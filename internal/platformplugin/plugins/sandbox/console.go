package sandbox

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilvalidation "k8s.io/apimachinery/pkg/util/validation"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// ExecuteCustomAction 处理沙箱插件自定义动作；目前支持同步动作 open_console。
func (p *sandboxPlugin) ExecuteCustomAction(
	ctx context.Context,
	action *pkgplugin.CustomActionContext,
	config map[string]any,
) (any, error) {
	if action == nil {
		return nil, types.ErrValidation("action", "缺少自定义动作上下文")
	}
	switch action.Name {
	case pkgplugin.CustomActionOpenConsole:
		return p.openConsole(ctx, action.Params, config)
	default:
		return nil, types.ErrValidation("action", fmt.Sprintf("沙箱插件不支持自定义动作 %q", action.Name))
	}
}

// openConsole 零信任校验目标沙箱实例与 Pod 物理归属，并向 BCS WebConsole OpenAPI 申请临时终端会话。
func (p *sandboxPlugin) openConsole(
	ctx context.Context,
	params map[string]any,
	config map[string]any,
) (map[string]any, error) {
	if !p.sandboxCfg.WebConsole.Enabled || p.webConsole == nil {
		return nil, types.NewPluginError(
			types.ErrCodePrerequisiteNotMet,
			"平台未启用沙箱 WebConsole 直连能力，请联系管理员配置",
			false,
		)
	}

	t, err := p.resolveTarget(config)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(t.Cluster.ProjectID) == "" {
		return nil, types.NewPluginError(
			types.ErrCodePrerequisiteNotMet,
			"当前沙箱集群未配置 BCS project_id，无法建立 WebConsole 会话",
			false,
		)
	}
	if t.Operator == "" || t.Operator == auth.SystemOperator {
		return nil, types.ErrValidation("operator", "缺少真实用户身份，拒绝创建 WebConsole 会话")
	}

	instanceName := strings.TrimSpace(stringValue(params, "instance_name"))
	if err := validateSandboxInstanceName(instanceName); err != nil {
		return nil, err
	}

	c, err := p.clientsFor(ctx, t.Cluster.ClusterID)
	if err != nil {
		return nil, err
	}

	cr, err := c.instances(t.Namespace).Get(ctx, instanceName, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, types.NewPluginError(
			types.ErrCodeResourceNotFound,
			fmt.Sprintf("沙箱实例 %s 不存在", instanceName),
			false,
		)
	}
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("查询沙箱实例 %s 失败: %w", instanceName, err))
	}
	if cr.GetDeletionTimestamp() != nil {
		return nil, types.NewPluginError(
			types.ErrCodePrerequisiteNotMet,
			fmt.Sprintf("沙箱实例 %s 正在删除中，暂不可登录", instanceName),
			false,
		)
	}
	if !ownsSandboxInstance(cr, t) {
		return nil, types.ErrResourceNotOwned(sandboxKind, instanceName, "")
	}

	pod, err := getInstancePod(ctx, c, t.Namespace, cr)
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("查询沙箱实例 %s 关联 Pod 失败: %w", instanceName, err))
	}
	if pod == nil || !isPodReady(pod) {
		return nil, types.NewPluginError(
			types.ErrCodePrerequisiteNotMet,
			fmt.Sprintf("沙箱实例 %s 尚未就绪，暂不可登录", instanceName),
			false,
		)
	}
	if !podOwnedByInstance(pod, cr) {
		return nil, types.ErrResourceNotOwned("Pod", pod.Name, "")
	}
	if !isMainContainerRunning(pod) {
		return nil, types.NewPluginError(
			types.ErrCodePrerequisiteNotMet,
			fmt.Sprintf("沙箱实例 %s 主容器未处于运行状态，暂不可登录", instanceName),
			false,
		)
	}

	wcCfg := p.sandboxCfg.WebConsole
	sess, err := p.webConsole.CreateSession(ctx, &bcs.CreateWebConsoleSessionRequest{
		ProjectID:       t.Cluster.ProjectID,
		ClusterID:       t.Cluster.ClusterID,
		Namespace:       t.Namespace,
		PodName:         pod.Name,
		ContainerName:   mainContainerName,
		Operator:        t.Operator,
		Command:         wcCfg.DefaultCommand,
		SessionTimeout:  wcCfg.SessionTimeoutMinutes,
		ConnIdleTimeout: wcCfg.ConnIdleTimeoutMinutes,
	})
	if err != nil {
		return nil, types.NewPluginError(types.ErrCodeOperationFailed, fmt.Sprintf("申请 WebConsole 会话失败: %v", err), false)
	}

	// 严禁打印 console_url 或 session_id；仅记录业务定位标识与上游 request_id 用于排障溯源。
	p.logger.Info("sandbox webconsole session created",
		zap.String("space_id", t.SpaceID),
		zap.String("component_id", t.ComponentID),
		zap.String("instance_name", instanceName),
		zap.String("operator", t.Operator),
		zap.String("bcs_request_id", sess.RequestID),
	)

	return map[string]any{
		"console_url":        sess.WebConsoleURL,
		"expires_in_seconds": wcCfg.SessionTimeoutMinutes * 60,
		"bcs_request_id":     sess.RequestID,
		"instance_name":      instanceName,
	}, nil
}

func validateSandboxInstanceName(name string) error {
	if name == "" {
		return types.ErrValidation("instance_name", "实例名称不能为空")
	}
	if !strings.HasPrefix(name, instancePrefix+"-") || len(utilvalidation.IsDNS1123Label(name)) != 0 {
		return types.ErrValidation("instance_name", fmt.Sprintf("非法的沙箱实例名称 %q", name))
	}
	return nil
}

// ownsSandboxInstance 核验 SandboxInstance CR 严格归属当前 space / component / env（空间级组件要求无 env-id 标签）。
func ownsSandboxInstance(cr *unstructured.Unstructured, t *target) bool {
	if cr == nil || t == nil {
		return false
	}
	labels := cr.GetLabels()
	return labels[labelManagedBy] == managedByValue &&
		labels[labelSpaceID] == sanitizeName(t.SpaceID) &&
		labels[labelComponentID] == sanitizeName(t.ComponentID) &&
		labels[labelEnvID] == sanitizeName(t.EnvironmentID)
}

// podOwnedByInstance 核验 Pod 的 OwnerReferences 指向目标 SandboxInstance CR，防止 status.podName 指向他人 Pod。
func podOwnedByInstance(pod *corev1.Pod, cr *unstructured.Unstructured) bool {
	if pod == nil || cr == nil {
		return false
	}
	crUID := cr.GetUID()
	crName := cr.GetName()
	for _, ref := range pod.OwnerReferences {
		if ref.Kind != sandboxKind || ref.Name != crName {
			continue
		}
		if crUID != "" && ref.UID != "" && ref.UID != crUID {
			continue
		}
		return true
	}
	return false
}

// isMainContainerRunning 核验 Pod 声明了主容器 main 且处于运行中。
func isMainContainerRunning(pod *corev1.Pod) bool {
	if pod == nil {
		return false
	}
	declared := false
	for i := range pod.Spec.Containers {
		if pod.Spec.Containers[i].Name == mainContainerName {
			declared = true
			break
		}
	}
	if !declared {
		return false
	}
	for i := range pod.Status.ContainerStatuses {
		cs := &pod.Status.ContainerStatuses[i]
		if cs.Name == mainContainerName {
			return cs.State.Running != nil
		}
	}
	return false
}
