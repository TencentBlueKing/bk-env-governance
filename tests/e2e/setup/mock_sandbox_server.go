package setup

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"

	"github.com/Tencent/bk-env-governance/pkg/extapi/txcmdb"
)

const (
	// SandboxE2EPassword 本地模拟使用的镜像初始密码，用于校验建单参数且不出现在输出中。
	SandboxE2EPassword = "sandbox-e2e-only-password"

	sandboxE2EClusterID  = "BCS-K8S-E2E-SANDBOX"
	sandboxAPIVersion    = "advanced.bkbcs.tencent.com/v1beta1"
	vpcIPClaimAPIVersion = "networking.tke.cloud.tencent.com/v1"
	annotationIPPolicy   = "tke.cloud.tencent.com/vpc-ip-claim-delete-policy"
	annotationRestartAt  = "advanced.bkbcs.tencent.com/restartedAt"
)

// SandboxCall 保留非敏感调用证据，用于验证跨系统时序与请求归属。
type SandboxCall struct {
	Action, Name, IP, AssetID, Operator, Scope string
	Constants                                  map[string]string
	Body                                       map[string]any
}

type sandboxTask struct {
	IP, AssetID string
	Started     bool
	Failed      bool
	Retries     int
}

// MockSandboxServer 在 HTTP 边界模拟控制器、内部 CMDB、BKCC 同步和 SOPS。
type MockSandboxServer struct {
	mu             sync.Mutex
	namespaces     map[string]*corev1.Namespace
	instances      map[string]*unstructured.Unstructured
	pods           map[string]*corev1.Pod
	pvcs           map[string]*corev1.PersistentVolumeClaim
	pvcExpandLeft  map[string]int
	ipClaims       map[string]*unstructured.Unstructured
	containers     map[string]*txcmdb.Container
	tasks          map[string]*sandboxTask
	removed        map[string]string
	removalChecks  map[string]int
	seq            int64
	calls          []SandboxCall
	podReady       bool
	sopsFailure    bool
	sopsFailures   int
	pvcExpandDelay int
}

var currentMockSandbox atomic.Pointer[MockSandboxServer]

func newMockSandboxServer() *MockSandboxServer {
	return &MockSandboxServer{
		namespaces:    map[string]*corev1.Namespace{},
		instances:     map[string]*unstructured.Unstructured{},
		pods:          map[string]*corev1.Pod{},
		pvcs:          map[string]*corev1.PersistentVolumeClaim{},
		pvcExpandLeft: map[string]int{},
		ipClaims:      map[string]*unstructured.Unstructured{},
		containers:    map[string]*txcmdb.Container{},
		tasks:         map[string]*sandboxTask{},
		removed:       map[string]string{},
		removalChecks: map[string]int{},
		podReady:      true,
	}
}

// CurrentMockSandboxServer 返回本轮完整沙箱链路的模拟状态。
func CurrentMockSandboxServer() *MockSandboxServer { return currentMockSandbox.Load() }

// Calls 返回调用证据副本。
func (m *MockSandboxServer) Calls() []SandboxCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]SandboxCall, len(m.calls))
	for i, call := range m.calls {
		result[i] = call
		if call.Constants != nil {
			result[i].Constants = map[string]string{}
			for key, value := range call.Constants {
				result[i].Constants[key] = value
			}
		}
	}
	return result
}

// SetPodReadiness 控制 Pod 是否已调度到母机（HostIP 是否可见）。
func (m *MockSandboxServer) SetPodReadiness(ready bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.podReady = ready
}

// SetSOPSFailure 控制已启动任务查询时返回 FAILED。
func (m *MockSandboxServer) SetSOPSFailure(fail bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sopsFailure = fail
}

// SetSOPSFailures 设置接下来启动的 n 个 SOPS 任务执行失败，用于模拟偶发失败。
func (m *MockSandboxServer) SetSOPSFailures(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sopsFailures = n
}

// SetPVCExpandDelay 设置 PVC 扩容需要经过多少次 GET 轮询才完成容量扩容，0 表示立即完成。
func (m *MockSandboxServer) SetPVCExpandDelay(polls int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pvcExpandDelay = polls
}

// IPClaimPolicy 返回指定名称 VpcIPClaim 的回收策略，不存在时 ok 为 false。
func (m *MockSandboxServer) IPClaimPolicy(name string) (policy string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, claim := range m.ipClaims {
		if claim.GetName() == name {
			policy, _, _ = unstructured.NestedString(claim.Object, "spec", "vpcIPClaimDeletePolicy")
			return policy, true
		}
	}
	return "", false
}

// PVCSize 返回指定 PVC 的 requests 和 status.capacity 容量字符串。
func (m *MockSandboxServer) PVCSize(name string) (req, cap string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, pvc := range m.pvcs {
		if pvc.Name != name {
			continue
		}
		if q, exists := pvc.Spec.Resources.Requests[corev1.ResourceStorage]; exists {
			req = q.String()
		}
		if q, exists := pvc.Status.Capacity[corev1.ResourceStorage]; exists {
			cap = q.String()
		}
		return req, cap, true
	}
	return "", "", false
}

// SandboxIP 按实例名查询沙箱 IP，供 Mock E2B 判断沙箱是否存在。
func (m *MockSandboxServer) SandboxIP(name string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, obj := range m.instances {
		if obj.GetName() == name {
			ip, _, _ := unstructured.NestedString(obj.Object, "status", "sandboxIP")
			return ip, true
		}
	}
	return "", false
}

// Counts 返回当前模拟的实例、Pod、固资和命名空间数量。
func (m *MockSandboxServer) Counts() (instances, pods, containers, namespaces int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.instances), len(m.pods), len(m.containers), len(m.namespaces)
}

// PVCUID 返回指定 PVC 的 UID，不存在时 ok 为 false。
func (m *MockSandboxServer) PVCUID(name string) (uid string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, pvc := range m.pvcs {
		if pvc.Name == name {
			return string(pvc.UID), true
		}
	}
	return "", false
}

// InstanceImage 返回实例主容器镜像与根盘镜像注解。
func (m *MockSandboxServer) InstanceImage(name string) (image, root string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, obj := range m.instances {
		if obj.GetName() != name {
			continue
		}
		containers, _, _ := unstructured.NestedSlice(obj.Object, "spec", "podTemplate", "containers")
		if len(containers) > 0 {
			image, _ = containers[0].(map[string]any)["image"].(string)
		}
		return image, obj.GetAnnotations()["bkenv.tencent.com/root-image"]
	}
	return "", ""
}

// sandboxClaimNames 返回实例 volumeClaimTemplates 中的 PVC 名称。
func sandboxClaimNames(obj *unstructured.Unstructured) []string {
	claims, _, _ := unstructured.NestedSlice(obj.Object, "spec", "volumeClaimTemplates")
	names := []string{}
	for _, raw := range claims {
		if claim, ok := raw.(map[string]any); ok {
			if name, _, _ := unstructured.NestedString(claim, "metadata", "name"); name != "" {
				names = append(names, name)
			}
		}
	}
	return names
}

// ensureClaims 模拟控制器按 volumeClaimTemplates 创建 PVC；同名 PVC 已存在时直接接管。
func (m *MockSandboxServer) ensureClaims(ns string, obj *unstructured.Unstructured) {
	claims, _, _ := unstructured.NestedSlice(obj.Object, "spec", "volumeClaimTemplates")
	for _, raw := range claims {
		claim, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _, _ := unstructured.NestedString(claim, "metadata", "name")
		if name == "" {
			continue
		}
		key := ns + "/" + name
		if m.pvcs[key] != nil {
			m.calls = append(m.calls, SandboxCall{Action: "pvc.reuse", Name: name})
			continue
		}
		m.seq++
		pvc := &corev1.PersistentVolumeClaim{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "PersistentVolumeClaim"},
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns, UID: types.UID(fmt.Sprintf("pvc-uid-%d", m.seq)),
				ResourceVersion: "1", Labels: obj.GetLabels(),
				OwnerReferences: []metav1.OwnerReference{{APIVersion: sandboxAPIVersion, Kind: "SandboxInstance",
					Name: obj.GetName(), UID: obj.GetUID()}}},
			Status: corev1.PersistentVolumeClaimStatus{Phase: corev1.ClaimBound},
		}
		if storage, _, _ := unstructured.NestedString(claim, "spec", "resources", "requests", "storage"); storage != "" {
			if qty, err := resource.ParseQuantity(storage); err == nil {
				pvc.Spec.Resources.Requests = corev1.ResourceList{corev1.ResourceStorage: qty}
				pvc.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: qty}
			}
		}
		m.pvcs[key] = pvc
		m.calls = append(m.calls, SandboxCall{Action: "pvc.create", Name: name})
	}
}

// releaseClaims 模拟控制器删除实例时的 PVC 处理：Retain 摘除 ownerReference，Delete 删除 PVC。
func (m *MockSandboxServer) releaseClaims(ns string, obj *unstructured.Unstructured) {
	retention, _, _ := unstructured.NestedString(obj.Object, "spec", "retention", "pvc")
	for _, name := range sandboxClaimNames(obj) {
		key := ns + "/" + name
		pvc := m.pvcs[key]
		if pvc == nil {
			continue
		}
		if retention == "Retain" {
			pvc.OwnerReferences = nil
			continue
		}
		delete(m.pvcs, key)
		m.calls = append(m.calls, SandboxCall{Action: "pvc.delete", Name: name})
	}
}

func serveSandboxExternalAPI(w http.ResponseWriter, r *http.Request) {
	m := CurrentMockSandboxServer()
	if m == nil {
		http.Error(w, "沙箱模拟未启动", http.StatusServiceUnavailable)
		return
	}
	m.ServeHTTP(w, r)
}

func sandboxJSON(w http.ResponseWriter, code int, body any) { writeExtAPIJSON(w, code, body) }

func sandboxK8sError(w http.ResponseWriter, code int, reason, name string) {
	sandboxJSON(w, code, &metav1.Status{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"},
		Status: "Failure", Code: int32(code), Reason: metav1.StatusReason(reason), Message: reason + ": " + name})
}

func sandboxDecode(w http.ResponseWriter, r *http.Request, value any) bool {
	// typed K8s client 默认以 protobuf 写核心资源；动态 CR 客户端仍使用 JSON。
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/vnd.kubernetes.protobuf") {
		obj, ok := value.(runtime.Object)
		if !ok {
			http.Error(w, "protobuf 请求必须为 K8s 对象", http.StatusBadRequest)
			return false
		}
		raw, err := io.ReadAll(r.Body)
		if err == nil {
			_, _, err = scheme.Codecs.UniversalDeserializer().Decode(raw, nil, obj)
		}
		if err != nil {
			http.Error(w, "K8s protobuf 请求非法", http.StatusBadRequest)
			return false
		}
		return true
	}
	if err := json.NewDecoder(r.Body).Decode(value); err != nil {
		http.Error(w, "请求 JSON 非法", http.StatusBadRequest)
		return false
	}
	return true
}

func (m *MockSandboxServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	path := r.URL.Path
	switch {
	case strings.HasPrefix(path, "/api/bk-sops/"):
		m.serveSOPS(w, r)
	case path == "/api/bk-cmdb/prod/api/v3/hosts/list_hosts_without_app":
		m.serveBKCC(w, r)
	case strings.HasPrefix(path, "/cmdb-service-"):
		m.serveCMDB(w, r)
	case strings.HasPrefix(path, "/apis/"+sandboxAPIVersion+"/namespaces/"):
		m.serveInstances(w, r)
	case strings.HasPrefix(path, "/apis/"+vpcIPClaimAPIVersion+"/namespaces/"):
		m.serveIPClaims(w, r)
	case strings.HasPrefix(path, "/api/v1/namespaces"):
		m.serveCore(w, r)
	case path == "/api/v1/persistentvolumes" && r.Method == http.MethodGet:
		sandboxJSON(w, 200, &corev1.PersistentVolumeList{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "PersistentVolumeList"}, Items: []corev1.PersistentVolume{}})
	default:
		sandboxK8sError(w, 404, "NotFound", path)
	}
}

func (m *MockSandboxServer) serveCore(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 3 && r.Method == http.MethodPost {
		var ns corev1.Namespace
		if !sandboxDecode(w, r, &ns) {
			return
		}
		if m.namespaces[ns.Name] != nil {
			sandboxK8sError(w, 409, "AlreadyExists", ns.Name)
			return
		}
		ns.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "Namespace"}
		ns.Status.Phase = corev1.NamespaceActive
		m.namespaces[ns.Name] = ns.DeepCopy()
		m.calls = append(m.calls, SandboxCall{Action: "namespace.create", Name: ns.Name})
		sandboxJSON(w, 201, &ns)
		return
	}
	if len(parts) < 4 {
		sandboxK8sError(w, 404, "NotFound", r.URL.Path)
		return
	}
	ns := parts[3]
	if len(parts) == 4 {
		value := m.namespaces[ns]
		if value == nil {
			sandboxK8sError(w, 404, "NotFound", ns)
			return
		}
		switch r.Method {
		case http.MethodGet:
			sandboxJSON(w, 200, value)
		case http.MethodDelete:
			for key := range m.instances {
				if strings.HasPrefix(key, ns+"/") {
					sandboxK8sError(w, 409, "Conflict", ns)
					return
				}
			}
			delete(m.namespaces, ns)
			m.calls = append(m.calls, SandboxCall{Action: "namespace.delete", Name: ns})
			sandboxJSON(w, 200, &metav1.Status{Status: "Success"})
		default:
			sandboxK8sError(w, 405, "MethodNotAllowed", ns)
		}
		return
	}
	if parts[4] == "persistentvolumeclaims" {
		m.servePVC(w, r, ns, parts)
		return
	}
	if len(parts) == 6 && parts[4] == "pods" && r.Method == http.MethodGet {
		pod := m.pods[ns+"/"+parts[5]]
		if pod == nil {
			sandboxK8sError(w, 404, "NotFound", parts[5])
			return
		}
		copy := pod.DeepCopy()
		if !m.podReady {
			copy.Status.HostIP = ""
		}
		m.calls = append(m.calls, SandboxCall{Action: "pod.get", Name: pod.Name, IP: pod.Status.PodIP})
		sandboxJSON(w, 200, copy)
		return
	}
	sandboxK8sError(w, 404, "NotFound", r.URL.Path)
}

func (m *MockSandboxServer) servePVC(w http.ResponseWriter, r *http.Request, ns string, parts []string) {
	if len(parts) == 5 && r.Method == http.MethodGet {
		selector, err := labels.Parse(r.URL.Query().Get("labelSelector"))
		if err != nil {
			sandboxK8sError(w, 400, "BadRequest", "labelSelector")
			return
		}
		items := []corev1.PersistentVolumeClaim{}
		for key, pvc := range m.pvcs {
			if strings.HasPrefix(key, ns+"/") && selector.Matches(labels.Set(pvc.Labels)) {
				items = append(items, *pvc.DeepCopy())
			}
		}
		sandboxJSON(w, 200, &corev1.PersistentVolumeClaimList{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "PersistentVolumeClaimList"}, Items: items})
		return
	}
	if len(parts) != 6 {
		sandboxK8sError(w, 404, "NotFound", r.URL.Path)
		return
	}
	key := ns + "/" + parts[5]
	current := m.pvcs[key]
	if current == nil {
		sandboxK8sError(w, 404, "NotFound", parts[5])
		return
	}
	switch r.Method {
	case http.MethodGet:
		if left := m.pvcExpandLeft[key]; left > 0 {
			left--
			m.pvcExpandLeft[key] = left
			if left == 0 {
				if reqQty, ok := current.Spec.Resources.Requests[corev1.ResourceStorage]; ok {
					current.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: reqQty}
				}
				current.Status.Conditions = nil
			} else {
				current.Status.Conditions = []corev1.PersistentVolumeClaimCondition{
					{Type: corev1.PersistentVolumeClaimFileSystemResizePending, Status: corev1.ConditionTrue},
				}
			}
		}
		sandboxJSON(w, 200, current)
	case http.MethodPut:
		var pvc corev1.PersistentVolumeClaim
		if !sandboxDecode(w, r, &pvc) {
			return
		}
		if pvc.ResourceVersion != current.ResourceVersion {
			sandboxK8sError(w, 409, "Conflict", parts[5])
			return
		}
		version, _ := strconv.Atoi(current.ResourceVersion)
		pvc.ResourceVersion = strconv.Itoa(version + 1)
		pvc.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "PersistentVolumeClaim"}
		oldReq := current.Spec.Resources.Requests[corev1.ResourceStorage]
		newReq := pvc.Spec.Resources.Requests[corev1.ResourceStorage]
		if newReq.Cmp(oldReq) > 0 {
			if m.pvcExpandDelay > 0 {
				pvc.Status.Capacity = current.Status.Capacity.DeepCopy()
				pvc.Status.Conditions = []corev1.PersistentVolumeClaimCondition{
					{Type: corev1.PersistentVolumeClaimResizing, Status: corev1.ConditionTrue},
				}
				m.pvcExpandLeft[key] = m.pvcExpandDelay
			} else {
				pvc.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: newReq}
				pvc.Status.Conditions = nil
			}
		}
		m.pvcs[key] = pvc.DeepCopy()
		m.calls = append(m.calls, SandboxCall{Action: "pvc.update", Name: pvc.Name})
		sandboxJSON(w, 200, &pvc)
	case http.MethodDelete:
		delete(m.pvcs, key)
		delete(m.pvcExpandLeft, key)
		m.calls = append(m.calls, SandboxCall{Action: "pvc.delete", Name: parts[5]})
		sandboxJSON(w, 200, &metav1.Status{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"}, Status: "Success"})
	default:
		sandboxK8sError(w, 405, "MethodNotAllowed", parts[5])
	}
}

func (m *MockSandboxServer) serveIPClaims(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 7 || parts[5] != "vpcipclaims" {
		sandboxK8sError(w, 404, "NotFound", r.URL.Path)
		return
	}
	ns, name := parts[4], parts[6]
	key := ns + "/" + name
	current := m.ipClaims[key]
	if current == nil {
		sandboxK8sError(w, 404, "NotFound", name)
		return
	}
	switch r.Method {
	case http.MethodGet:
		sandboxJSON(w, 200, current)
	case http.MethodPut:
		var obj unstructured.Unstructured
		if !sandboxDecode(w, r, &obj) {
			return
		}
		if obj.GetResourceVersion() != current.GetResourceVersion() {
			sandboxK8sError(w, 409, "Conflict", name)
			return
		}
		version, _ := strconv.Atoi(current.GetResourceVersion())
		obj.SetResourceVersion(strconv.Itoa(version + 1))
		m.ipClaims[key] = obj.DeepCopy()
		policy, _, _ := unstructured.NestedString(obj.Object, "spec", "vpcIPClaimDeletePolicy")
		m.calls = append(m.calls, SandboxCall{Action: "ipclaim.update", Name: name, Body: map[string]any{"policy": policy}})
		sandboxJSON(w, 200, &obj)
	case http.MethodDelete:
		delete(m.ipClaims, key)
		m.calls = append(m.calls, SandboxCall{Action: "ipclaim.delete", Name: name})
		sandboxJSON(w, 200, &metav1.Status{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"}, Status: "Success"})
	default:
		sandboxK8sError(w, 405, "MethodNotAllowed", name)
	}
}

func (m *MockSandboxServer) serveInstances(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 6 || parts[5] != "sandboxinstances" {
		sandboxK8sError(w, 404, "NotFound", r.URL.Path)
		return
	}
	ns := parts[4]
	name := ""
	if len(parts) == 7 {
		name = parts[6]
	}
	key := ns + "/" + name
	switch r.Method {
	case http.MethodGet:
		if name != "" {
			if obj := m.instances[key]; obj != nil {
				sandboxJSON(w, 200, obj)
			} else {
				sandboxK8sError(w, 404, "NotFound", name)
			}
			return
		}
		selector, err := labels.Parse(r.URL.Query().Get("labelSelector"))
		if err != nil {
			sandboxK8sError(w, 400, "BadRequest", "labelSelector")
			return
		}
		items := []unstructured.Unstructured{}
		for k, obj := range m.instances {
			if strings.HasPrefix(k, ns+"/") && selector.Matches(labels.Set(obj.GetLabels())) {
				items = append(items, *obj.DeepCopy())
			}
		}
		sort.Slice(items, func(i, j int) bool { return items[i].GetName() < items[j].GetName() })
		sandboxJSON(w, 200, map[string]any{"apiVersion": sandboxAPIVersion, "kind": "SandboxInstanceList",
			"metadata": map[string]any{}, "items": items})
	case http.MethodPost, http.MethodPut:
		var obj unstructured.Unstructured
		if !sandboxDecode(w, r, &obj) {
			return
		}
		if r.Method == http.MethodPost {
			name = obj.GetName()
			key = ns + "/" + name
		}
		current := m.instances[key]
		if r.Method == http.MethodPost && current != nil {
			sandboxK8sError(w, 409, "AlreadyExists", name)
			return
		}
		if r.Method == http.MethodPut {
			if current == nil {
				sandboxK8sError(w, 404, "NotFound", name)
				return
			}
			if obj.GetName() != name || obj.GetUID() != current.GetUID() || obj.GetResourceVersion() == "" ||
				obj.GetResourceVersion() != current.GetResourceVersion() {
				sandboxK8sError(w, 409, "Conflict", name)
				return
			}
			version, err := strconv.Atoi(current.GetResourceVersion())
			if err != nil {
				sandboxK8sError(w, 500, "InternalError", name)
				return
			}
			obj.SetResourceVersion(strconv.Itoa(version + 1))
			obj.SetDeletionTimestamp(current.GetDeletionTimestamp())
			if obj.GetDeletionTimestamp() != nil && len(obj.GetFinalizers()) == 0 {
				delete(m.instances, key)
				m.calls = append(m.calls, SandboxCall{Action: "cr.finalized", Name: name})
				sandboxJSON(w, 200, &obj)
				return
			}
			if retention, _, _ := unstructured.NestedString(obj.Object, "spec", "retention", "pvc"); retention == "Retain" {
				for _, claim := range sandboxClaimNames(&obj) {
					if pvc := m.pvcs[ns+"/"+claim]; pvc != nil {
						pvc.OwnerReferences = nil
					}
				}
			}
			// 模拟存量 CR 新增 volumeClaimTemplates 时控制器自动创建 PVC，以及 restartedAt 触发重建 Pod。
			m.ensureClaims(ns, &obj)
			if obj.GetAnnotations()[annotationRestartAt] != current.GetAnnotations()[annotationRestartAt] {
				ip, _, _ := unstructured.NestedString(obj.Object, "status", "sandboxIP")
				if claim := m.ipClaims[key]; claim != nil {
					policy, _, _ := unstructured.NestedString(claim.Object, "spec", "vpcIPClaimDeletePolicy")
					if policy != "Never" {
						m.seq++
						ip = fmt.Sprintf("10.240.%d.%d", m.seq/250, (m.seq%250)+1)
						_ = unstructured.SetNestedField(claim.Object, ip, "spec", "vpcIP")
					}
				}
				m.seq++
				_ = unstructured.SetNestedField(obj.Object, ip, "status", "sandboxIP")
				m.pods[ns+"/"+name+"-pod"] = &corev1.Pod{
					TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Pod"},
					ObjectMeta: metav1.ObjectMeta{
						Name: name + "-pod", Namespace: ns, UID: types.UID(fmt.Sprintf("pod-uid-%d", m.seq)),
						OwnerReferences: []metav1.OwnerReference{{
							APIVersion: sandboxAPIVersion, Kind: "SandboxInstance", Name: obj.GetName(), UID: obj.GetUID(),
						}},
					},
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{{Name: "main", Image: "mirrors.tencent.com/bkenv/ubuntu:latest"}},
					},
					Status: corev1.PodStatus{
						Phase: corev1.PodRunning, PodIP: ip, HostIP: "10.200.0.10",
						Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}},
						ContainerStatuses: []corev1.ContainerStatus{{
							Name: "main", Ready: true, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
						}},
					},
				}
				m.calls = append(m.calls, SandboxCall{Action: "pod.recreate", Name: name, IP: ip})
			}
		} else {
			if m.namespaces[ns] == nil {
				sandboxK8sError(w, 404, "NotFound", ns)
				return
			}
			m.seq++
			obj.SetUID(types.UID(fmt.Sprintf("sandbox-uid-%d", m.seq)))
			obj.SetResourceVersion("1")
			obj.SetGeneration(1)
			ip := fmt.Sprintf("10.240.%d.%d", m.seq/250, (m.seq%250)+1)
			if existingClaim := m.ipClaims[key]; existingClaim != nil {
				if claimedIP, _, _ := unstructured.NestedString(existingClaim.Object, "spec", "vpcIP"); claimedIP != "" {
					ip = claimedIP
				}
			} else {
				policy := obj.GetAnnotations()[annotationIPPolicy]
				if policy == "" {
					policy = "Immediate"
				}
				m.ipClaims[key] = &unstructured.Unstructured{Object: map[string]any{
					"apiVersion": vpcIPClaimAPIVersion,
					"kind":       "VpcIPClaim",
					"metadata":   map[string]any{"name": name, "namespace": ns, "resourceVersion": "1"},
					"spec":       map[string]any{"vpcIP": ip, "vpcIPClaimDeletePolicy": policy},
					"status":     map[string]any{"phase": "Bound"},
				}}
			}
			obj.Object["status"] = map[string]any{"phase": "Running", "sandboxIP": ip, "podName": name + "-pod",
				"observedGeneration": int64(1),
				"conditions":         []any{map[string]any{"type": "Ready", "status": "True"}}}
			m.pods[ns+"/"+name+"-pod"] = &corev1.Pod{
				TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Pod"},
				ObjectMeta: metav1.ObjectMeta{
					Name: name + "-pod", Namespace: ns, UID: types.UID(fmt.Sprintf("pod-uid-%d", m.seq)),
					OwnerReferences: []metav1.OwnerReference{{
						APIVersion: sandboxAPIVersion, Kind: "SandboxInstance", Name: obj.GetName(), UID: obj.GetUID(),
					}},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{Name: "main", Image: "mirrors.tencent.com/bkenv/ubuntu:latest"}},
				},
				Status: corev1.PodStatus{
					Phase: corev1.PodRunning, PodIP: ip, HostIP: "10.200.0.10",
					Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}},
					ContainerStatuses: []corev1.ContainerStatus{{
						Name: "main", Ready: true, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
					}},
				},
			}
			rootImage := obj.GetAnnotations()["bkenv.tencent.com/root-image"]
			m.calls = append(m.calls, SandboxCall{Action: "cr.create", Name: name, IP: ip,
				Body: map[string]any{"uid": string(obj.GetUID()), "root_image": rootImage}})
			m.ensureClaims(ns, &obj)
		}
		obj.SetNamespace(ns)
		m.instances[key] = obj.DeepCopy()
		code := 200
		if r.Method == http.MethodPost {
			code = 201
		}
		sandboxJSON(w, code, &obj)
	case http.MethodDelete:
		obj := m.instances[key]
		if obj == nil {
			sandboxK8sError(w, 404, "NotFound", name)
			return
		}
		ip, _, _ := unstructured.NestedString(obj.Object, "status", "sandboxIP")
		asset, _ := txcmdb.AssetIDForIP(ip)
		if m.containers[asset] != nil || m.removed[asset] != "" && m.removalChecks[ip] < 2 {
			sandboxK8sError(w, 409, "Conflict", "资产尚未回收")
			return
		}
		delete(m.pods, ns+"/"+name+"-pod")
		if claim := m.ipClaims[key]; claim != nil {
			if policy, _, _ := unstructured.NestedString(claim.Object, "spec", "vpcIPClaimDeletePolicy"); policy != "Never" {
				delete(m.ipClaims, key)
			}
		}
		m.releaseClaims(ns, obj)
		m.calls = append(m.calls, SandboxCall{Action: "cr.delete", Name: name, IP: ip, AssetID: asset})
		if len(obj.GetFinalizers()) > 0 {
			// 控制器完成清理后仅剩外部 finalizer，CR 以 Terminating 保留。
			if obj.GetDeletionTimestamp() == nil {
				now := metav1.Now()
				obj.SetDeletionTimestamp(&now)
				version, _ := strconv.Atoi(obj.GetResourceVersion())
				obj.SetResourceVersion(strconv.Itoa(version + 1))
			}
			sandboxJSON(w, 200, obj)
			return
		}
		delete(m.instances, key)
		sandboxJSON(w, 200, &metav1.Status{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"}, Status: "Success"})
	default:
		sandboxK8sError(w, 405, "MethodNotAllowed", name)
	}
}
