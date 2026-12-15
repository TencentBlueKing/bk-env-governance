package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bksops"
	"github.com/Tencent/bk-env-governance/pkg/extapi/txcmdb"
)

const annotationDelivery = "bkenv.tencent.com/delivery"

// deliveryState 不包含密码；状态随 CR 保存，可在插件重启后恢复。
type deliveryState struct {
	Mode     string `json:"mode"`
	Stage    string `json:"stage"`
	Operator string `json:"operator"`
	BizID    string `json:"biz_id,omitempty"`
	IP       string `json:"ip,omitempty"`
	AssetID  string `json:"asset_id,omitempty"`
	TaskID   string `json:"task_id,omitempty"`
	TaskURL  string `json:"task_url,omitempty"`
	Retries  int    `json:"retries,omitempty"`
	// SopsTerminal 标记原标准运维任务无法通过 operate_node 重试（如已被人工终止或无失败子节点），显式重新部署时需新建任务。
	SopsTerminal bool `json:"sops_terminal,omitempty"`
	// RetriedSnapshot / RetriedAt 最近一次发起节点重试时的失败节点快照与时间，用于识别 get_task_status 10 秒缓存旧数据。
	RetriedSnapshot string    `json:"retried_snapshot,omitempty"`
	RetriedAt       time.Time `json:"retried_at,omitempty"`
	StartedAt       time.Time `json:"started_at"`
	// ResetTo Update 登记的待重置目标镜像；Get 轮询只推进已登记的重置，普通查询不会发起重置。
	ResetTo string `json:"reset_to,omitempty"`
	// ResetRetention 重置前 spec.retention.pvc 原值；重置中途删除组件时据此恢复磁盘回收策略。
	// 不能从 PVC 模板的 retain 标签推导：模板创建后不再更新，用户之后修改 retain_on_delete 时标签会过期。
	ResetRetention string `json:"reset_retention,omitempty"`
	// ExpandingDisks 底层 CBS PVC 正在异步扩容，扩容到位后再提交 CR spec 变更与原地重启。
	ExpandingDisks bool `json:"expanding_disks,omitempty"`
	// RestartFromPodUID 触发 restartedAt 原地重启前记录的旧 Pod UID，用于防止旧 Pod Terminating 窗口期误判就绪。
	RestartFromPodUID string `json:"restart_from_pod_uid,omitempty"`
}

// WithDeliveryClients 注入交付依赖，生产和测试使用相同流程。
func WithDeliveryClients(cmdb txcmdb.ContainerClient, cc bkcc.HostClient, sops bksops.Client) Option {
	return func(p *sandboxPlugin) { p.cmdb, p.cc, p.sops = cmdb, cc, sops }
}

func loadDelivery(obj *unstructured.Unstructured) (deliveryState, error) {
	var state deliveryState
	raw := obj.GetAnnotations()[annotationDelivery]
	if raw == "" {
		return state, nil
	}
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return state, fmt.Errorf("交付状态损坏: %w", err)
	}
	return state, nil
}

// setDeliveryAnnotation 在尚未提交的对象上写入交付进度（重建实例时随创建一并提交）。
func setDeliveryAnnotation(obj *unstructured.Unstructured, state deliveryState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	annotations := obj.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[annotationDelivery] = string(raw)
	obj.SetAnnotations(annotations)
	return nil
}

func saveDelivery(ctx context.Context, c *clients, obj *unstructured.Unstructured, state deliveryState) error {
	// 控制器会并发更新 CR 状态，版本冲突时基于最新对象重写注解。
	err := mutateInstance(ctx, c, obj, func(u *unstructured.Unstructured) error {
		return setDeliveryAnnotation(u, state)
	})
	if err != nil {
		return fmt.Errorf("保存交付进度失败: %w", err)
	}
	return nil
}

// deliveryPreflight 在创建资源前确认交付所需的操作人与业务。
func deliveryPreflight(config map[string]any) error {
	if stringValue(config, keyOperator) == "" {
		return types.ErrValidation("operator", "交付缺少操作人")
	}
	if stringValue(config, keyBizID) == "" {
		return types.ErrValidation("bk_biz_id", "交付缺少空间业务 ID")
	}
	return nil
}

// startDelivery 为新实例初始化交付进度并登记待重置镜像（每台实例仅写一次 CR）；
// 重新部署时重置超时与自动重试次数：存在可重试的原标准运维任务时继续在原任务上重试失败节点，
// 仅在原任务不可重试（如被人工终止）或尚未建单时才重新建单。
// 重置中的实例同样重置超时，使超时失败的重置可经重新部署续跑。
func (p *sandboxPlugin) startDelivery(
	ctx context.Context, c *clients, t *target, cfg *managedConfig, config map[string]any,
) error {
	items, err := listComponentInstances(ctx, c, t)
	if err != nil {
		return err
	}
	for i := range items {
		obj := &items[i]
		state, err := loadDelivery(obj)
		if err != nil {
			return err
		}
		switch state.Mode {
		case modeRecycle:
			continue
		case "":
			state.Mode = modeDeliver
			state.Stage = stageWaitingPod
			state.Operator = stringValue(config, keyOperator)
			state.BizID = stringValue(config, keyBizID)
		}
		if state.Mode != modeReset {
			state.ResetTo = ""
			if needsRootReset(obj, cfg) {
				state.ResetTo = cfg.Image
			}
		}
		if state.Stage == stageSopsFailed {
			if state.TaskID != "" && !state.SopsTerminal {
				state.Stage = stageInstalling
			} else {
				state.Stage, state.TaskID, state.TaskURL, state.SopsTerminal = stageWaitingBKCC, "", "", false
			}
		}
		state.Retries = 0
		state.RetriedSnapshot = ""
		state.RetriedAt = time.Time{}
		state.StartedAt = p.now()
		if err := saveDelivery(ctx, c, obj, state); err != nil {
			return err
		}
	}
	return nil
}

// advanceDelivery 每次轮询推进一步；外部写入均先回查，重复执行不会重复登记资产。
func (p *sandboxPlugin) advanceDelivery(ctx context.Context, c *clients, t *target, cfg *managedConfig,
	obj *unstructured.Unstructured, state *deliveryState) error {
	if state.Stage == stageSopsFailed {
		return types.ErrValidation("delivery",
			fmt.Sprintf("标准运维任务失败（已自动重试 %d 次），请查看任务并重新部署", state.Retries))
	}
	if state.ExpandingDisks {
		return p.advanceDiskExpansion(ctx, c, t, cfg, obj, state)
	}
	if state.RestartFromPodUID != "" {
		return p.advancePodRestart(ctx, c, t, obj, state)
	}
	if state.Stage != stageReady && p.now().Sub(state.StartedAt) > pluginconfig.SandboxDeliveryTimeout {
		kept := ""
		if disks := dataClaimNames(obj); len(disks) > 0 {
			kept = fmt.Sprintf("，数据盘 PVC %v 已保留", disks)
		}
		return types.ErrValidation("delivery", fmt.Sprintf(
			"实例 %s 沙箱交付超时%s，保留现场，请核查实例与 PVC 状态后重新部署续跑", obj.GetName(), kept))
	}
	view := viewFromInstance(obj)
	if !view.Ready {
		return nil
	}
	if state.IP != "" && state.IP != view.IP {
		return types.ErrValidation("ip", "交付过程中实例 IP 改变，请核查原资产绑定")
	}
	if state.Stage == stageReady {
		return nil
	}
	ctx = auth.WithUserInfo(ctx, auth.UserInfo{Username: state.Operator})
	d := p.sandboxCfg.Delivery
	switch state.Stage {
	case stageWaitingPod:
		assetID, err := txcmdb.AssetIDForIP(view.IP)
		if err != nil {
			return types.ErrValidation("ip", err.Error())
		}
		state.IP, state.AssetID, state.Stage = view.IP, assetID, stageRegisteringCMDB
	case stageRegisteringCMDB:
		container, err := p.cmdb.QueryContainer(ctx, state.AssetID)
		if err != nil {
			return err
		}
		if container == nil {
			if container, err = p.addContainer(ctx, c, t, cfg, obj, state); err != nil || container == nil {
				return err
			}
		}
		if len(container.IPs) > 0 && !slices.Contains(container.IPs, state.IP) {
			return types.ErrValidation("ip", "CMDB 资产已绑定其他 IP")
		}
		if len(container.IPs) == 0 {
			// 绑定后由下一次轮询回查确认。
			return p.cmdb.BindIPv4(ctx, state.IP, state.AssetID, state.Operator)
		}
		state.Stage = stageWaitingBKCC
	case stageWaitingBKCC:
		hosts, err := p.cc.ListHostsByIP(ctx, state.IP)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(hosts, func(h bkcc.Host) bool { return h.AssetID == state.AssetID }) {
			return nil
		}
		response, err := p.sops.CreateTask(ctx, &bksops.CreateTaskPathParas{
			BkBizID: d.TemplateScopeID, TemplateID: d.TemplateID, Operator: state.Operator},
			&bksops.CreateTaskRequest{
				Scope:          pluginconfig.SandboxDeliveryScope,
				TemplateSource: pluginconfig.SandboxDeliverySource,
				TaskName:       "bkenv-sandbox-" + obj.GetName(),
				Constants: map[string]string{"${ip_list}": state.IP, "${password}": d.InitialPassword,
					"${bk_biz_id}": state.BizID, "${biz_cc_id}": state.BizID}})
		if err != nil {
			return err
		}
		state.TaskID, state.TaskURL = strconv.Itoa(response.Data.TaskID), response.Data.TaskURL
		state.SopsTerminal, state.RetriedSnapshot, state.RetriedAt = false, "", time.Time{}
		state.Stage = stageInstalling
	case stageInstalling:
		return p.advanceSopsTask(ctx, c, obj, state, d.TemplateScopeID)
	default:
		return types.ErrValidation("delivery", "未知交付阶段")
	}
	return saveDelivery(ctx, c, obj, *state)
}

// advanceDiskExpansion 等待底层 CBS PVC 扩容到位后，再更新 CR spec 并触发原地重启。
func (p *sandboxPlugin) advanceDiskExpansion(
	ctx context.Context, c *clients, t *target, cfg *managedConfig, obj *unstructured.Unstructured, state *deliveryState,
) error {
	if p.now().Sub(state.StartedAt) > pluginconfig.SandboxDeliveryTimeout {
		return types.ErrValidation("root_disk.size",
			fmt.Sprintf("实例 %s 底层云盘 PVC 扩容超时，请核查 PVC 状态后重新部署续跑", obj.GetName()))
	}
	ready, err := p.ensureDisksExpanded(ctx, c, t, cfg, obj.GetName())
	if err != nil {
		return types.ErrInternal(err)
	}
	if !ready {
		return nil
	}
	desired, err := renderInstance(t, cfg, instanceIndex(obj))
	if err != nil {
		return types.ErrValidation("config", err.Error())
	}
	return p.applyInstanceUpdate(ctx, c, t, obj, desired, state)
}

// advancePodRestart 等待新 Pod 替代旧 Pod 并就绪，避免旧 Pod Terminating 期间误判为重启完成。
func (p *sandboxPlugin) advancePodRestart(
	ctx context.Context, c *clients, t *target, obj *unstructured.Unstructured, state *deliveryState,
) error {
	if p.now().Sub(state.StartedAt) > pluginconfig.SandboxDeliveryTimeout {
		return types.ErrValidation("restart",
			fmt.Sprintf("实例 %s 原地重启超时，请核查 Pod 状态后重新部署续跑", obj.GetName()))
	}
	view := viewFromInstance(obj)
	if !view.Ready {
		return nil
	}
	pod, err := getInstancePod(ctx, c, t.Namespace, obj)
	if err != nil {
		return err
	}
	if pod == nil || string(pod.UID) == state.RestartFromPodUID || !isPodReady(pod) {
		return nil
	}
	if state.IP != "" && state.IP != view.IP {
		return types.ErrValidation("ip", "重启后实例 IP 改变，请核查原资产绑定")
	}
	state.RestartFromPodUID = ""
	return saveDelivery(ctx, c, obj, *state)
}

// advanceSopsTask 推进并监控标准运维任务；任务节点失败时在原任务上通过 operate_node 重试失败节点。
func (p *sandboxPlugin) advanceSopsTask(
	ctx context.Context, c *clients, obj *unstructured.Unstructured, state *deliveryState, scopeID string,
) error {
	paras := &bksops.TaskPathParas{BkBizID: scopeID, TaskID: state.TaskID, Operator: state.Operator}
	response, err := p.sops.GetTaskStatus(ctx, paras, &bksops.StartTaskRequest{Scope: pluginconfig.SandboxDeliveryScope})
	if err != nil {
		return err
	}
	if response.Data == nil {
		return fmt.Errorf("标准运维任务状态缺失")
	}
	switch bksops.TaskState(response.Data.State) {
	case bksops.StateCreated:
		_, err = p.sops.StartTask(ctx, paras, &bksops.StartTaskRequest{Scope: pluginconfig.SandboxDeliveryScope})
		return err
	case bksops.StateFinished:
		state.Stage = stageReady
		state.RetriedSnapshot, state.RetriedAt = "", time.Time{}
	case bksops.StateFailed:
		failedNodes := response.Data.FailedNodes()
		snap := failedNodesSnapshot(failedNodes)
		if state.RetriedSnapshot != "" && snap == state.RetriedSnapshot &&
			!state.RetriedAt.IsZero() && p.now().Sub(state.RetriedAt) < sopsStatusCacheTTL {
			return nil
		}
		if len(failedNodes) == 0 {
			state.Stage, state.SopsTerminal = stageSopsFailed, true
			state.RetriedSnapshot, state.RetriedAt = "", time.Time{}
			break
		}
		if state.Retries >= maxSopsRetries {
			state.Stage = stageSopsFailed
			state.RetriedSnapshot, state.RetriedAt = "", time.Time{}
			break
		}
		for _, node := range failedNodes {
			if _, err := p.sops.OperateNode(ctx, paras, &bksops.OperateNodeRequest{
				Scope:  pluginconfig.SandboxDeliveryScope,
				NodeID: node.ID,
				Action: bksops.NodeActionRetry,
			}); err != nil {
				return err
			}
		}
		state.Retries++
		state.RetriedSnapshot, state.RetriedAt = snap, p.now()
	case bksops.StateRevoked:
		// 撤销为人工操作，不自动重试；已终止任务无法在原单重试节点，显式重新部署时需重建任务。
		state.Stage, state.SopsTerminal = stageSopsFailed, true
		state.RetriedSnapshot, state.RetriedAt = "", time.Time{}
	default:
		if state.RetriedSnapshot == "" {
			return nil
		}
		state.RetriedSnapshot, state.RetriedAt = "", time.Time{}
	}
	return saveDelivery(ctx, c, obj, *state)
}

func failedNodesSnapshot(nodes []bksops.FailedNode) string {
	if len(nodes) == 0 {
		return ""
	}
	parts := make([]string, 0, len(nodes))
	for _, n := range nodes {
		parts = append(parts, fmt.Sprintf("%s:%d", n.ID, n.Retry))
	}
	return strings.Join(parts, ",")
}

// addContainer 登记容器资产；所属 Pod 尚未调度到母机时返回 nil 等待下次轮询。
func (p *sandboxPlugin) addContainer(ctx context.Context, c *clients, t *target, cfg *managedConfig,
	obj *unstructured.Unstructured, state *deliveryState) (*txcmdb.Container, error) {
	podName, _, _ := unstructured.NestedString(obj.Object, "status", "podName")
	if podName == "" {
		podName = obj.GetName()
	}
	pod, err := c.core.CoreV1().Pods(t.Namespace).Get(ctx, podName, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if pod.Status.HostIP == "" {
		return nil, nil
	}
	parent, err := p.cmdb.QueryHostAsset(ctx, pod.Status.HostIP)
	if err != nil {
		return nil, err
	}
	deviceClass, err := deviceClassFor(cfg)
	if err != nil {
		return nil, err
	}
	d := p.sandboxCfg.Delivery
	return p.cmdb.AddContainer(ctx, txcmdb.AddContainerRequest{
		AssetID: state.AssetID, ParentAssetID: parent, DeviceClass: deviceClass, Operator: state.Operator,
		BusinessLevel3ID: d.BusinessLevel3ID, MaintenanceDepartmentID: d.MaintenanceDepartmentID,
		OSName: d.OSName, OSKernelVersion: d.OSKernelVersion,
	})
}

func deviceClassFor(cfg *managedConfig) (string, error) {
	memory, err := resource.ParseQuantity(cfg.Spec.Memory)
	if err != nil {
		return "", err
	}
	disk, err := resource.ParseQuantity(cfg.RootDisk.Size)
	if err != nil {
		return "", err
	}
	for _, d := range cfg.DataDisks {
		q, err := resource.ParseQuantity(d.Size)
		if err != nil {
			return "", err
		}
		disk.Add(q)
	}
	const gib = int64(1 << 30)
	return fmt.Sprintf("DV%d-%d-%d-0", cfg.Spec.CPU, (memory.Value()+gib-1)/gib, (disk.Value()+gib-1)/gib), nil
}
