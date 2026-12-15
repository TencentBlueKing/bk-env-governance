// Package sandbox 提供沙箱（PVM MicroVM）资源层插件实现。
//
// 插件经 BCS 网关读写 advanced.bkbcs.tencent.com/v1beta1 SandboxInstance。
// 集群由平台配置决定，命名空间按空间自动隔离，并通过空间、环境、组件标签区分归属；插件按副本数创建实例，
// 完成内部 CMDB 登记、BKCC 同步确认与标准运维交付后输出可用实例。
package sandbox

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bksops"
	"github.com/Tencent/bk-env-governance/pkg/extapi/txcmdb"
)

// K8SClientFactory 经 BCS 网关获取集群客户端。
type K8SClientFactory interface {
	GetClientset(ctx context.Context, clusterID string) (kubernetes.Interface, error)
	GetDynamicClient(ctx context.Context, clusterID string) (dynamic.Interface, error)
}

type sandboxPlugin struct {
	*plugin.BasePlugin
	clientFactory K8SClientFactory
	credResolver  RegistryCredentialResolver
	sandboxCfg    pluginconfig.SandboxConfig
	logger        *zap.Logger
	now           func() time.Time
	cmdb          txcmdb.ContainerClient
	cc            bkcc.HostClient
	sops          bksops.Client
	webConsole    bcs.WebConsoleClient
}

// Option 配置沙箱插件。
type Option func(*sandboxPlugin)

// WithClock 覆盖时钟（仅测试使用）。
func WithClock(now func() time.Time) Option {
	return func(p *sandboxPlugin) { p.now = now }
}

// WithWebConsoleClient 注入 BCS WebConsole OpenAPI 客户端。
func WithWebConsoleClient(c bcs.WebConsoleClient) Option {
	return func(p *sandboxPlugin) { p.webConsole = c }
}

// New 创建沙箱插件。sandboxCfg 需已 Normalize。
func New(
	clientFactory K8SClientFactory,
	sandboxCfg pluginconfig.SandboxConfig,
	logger *zap.Logger,
	opts ...Option,
) plugin.Plugin {
	if logger == nil {
		logger = zap.NewNop()
	}
	p := &sandboxPlugin{
		BasePlugin:    plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeSandbox, sandboxTemplate(sandboxCfg)),
		clientFactory: clientFactory,
		sandboxCfg:    sandboxCfg,
		logger:        logger,
		now:           time.Now,
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// EnrichConfig 注入组件 ID、组件名称、空间 ID 与环境 ID（隐藏字段，仅本次调用有效）。
func (p *sandboxPlugin) EnrichConfig(_ types.ActionType, config map[string]any, actx plugin.ActionContext) {
	if config == nil {
		return
	}
	config[keyComponentID] = strings.TrimSpace(actx.ComponentID)
	name := strings.TrimSpace(actx.RequestContext["component_name"])
	if name == "" {
		name = strings.TrimSpace(actx.RequestContext["component"])
	}
	config[keyComponentName] = name
	config[keySpaceID] = strings.TrimSpace(actx.RequestContext["space_id"])
	config[keyEnvironmentID] = strings.TrimSpace(actx.RequestContext["environment_id"])
	config[keyOperator] = strings.TrimSpace(actx.Operator)
	config[keyBizID] = strings.TrimSpace(actx.RequestContext["business_id"])
}

// ==================== 生命周期 ====================

// Create 在空间托管命名空间内创建包存储卷与沙箱实例。
func (p *sandboxPlugin) Create(ctx context.Context, config map[string]any) (any, error) {
	t, cfg, c, err := p.prepareManaged(ctx, config)
	if err != nil {
		return nil, err
	}
	if err := deliveryPreflight(config); err != nil {
		return nil, err
	}
	if err := ensureNamespace(ctx, c, t); err != nil {
		return nil, err
	}
	if err := p.ensurePullSecret(ctx, c, t, cfg); err != nil {
		return nil, err
	}
	if err := ensurePackageVolumes(ctx, c, t, cfg.Volumes); err != nil {
		return nil, err
	}
	if err := p.ensureReplicas(ctx, c, t, cfg); err != nil {
		return nil, err
	}
	p.logger.Info("sandbox instances submitted",
		zap.String("cluster_id", t.Cluster.ClusterID),
		zap.String("namespace", t.Namespace),
		zap.String("component_id", t.ComponentID),
		zap.Int("replicas", cfg.Replicas),
	)
	if err := p.startDelivery(ctx, c, t, cfg, config); err != nil {
		return nil, err
	}
	return p.runManaged(ctx, c, t, cfg, true)
}

// Get 观测并推进已启动的交付或回收，普通查询不启动新操作。
func (p *sandboxPlugin) Get(ctx context.Context, config map[string]any) (any, error) {
	t, cfg, c, err := p.prepareManaged(ctx, config)
	if err != nil {
		return nil, err
	}
	if deliveryMode(config) == modeDelete {
		return p.runDelete(ctx, c, t)
	}
	return p.runManaged(ctx, c, t, cfg, true)
}

// Update 扩缩容、变更规格/镜像/磁盘/卷（按实例更新 spec 并触发原地重启）。
func (p *sandboxPlugin) Update(ctx context.Context, config map[string]any) (any, error) {
	t, cfg, c, err := p.prepareManaged(ctx, config)
	if err != nil {
		return nil, err
	}
	if err := deliveryPreflight(config); err != nil {
		return nil, err
	}
	if err := ensureNamespace(ctx, c, t); err != nil {
		return nil, err
	}
	if err := p.ensurePullSecret(ctx, c, t, cfg); err != nil {
		return nil, err
	}
	existing, err := listComponentInstances(ctx, c, t)
	if err != nil {
		return nil, err
	}
	if err := ensurePackageVolumes(ctx, c, t, cfg.Volumes); err != nil {
		return nil, err
	}
	if err := p.reconcileReplicas(ctx, c, t, cfg, existing); err != nil {
		return nil, err
	}
	if err := p.startDelivery(ctx, c, t, cfg, config); err != nil {
		return nil, err
	}
	return p.runManaged(ctx, c, t, cfg, true)
}

// Delete 删除组件实例与包存储卷。
func (p *sandboxPlugin) Delete(ctx context.Context, config map[string]any) (any, error) {
	t, err := p.resolveTarget(config)
	if err != nil {
		return nil, err
	}
	c, err := p.clientsFor(ctx, t.Cluster.ClusterID)
	if err != nil {
		return nil, err
	}
	items, err := listComponentInstances(ctx, c, t)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if err := p.startRecycle(ctx, c, &items[i], t.Operator); err != nil {
			return nil, err
		}
	}
	return p.runDelete(ctx, c, t)
}

// HealthCheck 检查沙箱实例是否处于就绪状态。
func (p *sandboxPlugin) HealthCheck(ctx context.Context, config map[string]any) (*types.HealthCheckResult, error) {
	var resp any
	t, cfg, c, err := p.prepareManaged(ctx, config)
	if err == nil {
		resp, err = p.runManaged(ctx, c, t, cfg, false)
	}
	if err != nil {
		return &types.HealthCheckResult{Healthy: false, Status: "error", Message: err.Error()}, nil
	}
	r, _ := resp.(*plugin.ExecuteComponentResponse)
	if r == nil {
		return &types.HealthCheckResult{Healthy: false, Status: "error", Message: "empty response"}, nil
	}
	status := "unhealthy"
	if r.ComponentReady {
		status = "healthy"
	}
	return &types.HealthCheckResult{
		Healthy: r.ComponentReady,
		Status:  status,
		Message: outputMessage(r.Output),
		Details: map[string]string{"phase": r.ComponentPhase},
	}, nil
}

// ==================== 内部流程 ====================

// prepareManaged 解析 managed 配置并获取集群客户端。
func (p *sandboxPlugin) prepareManaged(
	ctx context.Context,
	config map[string]any,
) (*target, *managedConfig, *clients, error) {
	t, err := p.resolveTarget(config)
	if err != nil {
		return nil, nil, nil, err
	}
	cfg, err := parseManagedConfig(config)
	if err != nil {
		return nil, nil, nil, err
	}
	c, err := p.clientsFor(ctx, t.Cluster.ClusterID)
	if err != nil {
		return nil, nil, nil, err
	}
	return t, cfg, c, nil
}

// resolveTarget 定位组件所在集群与指定命名空间（由平台配置决定，不对用户暴露）。
func (p *sandboxPlugin) resolveTarget(config map[string]any) (*target, error) {
	componentID := stringValue(config, keyComponentID)
	if componentID == "" || sanitizeName(componentID) == "" {
		return nil, types.ErrValidation("component_id", "缺少组件 ID，无法生成沙箱实例名")
	}
	t := &target{
		ComponentID:   componentID,
		ComponentName: stringValue(config, keyComponentName),
		SpaceID:       stringValue(config, keySpaceID),
		EnvironmentID: stringValue(config, keyEnvironmentID),
		Operator:      stringValue(config, keyOperator),
	}
	if t.SpaceID == "" {
		return nil, types.ErrValidation("space_id", "sandbox 组件须属于某个空间（缺少 space_id）")
	}
	var err error
	t.Cluster, err = p.sandboxCfg.FindCluster("")
	if err != nil {
		return nil, types.NewPluginError(types.ErrCodePrerequisiteNotMet, err.Error(), false)
	}
	t.Namespace, err = t.resolveTargetNamespace()
	if err != nil {
		return nil, err
	}
	return t, nil
}

// resolveTargetNamespace 将实例与配套资源统一放入空间托管的命名空间。
func (t *target) resolveTargetNamespace() (string, error) { return NamespaceForSpace(t.SpaceID) }

// NamespaceForSpace 根据空间 ID 计算平台托管的沙箱命名空间名称。
func NamespaceForSpace(spaceID string) (string, error) {
	space := sanitizeName(spaceID)
	if space == "" || len(resourcePrefix)+len(space) > 63 {
		return "", types.ErrValidation("space_id", "空间 ID 无法生成有效的沙箱命名空间")
	}
	return resourcePrefix + space, nil
}

func namespaceForSpace(spaceID string) (string, error) { return NamespaceForSpace(spaceID) }

// ensureReplicas 创建缺失序号的实例（Create 路径，已存在的实例直接接管）。
func (p *sandboxPlugin) ensureReplicas(ctx context.Context, c *clients, t *target, cfg *managedConfig) error {
	for index := 0; index < cfg.Replicas; index++ {
		obj, err := renderInstance(t, cfg, index)
		if err != nil {
			return types.ErrValidation("config", err.Error())
		}
		if err := createInstance(ctx, c, t, obj); err != nil {
			return err
		}
	}
	return nil
}

// reconcileReplicas Update 路径：缩容删除序号最大的实例，扩容新建，规格变化时更新 spec 并触发重启。
func (p *sandboxPlugin) reconcileReplicas(
	ctx context.Context,
	c *clients,
	t *target,
	cfg *managedConfig,
	existing []unstructured.Unstructured,
) error {
	present := make(map[int]*unstructured.Unstructured, len(existing))
	for i := range existing {
		obj := &existing[i]
		index := instanceIndex(obj)
		if index < 0 || index >= cfg.Replicas {
			if err := p.startRecycle(ctx, c, obj, t.Operator); err != nil {
				return err
			}
			continue
		}
		runtime, _, _ := unstructured.NestedString(obj.Object, "spec", "runtimeClassName")
		if runtime != "" && runtime != cfg.Runtime {
			return types.ErrValidation("runtime", fmt.Sprintf("runtime 创建后不可修改（当前 %s）", runtime))
		}
		if err := checkDiskChanges(obj, cfg); err != nil {
			return err
		}
		present[index] = obj
	}

	for index := 0; index < cfg.Replicas; index++ {
		desired, err := renderInstance(t, cfg, index)
		if err != nil {
			return types.ErrValidation("config", err.Error())
		}
		current, ok := present[index]
		if !ok {
			if err := createInstance(ctx, c, t, desired); err != nil {
				return err
			}
			continue
		}
		state, err := loadDelivery(current)
		if err != nil {
			return err
		}
		// 重置中的实例由轮询续跑，不做原地更新。
		if state.Mode == modeReset || current.GetDeletionTimestamp() != nil {
			continue
		}
		// 镜像变化且策略为 reset：不原地重启（重建已包含规格变更），由 startDelivery 登记、轮询逐台重建。
		if needsRootReset(current, cfg) {
			continue
		}
		if err := p.updateInstance(ctx, c, t, cfg, current, desired); err != nil {
			return err
		}
	}
	return nil
}

// updateInstance 将实例更新为期望 spec：
//   - 已有的 volumeClaimTemplates 保持不变（磁盘扩容直接调大底层 PVC），仅追加新增数据盘；
//   - 涉及磁盘扩容且底层 PVC 尚未完成容量与文件系统扩容时，先标记 ExpandingDisks 等待扩容到位再更新 CR 与重启；
//   - spec 摘要变化时确保 VpcIPClaim 为 Never（保留静态 IP）、记录当前 Pod UID 防假 Ready，再写入 restartedAt 触发原地重启；
//   - 仅保留策略变化时只更新 retention，不重启；存量实例缺静态 IP 注解时静默补齐，不重启。
func (p *sandboxPlugin) updateInstance(
	ctx context.Context,
	c *clients,
	t *target,
	cfg *managedConfig,
	current, desired *unstructured.Unstructured,
) error {
	desiredHash := desired.GetAnnotations()[annotationSpec]
	currentHash := current.GetAnnotations()[annotationSpec]
	desiredPVC, _, _ := unstructured.NestedString(desired.Object, "spec", "retention", "pvc")
	currentPVC, _, _ := unstructured.NestedString(current.Object, "spec", "retention", "pvc")
	ipPolicyMissing := current.GetAnnotations()[annotationIPClaimDeletePolicy] != pluginconfig.SandboxIPClaimDeletePolicy
	if desiredHash == currentHash && desiredPVC == currentPVC {
		state, err := loadDelivery(current)
		if err != nil {
			return types.ErrInternal(err)
		}
		if !ipPolicyMissing && !state.ExpandingDisks {
			return nil
		}
		if ipPolicyMissing {
			if err := p.setIPClaimDeletePolicy(ctx, c, t.Namespace, current.GetName(),
				pluginconfig.SandboxIPClaimDeletePolicy); err != nil {
				return types.ErrInternal(err)
			}
		}
		if err := mutateInstance(ctx, c, current, func(u *unstructured.Unstructured) error {
			if ipPolicyMissing {
				ann := u.GetAnnotations()
				if ann == nil {
					ann = map[string]string{}
				}
				ann[annotationIPClaimDeletePolicy] = pluginconfig.SandboxIPClaimDeletePolicy
				u.SetAnnotations(ann)
			}
			curState, err := loadDelivery(u)
			if err != nil {
				return err
			}
			if curState.ExpandingDisks {
				curState.ExpandingDisks = false
				return setDeliveryAnnotation(u, curState)
			}
			return nil
		}); err != nil {
			return types.ErrInternal(fmt.Errorf("patch instance %s: %w", current.GetName(), err))
		}
		return nil
	}

	if desiredHash != currentHash {
		ready, err := p.ensureDisksExpanded(ctx, c, t, cfg, current.GetName())
		if err != nil {
			return types.ErrInternal(err)
		}
		if !ready {
			if err := p.markExpandingDisks(ctx, c, t, current); err != nil {
				return types.ErrInternal(err)
			}
			return nil
		}
	}

	return p.applyInstanceUpdate(ctx, c, t, current, desired, nil)
}

// markExpandingDisks 记录实例正在等待底层 PVC 扩容完成，同时为存量实例提前补齐静态 IP 保留策略（不触发重启）。
func (p *sandboxPlugin) markExpandingDisks(
	ctx context.Context,
	c *clients,
	t *target,
	current *unstructured.Unstructured,
) error {
	if err := p.setIPClaimDeletePolicy(ctx, c, t.Namespace, current.GetName(),
		pluginconfig.SandboxIPClaimDeletePolicy); err != nil {
		return err
	}
	return mutateInstance(ctx, c, current, func(u *unstructured.Unstructured) error {
		ann := u.GetAnnotations()
		if ann == nil {
			ann = map[string]string{}
		}
		ann[annotationIPClaimDeletePolicy] = pluginconfig.SandboxIPClaimDeletePolicy
		u.SetAnnotations(ann)
		state, err := loadDelivery(u)
		if err != nil {
			return err
		}
		state.ExpandingDisks = true
		state.StartedAt = p.now()
		return setDeliveryAnnotation(u, state)
	})
}

// applyInstanceUpdate 将期望 spec 写入 CR，需要重启时先固化静态 IP 策略并记录旧 Pod UID 后再写 restartedAt。
func (p *sandboxPlugin) applyInstanceUpdate(
	ctx context.Context,
	c *clients,
	t *target,
	current, desired *unstructured.Unstructured,
	state *deliveryState,
) error {
	desiredHash := desired.GetAnnotations()[annotationSpec]
	currentHash := current.GetAnnotations()[annotationSpec]
	needRestart := desiredHash != currentHash

	var restartFromPodUID string
	if needRestart {
		if err := p.setIPClaimDeletePolicy(ctx, c, t.Namespace, current.GetName(),
			pluginconfig.SandboxIPClaimDeletePolicy); err != nil {
			return types.ErrInternal(err)
		}
		pod, err := getInstancePod(ctx, c, t.Namespace, current)
		if err != nil {
			return types.ErrInternal(err)
		}
		if pod != nil && pod.UID != "" {
			restartFromPodUID = string(pod.UID)
		}
	}

	err := mutateInstance(ctx, c, current, func(u *unstructured.Unstructured) error {
		spec, _, _ := unstructured.NestedMap(desired.Object, "spec")
		spec["volumeClaimTemplates"] = mergeClaimTemplates(u, desired)
		if err := unstructured.SetNestedMap(u.Object, spec, "spec"); err != nil {
			return err
		}
		annotations := u.GetAnnotations()
		if annotations == nil {
			annotations = map[string]string{}
		}
		// 原地重启不会改变根盘内容，根盘镜像沿用实例原值。
		currentRoot := rootImage(u)
		for k, v := range desired.GetAnnotations() {
			annotations[k] = v
		}
		annotations[annotationRootImage] = currentRoot
		if needRestart {
			restartedAt := p.now().UTC().Format(time.RFC3339Nano)
			if restartedAt == annotations[annotationRestartedAt] {
				restartedAt = p.now().UTC().Add(time.Nanosecond).Format(time.RFC3339Nano)
			}
			annotations[annotationRestartedAt] = restartedAt
		}
		u.SetAnnotations(annotations)
		labels := u.GetLabels()
		if labels == nil {
			labels = map[string]string{}
		}
		for k, v := range desired.GetLabels() {
			labels[k] = v
		}
		u.SetLabels(labels)

		curState, err := loadDelivery(u)
		if err != nil {
			return err
		}
		if state != nil {
			curState = *state
		}
		curState.ExpandingDisks = false
		if restartFromPodUID != "" {
			curState.RestartFromPodUID = restartFromPodUID
			curState.StartedAt = p.now()
		}
		if state != nil {
			*state = curState
		}
		if curState.Mode != "" || curState.Stage != "" || curState.RestartFromPodUID != "" {
			return setDeliveryAnnotation(u, curState)
		}
		return nil
	})
	if err != nil {
		return types.ErrInternal(fmt.Errorf("update sandbox instance %s: %w", current.GetName(), err))
	}
	p.logger.Info("sandbox instance updated",
		zap.String("name", current.GetName()),
		zap.Bool("restart", needRestart),
		zap.String("restart_from_pod_uid", restartFromPodUID),
	)
	return nil
}

// ensureDisksExpanded 调大实例根盘与已有数据盘的底层 PVC（含预留余量），返回全部已有 PVC 是否已完成扩容。
func (p *sandboxPlugin) ensureDisksExpanded(
	ctx context.Context, c *clients, t *target, cfg *managedConfig, instance string,
) (bool, error) {
	ratio := pluginconfig.SandboxDiskReserveRatio
	storage, err := reservedDiskSize(cfg.RootDisk.Size, ratio)
	if err != nil {
		return false, err
	}
	allReady, err := expandPVCIfNeeded(ctx, c, t.Namespace, statePVCName(instance), storage)
	if err != nil {
		return false, err
	}
	for _, disk := range cfg.DataDisks {
		storage, err := reservedDiskSize(disk.Size, ratio)
		if err != nil {
			return false, err
		}
		ready, err := expandPVCIfNeeded(ctx, c, t.Namespace, dataPVCName(instance, disk.Name), storage)
		if err != nil {
			return false, err
		}
		if !ready {
			allReady = false
		}
	}
	return allReady, nil
}

// ==================== 输出 ====================

// buildResponse 组装组件输出（hosts[]、ips[] 与 status，不暴露集群、命名空间、节点等底层信息）。
func buildResponse(obs observation) *plugin.ExecuteComponentResponse {
	hosts := make([]any, 0, len(obs.Hosts))
	ips := make([]any, 0, len(obs.Hosts))
	for i := range obs.Hosts {
		h := &obs.Hosts[i]
		hosts = append(hosts, map[string]any{
			"name":         h.Name,
			"asset_id":     h.AssetID,
			"cloud_id":     "",
			"ip":           h.IP,
			"status":       h.Phase,
			"ready":        h.Ready,
			"agent_status": h.AgentStatus,
			"task_id":      h.TaskID,
			"task_url":     h.TaskURL,
		})
		if h.IP != "" {
			ips = append(ips, h.IP)
		}
	}
	output := map[string]any{
		"hosts": hosts,
		"ips":   ips,
		"status": map[string]any{
			"ready":   obs.Ready,
			"phase":   obs.Phase,
			"message": obs.Message,
		},
	}
	resp := &plugin.ExecuteComponentResponse{
		Success:        !obs.Failed,
		ComponentReady: obs.Ready,
		ComponentPhase: obs.Phase,
		Output:         output,
	}
	if obs.Failed {
		resp.Error = types.NewPluginError(types.ErrCodeOperationFailed, obs.Message, false)
	}
	return resp
}

func deletedResponse() *plugin.ExecuteComponentResponse {
	return &plugin.ExecuteComponentResponse{
		Success:        true,
		ComponentReady: false,
		ComponentPhase: phaseDeleted,
		Output: map[string]any{
			"status": map[string]any{"ready": false, "phase": phaseDeleted, "message": "沙箱组件已删除"},
		},
	}
}

func outputMessage(output any) string {
	m, ok := output.(map[string]any)
	if !ok {
		return ""
	}
	status, _ := m["status"].(map[string]any)
	msg, _ := status["message"].(string)
	return msg
}
