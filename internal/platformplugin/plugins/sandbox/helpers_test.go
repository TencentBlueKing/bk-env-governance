package sandbox

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bksops"
	"github.com/Tencent/bk-env-governance/pkg/extapi/txcmdb"
)

const (
	testClusterID     = "BCS-K8S-42222"
	testClusterName   = "gz-pvm-01"
	testSpaceID       = "space-k3m9x2qa"
	testEnvID         = "env-p3q8n5yz"
	testComponentID   = "cmp-j4w6r1cd"
	testComponentName = "game-svr"
	testNamespace     = "bkenv-sbx-" + testSpaceID
	testLegacyNS      = "bkenv-sandbox"
	testOperator      = "alice"
)

// fakeCluster 单个 fake 集群的客户端。
type fakeCluster struct {
	core *k8sfake.Clientset
	dyn  *dynamicfake.FakeDynamicClient
}

func newFakeCluster() *fakeCluster {
	return &fakeCluster{
		core: k8sfake.NewClientset(),
		dyn: dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
			map[schema.GroupVersionResource]string{
				sandboxGVR:    "SandboxInstanceList",
				vpcIPClaimGVR: "VpcIPClaimList",
			}),
	}
}

// fakeFactory 按集群 ID 返回各自的 fake 客户端；未单独登记的集群 ID 使用默认集群。
type fakeFactory struct {
	def      *fakeCluster
	clusters map[string]*fakeCluster
}

func (f *fakeFactory) pick(clusterID string) *fakeCluster {
	if c, ok := f.clusters[clusterID]; ok {
		return c
	}
	return f.def
}

func (f *fakeFactory) GetClientset(_ context.Context, clusterID string) (kubernetes.Interface, error) {
	return f.pick(clusterID).core, nil
}

func (f *fakeFactory) GetDynamicClient(_ context.Context, clusterID string) (dynamic.Interface, error) {
	return f.pick(clusterID).dyn, nil
}

type testEnv struct {
	external *fakeDelivery
	plugin   *sandboxPlugin
	core     *k8sfake.Clientset
	dyn      *dynamicfake.FakeDynamicClient
	factory  *fakeFactory
	now      time.Time
}

// addCluster 追加登记一个沙箱集群并为其准备独立的 fake 客户端。
func (e *testEnv) addCluster(t *testing.T, cluster pluginconfig.SandboxClusterConfig) *fakeCluster {
	t.Helper()
	cfg := pluginconfig.SandboxConfig{
		Clusters: append(append([]pluginconfig.SandboxClusterConfig(nil), e.plugin.sandboxCfg.Clusters...), cluster),
		Delivery: testDeliveryConfig(),
	}
	cfg.Normalize()
	require.NoError(t, cfg.Validate())
	e.plugin.sandboxCfg = cfg
	fc := newFakeCluster()
	e.factory.clusters[cluster.ClusterID] = fc
	return fc
}

// enrichFor 以指定组件 / 空间 / 环境模拟 handler 的 EnrichConfig 注入。
func (e *testEnv) enrichFor(config map[string]any, componentID, spaceID, envID string) map[string]any {
	reqCtx := map[string]string{
		"business_id":    "1001",
		"component_name": testComponentName,
	}
	if spaceID != "" {
		reqCtx["space_id"] = spaceID
	}
	if envID != "" {
		reqCtx["environment_id"] = envID
	}
	e.plugin.EnrichConfig("create", config, plugin.ActionContext{
		Operator: testOperator, ComponentID: componentID, RequestContext: reqCtx,
	})
	return config
}

func testClusterConfig() pluginconfig.SandboxClusterConfig {
	return pluginconfig.SandboxClusterConfig{
		Name:      testClusterName,
		ClusterID: testClusterID,
		Namespace: testLegacyNS,
		Default:   true,
	}
}

func testDeliveryConfig() pluginconfig.SandboxDeliveryConfig {
	return pluginconfig.SandboxDeliveryConfig{
		BusinessLevel3ID:        307206041,
		MaintenanceDepartmentID: 3,
		InitialPassword:         "test-initial-secret",
		OSName:                  "Ubuntu",
		OSKernelVersion:         "6.6",
	}
}

func newTestEnv(t *testing.T, mutate func(*pluginconfig.SandboxClusterConfig), opts ...Option) *testEnv {
	t.Helper()
	cluster := testClusterConfig()
	if mutate != nil {
		mutate(&cluster)
	}
	cfg := pluginconfig.SandboxConfig{
		Clusters: []pluginconfig.SandboxClusterConfig{cluster},
		Delivery: testDeliveryConfig(),
	}
	cfg.Normalize()
	require.NoError(t, cfg.Validate())

	def := newFakeCluster()
	env := &testEnv{
		core: def.core, dyn: def.dyn, now: time.Date(2026, 10, 26, 10, 0, 0, 0, time.UTC),
		factory: &fakeFactory{def: def, clusters: map[string]*fakeCluster{}},
	}
	env.external = &fakeDelivery{
		containers:  map[string]*txcmdb.Container{},
		tasks:       map[string]string{},
		taskRetries: map[string]int{},
	}
	allOpts := append([]Option{
		WithClock(func() time.Time { return env.now }),
		WithDeliveryClients(env.external, env.external, env.external),
	}, opts...)
	env.plugin = New(env.factory, cfg, nil, allOpts...).(*sandboxPlugin)
	return env
}

func baseConfig() map[string]any {
	return map[string]any{
		"instance_type":  "managed",
		"component_type": "sandbox",
		"replicas":       float64(2),
		"spec":           map[string]any{"cpu": float64(2), "memory": "4Gi"},
		"image":          "mirrors.tencent.com/tencentos/tencentos4-gnome:latest",
		"root_disk":      map[string]any{"size": "200Gi"},
		"data_disks": []any{
			map[string]any{"name": "data", "mount_path": "/data", "size": "500Gi"},
		},
		"volumes": []any{
			map[string]any{"name": "pkg", "nfs": "198.51.100.17:/w01anzue", "mount_path": "/data/home/user00/pkg", "read_only": true},
		},
	}
}

// enrich 模拟 handler 的 EnrichConfig 注入。
func (e *testEnv) enrich(config map[string]any) map[string]any {
	e.plugin.EnrichConfig("create", config, plugin.ActionContext{
		Operator:    testOperator,
		ComponentID: testComponentID,
		RequestContext: map[string]string{
			"space_id":       testSpaceID,
			"environment_id": testEnvID,
			"business_id":    "1001",
			"component_name": testComponentName,
		},
	})
	return config
}

func (e *testEnv) instance(t *testing.T, name string) *unstructured.Unstructured {
	t.Helper()
	obj, err := e.dyn.Resource(sandboxGVR).Namespace(testNamespace).Get(context.Background(), name, metav1.GetOptions{})
	require.NoError(t, err)
	return obj
}

func (e *testEnv) listInstances(t *testing.T, namespace string) []unstructured.Unstructured {
	t.Helper()
	list, err := e.dyn.Resource(sandboxGVR).Namespace(namespace).List(context.Background(), metav1.ListOptions{})
	require.NoError(t, err)
	return list.Items
}

// markReady 将实例状态置为 Running + Ready 并分配 IP。
func (e *testEnv) markReady(t *testing.T, name, ip string, readySince time.Time) {
	t.Helper()
	obj := e.instance(t, name)
	require.NoError(t, unstructured.SetNestedMap(obj.Object, map[string]any{
		"phase":     "Running",
		"sandboxIP": ip,
		"nodeName":  "198.51.100.24",
		"conditions": []any{map[string]any{
			"type": "Ready", "status": "True", "lastTransitionTime": readySince.Format(time.RFC3339),
		}},
	}, "status"))
	_, err := e.dyn.Resource(sandboxGVR).Namespace(testNamespace).Update(context.Background(), obj, metav1.UpdateOptions{})
	require.NoError(t, err)
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: testNamespace},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, PodIP: ip, HostIP: "198.51.100.24"}}
	if _, err := e.core.CoreV1().Pods(testNamespace).Get(context.Background(), name, metav1.GetOptions{}); err == nil {
		_, err = e.core.CoreV1().Pods(testNamespace).Update(context.Background(), pod, metav1.UpdateOptions{})
		require.NoError(t, err)
	} else {
		_, err = e.core.CoreV1().Pods(testNamespace).Create(context.Background(), pod, metav1.CreateOptions{})
		require.NoError(t, err)
	}
}

// fakeDelivery 模拟外部平台真实状态变化，断言针对插件交付与回收结果。
type fakeDelivery struct {
	containers       map[string]*txcmdb.Container
	tasks            map[string]string
	taskRetries      map[string]int
	cachedSnapshot   *bksops.StatusData
	staleStatusPolls int // 模拟标准运维 get_task_status 10 秒缓存命中的轮询次数
	created          int
	nodeRetries      int
	retriedTaskIDs   []string
	retriedNodeIDs   []string
	ccDelay          bool
	removeDelay      bool
	createErr        error
	operateErr       error
	noFailedNodes    bool
	state            string
	failExecutions   int // 前 N 次执行（含首次启动与节点重试）失败
	constants        map[string]string
	events           []string
}

func (f *fakeDelivery) QueryContainer(_ context.Context, id string) (*txcmdb.Container, error) {
	return f.containers[id], nil
}
func (f *fakeDelivery) QueryHostAsset(_ context.Context, _ string) (string, error) {
	return "TC260603014923", nil
}
func (f *fakeDelivery) AddContainer(_ context.Context, r txcmdb.AddContainerRequest) (*txcmdb.Container, error) {
	c := &txcmdb.Container{AssetID: r.AssetID, ServerID: int64(len(f.containers) + 1)}
	f.containers[r.AssetID] = c
	f.events = append(f.events, "add")
	return c, nil
}
func (f *fakeDelivery) BindIPv4(_ context.Context, ip, id, _ string) error {
	f.containers[id].IPs = []string{ip}
	f.events = append(f.events, "bind")
	return nil
}
func (f *fakeDelivery) UnbindIPv4(_ context.Context, _, id, _ string) error {
	f.containers[id].IPs = nil
	f.events = append(f.events, "unbind")
	return nil
}
func (f *fakeDelivery) DeleteContainer(_ context.Context, _ int64, id, _ string) error {
	delete(f.containers, id)
	f.events = append(f.events, "delete-asset")
	return nil
}
func (f *fakeDelivery) ListHostsByIP(_ context.Context, ip string) ([]bkcc.Host, error) {
	if f.ccDelay {
		return nil, nil
	}
	for _, c := range f.containers {
		if len(c.IPs) > 0 && c.IPs[0] == ip {
			return []bkcc.Host{{ID: c.ServerID, IP: ip, AssetID: c.AssetID}}, nil
		}
	}
	if f.removeDelay {
		id, _ := txcmdb.AssetIDForIP(ip)
		return []bkcc.Host{{ID: 1, IP: ip, AssetID: id}}, nil
	}
	return nil, nil
}
func (f *fakeDelivery) CreateTask(_ context.Context, _ *bksops.CreateTaskPathParas, r *bksops.CreateTaskRequest) (*bksops.CreateTaskResponse, error) {
	f.created++
	f.constants = r.Constants
	if f.createErr != nil {
		return nil, f.createErr
	}
	id := strconv.Itoa(f.created)
	f.tasks[id] = string(bksops.StateCreated)
	return &bksops.CreateTaskResponse{Result: true, Data: &bksops.ResData{TaskID: f.created, TaskURL: "https://sops.example/task/" + id}}, nil
}
func (f *fakeDelivery) StartTask(_ context.Context, p *bksops.TaskPathParas, _ *bksops.StartTaskRequest) (*bksops.StartTaskResponse, error) {
	f.tasks[p.TaskID] = string(bksops.StateFinished)
	if f.failExecutions > 0 {
		f.failExecutions--
		f.tasks[p.TaskID] = string(bksops.StateFailed)
	}
	if f.state != "" {
		f.tasks[p.TaskID] = f.state
	}
	return &bksops.StartTaskResponse{Result: true}, nil
}
func (f *fakeDelivery) OperateNode(_ context.Context, p *bksops.TaskPathParas, req *bksops.OperateNodeRequest) (*bksops.OperateNodeResponse, error) {
	if f.operateErr != nil {
		return nil, f.operateErr
	}
	f.nodeRetries++
	f.retriedTaskIDs = append(f.retriedTaskIDs, p.TaskID)
	f.retriedNodeIDs = append(f.retriedNodeIDs, req.NodeID)
	if f.staleStatusPolls > 0 {
		prevRetry := f.taskRetries[p.TaskID]
		f.cachedSnapshot = &bksops.StatusData{
			ID:    "root-" + p.TaskID,
			State: string(bksops.StateFailed),
			Children: map[string]bksops.StatusData{
				"node-pwd":   {ID: "node-pwd", Name: "修改密码", State: string(bksops.StateFinished)},
				"node-agent": {ID: "node-agent", Name: "蓝鲸-Agent安装", State: string(bksops.StateFailed), Retry: prevRetry},
			},
		}
	}
	f.taskRetries[p.TaskID]++
	if f.failExecutions > 0 {
		f.failExecutions--
		f.tasks[p.TaskID] = string(bksops.StateFailed)
	} else if f.state != "" {
		f.tasks[p.TaskID] = f.state
	} else {
		f.tasks[p.TaskID] = string(bksops.StateFinished)
	}
	return &bksops.OperateNodeResponse{Result: true}, nil
}
func (f *fakeDelivery) GetTaskStatus(_ context.Context, p *bksops.TaskPathParas, _ *bksops.StartTaskRequest) (*bksops.TaskStatusResponse, error) {
	if f.staleStatusPolls > 0 && f.cachedSnapshot != nil {
		f.staleStatusPolls--
		snap := *f.cachedSnapshot
		if f.staleStatusPolls == 0 {
			f.cachedSnapshot = nil
		}
		return &bksops.TaskStatusResponse{Result: true, Data: &snap}, nil
	}
	state := f.tasks[p.TaskID]
	if f.state != "" {
		state = f.state
	}
	data := &bksops.StatusData{ID: "root-" + p.TaskID, State: state}
	if bksops.TaskState(state) == bksops.StateFailed && !f.noFailedNodes {
		data.Children = map[string]bksops.StatusData{
			"node-pwd":   {ID: "node-pwd", Name: "修改密码", State: string(bksops.StateFinished)},
			"node-agent": {ID: "node-agent", Name: "蓝鲸-Agent安装", State: string(bksops.StateFailed), Retry: f.taskRetries[p.TaskID]},
		}
	}
	return &bksops.TaskStatusResponse{Result: true, Data: data}, nil
}
func (f *fakeDelivery) GetBusinessTemplateList(context.Context, *bksops.TemplateListPathPara, *bksops.TemplateRequest) ([]*bksops.TemplateData, error) {
	return nil, nil
}
func (f *fakeDelivery) GetBusinessTemplateInfo(context.Context, *bksops.TemplateDetailPathPara, *bksops.TemplateRequest) ([]bksops.ConstantValue, error) {
	return nil, nil
}

func (e *testEnv) finishDelivery(t *testing.T, config map[string]any) *plugin.ExecuteComponentResponse {
	t.Helper()
	var response *plugin.ExecuteComponentResponse
	for i := 0; i < 12; i++ {
		response = asResponse(t, must(t)(e.plugin.Get(context.Background(), config)))
		if response.ComponentReady {
			return response
		}
		require.NotEqual(t, phaseFailed, response.ComponentPhase, outputMessage(response.Output))
	}
	t.Fatal("交付未完成")
	return response
}

func (e *testEnv) pollUntilFailed(t *testing.T, config map[string]any) *plugin.ExecuteComponentResponse {
	t.Helper()
	for i := 0; i < 20; i++ {
		response := asResponse(t, must(t)(e.plugin.Get(context.Background(), config)))
		if response.ComponentPhase == phaseFailed {
			return response
		}
	}
	t.Fatal("交付未失败")
	return nil
}

func (e *testEnv) markAllReady(t *testing.T, ips ...string) {
	t.Helper()
	for i, ip := range ips {
		e.markReady(t, instanceName(testComponentName, testComponentID, i), ip, e.now.Add(-time.Minute))
	}
}

func asResponse(t *testing.T, v any) *plugin.ExecuteComponentResponse {
	t.Helper()
	resp, ok := v.(*plugin.ExecuteComponentResponse)
	require.True(t, ok, "expected *ExecuteComponentResponse, got %T", v)
	return resp
}

func outputMap(t *testing.T, resp *plugin.ExecuteComponentResponse) map[string]any {
	t.Helper()
	out, ok := resp.Output.(map[string]any)
	require.True(t, ok)
	return out
}

func outputHosts(t *testing.T, resp *plugin.ExecuteComponentResponse) []map[string]any {
	t.Helper()
	raw, ok := outputMap(t, resp)["hosts"].([]any)
	require.True(t, ok)
	hosts := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		h, ok := item.(map[string]any)
		require.True(t, ok)
		hosts = append(hosts, h)
	}
	return hosts
}

func mustQuantity(value string) resource.Quantity {
	return resource.MustParse(value)
}
