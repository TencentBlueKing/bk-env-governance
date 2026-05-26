// Package helmrelease 提供 Helm Release 插件实现。
//
// 本插件管理 BCS Helm Manager 上的 Helm Release 资源，支持创建、更新、删除、获取和健康检查。
// 所有 Helm 操作通过 BCS Helm Manager REST API 完成，不直接使用 Helm SDK。
// 不支持导入已有 Helm Release 和派生操作。
package helmrelease

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/bcs"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// helmReleasePlugin Helm Release 插件实现
// 嵌入 BasePlugin 提供通用元数据和默认实现
type helmReleasePlugin struct {
	*plugin.BasePlugin
	helmClient bcs.HelmManagerClient
	logger     *zap.Logger
}

// New 创建 Helm Release 插件实例
// 参数：
//   - helmClient: BCS Helm Manager 客户端
//   - logger: 日志记录器
//
// 返回实现 plugin.Plugin 接口的插件实例
func New(helmClient bcs.HelmManagerClient, logger *zap.Logger) plugin.Plugin {
	tmpl := helmReleaseTemplate()
	return &helmReleasePlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeHelmRelease, tmpl),
		helmClient: helmClient,
		logger:     logger,
	}
}

// ==================== 资源操作实现 ====================

// Create 创建 Helm Release
// 调用 BCS Helm Manager 安装/升级 Release 后立即返回，
// status.ready=false 表示资源尚未就绪，由上层 task-server 轮询 Get 动作直到 deployed。
func (p *helmReleasePlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	return p.upgradeAsync(ctx, rawConfig, "create")
}

// Update 更新 Helm Release
// 调用 BCS Helm Manager 升级 Release 后立即返回，
// status.ready=false 表示资源尚未就绪，由上层 task-server 轮询 Get 动作直到 deployed。
func (p *helmReleasePlugin) Update(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	return p.upgradeAsync(ctx, rawConfig, "update")
}

// upgradeAsync 执行 UpgradeRelease 后返回异步中间状态（Create/Update 共用）
// BCS Helm Manager 的 UpgradeRelease 是同步阻塞的，但 Release 下发到 K8s 后
// 各资源就绪需要时间，因此返回 ComponentReady=false 触发上层轮询。
func (p *helmReleasePlugin) upgradeAsync(
	ctx context.Context,
	rawConfig map[string]interface{},
	operation string,
) (interface{}, error) {
	var config types.HelmReleaseConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	if err := p.validateConfig(&config); err != nil {
		return nil, err
	}

	p.logger.Info(operation+" helm release",
		zap.String("project_code", config.ProjectCode),
		zap.String("cluster_id", config.ClusterID),
		zap.String("namespace", config.Namespace),
		zap.String("release_name", config.ReleaseName),
		zap.String("chart", config.Chart),
		zap.String("version", config.Version),
	)

	// 将用户输入的 YAML 字符串转为 []string 传给 Helm Manager API
	var values []string
	if config.Values != "" {
		values = []string{config.Values}
	}

	// 调用 UpgradeRelease（兼容 install 和 upgrade）
	if err := p.helmClient.UpgradeRelease(ctx, &bcs.UpgradeReleaseReq{
		ProjectCode: config.ProjectCode,
		ClusterID:   config.ClusterID,
		Namespace:   config.Namespace,
		Name:        config.ReleaseName,
		Repository:  config.Repository,
		Chart:       config.Chart,
		Version:     config.Version,
		Values:      values,
		Args:        config.Args,
		Operator:    config.Operator,
	}); err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to %s helm release: %w", operation, err))
	}

	p.logger.Info("helm release "+operation+" submitted, awaiting readiness",
		zap.String("release_name", config.ReleaseName),
		zap.String("namespace", config.Namespace),
	)

	// 返回中间状态：Ready=false，触发 task-server 轮询 Get 动作
	return &types.HelmReleaseOutput{
		ReleaseName:  config.ReleaseName,
		Namespace:    config.Namespace,
		Repo:         config.Repository,
		Chart:        config.Chart,
		ChartVersion: config.Version,
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   "progressing",
			Message: fmt.Sprintf("Helm release %s %sd, waiting for resources to be ready", config.ReleaseName, operation),
		},
	}, nil
}

// Delete 删除 Helm Release（支持幂等）
// 如果 outputValues 中 revision=0 或 Release 不存在，返回成功
func (p *helmReleasePlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.HelmReleaseConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	p.logger.Info("deleting helm release",
		zap.String("project_code", config.ProjectCode),
		zap.String("cluster_id", config.ClusterID),
		zap.String("namespace", config.Namespace),
		zap.String("release_name", config.ReleaseName),
	)

	if revision, ok := extractRevision(rawConfig); ok && revision == 0 {
		p.logger.Info("helm release revision is 0, treating as deleted",
			zap.String("release_name", config.ReleaseName),
			zap.String("namespace", config.Namespace),
		)
		return nil, nil
	}

	detail, err := p.helmClient.GetReleaseDetail(ctx, &bcs.GetReleaseReq{
		ProjectCode: config.ProjectCode,
		ClusterID:   config.ClusterID,
		Namespace:   config.Namespace,
		Name:        config.ReleaseName,
	})
	if err != nil {
		if isNotFoundError(err) {
			p.logger.Info("helm release not found before uninstall, treating as deleted",
				zap.String("release_name", config.ReleaseName),
				zap.String("namespace", config.Namespace),
			)
			return nil, nil
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to get helm release before delete: %w", err))
	}

	if detail == nil {
		p.logger.Info("helm release detail is empty, treating as deleted",
			zap.String("release_name", config.ReleaseName),
			zap.String("namespace", config.Namespace),
		)
		return nil, nil
	}

	err = p.helmClient.UninstallRelease(ctx, &bcs.UninstallReleaseReq{
		ProjectCode: config.ProjectCode,
		ClusterID:   config.ClusterID,
		Namespace:   config.Namespace,
		Name:        config.ReleaseName,
	})
	if err != nil {
		// 幂等：Release 不存在时视为成功
		if isNotFoundError(err) {
			p.logger.Info("helm release not found, treating as deleted",
				zap.String("release_name", config.ReleaseName),
				zap.String("namespace", config.Namespace),
			)
			return nil, nil
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to delete helm release: %w", err))
	}

	p.logger.Info("helm release deleted",
		zap.String("release_name", config.ReleaseName),
		zap.String("namespace", config.Namespace),
	)

	return nil, nil
}

// Get 获取 Helm Release 状态
func (p *helmReleasePlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.HelmReleaseConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	detail, err := p.helmClient.GetReleaseDetail(ctx, &bcs.GetReleaseReq{
		ProjectCode: config.ProjectCode,
		ClusterID:   config.ClusterID,
		Namespace:   config.Namespace,
		Name:        config.ReleaseName,
	})
	if err != nil {
		if isNotFoundError(err) {
			return nil, types.ErrResourceNotFound("HelmRelease", config.ReleaseName, config.Namespace)
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to get helm release: %w", err))
	}

	return toOutput(detail), nil
}

// HealthCheck 健康检查
// 通过 GetReleaseDetail 获取 Release 状态并判断健康
func (p *helmReleasePlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	var config types.HelmReleaseConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	detail, err := p.helmClient.GetReleaseDetail(ctx, &bcs.GetReleaseReq{
		ProjectCode: config.ProjectCode,
		ClusterID:   config.ClusterID,
		Namespace:   config.Namespace,
		Name:        config.ReleaseName,
	})
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
		}, nil
	}

	status := toUnifiedStatus(detail.Status, detail.Message)

	if status.Ready {
		return &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "Helm Release is deployed and healthy",
			Details: map[string]string{
				"release_name":  detail.Name,
				"namespace":     detail.Namespace,
				"revision":      fmt.Sprintf("%d", detail.Revision),
				"chart":         detail.Chart,
				"chart_version": detail.ChartVersion,
				"phase":         detail.Status,
			},
		}, nil
	}

	return &types.HealthCheckResult{
		Healthy: false,
		Status:  "unhealthy",
		Message: status.Message,
		Details: map[string]string{
			"release_name":  detail.Name,
			"namespace":     detail.Namespace,
			"revision":      fmt.Sprintf("%d", detail.Revision),
			"chart":         detail.Chart,
			"chart_version": detail.ChartVersion,
			"phase":         detail.Status,
		},
	}, nil
}

// ==================== 辅助方法 ====================

// validateConfig 校验必填字段
func (p *helmReleasePlugin) validateConfig(config *types.HelmReleaseConfig) error {
	if config.ProjectCode == "" {
		return types.ErrValidation("project_code", "project_code is required")
	}
	if config.ClusterID == "" {
		return types.ErrValidation("cluster_id", "cluster_id is required")
	}
	if config.Namespace == "" {
		return types.ErrValidation("namespace", "namespace is required")
	}
	if config.ReleaseName == "" {
		return types.ErrValidation("release_name", "release_name is required")
	}
	if config.Repository == "" {
		return types.ErrValidation("repository", "repository is required")
	}
	if config.Chart == "" {
		return types.ErrValidation("chart", "chart is required")
	}
	return nil
}

// toOutput 将 ReleaseDetail 转换为 HelmReleaseOutput
func toOutput(detail *bcs.ReleaseDetail) *types.HelmReleaseOutput {
	return &types.HelmReleaseOutput{
		ReleaseName:  detail.Name,
		Namespace:    detail.Namespace,
		Revision:     detail.Revision,
		Chart:        detail.Chart,
		ChartVersion: detail.ChartVersion,
		AppVersion:   detail.AppVersion,
		Repo:         detail.Repo,
		Description:  detail.Description,
		Notes:        detail.Notes,
		UpdateTime:   detail.UpdateTime,
		Status:       toUnifiedStatus(detail.Status, detail.Message),
	}
}

// toUnifiedStatus 将 Helm Release 状态映射为统一状态
func toUnifiedStatus(releaseStatus, message string) types.UnifiedStatus {
	switch releaseStatus {
	case "deployed":
		return types.UnifiedStatus{Ready: true, Phase: "deployed", Message: "Release is deployed"}
	case "pending-install", "pending-upgrade", "pending-rollback":
		return types.UnifiedStatus{Ready: false, Phase: "progressing", Message: "Release is " + releaseStatus}
	case "uninstalling":
		return types.UnifiedStatus{Ready: false, Phase: "terminating", Message: "Release is being uninstalled"}
	case "superseded":
		return types.UnifiedStatus{Ready: false, Phase: "superseded", Message: "Release has been superseded"}
	default:
		if strings.HasPrefix(releaseStatus, "failed") {
			return types.UnifiedStatus{Ready: false, Phase: "failed", Message: message}
		}
		return types.UnifiedStatus{Ready: false, Phase: releaseStatus, Message: message}
	}
}

// isNotFoundError 判断错误是否为资源不存在
func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	errMsg := strings.ToLower(err.Error())
	return strings.Contains(errMsg, "not found") || strings.Contains(errMsg, "not_found")
}

func extractRevision(rawConfig map[string]interface{}) (int64, bool) {
	if rawConfig == nil {
		return 0, false
	}

	if revision, ok := parseRevision(rawConfig["revision"]); ok {
		return revision, true
	}

	for _, key := range []string{"output_values", "outputValues"} {
		outputValues, ok := rawConfig[key].(map[string]interface{})
		if !ok {
			continue
		}
		if revision, ok := parseRevision(outputValues["revision"]); ok {
			return revision, true
		}
	}

	return 0, false
}

func parseRevision(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case float32:
		return int64(v), true
	case float64:
		return int64(v), true
	case string:
		revision, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return 0, false
		}
		return revision, true
	default:
		return 0, false
	}
}
