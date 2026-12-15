// Package registrar 实现组件模版的自动注册功能。
//
// Registrar 负责在插件启动时将组件模版定义注册到 component-service，
// 采用 Upsert 策略：模版已存在时同步版本与定义，不存在时创建。
package registrar

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/structpb"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// Config 注册器配置
type Config struct {
	// Address environment-server 的 gRPC 地址，用于 dial ComponentService 客户端。
	Address string
	// SystemSpaceID 系统级公共空间 ID
	SystemSpaceID string
	// Timeout 请求超时时间
	Timeout time.Duration
	// MaxRetries 最大重试次数
	MaxRetries int
	// RetryInterval 重试间隔
	RetryInterval time.Duration
	// ComponentEnabled 判断指定 provider + component_type 是否允许暴露模板。
	// 返回 false 时，Registrar 仅在模板已存在时执行禁用。
	ComponentEnabled func(provider, componentType string) bool
}

// Registrar 组件模版注册器
type Registrar struct {
	config Config
	logger *zap.Logger
}

// New 创建模版注册器
func New(config Config, logger *zap.Logger) *Registrar {
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}
	if config.MaxRetries == 0 {
		config.MaxRetries = 3
	}
	if config.RetryInterval == 0 {
		config.RetryInterval = 5 * time.Second
	}
	return &Registrar{
		config: config,
		logger: logger,
	}
}

// RegisterAllTemplates 从全局 PluginRegistry 获取所有模版并注册
// 这是推荐的调用方式，自动从 Registry 获取模版定义
func (r *Registrar) RegisterAllTemplates(ctx context.Context) error {
	return r.RegisterTemplates(ctx, plugin.GetAllTemplates())
}

// RegisterTemplates 注册指定的组件模版列表
// 遍历模版列表，对每个模版按开关执行模板协调：
//   - 开关开启：模板不存在时创建；已存在时同步版本与定义
//   - 开关关闭：模板存在时禁用；不存在则跳过
//
// 此方法主要用于测试或需要自定义模版列表的场景
func (r *Registrar) RegisterTemplates(ctx context.Context, tmpls []*plugin.TemplateDefinition) error {
	if r.config.Address == "" {
		r.logger.Warn("component service address not configured, skipping template registration")
		return nil
	}

	r.logger.Info("starting component template registration",
		zap.String("component_service", r.config.Address),
		zap.String("system_space_id", r.config.SystemSpaceID),
		zap.Int("template_count", len(tmpls)),
	)

	// 连接 component-service（带重试）
	client, conn, err := r.connectWithRetry(ctx)
	if err != nil {
		return fmt.Errorf("failed to connect to component-service: %w", err)
	}
	defer conn.Close()

	var successCount, failCount int
	for _, tmpl := range tmpls {
		if err := r.reconcileTemplate(ctx, client, *tmpl); err != nil {
			failCount++
			r.logger.Error("failed to reconcile template",
				zap.String("component_type", tmpl.ComponentType),
				zap.String("provider", tmpl.Provider),
				zap.String("name", tmpl.Name),
				zap.Error(err),
			)
		} else {
			successCount++
			r.logger.Info("template reconciled successfully",
				zap.String("component_type", tmpl.ComponentType),
				zap.String("provider", tmpl.Provider),
				zap.String("name", tmpl.Name),
			)
		}
	}

	r.logger.Info("component template registration completed",
		zap.Int("success", successCount),
		zap.Int("failed", failCount),
		zap.Int("total", len(tmpls)),
	)

	if failCount > 0 {
		return fmt.Errorf("failed to register %d/%d templates", failCount, len(tmpls))
	}
	return nil
}

func (r *Registrar) reconcileTemplate(
	ctx context.Context,
	client componentpb.ComponentServiceClient,
	tmpl plugin.TemplateDefinition,
) error {
	existing, err := r.getExistingTemplate(ctx, client, tmpl.Provider, tmpl.ComponentType)
	if err != nil {
		return err
	}

	if !r.isComponentEnabled(tmpl.Provider, tmpl.ComponentType) {
		if existing == nil {
			r.logger.Debug("component switch disabled and template not found, skipping disable",
				zap.String("provider", tmpl.Provider),
				zap.String("component_type", tmpl.ComponentType),
				zap.String("name", tmpl.Name),
			)
			return nil
		}
		return r.disableTemplate(ctx, client, existing)
	}

	if existing == nil {
		return r.createTemplateWithRetry(ctx, client, tmpl)
	}

	if !existing.Enabled {
		if err := r.enableTemplate(ctx, client, existing); err != nil {
			return err
		}
	}

	r.logger.Debug("template already exists, syncing",
		zap.String("provider", tmpl.Provider),
		zap.String("component_type", tmpl.ComponentType),
		zap.String("name", tmpl.Name),
		zap.String("template_id", existing.TemplateId),
		zap.Bool("enabled", existing.Enabled),
		zap.String("version", tmpl.Version),
	)
	return r.syncTemplateWithRetry(ctx, client, tmpl)
}

// createTemplateWithRetry 带重试创建组件模版，处理服务/数据库临时不可用的情况。
func (r *Registrar) createTemplateWithRetry(
	ctx context.Context,
	client componentpb.ComponentServiceClient,
	tmpl plugin.TemplateDefinition,
) error {
	var lastErr error
	for attempt := 0; attempt <= r.config.MaxRetries; attempt++ {
		if attempt > 0 {
			r.logger.Warn("retrying template create",
				zap.String("component_type", tmpl.ComponentType),
				zap.String("provider", tmpl.Provider),
				zap.String("name", tmpl.Name),
				zap.Int("attempt", attempt+1),
				zap.Int("max_retries", r.config.MaxRetries),
				zap.Error(lastErr),
			)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(r.config.RetryInterval):
			}
		}

		if lastErr = r.createTemplate(ctx, client, tmpl); lastErr == nil {
			return nil
		}
	}
	return fmt.Errorf("failed after %d retries: %w", r.config.MaxRetries, lastErr)
}

func (r *Registrar) isComponentEnabled(provider, componentType string) bool {
	if r.config.ComponentEnabled == nil {
		return true
	}
	return r.config.ComponentEnabled(provider, componentType)
}

// connectWithRetry 带重试的连接
func (r *Registrar) connectWithRetry(
	ctx context.Context,
) (componentpb.ComponentServiceClient, *grpc.ClientConn, error) {
	var lastErr error
	for i := 0; i <= r.config.MaxRetries; i++ {
		if i > 0 {
			r.logger.Info("retrying connection to component-service",
				zap.Int("attempt", i+1),
				zap.Int("max_retries", r.config.MaxRetries),
			)
			select {
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			case <-time.After(r.config.RetryInterval):
			}
		}

		conn, err := grpc.NewClient(
			r.config.Address,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
		if err != nil {
			lastErr = err
			continue
		}

		client := componentpb.NewComponentServiceClient(conn)
		return client, conn, nil
	}
	return nil, nil, fmt.Errorf("failed to connect after %d retries: %w", r.config.MaxRetries, lastErr)
}

// getExistingTemplate 查询已存在的模板。
func (r *Registrar) getExistingTemplate(
	ctx context.Context,
	client componentpb.ComponentServiceClient,
	provider, componentType string,
) (*componentpb.ComponentTemplate, error) {
	reqCtx, cancel := context.WithTimeout(ctx, r.config.Timeout)
	defer cancel()

	listResp, err := client.ListTemplates(reqCtx, &componentpb.ListTemplatesRequest{
		SpaceId:       r.config.SystemSpaceID,
		Provider:      provider,
		ComponentType: componentType,
		PageSize:      1,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list templates: %w", err)
	}

	if len(listResp.Templates) == 0 {
		return nil, nil
	}
	return listResp.Templates[0], nil
}

// disableTemplate 禁用已有模板。
func (r *Registrar) disableTemplate(
	ctx context.Context,
	client componentpb.ComponentServiceClient,
	existing *componentpb.ComponentTemplate,
) error {
	reqCtx, cancel := context.WithTimeout(ctx, r.config.Timeout)
	defer cancel()

	r.logger.Debug("disabling template",
		zap.String("template_id", existing.TemplateId),
		zap.String("provider", existing.Provider),
		zap.String("component_type", existing.ComponentType),
	)

	_, err := client.SetTemplateEnabled(reqCtx, &componentpb.SetTemplateEnabledRequest{
		TemplateId: existing.TemplateId,
		Enabled:    false,
	})
	if err != nil {
		return fmt.Errorf("SetTemplateEnabled failed: %w", err)
	}

	return nil
}

// enableTemplate 启用已有模板。
func (r *Registrar) enableTemplate(
	ctx context.Context,
	client componentpb.ComponentServiceClient,
	existing *componentpb.ComponentTemplate,
) error {
	reqCtx, cancel := context.WithTimeout(ctx, r.config.Timeout)
	defer cancel()

	r.logger.Debug("enabling template",
		zap.String("template_id", existing.TemplateId),
		zap.String("provider", existing.Provider),
		zap.String("component_type", existing.ComponentType),
	)

	_, err := client.SetTemplateEnabled(reqCtx, &componentpb.SetTemplateEnabledRequest{
		TemplateId: existing.TemplateId,
		Enabled:    true,
	})
	if err != nil {
		return fmt.Errorf("SetTemplateEnabled failed: %w", err)
	}

	return nil
}

// syncTemplateWithRetry 带重试同步组件模版，处理服务/数据库临时不可用的情况。
func (r *Registrar) syncTemplateWithRetry(
	ctx context.Context,
	client componentpb.ComponentServiceClient,
	tmpl plugin.TemplateDefinition,
) error {
	var lastErr error
	for attempt := 0; attempt <= r.config.MaxRetries; attempt++ {
		if attempt > 0 {
			r.logger.Warn("retrying template sync",
				zap.String("component_type", tmpl.ComponentType),
				zap.String("provider", tmpl.Provider),
				zap.String("name", tmpl.Name),
				zap.Int("attempt", attempt+1),
				zap.Int("max_retries", r.config.MaxRetries),
				zap.Error(lastErr),
			)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(r.config.RetryInterval):
			}
		}

		if lastErr = r.syncTemplate(ctx, client, tmpl); lastErr == nil {
			return nil
		}
	}
	return fmt.Errorf("failed after %d retries: %w", r.config.MaxRetries, lastErr)
}

// createTemplate 创建新模版
func (r *Registrar) createTemplate(
	ctx context.Context,
	client componentpb.ComponentServiceClient,
	tmpl plugin.TemplateDefinition,
) error {
	req, err := r.buildRegisterRequest(tmpl)
	if err != nil {
		return err
	}
	req.SpaceId = r.config.SystemSpaceID

	r.logger.Debug("creating template",
		zap.String("name", tmpl.Name),
		zap.String("provider", tmpl.Provider),
		zap.String("component_type", tmpl.ComponentType),
	)

	_, err = client.RegisterTemplate(ctx, req)
	if err != nil {
		return fmt.Errorf("RegisterTemplate failed: %w", err)
	}

	return nil
}

// syncTemplate 同步已有模版定义，SpaceId 为空以走插件注册路径，
// 由 component-service 进行版本比对并决定是否更新。
func (r *Registrar) syncTemplate(
	ctx context.Context,
	client componentpb.ComponentServiceClient,
	tmpl plugin.TemplateDefinition,
) error {
	req, err := r.buildRegisterRequest(tmpl)
	if err != nil {
		return err
	}
	req.SpaceId = "" // 走插件注册路径，由 component-service 进行版本比对

	r.logger.Debug("syncing template",
		zap.String("name", tmpl.Name),
		zap.String("provider", tmpl.Provider),
		zap.String("component_type", tmpl.ComponentType),
		zap.String("version", tmpl.Version),
	)

	_, err = client.RegisterTemplate(ctx, req)
	if err != nil {
		return fmt.Errorf("RegisterTemplate sync failed: %w", err)
	}

	return nil
}

// buildRegisterRequest 构建 RegisterTemplateRequest 的公共字段。
func (r *Registrar) buildRegisterRequest(tmpl plugin.TemplateDefinition) (*componentpb.RegisterTemplateRequest, error) {
	mergedMetadata := mergeProviderIntoMetadata(tmpl.Metadata, tmpl.Provider)
	metadata, err := toStructpb(mergedMetadata)
	if err != nil {
		return nil, fmt.Errorf("failed to convert metadata: %w", err)
	}

	instanceTypes, err := toInstanceTypesProto(tmpl.InstanceTypes)
	if err != nil {
		return nil, fmt.Errorf("failed to convert instance_types: %w", err)
	}

	subResourceTypes, err := toSubResourceTypesProto(tmpl.SubResourceTypes)
	if err != nil {
		return nil, fmt.Errorf("failed to convert sub_resource_types: %w", err)
	}

	policyContracts, err := toPolicyContractsProto(tmpl.PolicyContracts)
	if err != nil {
		return nil, fmt.Errorf("failed to convert policy_contracts: %w", err)
	}

	return &componentpb.RegisterTemplateRequest{
		Name:             tmpl.Name,
		DisplayName:      tmpl.DisplayName,
		Description:      tmpl.Description,
		Version:          tmpl.Version,
		Category:         tmpl.Category,
		Provider:         tmpl.Provider,
		ComponentType:    tmpl.ComponentType,
		Layer:            tmpl.Layer,
		Application:      tmpl.Application,
		Icon:             tmpl.Icon,
		Tags:             tmpl.Tags,
		Metadata:         metadata,
		InstanceTypes:    instanceTypes,
		SubResourceTypes: subResourceTypes,
		PolicyContracts:  policyContracts,
		Status:           tmpl.Status,
	}, nil
}

// ==================== 辅助方法 ====================

// mergeProviderIntoMetadata 将 provider 写入 metadata map
// proto 中尚无 provider 字段，暂通过 metadata 传递
func mergeProviderIntoMetadata(metadata map[string]interface{}, provider string) map[string]interface{} {
	if provider == "" {
		return metadata
	}
	merged := make(map[string]interface{})
	for k, v := range metadata {
		merged[k] = v
	}
	merged["provider"] = provider
	return merged
}

// toStructpb 将 map 转换为 protobuf Struct
func toStructpb(m map[string]interface{}) (*structpb.Struct, error) {
	if m == nil {
		return nil, nil
	}

	// 通过 JSON 做中间转换，确保类型兼容
	jsonBytes, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}

	var normalized map[string]interface{}
	if err := json.Unmarshal(jsonBytes, &normalized); err != nil {
		return nil, err
	}

	return structpb.NewStruct(normalized)
}

// toInstanceTypesProto 将 InstanceTypes 定义转换为 protobuf 定义
func toInstanceTypesProto(
	instanceTypes map[types.InstanceType]*plugin.InstanceTypeDefinition,
) (map[string]*componentpb.InstanceTypeDefinition, error) {
	if instanceTypes == nil {
		return nil, nil
	}
	result := make(map[string]*componentpb.InstanceTypeDefinition, len(instanceTypes))
	for key, def := range instanceTypes {
		if def == nil {
			continue
		}
		pbDef := &componentpb.InstanceTypeDefinition{
			Title:       def.Title,
			Description: def.Description,
		}
		if def.SpecSchema != nil {
			specSchema, convErr := toStructpb(def.SpecSchema)
			if convErr != nil {
				return nil, fmt.Errorf("failed to convert spec_schema: %w", convErr)
			}
			pbDef.SpecSchema = specSchema
		}
		if def.Lifecycle != nil {
			lc, convErr := toInstanceLifecycleProto(def.Lifecycle)
			if convErr != nil {
				return nil, convErr
			}
			pbDef.Lifecycle = lc
		}
		result[string(key)] = pbDef
	}
	return result, nil
}

// toSubResourceTypesProto 将 SubResourceTypes 定义转换为 protobuf 定义；未声明时返回 nil。
func toSubResourceTypesProto(
	subTypes []*plugin.SubResourceTypeDefinition,
) ([]*componentpb.SubResourceTypeDefinition, error) {
	if len(subTypes) == 0 {
		return nil, nil
	}
	result := make([]*componentpb.SubResourceTypeDefinition, 0, len(subTypes))
	for _, def := range subTypes {
		if def == nil {
			continue
		}
		specSchema, err := toStructpb(def.SpecSchema)
		if err != nil {
			return nil, fmt.Errorf("failed to convert sub_resource_type %q spec_schema: %w", def.Name, err)
		}
		result = append(result, &componentpb.SubResourceTypeDefinition{
			Name:        def.Name,
			Title:       def.Title,
			ParentTypes: def.ParentTypes,
			SpecSchema:  specSchema,
		})
	}
	if len(result) == 0 {
		return nil, nil
	}
	return result, nil
}

// toPolicyContractsProto 将 PolicyContracts 定义转换为 protobuf 定义；未声明时返回 nil。
func toPolicyContractsProto(
	contracts []*plugin.PolicyContractDefinition,
) ([]*componentpb.PolicyContractDefinition, error) {
	if len(contracts) == 0 {
		return nil, nil
	}
	result := make([]*componentpb.PolicyContractDefinition, 0, len(contracts))
	for _, c := range contracts {
		if c == nil {
			continue
		}
		itemSchema, err := toStructpb(c.ItemSchema)
		if err != nil {
			return nil, fmt.Errorf("failed to convert policy_contract %q item_schema: %w", c.Field, err)
		}
		outputSchema, err := toStructpb(c.OutputSchema)
		if err != nil {
			return nil, fmt.Errorf("failed to convert policy_contract %q output_schema: %w", c.Field, err)
		}
		result = append(result, &componentpb.PolicyContractDefinition{
			Field:            c.Field,
			Title:            c.Title,
			ItemSchema:       itemSchema,
			UniqueBy:         c.UniqueBy,
			KeyFormat:        c.KeyFormat,
			SubResourceTypes: c.SubResourceTypes,
			OutputSchema:     outputSchema,
		})
	}
	if len(result) == 0 {
		return nil, nil
	}
	return result, nil
}

// toInstanceLifecycleProto 将 UnifiedLifecycle 转换为 protobuf 定义
func toInstanceLifecycleProto(lc *plugin.UnifiedLifecycle) (*componentpb.InstanceLifecycle, error) {
	type field struct {
		src *plugin.ActionDefinitionV2
		dst **componentpb.ActionDefinitionV2
	}
	pb := &componentpb.InstanceLifecycle{}
	fields := []field{
		{lc.Create, &pb.Create},
		{lc.Update, &pb.Update},
		{lc.Delete, &pb.Delete},
		{lc.Get, &pb.Get},
		{lc.HealthCheck, &pb.HealthCheck},
	}
	for _, f := range fields {
		converted, err := toActionDefinitionV2Proto(f.src)
		if err != nil {
			return nil, err
		}
		*f.dst = converted
	}
	for _, ca := range lc.CustomActions {
		if ca == nil {
			continue
		}
		inputSchema, err := toStructpb(ca.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("failed to convert custom action %s input_schema: %w", ca.Name, err)
		}
		outputSchema, err := toStructpb(ca.OutputSchema)
		if err != nil {
			return nil, fmt.Errorf("failed to convert custom action %s output_schema: %w", ca.Name, err)
		}
		pb.CustomActions = append(pb.CustomActions, &componentpb.CustomAction{
			Name:             ca.Name,
			Description:      ca.Description,
			InputSchema:      inputSchema,
			OutputSchema:     outputSchema,
			ApplicableStatus: ca.ApplicableStatus,
			TimeoutSeconds:   ca.TimeoutSeconds,
		})
	}
	return pb, nil
}

// toActionDefinitionV2Proto 将 ActionDefinitionV2 转换为 protobuf 定义
func toActionDefinitionV2Proto(ad *plugin.ActionDefinitionV2) (*componentpb.ActionDefinitionV2, error) {
	if ad == nil {
		return nil, nil
	}
	inputSchema, err := toStructpb(ad.InputSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to convert input_schema: %w", err)
	}
	outputSchema, err := toStructpb(ad.OutputSchema)
	if err != nil {
		return nil, fmt.Errorf("failed to convert output_schema: %w", err)
	}
	return &componentpb.ActionDefinitionV2{
		Action:         ad.Action,
		Description:    ad.Description,
		TimeoutSeconds: ad.TimeoutSeconds,
		RetryCount:     ad.RetryCount,
		InputSchema:    inputSchema,
		OutputSchema:   outputSchema,
	}, nil
}
