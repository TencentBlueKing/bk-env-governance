// Package cos 提供腾讯云对象存储（COS）插件实现。
//
// 通过 bk-hcm API 网关异步创建/删除 COS Bucket。
// Create 返回 cloud_name 后通过 List API 轮询确认 Bucket 就绪。
package cos

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

type cosPlugin struct {
	*plugin.BasePlugin
	hcmClient hcm.Client
	logger    *zap.Logger
}

// New 创建 COS 插件实例
func New(hcmClient hcm.Client, logger *zap.Logger) plugin.Plugin {
	tmpl := cosTemplate()
	return &cosPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeCOS, tmpl),
		hcmClient:  hcmClient,
		logger:     logger,
	}
}

// EnrichConfig 注入 HCM 必填的 manager / bak_manager。
// 两者不在 InputSchema 暴露，取组件创建人（Operator），语义为 Bucket 负责人。
func (p *cosPlugin) EnrichConfig(action types.ActionType, config map[string]interface{}, actx plugin.ActionContext) {
	if action != types.ActionCreate {
		return
	}
	plugin.InjectStringIfEmpty(config, "manager", actx.Operator)
	plugin.InjectStringIfEmpty(config, "bak_manager", actx.Operator)
}

var cosTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "cos",
	DisplayName:   "对象存储 COS",
	Description:   "通过 bk-hcm 网关创建腾讯云 COS Bucket，异步创建，通过 List 轮询确认就绪；支持导入已有 Bucket 纳管。",
	Version:       "v2.2.2",
	Category:      plugin.CategoryStorage,
	ComponentType: types.ComponentTypeCOS,
	Layer:         "component",
	Tags:          []string{"cos", "object-storage", "tencent-cloud", "storage"},
}

func cosTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		cosTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "托管 COS Bucket",
				Description: "通过 bk-hcm 创建并管理腾讯云 COS Bucket",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      cosCreateAction(),
					Get:         cosGetAction(),
					Delete:      cosDeleteAction(),
					HealthCheck: cosHealthCheckAction(),
				},
			},
			types.InstanceTypeImported: {
				Title:       "导入 COS Bucket",
				Description: "导入已有腾讯云 COS Bucket，部署时查询回填输出值；删除时仅解除纳管，不销毁云上资源",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      cosImportedCreateAction(),
					Get:         cosGetAction(),
					Delete:      cosImportedDeleteAction(),
					HealthCheck: cosHealthCheckAction(),
				},
			},
		},
	)
}

func cosCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "create",
		Description:    "创建 COS Bucket（异步，通过 List 轮询确认就绪）",
		TimeoutSeconds: 300,
		RetryCount:     2,
		InputSchema:    cosInputSchema(),
		OutputSchema:   cosOutputSchema(),
	}
}

func cosGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "get",
		Description:    "查询 COS Bucket 信息（通过 List API 远程验证）",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    cosIdentifierSchema(),
		OutputSchema:   cosOutputSchema(),
	}
}

func cosDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "delete",
		Description:    "删除 COS Bucket",
		TimeoutSeconds: 60,
		RetryCount:     2,
		InputSchema:    cosIdentifierSchema(),
	}
}

func cosHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "health_check",
		Description:    "COS Bucket 健康检查（远程验证）",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    cosIdentifierSchema(),
	}
}

func cosImportedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "create",
		Description:    "导入已有 COS Bucket（部署时查询存在性并回填输出值）",
		TimeoutSeconds: 60,
		RetryCount:     1,
		InputSchema:    cosImportedCreateInputSchema(),
		OutputSchema:   cosOutputSchema(),
	}
}

func cosImportedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "delete",
		Description:    "解除 COS Bucket 纳管（不删除云上真实资源）",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    cosIdentifierSchema(),
	}
}

func cosInputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务 ID", "蓝鲸业务 ID"),
			"account_id": map[string]interface{}{
				"type":        "string",
				"title":       "云账号",
				"description": "留空则使用平台默认账号",
				"ui:component": map[string]interface{}{
					"name":        "select",
					"placeholder": "请选择云账号（可留空使用默认）",
					"clearable":   true,
					"remoteConfig": map[string]interface{}{
						"url": "{{ '/api/v1/plugin-resources/select/accounts?bk_biz_id=' + " +
							"$rootData.bk_biz_id + '&vendor=tcloud' }}",
						"method": "GET",
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"source": "bk_biz_id",
						"then": map[string]interface{}{
							"actions": []string{"{{ $loadDataSource() }}"},
						},
					},
				},
			},
			"region": map[string]interface{}{
				"type":  "string",
				"title": "云地域",
				"ui:component": map[string]interface{}{
					"name":        "select",
					"placeholder": "请选择地域",
					"remoteConfig": map[string]interface{}{
						"url": "{{ '/api/v1/plugin-resources/select/regions?bk_biz_id=' + " +
							"$rootData.bk_biz_id + '&account_id=' + ($rootData.account_id || '') }}",
						"method": "GET",
					},
				},
				"ui:reactions": []map[string]interface{}{
					{
						"lifetime": "init",
						"then": map[string]interface{}{
							"actions": []string{"{{ $loadDataSource() }}"},
						},
					},
					{
						"source": "account_id",
						"then": map[string]interface{}{
							"state":   map[string]interface{}{"value": ""},
							"actions": []string{"{{ $loadDataSource() }}"},
						},
					},
				},
			},
			"name": map[string]interface{}{
				"type":  "string",
				"title": "Bucket 名称",
				"ui:component": map[string]interface{}{
					"placeholder": "请输入 Bucket 名称（系统自动生成完整 cloud_name）",
				},
			},
			"bucket_az_config": map[string]interface{}{
				"type":  "string",
				"title": "可用区配置",
				"ui:component": map[string]interface{}{
					"name": "select",
					"datasource": []map[string]interface{}{
						{"label": "单可用区（默认）", "value": ""},
						{"label": "多可用区（MAZ）", "value": "MAZ"},
					},
				},
			},
		},
		"required": []string{"bk_biz_id", "region", "name"},
		"ui:order": []string{"bk_biz_id", "account_id", "region", "name", "bucket_az_config"},
	}
}

// cosImportedCreateInputSchema 导入已有 Bucket 的表单 Schema。
// 画布填写阶段不做实时校验，真实存在性校验发生在部署任务查询环节。
func cosImportedCreateInputSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"bk_biz_id": plugin.HiddenBkBizIDField("业务 ID", "蓝鲸业务 ID"),
			"account_id": map[string]any{
				"type":        "string",
				"title":       "云账号",
				"description": "Bucket 所属云账号，留空则使用平台默认账号",
				"ui:component": map[string]any{
					"name":        "select",
					"placeholder": "请选择云账号（可留空使用默认）",
					"clearable":   true,
					"remoteConfig": map[string]any{
						"url": "{{ '/api/v1/plugin-resources/select/accounts?bk_biz_id=' + " +
							"$rootData.bk_biz_id + '&vendor=tcloud' }}",
						"method": "GET",
					},
				},
				"ui:reactions": []map[string]any{
					{
						"source": "bk_biz_id",
						"then": map[string]any{
							"actions": []string{"{{ $loadDataSource() }}"},
						},
					},
				},
			},
			"region": map[string]any{
				"type":        "string",
				"title":       "云地域",
				"description": "Bucket 所在地域",
				"ui:component": map[string]any{
					"name":        "select",
					"placeholder": "请选择地域",
					"remoteConfig": map[string]any{
						"url": "{{ '/api/v1/plugin-resources/select/regions?bk_biz_id=' + " +
							"$rootData.bk_biz_id + '&account_id=' + ($rootData.account_id || '') }}",
						"method": "GET",
					},
				},
				"ui:reactions": []map[string]any{
					{
						"lifetime": "init",
						"then": map[string]any{
							"actions": []string{"{{ $loadDataSource() }}"},
						},
					},
					{
						"source": "account_id",
						"then": map[string]any{
							"state":   map[string]any{"value": ""},
							"actions": []string{"{{ $loadDataSource() }}"},
						},
					},
				},
			},
			"cloud_name": map[string]any{
				"type":        "string",
				"title":       "Bucket 完整名称",
				"description": "已存在的 Bucket 完整名称（含 AppID 后缀，如 example-1250000000）",
				"ui:component": map[string]any{
					"placeholder": "请输入 Bucket 完整名称（含 AppID 后缀）",
				},
			},
		},
		"required": []string{"bk_biz_id", "region", "cloud_name"},
		"ui:order": []string{"bk_biz_id", "account_id", "region", "cloud_name"},
	}
}

func cosOutputSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"cloud_name": map[string]interface{}{
				"type":        "string",
				"title":       "Bucket 完整名称",
				"description": "HCM 返回的完整 bucket 名称（含 AppID 后缀）",
			},
			"region": map[string]interface{}{
				"type":  "string",
				"title": "所在地域",
			},
			"account_id": map[string]interface{}{
				"type":  "string",
				"title": "云账号",
			},
			"status": map[string]interface{}{
				"type":  "object",
				"title": "统一状态",
				"properties": map[string]interface{}{
					"ready":   map[string]interface{}{"type": "boolean", "description": "组件是否就绪"},
					"phase":   map[string]interface{}{"type": "string", "description": "pending/running/failed"},
					"message": map[string]interface{}{"type": "string", "description": "状态描述"},
				},
			},
		},
	}
}

func cosIdentifierSchema() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"bk_biz_id": map[string]interface{}{
				"type":  "integer",
				"title": "业务 ID",
			},
			"region": map[string]interface{}{
				"type":  "string",
				"title": "所在地域",
			},
			"name": map[string]interface{}{
				"type":  "string",
				"title": "Bucket 名称",
			},
			"cloud_name": map[string]interface{}{
				"type":  "string",
				"title": "Bucket 完整名称",
			},
			"account_id": map[string]interface{}{
				"type":  "string",
				"title": "云账号",
			},
		},
		"required": []string{"cloud_name", "bk_biz_id", "region"},
		"ui:order": []string{"bk_biz_id", "account_id", "region", "name", "cloud_name"},
	}
}

// ==================== 资源操作实现 ====================

// Create 创建或导入 COS Bucket（按 instance_type 分支）
// imported + create → 查询已有 Bucket 存在性并回填输出值，不存在则报错（部署失败）
// managed  + create → 通过 bk-hcm 异步创建，返回 pending 状态
func (p *cosPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(rawConfig) {
		return p.importExisting(ctx, rawConfig)
	}

	var config types.COSConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	if err := p.validateCreateConfig(&config); err != nil {
		return nil, err
	}

	p.logger.Info("creating COS bucket",
		zap.Int64("bk_biz_id", config.BkBizID),
		zap.String("region", config.Region),
		zap.String("name", config.Name),
	)

	req := &hcm.CreateCOSBucketReq{
		BkBizID:    config.BkBizID,
		Region:     config.Region,
		Name:       config.Name,
		AccountID:  config.AccountID,
		Manager:    config.Manager,
		BakManager: config.BakManager,
	}
	if config.BucketAZConfig != "" {
		req.CreateBucketConfiguration = &hcm.CreateBucketConfiguration{
			BucketAZConfig: config.BucketAZConfig,
		}
	}

	cloudName, err := p.hcmClient.CreateCOSBucket(ctx, req)
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to create COS bucket: %w", err))
	}

	p.logger.Info("COS bucket create submitted",
		zap.String("cloud_name", cloudName),
	)

	return &types.COSOutput{
		CloudName: cloudName,
		Region:    config.Region,
		AccountID: config.AccountID,
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   "pending",
			Message: "COS bucket creation submitted, waiting for confirmation",
		},
	}, nil
}

// importExisting 导入已有 COS Bucket：
// 通过 List API 查询存在性，存在则回填输出值并返回就绪状态；
// 不存在或无权限访问则返回错误，使部署任务失败，不生成无效纳管记录。
func (p *cosPlugin) importExisting(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	cloudName, _ := rawConfig["cloud_name"].(string)
	if cloudName == "" {
		return nil, types.ErrValidation("cloud_name", "cloud_name is required for imported COS bucket")
	}
	region, _ := rawConfig["region"].(string)
	if region == "" {
		return nil, types.ErrValidation("region", "region is required for imported COS bucket")
	}
	accountID, _ := rawConfig["account_id"].(string)
	bkBizID := parseBkBizID(rawConfig)
	if bkBizID == 0 {
		return nil, types.ErrValidation("bk_biz_id", "bk_biz_id is required for imported COS bucket")
	}

	p.logger.Info("importing existing COS bucket",
		zap.Int64("bk_biz_id", bkBizID),
		zap.String("region", region),
		zap.String("cloud_name", cloudName),
	)

	found, err := p.findBucket(ctx, bkBizID, region, accountID, cloudName)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, types.ErrResourceNotFound("COSBucket", cloudName, "")
	}

	return &types.COSOutput{
		CloudName: cloudName,
		Region:    region,
		AccountID: accountID,
		Status: types.UnifiedStatus{
			Ready:   true,
			Phase:   "running",
			Message: "COS bucket imported and verified",
		},
	}, nil
}

// Get 查询 COS Bucket 信息（通过 List API 远程验证）
// imported 实例查询不到时返回 NotFound 错误（如实映射云上真实状态）
func (p *cosPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	cloudName, _ := rawConfig["cloud_name"].(string)
	region, _ := rawConfig["region"].(string)
	accountID, _ := rawConfig["account_id"].(string)
	bkBizID := parseBkBizID(rawConfig)

	if cloudName == "" {
		return &types.COSOutput{
			Region:    region,
			AccountID: accountID,
			Status: types.UnifiedStatus{
				Ready:   false,
				Phase:   "pending",
				Message: "cloud_name not available yet",
			},
		}, nil
	}

	found, err := p.findBucket(ctx, bkBizID, region, accountID, cloudName)
	if err != nil {
		return nil, err
	}

	if found {
		return &types.COSOutput{
			CloudName: cloudName,
			Region:    region,
			AccountID: accountID,
			Status: types.UnifiedStatus{
				Ready:   true,
				Phase:   "running",
				Message: "COS bucket is available",
			},
		}, nil
	}

	if plugin.IsImported(rawConfig) {
		return nil, types.ErrResourceNotFound("COSBucket", cloudName, "")
	}

	return &types.COSOutput{
		CloudName: cloudName,
		Region:    region,
		AccountID: accountID,
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   "pending",
			Message: "等待 bucket 创建完成",
		},
	}, nil
}

// Delete 删除或解除纳管 COS Bucket（按 instance_type 分支）
// imported + delete → 仅解除纳管，不调用云上删除接口
// managed  + delete → 真实删除云上 Bucket；cloud_name 为空说明未创建成功，跳过云删
func (p *cosPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(rawConfig) {
		p.logger.Info("unmanaging imported COS bucket (not deleting cloud resource)")
		return nil, nil
	}

	cloudName, _ := rawConfig["cloud_name"].(string)
	if cloudName == "" {
		p.logger.Info("skipping COS cloud delete: cloud_name empty (bucket not created)")
		return nil, nil
	}

	region, _ := rawConfig["region"].(string)
	accountID, _ := rawConfig["account_id"].(string)
	bkBizID := parseBkBizID(rawConfig)

	p.logger.Info("deleting COS bucket",
		zap.String("cloud_name", cloudName),
		zap.String("region", region),
		zap.Int64("bk_biz_id", bkBizID),
	)

	if err := p.hcmClient.DeleteCOSBucket(ctx, &hcm.DeleteCOSBucketReq{
		BkBizID:   bkBizID,
		Region:    region,
		AccountID: accountID,
		CloudName: cloudName,
	}); err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to delete COS bucket: %w", err))
	}

	p.logger.Info("COS bucket deleted successfully",
		zap.String("cloud_name", cloudName),
	)
	return nil, nil
}

// HealthCheck COS Bucket 健康检查（远程验证）
func (p *cosPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	cloudName, _ := rawConfig["cloud_name"].(string)
	if cloudName == "" {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "unhealthy",
			Message: "COS bucket not created yet",
		}, nil
	}

	region, _ := rawConfig["region"].(string)
	accountID, _ := rawConfig["account_id"].(string)
	bkBizID := parseBkBizID(rawConfig)

	found, err := p.findBucket(ctx, bkBizID, region, accountID, cloudName)
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: fmt.Sprintf("failed to check COS bucket: %v", err),
		}, nil
	}

	if found {
		return &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "COS bucket is available",
			Details: map[string]string{"cloud_name": cloudName},
		}, nil
	}

	return &types.HealthCheckResult{
		Healthy: false,
		Status:  "unhealthy",
		Message: "COS bucket not found in HCM",
		Details: map[string]string{"cloud_name": cloudName},
	}, nil
}

// findBucket 通过 List API 查找指定 cloud_name 的 Bucket 是否存在
func (p *cosPlugin) findBucket(ctx context.Context, bkBizID int64, region, accountID, cloudName string) (bool, error) {
	buckets, err := p.hcmClient.ListCOSBuckets(ctx, &hcm.ListCOSBucketsReq{
		BkBizID:   bkBizID,
		Region:    region,
		AccountID: accountID,
	})
	if err != nil {
		return false, types.ErrInternal(fmt.Errorf("failed to list COS buckets: %w", err))
	}

	for _, b := range buckets {
		if b.CloudName == cloudName {
			return true, nil
		}
	}
	return false, nil
}

func (p *cosPlugin) validateCreateConfig(config *types.COSConfig) error {
	if config.BkBizID == 0 {
		return types.ErrValidation("bk_biz_id", "bk_biz_id is required")
	}
	if config.Region == "" {
		return types.ErrValidation("region", "region is required")
	}
	if config.Name == "" {
		return types.ErrValidation("name", "name is required")
	}
	// manager / bak_manager 由 EnrichConfig 从组件创建人注入，为空说明操作人链路取值失败。
	// 在此拦截可避免 HCM 侧抛出难以定位的 required 校验错误。
	if config.Manager == "" {
		return types.ErrValidation("manager", "manager is required, expected to be injected from component creator")
	}
	if config.BakManager == "" {
		return types.ErrValidation(
			"bak_manager", "bak_manager is required, expected to be injected from component creator")
	}
	return nil
}

// parseBkBizID 从 rawConfig 中解析 bk_biz_id（支持 float64 和 int64）
func parseBkBizID(rawConfig map[string]interface{}) int64 {
	switch v := rawConfig["bk_biz_id"].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	default:
		return 0
	}
}
