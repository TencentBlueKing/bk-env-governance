// Package component provides component management service.
package component

// TODO: 当前文件仍有很大的优化空间，如职责过多，整体复杂度过高等

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/samber/lo"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/internal/componentconfig"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/idgen"
	"github.com/Tencent/bk-env-governance/pkg/jsonschema"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
)

// ServiceOption configures the Service.
type ServiceOption func(*Service)

// WithTemplateStore sets the component template store.
func WithTemplateStore(store componentStore.ComponentTemplateStore) ServiceOption {
	return func(s *Service) {
		s.templateStore = store
	}
}

// WithInstanceStore sets the component instance store.
func WithInstanceStore(store componentStore.ComponentInstanceStore) ServiceOption {
	return func(s *Service) {
		s.instanceStore = store
	}
}

// WithSpaceStore sets the space store for validation.
func WithSpaceStore(store space.SpaceStore) ServiceOption {
	return func(s *Service) {
		s.spaceStore = store
	}
}

// WithEnvStore sets the environment store for validation.
func WithEnvStore(store envStore.EnvironmentStore) ServiceOption {
	return func(s *Service) {
		s.envStore = store
	}
}

// WithDepValidator sets the dependency validator.
func WithDepValidator(validator *depgraph.Validator) ServiceOption {
	return func(s *Service) {
		s.depValidator = validator
	}
}

// WithTaskClient sets the task service client, required by DeploySpaceScopedComponent
// to create and start the deploy task for space-scoped components.
func WithTaskClient(client taskpb.TaskServiceClient) ServiceOption {
	return func(s *Service) {
		s.taskClient = client
	}
}

// WithHookTemplateRegistry injects an isolated Hook template registry for validation.
func WithHookTemplateRegistry(registry *hooktemplate.Registry) ServiceOption {
	return func(s *Service) {
		s.hookRegistry = registry
	}
}

// WithAuthorizer injects a resource-scoped authorizer used after loading real SpaceID.
func WithAuthorizer(authorizer auth.Authorizer) ServiceOption {
	return func(s *Service) {
		s.authorizer = authorizer
	}
}

// WithSecretCipher 注入策略 x-secret 字段加密服务。
func WithSecretCipher(cipher subresource.SecretCipher) ServiceOption {
	return func(s *Service) {
		s.secretCipher = cipher
	}
}

// WithSubResourceStore 注入子资源存储，删除空间级组件前据此检查并按 force 清理其他组件归属的子资源记录。
func WithSubResourceStore(store componentStore.ComponentSubResourceStore) ServiceOption {
	return func(s *Service) {
		s.subResourceStore = store
	}
}

// WithApplicationValidator 注入动态应用配置的插件校验方（plugin.ClientApplication）。
func WithApplicationValidator(validator application.ConfigValidator) ServiceOption {
	return func(s *Service) {
		s.appValidator = validator
	}
}

// WithAuditHelper 注入审计记录器；目前用于记录组件自定义动作的触发。
func WithAuditHelper(helper *audithelper.Helper) ServiceOption {
	return func(s *Service) {
		s.auditHelper = helper
	}
}

// Service provides component business logic.
type Service struct {
	templateStore  componentStore.ComponentTemplateStore
	instanceStore  componentStore.ComponentInstanceStore
	spaceStore     space.SpaceStore
	envStore       envStore.EnvironmentStore
	numberingStore envStore.EnvironmentNumberingStore
	depValidator   *depgraph.Validator
	hookStore      hookexecution.Store
	taskClient     taskpb.TaskServiceClient
	hookRegistry   *hooktemplate.Registry
	authorizer     auth.Authorizer
	secretCipher   subresource.SecretCipher
	// subResourceStore 用于删除空间级组件前检查其他组件归属的子资源；未注入时跳过该检查
	subResourceStore componentStore.ComponentSubResourceStore
	auditHelper      *audithelper.Helper
	// appValidator 经插件校验动态应用配置的流程语义
	appValidator application.ConfigValidator
	// configSetSource 读取配置集，校验前展开 configSetFile 引用
	configSetSource configsetref.Source
	// consoleOpener 经插件服务同步申请沙箱实例 WebConsole 会话
	consoleOpener  ConsoleOpener
	consoleLimiter *consoleRateLimiter
}

// NewService creates a new component service.
func NewService(opts ...ServiceOption) *Service {
	s := &Service{
		depValidator:   depgraph.NewValidator(), // 默认初始化依赖校验器
		hookRegistry:   hooktemplate.DefaultRegistry(),
		consoleLimiter: newConsoleRateLimiter(defaultConsoleRateLimit, defaultConsoleRateWindow),
	}
	for _, opt := range opts {
		opt(s)
	}
	if s.hookRegistry == nil {
		s.hookRegistry = hooktemplate.DefaultRegistry()
	}
	return s
}

// ==================== Template CRUD ====================

// RegisterTemplate registers a new component template.
func (s *Service) RegisterTemplate(
	ctx context.Context,
	req *pb.RegisterTemplateRequest,
) (*pb.RegisterTemplateResponse, error) {
	// 1. 参数校验
	if req.Name == "" {
		return nil, ErrTemplateNameRequired
	}
	if !namePattern.MatchString(req.Name) {
		return nil, status.Error(codes.InvalidArgument, "CMP-VAL-009: 模板名称格式非法")
	}
	if req.Version == "" {
		return nil, ErrVersionRequired
	}
	if req.Provider == "" {
		return nil, ErrProviderRequired
	}
	declarations := registerRequestDeclarations(req)
	if err := validateTemplateDeclarations(declarations); err != nil {
		return nil, err
	}

	// 2. 插件注册路径（SpaceId 为空）：幂等注册，按 pluginType+componentType 查找已有模板
	if req.SpaceId == "" {
		return s.registerTemplateForPlugin(ctx, req)
	}

	// 3. 校验 Space 存在（"-" 表示全局模板，不关联空间）
	spaceID := req.SpaceId
	if spaceID == "-" {
		spaceID = ""
	} else {
		spaceModel, err := s.requireSpace(ctx, req.SpaceId)
		if err != nil {
			return nil, err
		}
		spaceID = spaceModel.SpaceID
	}

	// 4. 校验 InputSchema 和 OutputSchema 结构合法性
	if req.InputSchema != nil {
		schemaMap := req.InputSchema.AsMap()
		if vr := jsonschema.ValidateSchema(schemaMap); !vr.Valid {
			return nil, status.Errorf(codes.InvalidArgument, "CMP-VAL-002: InputSchema 校验失败: %s", vr.String())
		}
	}
	if req.OutputSchema != nil {
		schemaMap := req.OutputSchema.AsMap()
		if vr := jsonschema.ValidateSchema(schemaMap); !vr.Valid {
			return nil, status.Errorf(codes.InvalidArgument, "CMP-VAL-002: OutputSchema 校验失败: %s", vr.String())
		}
	}

	// 5. 创建模板模型
	template := &model.ComponentTemplate{
		TemplateID:    idgen.TemplateID(),
		SpaceID:       spaceID,
		Name:          req.Name,
		DisplayName:   req.DisplayName,
		Description:   req.Description,
		Version:       req.Version,
		Category:      req.Category,
		Provider:      req.Provider,
		ComponentType: req.ComponentType,
		Icon:          req.Icon,
		InputSchema:   StructToJSON(req.InputSchema),
		OutputSchema:  StructToJSON(req.OutputSchema),
		// TODO: 方便调试暂时默认发布状态
		Status:   model.StatusPublished,
		Enabled:  true,
		Tags:     req.Tags,
		Metadata: StructToJSON(req.Metadata),
	}

	// 存储 InstanceTypes
	if len(req.InstanceTypes) > 0 {
		instanceTypesJSON, err := InstanceTypesProtoToJSON(req.InstanceTypes)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "failed to marshal instance_types: %v", err)
		}
		template.InstanceTypes = instanceTypesJSON
	}
	if err := applyTemplateDeclarations(template, declarations); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// 6. 调用 Store.Create
	if err := s.templateStore.Create(ctx, template); err != nil {
		return nil, fmt.Errorf("failed to create template: %v", err)
	}

	return &pb.RegisterTemplateResponse{
		Template: TemplateToProto(template),
	}, nil
}

// GetTemplate retrieves a component template.
func (s *Service) GetTemplate(ctx context.Context, req *pb.GetTemplateRequest) (*pb.GetTemplateResponse, error) {
	if req.TemplateId == "" {
		return nil, ErrInvalidID
	}

	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return nil, fmt.Errorf("failed to get template: %v", err)
	}
	if template == nil {
		return nil, ErrTemplateNotFound
	}

	return &pb.GetTemplateResponse{
		Template: TemplateToProto(template),
	}, nil
}

// UpdateTemplate updates a component template.
func (s *Service) UpdateTemplate(
	ctx context.Context,
	req *pb.UpdateTemplateRequest,
) (*pb.UpdateTemplateResponse, error) {
	if req.TemplateId == "" {
		return nil, ErrInvalidID
	}

	// 1. 获取现有模板
	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return nil, fmt.Errorf("failed to get template: %v", err)
	}
	if template == nil {
		return nil, ErrTemplateNotFound
	}

	// 2. 更新非空字段
	if req.DisplayName != "" {
		template.DisplayName = req.DisplayName
	}
	if req.Description != "" {
		template.Description = req.Description
	}
	if req.Category != "" {
		template.Category = req.Category
	}
	if req.Tags != nil {
		template.Tags = req.Tags
	}

	// 3. 更新 Schema 字段（如果提供）
	if req.InputSchema != nil {
		schemaMap := req.InputSchema.AsMap()
		if vr := jsonschema.ValidateSchema(schemaMap); !vr.Valid {
			return nil, status.Errorf(codes.InvalidArgument, "CMP-VAL-002: InputSchema 校验失败: %s", vr.String())
		}
		template.InputSchema = StructToJSON(req.InputSchema)
	}
	if req.OutputSchema != nil {
		schemaMap := req.OutputSchema.AsMap()
		if vr := jsonschema.ValidateSchema(schemaMap); !vr.Valid {
			return nil, status.Errorf(codes.InvalidArgument, "CMP-VAL-002: OutputSchema 校验失败: %s", vr.String())
		}
		template.OutputSchema = StructToJSON(req.OutputSchema)
	}
	if req.Metadata != nil {
		template.Metadata = StructToJSON(req.Metadata)
	}
	declarations, err := mergeUpdateDeclarations(template, req)
	if err != nil {
		return nil, fmt.Errorf("failed to load template declarations: %v", err)
	}
	if err := validateTemplateDeclarations(declarations); err != nil {
		return nil, err
	}
	if len(req.InstanceTypes) > 0 {
		instanceTypesJSON, err := InstanceTypesProtoToJSON(req.InstanceTypes)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "failed to marshal instance_types: %v", err)
		}
		template.InstanceTypes = instanceTypesJSON
	}
	if err := applyTemplateDeclarations(template, declarations); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// 4. 调用 Store.Update
	if err := s.templateStore.Update(ctx, template); err != nil {
		return nil, fmt.Errorf("failed to update template: %v", err)
	}

	return &pb.UpdateTemplateResponse{
		Template: TemplateToProto(template),
	}, nil
}

// DeleteTemplate deletes a component template.
func (s *Service) DeleteTemplate(ctx context.Context, req *pb.DeleteTemplateRequest) error {
	if req.TemplateId == "" {
		return ErrInvalidID
	}

	// 1. 获取模板
	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return fmt.Errorf("failed to get template: %v", err)
	}
	if template == nil {
		return ErrTemplateNotFound
	}

	// 2. 检查是否有关联实例 (force=false 时)
	if !req.Force && s.instanceStore != nil {
		count, err := s.instanceStore.CountByTemplate(ctx, req.TemplateId)
		if err != nil {
			return fmt.Errorf("failed to count instances: %v", err)
		}
		if count > 0 {
			return ErrTemplateHasInstances
		}
	}

	// 3. 调用 Store.Delete
	if err := s.templateStore.Delete(ctx, template.ID); err != nil {
		return fmt.Errorf("failed to delete template: %v", err)
	}

	return nil
}

// ListTemplates lists component templates.
func (s *Service) ListTemplates(ctx context.Context, req *pb.ListTemplatesRequest) (*pb.ListTemplatesResponse, error) {
	spaceID := req.SpaceId

	// "-" 表示仅查询全局模板（space_id = ""），跳过空间校验
	switch spaceID {
	case "-":
		spaceID = ""
	case "":
		return nil, ErrSpaceRequired
	default:
		// 通过业务 ID 校验 Space 存在
		if _, err := s.requireSpace(ctx, req.SpaceId); err != nil {
			return nil, err
		}
	}

	// 构建 ListOptions
	opts := &componentStore.ListOptions{
		Page:     int(req.Page),
		PageSize: int(req.PageSize),
		Filters:  make(map[string]interface{}),
	}

	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	// 应用过滤条件
	if req.Category != "" {
		opts.Filters["category"] = req.Category
	}
	if req.Provider != "" {
		opts.Filters["provider"] = req.Provider
	}
	if req.ComponentType != "" {
		opts.Filters["component_type"] = req.ComponentType
	}
	if req.Status != "" {
		opts.Filters["status"] = req.Status
	}
	if req.Keyword != "" {
		opts.Filters["name"] = req.Keyword
	}

	// 调用 Store.ListBySpace（spaceID 为空时仅返回全局模板）
	templates, total, err := s.templateStore.ListBySpace(ctx, spaceID, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to list templates: %v", err)
	}

	return &pb.ListTemplatesResponse{
		Templates: TemplatesToProto(templates),
		Total:     int32(total),
		Page:      int32(opts.Page),
		PageSize:  int32(opts.PageSize),
	}, nil
}

// SetTemplateEnabled enables or disables a component template.
func (s *Service) SetTemplateEnabled(ctx context.Context, req *pb.SetTemplateEnabledRequest) error {
	if req.TemplateId == "" {
		return ErrInvalidID
	}

	// 1. 获取模板
	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return fmt.Errorf("failed to get template: %v", err)
	}
	if template == nil {
		return ErrTemplateNotFound
	}

	// 2. 更新 enabled 字段
	template.Enabled = req.Enabled
	if err := s.templateStore.Update(ctx, template); err != nil {
		return fmt.Errorf("failed to update template: %v", err)
	}

	return nil
}

// SetTemplateStatus sets the status of a component template.
func (s *Service) SetTemplateStatus(ctx context.Context, req *pb.SetTemplateStatusRequest) error {
	if req.TemplateId == "" {
		return ErrInvalidID
	}

	// 1. 获取模板
	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return fmt.Errorf("failed to get template: %v", err)
	}
	if template == nil {
		return ErrTemplateNotFound
	}

	// 2. 更新 status 字段
	if err := s.templateStore.UpdateStatus(ctx, template.ID, req.Status); err != nil {
		return fmt.Errorf("failed to update template status: %v", err)
	}

	return nil
}

// ==================== Instance CRUD ====================

// CreateInstance creates a new component instance.
func (s *Service) CreateInstance(
	ctx context.Context,
	req *pb.CreateInstanceRequest,
) (*pb.CreateInstanceResponse, error) {
	// 1. 参数校验
	if err := validateInstanceFields(req.Name, req.TemplateId, req.SpaceId); err != nil {
		return nil, err
	}
	if err := validateProtoDependencies(req.Dependencies); err != nil {
		return nil, err
	}

	// 2. 校验 Space 存在
	spaceModel, err := s.requireSpace(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	// 3. 校验 Environment 存在（如果指定）
	env, err := s.resolveEnvironment(ctx, req.EnvironmentId)
	if err != nil {
		return nil, err
	}
	var envID *uint64
	if env != nil {
		envID = &env.ID
	}

	// 4. 校验 Template 存在且已发布
	template, err := s.requirePublishedTemplate(ctx, req.TemplateId)
	if err != nil {
		return nil, err
	}

	// 5. 校验 InputConfig 是否符合模板的 InputSchema，并生成 desired_config（含规范化 hooks）
	if err := rejectNestedInputConfigHooks(req.InputConfig); err != nil {
		return nil, err
	}
	normalizedHooks, err := s.normalizeComponentHooks(template.ComponentType, req.Hooks)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}
	desiredConfig, err := buildDesiredConfig(template, req.InputConfig)
	if err != nil {
		return nil, err
	}
	desiredConfig, err = mergeNormalizedHooksIntoDesiredConfig(desiredConfig, normalizedHooks)
	if err != nil {
		return nil, err
	}
	if err := rejectReservedInputConfigKeys(req.InputConfig); err != nil {
		return nil, err
	}
	desiredConfig, err = mergePoliciesIntoConfig(desiredConfig, nil, req.GetPolicies())
	if err != nil {
		return nil, err
	}
	desiredConfig, err = s.sealPolicySecrets(template, model.InstanceTypeManaged, desiredConfig, nil)
	if err != nil {
		return nil, err
	}
	if err := validateDraftConfig(template, model.InstanceTypeManaged, nil, desiredConfig); err != nil {
		return nil, err
	}
	expandedDraft, err := s.expandConfigSetRefs(ctx, &model.ComponentInstance{
		SpaceID: spaceModel.SpaceID, Name: req.Name, DesiredConfig: desiredConfig,
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeAdd,
	})
	if err != nil {
		return nil, err
	}
	if err := s.validateApplicationConfig(
		ctx, template, "", model.InstanceTypeManaged, envID, nil, expandedDraft.DesiredConfig,
	); err != nil {
		return nil, err
	}
	if err := s.validateComponentEnvNumbering(ctx, env, envID, req.Name, expandedDraft.DesiredConfig); err != nil {
		return nil, err
	}

	// 5.5 校验并转换自定义属性（nil=字段缺失→NULL；空 Struct→{}；非法→拒绝且不创建实例）
	customAttrs, err := CustomAttributesFromProto(req.GetCustomAttributes())
	if err != nil {
		return nil, err
	}

	// 6. 实例名唯一性校验（环境内 / 空间级）
	if envID != nil {
		if err := s.ensureUniqueInstanceNameInEnvironment(ctx, *envID, "", req.Name); err != nil {
			return nil, err
		}
	} else if err := s.ensureUniqueSpaceScopedName(ctx, spaceModel.SpaceID, req.Name); err != nil {
		return nil, err
	}

	// 7. 生成组件 ID
	newComponentID := idgen.ComponentID()

	// 8. 依赖校验（如果指定了依赖）
	var depsJSON model.JSON
	var deps []model.ComponentDependency
	if len(req.Dependencies) > 0 && envID != nil {
		deps, err = s.validateInstanceDependencies(
			ctx, req.SpaceId, *envID, newComponentID, template.ComponentType, req.Name,
			req.Dependencies, req.InputConfig,
		)
		if err != nil {
			return nil, err
		}
		depsJSON, err = json.Marshal(deps)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal dependencies: %w", err)
		}
	}

	// 9. 获取用户 ID
	userID := auth.GetOperator(ctx)
	now := time.Now()

	// 10. 创建实例模型（写入 desired_config，设置 pending 状态）
	instance := &model.ComponentInstance{
		ComponentID:       newComponentID,
		SpaceID:           spaceModel.SpaceID,
		EnvironmentID:     envID,
		TemplateID:        template.TemplateID,
		TemplateVersion:   template.Version,
		Name:              req.Name,
		DisplayName:       req.DisplayName,
		Description:       req.Description,
		InstanceType:      model.InstanceTypeManaged,
		Category:          template.Category,
		Provider:          template.Provider,
		ComponentType:     template.ComponentType,
		DesiredConfig:     desiredConfig,
		InputConfig:       nil,
		Dependencies:      depsJSON,
		CustomAttributes:  customAttrs,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		LastEditedAt:      &now,
		LastEditedBy:      userID,
		SpecVersion:       1,
		Status:            model.StatusUndeployed,
		HealthStatus:      model.HealthStatusUnknown,
	}
	instance.CreatedBy = userID
	instance.UpdatedBy = userID
	if err := s.validateSpaceScopedConfigSetConfig(ctx, instance); err != nil {
		return nil, err
	}
	if err := s.validateEnvironmentDAG(ctx, instance); err != nil {
		return nil, err
	}

	// 11. 调用 Store.Create
	if err := s.instanceStore.Create(ctx, instance); err != nil {
		return nil, fmt.Errorf("failed to create instance: %w", err)
	}

	// 11b. 依赖建立成功后，向指向空间级组件的依赖目标写入 SharedRefs（去重），
	// 使空间级组件既有的删除保护在真实数据下生效
	if len(deps) > 0 {
		if err := s.syncSharedRefs(ctx, *envID, instance.ComponentID, nil, deps); err != nil {
			return nil, fmt.Errorf("failed to update shared refs: %w", err)
		}
	}

	// 12. 更新 Space/Environment 的组件计数（使用业务 ID）
	if s.spaceStore != nil {
		_ = s.spaceStore.IncrementComponentCountBySpaceID(ctx, req.SpaceId, 1)
	}
	if envID != nil && s.envStore != nil {
		_ = s.envStore.UpdateComponentCount(ctx, *envID, 1)
	}

	return &pb.CreateInstanceResponse{
		Instance: InstanceToProto(instance),
	}, nil
}

// GetInstance retrieves a component instance.
func (s *Service) GetInstance(ctx context.Context, req *pb.GetInstanceRequest) (*pb.GetInstanceResponse, error) {
	if req.ComponentId == "" {
		return nil, ErrInvalidID
	}

	instance, err := s.resolveInstance(ctx, req.ComponentId)
	if err != nil {
		return nil, err
	}
	if err := s.authorizeResource(ctx, instance.SpaceID, auth.PermComponentRead); err != nil {
		return nil, err
	}

	return &pb.GetInstanceResponse{
		Instance: InstanceToProto(instance),
	}, nil
}

func (s *Service) authorizeResource(ctx context.Context, spaceID, permission string) error {
	return auth.Authorize(ctx, s.authorizer, spaceID, permission, "space", "")
}

// UpdateInstance updates a component instance.
func (s *Service) UpdateInstance(
	ctx context.Context,
	req *pb.UpdateInstanceRequest,
) (*pb.UpdateInstanceResponse, error) {
	// 1. 参数校验
	if req.ComponentId == "" {
		return nil, ErrInvalidID
	}
	if err := validateProtoDependencies(req.Dependencies); err != nil {
		return nil, err
	}

	transactionStore, ok := s.instanceStore.(componentStore.ComponentUpdateTransactionStore)
	if !ok {
		return nil, status.Error(
			codes.Internal,
			"component instance store does not support transactional updates",
		)
	}
	return s.updateInstanceInTransaction(ctx, req, transactionStore)
}

var errComponentUpdateLockSetChanged = errors.New("component update lock set changed")

func (s *Service) updateInstanceInTransaction(
	ctx context.Context,
	req *pb.UpdateInstanceRequest,
	transactionStore componentStore.ComponentUpdateTransactionStore,
) (*pb.UpdateInstanceResponse, error) {
	const maxLockPlanAttempts = 3
	for attempt := 0; attempt < maxLockPlanAttempts; attempt++ {
		lockIDs, plannedTargets, err := s.planUpdateTransactionLocks(ctx, req)
		if err != nil {
			return nil, err
		}

		var response *pb.UpdateInstanceResponse
		err = transactionStore.WithUpdateTransaction(
			ctx,
			lockIDs,
			func(boundStore componentStore.ComponentInstanceStore) error {
				txService := *s
				txService.instanceStore = boundStore

				lockedInstance, resolveErr := txService.resolveInstance(ctx, req.ComponentId)
				if resolveErr != nil {
					return resolveErr
				}
				if req.Dependencies != nil && lockedInstance.EnvironmentID != nil {
					actualDependencies, parseErr := lockedInstance.GetDependencies()
					if parseErr != nil {
						return fmt.Errorf("failed to parse existing dependencies: %w", parseErr)
					}
					for _, dependency := range actualDependencies {
						if _, exists := plannedTargets[dependency.ComponentID]; !exists {
							return errComponentUpdateLockSetChanged
						}
					}
				}

				response, resolveErr = txService.updateInstance(ctx, req)
				return resolveErr
			},
		)
		if errors.Is(err, errComponentUpdateLockSetChanged) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return response, nil
	}
	return nil, fmt.Errorf("component update lock set changed too frequently")
}

func (s *Service) planUpdateTransactionLocks(
	ctx context.Context,
	req *pb.UpdateInstanceRequest,
) ([]uint64, map[string]struct{}, error) {
	instance, err := s.resolveInstance(ctx, req.ComponentId)
	if err != nil {
		return nil, nil, err
	}
	lockIDs := []uint64{instance.ID}
	plannedTargets := make(map[string]struct{})
	if req.Dependencies == nil || instance.EnvironmentID == nil {
		return lockIDs, plannedTargets, nil
	}

	oldDependencies, err := instance.GetDependencies()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse existing dependencies: %w", err)
	}
	for _, dependency := range oldDependencies {
		plannedTargets[dependency.ComponentID] = struct{}{}
	}
	for _, dependency := range req.Dependencies {
		plannedTargets[dependency.ComponentId] = struct{}{}
	}
	componentIDs := make([]string, 0, len(plannedTargets))
	for componentID := range plannedTargets {
		componentIDs = append(componentIDs, componentID)
	}
	targets, err := s.instanceStore.ListByComponentIDs(ctx, componentIDs)
	if err != nil {
		return nil, nil, err
	}
	for _, target := range targets {
		lockIDs = append(lockIDs, target.ID)
	}
	return lockIDs, plannedTargets, nil
}

type updateInstanceOption func(*updateInstanceOptions)

type updateInstanceOptions struct {
	skipComponentAuth bool
}

func skipResourceAuth() updateInstanceOption {
	return func(o *updateInstanceOptions) {
		o.skipComponentAuth = true
	}
}

// isCustomAttributesOnlyUpdate 判断本次更新是否「仅变更自定义属性」——
// 带了 customAttributes，且不含任何配置意图（无 inputConfig、无 hooks）。
// 这类请求必须绕开配置与 hooks 的全量替换逻辑，否则改一条备注就会顺手清空 hooks 并置 pending。
//
// 不带 customAttributes 的请求一律返回 false，据此保住「hooks 省略/传空数组均清空」的既有契约。
// 属性与配置正交：纯属性请求不表达「清空 hooks」这类配置意图，要动 hooks 就走配置更新
// （带 inputConfig，或单独发一次不带 customAttributes 的 hooks 更新）。
//
// TODO: hooks 是 UpdateInstance 里唯一的 PUT 语义字段（省略即清空），其余字段均为 PATCH 语义
// （displayName 非空覆盖、inputConfig/dependencies 缺失不改、customAttributes 三态）。本函数正是
// 为在两种语义间打补丁而存在。将 hooks 改为三态 PATCH（wrapper message：字段缺失=不改，空集合=清空）
// 后即可删除本函数与调用处的分支。契约变更需同步 CLI 帮助文案、gateway 与 e2e 用例，单开 PR 处理。
//
// DAG 编辑器把「写库」拆成两条链路，这是产品设计而非漏传字段：侧滑保存对已落库节点立刻
// UpdateInstance（displayName / inputConfig / customAttributes），hooks 只进本地 metadata，
// 等画布底栏 SaveCanvas 再提交。UpdateInstance 省略 hooks 即清空，侧滑这次半包 PUT 会清掉
// 实例已有 hooks 并置 pending。后续评估能否取消侧滑即时请求，统一等到保存画布时再发。
func isCustomAttributesOnlyUpdate(req *pb.UpdateInstanceRequest) bool {
	return req.GetCustomAttributes() != nil &&
		req.GetInputConfig() == nil &&
		req.GetPolicies() == nil &&
		len(req.GetHooks()) == 0
}

func (s *Service) updateInstance(
	ctx context.Context,
	req *pb.UpdateInstanceRequest,
	opts ...updateInstanceOption,
) (*pb.UpdateInstanceResponse, error) {
	options := &updateInstanceOptions{}
	for _, opt := range opts {
		opt(options)
	}

	// 2. 获取现有实例（事务内已持有行锁）
	instance, err := s.resolveInstance(ctx, req.ComponentId)
	if err != nil {
		return nil, err
	}
	if !options.skipComponentAuth {
		if err := s.authorizeResource(ctx, instance.SpaceID, auth.PermComponentUpdate); err != nil {
			return nil, err
		}
	}

	userID := auth.GetOperator(ctx)

	if err := checkSpecVersion(instance, req.GetSpecVersion()); err != nil {
		return nil, err
	}
	if err := rejectReservedInputConfigKeys(req.InputConfig); err != nil {
		return nil, err
	}
	prevDesired := instance.DesiredConfig
	prevEffective := instance.GetEffectiveConfig()

	// 3. 更新基础字段（非空覆盖）
	if req.DisplayName != "" {
		instance.DisplayName = req.DisplayName
	}
	if req.Description != "" {
		instance.Description = req.Description
	}

	// 4. 更新配置（校验/合并后写入 desired_config 并设置 pending 状态）
	var resolvedInputConfig map[string]any
	if req.InputConfig != nil {
		resolvedInputConfig, err = s.updateDesiredConfig(ctx, instance, req.InputConfig, userID)
		if err != nil {
			return nil, err
		}
	}

	// 4b. 顶层 hooks 为最终集合：omitted/[] 均清空（全量替换，不做 diff）。
	// 仅变更自定义属性的请求例外，不进入该链路，以满足「仅变更属性不产生部署」。
	configChanged := false
	if !isCustomAttributesOnlyUpdate(req) {
		newHooks, hookErr := s.normalizeComponentHooks(instance.ComponentType, req.Hooks)
		if hookErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "%v", hookErr)
		}
		// hooks-only 更新时 DesiredConfig 可能尚未初始化；必须以当前有效配置为基线，
		// 否则会把已部署组件的资源参数全部清掉，只留下 hooks。
		desiredWithHooks, mergeErr := mergeNormalizedHooksIntoDesiredConfig(instance.GetEffectiveConfig(), newHooks)
		if mergeErr != nil {
			return nil, mergeErr
		}
		if hasConfigChanged(instance.DesiredConfig, desiredWithHooks) {
			setConfigDraft(instance, desiredWithHooks, userID)
		}

		// 4b'. 策略与 inputConfig 同级：缺失时沿用更新前的有效策略，空对象清空，非空全量替换。
		withPolicies, policyErr := mergePoliciesIntoConfig(instance.GetEffectiveConfig(), prevEffective, req.GetPolicies())
		if policyErr != nil {
			return nil, policyErr
		}
		withPolicies, policyErr = s.sealPolicySecrets(
			s.templateForInstance(ctx, instance), instance.InstanceType, withPolicies, prevEffective,
		)
		if policyErr != nil {
			return nil, policyErr
		}
		if hasConfigChanged(instance.GetEffectiveConfig(), withPolicies) {
			setConfigDraft(instance, withPolicies, userID)
		}

		configChanged = hasConfigChanged(prevEffective, instance.GetEffectiveConfig()) ||
			(instance.HasPendingChanges && hasConfigChanged(prevDesired, instance.DesiredConfig))
		if configChanged {
			if err := s.validateSpaceScopedConfigSetConfig(ctx, instance); err != nil {
				return nil, err
			}
			tpl := s.templateForInstance(ctx, instance)
			if err := validateDraftConfig(
				tpl, instance.InstanceType, instance.InputConfig, instance.GetEffectiveConfig(),
			); err != nil {
				return nil, err
			}
			expanded, err := s.expandConfigSetRefs(ctx, instance)
			if err != nil {
				return nil, err
			}
			if err := s.validateApplicationConfig(
				ctx, tpl, instance.ComponentID, instance.InstanceType,
				instance.EnvironmentID, expanded.InputConfig, expanded.GetEffectiveConfig(),
			); err != nil {
				return nil, err
			}
			if err := s.validateComponentEnvNumbering(
				ctx, nil, instance.EnvironmentID, instance.Name, expanded.GetEffectiveConfig(),
			); err != nil {
				return nil, err
			}
			instance.SpecVersion++
		}
	}

	// 4c. 独立属性写入：与 updateDesiredConfig 完全解耦，不触发 pending/LastEdited。
	// 三态语义：nil = 字段缺失不改；空 Struct = 全量替换为 {}；非空 Struct = 全量替换。
	if req.CustomAttributes != nil {
		attrs, attrErr := CustomAttributesFromProto(req.CustomAttributes)
		if attrErr != nil {
			return nil, attrErr
		}
		instance.CustomAttributes = attrs
	}

	// 5. 更新依赖关系（在实例所属环境内校验后写入）
	// 仅环境内实例（非空间级组件）提交了新依赖时才需要走图校验；该条件同时决定了第 7 步是否需要同步 SharedRefs。
	hasEnvScopedDeps := req.Dependencies != nil && instance.EnvironmentID != nil
	// 保留更新前依赖，供第 7 步 SharedRefs diff 使用；须在 updateDependencies 写入新依赖之前取值。
	var oldDeps, newDeps []model.ComponentDependency
	if hasEnvScopedDeps {
		oldDeps, err = instance.GetDependencies()
		if err != nil {
			return nil, fmt.Errorf("failed to parse existing dependencies: %w", err)
		}
		newDeps, err = s.updateDependencies(ctx, instance, req.Dependencies, resolvedInputConfig)
		if err != nil {
			return nil, err
		}
	}
	if configChanged || hasEnvScopedDeps {
		if err := s.validateEnvironmentDAG(ctx, instance); err != nil {
			return nil, err
		}
	}

	instance.UpdatedBy = userID

	// 6. 调用 Store.Update
	if err := s.instanceStore.Update(ctx, instance); err != nil {
		return nil, fmt.Errorf("failed to update instance: %w", err)
	}

	// 7. 依赖更新成功后，维护指向空间级组件的 SharedRefs
	if hasEnvScopedDeps {
		if err := s.syncSharedRefs(ctx, *instance.EnvironmentID, instance.ComponentID, oldDeps, newDeps); err != nil {
			return nil, fmt.Errorf("failed to update shared refs: %w", err)
		}
	}

	return &pb.UpdateInstanceResponse{
		Instance: InstanceToProto(instance),
	}, nil
}

// DeleteInstance marks a component instance for deletion (pending remove).
// The actual deletion is performed by DeployEnvironment or async cleanup tasks.
func (s *Service) DeleteInstance(ctx context.Context, req *pb.DeleteInstanceRequest) error {
	if req.ComponentId == "" {
		return ErrInvalidID
	}

	// 1. 获取实例
	instance, err := s.resolveInstance(ctx, req.ComponentId)
	if err != nil {
		return err
	}
	if instance.IsSpaceScoped() {
		return ErrSpaceScopedDeleteRequiresDedicatedAPI
	}

	// 2. 检查是否已经标记为删除
	if instance.IsPendingRemove() {
		return nil // 已标记删除，无需重复操作
	}

	// 3. 检查是否有其他组件依赖此组件 (force=false 时)
	if !req.Force && instance.EnvironmentID != nil {
		graph, err := s.buildDependencyGraph(ctx, instance.SpaceID, *instance.EnvironmentID)
		if err != nil {
			return fmt.Errorf("failed to build dependency graph: %v", err)
		}

		result := s.depValidator.ValidateComponentDeletion(graph, instance.ComponentID, false)
		if !result.IsValid {
			return convertValidationErrors(result.Errors)
		}
	}

	// 4. 获取用户 ID
	userID := auth.GetOperator(ctx)

	// 5. 标记为待删除（使用 MarkForRemoval）
	if err := s.instanceStore.MarkForRemoval(ctx, instance.ID, userID); err != nil {
		return fmt.Errorf("failed to mark instance for removal: %v", err)
	}

	// 5b. 标记删除即视为解除该实例的所有依赖，清理其指向空间级组件的 SharedRefs
	// （本环境内已无其他实例依赖同一目标时才移除）
	if instance.EnvironmentID != nil && len(instance.Dependencies) > 0 {
		deps, err := instance.GetDependencies()
		if err != nil {
			return fmt.Errorf("failed to parse dependencies: %v", err)
		}
		if len(deps) > 0 {
			if err := s.syncSharedRefs(
				ctx, *instance.EnvironmentID, instance.ComponentID, deps, nil,
			); err != nil {
				return fmt.Errorf("failed to update shared refs: %v", err)
			}
		}
	}

	// 注意：组件计数在 DeployEnvironment 实际删除时更新，而非此处
	return nil
}

// ListInstances lists component instances.
// When req.SpaceScopedOnly is true and environmentId is empty, only space-scoped
// components (environment_id IS NULL) are returned.
func (s *Service) ListInstances(ctx context.Context, req *pb.ListInstancesRequest) (*pb.ListInstancesResponse, error) {
	if _, err := s.requireSpace(ctx, req.SpaceId); err != nil {
		return nil, err
	}

	opts := &componentStore.ListOptions{
		Page:     int(req.Page),
		PageSize: int(req.PageSize),
		Filters:  make(map[string]interface{}),
	}

	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	// 应用过滤条件
	if req.EnvironmentId != "" {
		// 将 string EnvironmentID 转换为 numeric ID
		env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
		if err != nil {
			return nil, fmt.Errorf("failed to get environment: %v", err)
		}
		if env == nil {
			return nil, ErrEnvironmentNotFound
		}
		opts.Filters["environment_id"] = env.ID
	} else if req.SpaceScopedOnly {
		// 仅查询空间级组件（environment_id IS NULL）
		opts.Filters["environment_id"] = nil
	}
	if req.TemplateId != "" {
		opts.Filters["template_id"] = req.TemplateId
	}
	if req.Category != "" {
		opts.Filters["category"] = req.Category
	}
	if req.ComponentType != "" {
		opts.Filters["component_type"] = req.ComponentType
	}
	if req.Status != "" {
		opts.Filters["status"] = req.Status
	}
	if req.Keyword != "" {
		opts.Filters["name"] = req.Keyword
	}

	instances, total, err := s.instanceStore.ListBySpace(ctx, req.SpaceId, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to list instances: %v", err)
	}

	return &pb.ListInstancesResponse{
		Instances: InstancesToProto(instances),
		Total:     int32(total),
		Page:      int32(opts.Page),
		PageSize:  int32(opts.PageSize),
	}, nil
}

// ==================== Instance 扩展操作 ====================

// ImportInstance imports an existing external component instance.
func (s *Service) ImportInstance(
	ctx context.Context,
	req *pb.ImportInstanceRequest,
) (*pb.ImportInstanceResponse, error) {
	// 1. 参数校验
	if err := validateInstanceFields(req.Name, req.TemplateId, req.SpaceId); err != nil {
		return nil, err
	}
	if req.ExternalInfo == nil {
		return nil, status.Error(codes.InvalidArgument, "external_info is required for import")
	}

	// 2. 校验 Space 存在
	spaceModel, err := s.requireSpace(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}

	// 3. 校验 Environment 存在（如果指定）
	env, err := s.resolveEnvironment(ctx, req.EnvironmentId)
	if err != nil {
		return nil, err
	}
	var envID *uint64
	if env != nil {
		envID = &env.ID
	}

	// 4. 校验 Template 存在
	template, err := s.requireTemplate(ctx, req.TemplateId)
	if err != nil {
		return nil, err
	}

	// 4.5 校验并转换自定义属性（nil=字段缺失→NULL；空 Struct→{}；非法→拒绝且不创建实例）
	customAttrs, err := CustomAttributesFromProto(req.GetCustomAttributes())
	if err != nil {
		return nil, err
	}

	// 5. 实例名唯一性校验（环境内 / 空间级）
	if envID != nil {
		if err := s.ensureUniqueInstanceNameInEnvironment(ctx, *envID, "", req.Name); err != nil {
			return nil, err
		}
	} else if err := s.ensureUniqueSpaceScopedName(ctx, spaceModel.SpaceID, req.Name); err != nil {
		return nil, err
	}

	// 6. 创建实例模型
	instance := &model.ComponentInstance{
		ComponentID:      idgen.ComponentID(),
		SpaceID:          spaceModel.SpaceID,
		EnvironmentID:    envID,
		TemplateID:       template.TemplateID,
		TemplateVersion:  template.Version,
		Name:             req.Name,
		DisplayName:      req.DisplayName,
		Description:      req.Description,
		InstanceType:     model.InstanceTypeImported,
		Category:         template.Category,
		Provider:         template.Provider,
		ComponentType:    template.ComponentType,
		Status:           model.StatusRunning,
		HealthStatus:     model.HealthStatusUnknown,
		ExternalInfo:     StructToJSON(req.ExternalInfo),
		InputConfig:      StructToJSON(req.InputConfig),
		CustomAttributes: customAttrs,
	}

	// 7. 调用 Store.Create
	if err := s.instanceStore.Create(ctx, instance); err != nil {
		return nil, fmt.Errorf("failed to create instance: %v", err)
	}
	if s.spaceStore != nil {
		if err := s.spaceStore.IncrementComponentCountBySpaceID(ctx, req.SpaceId, 1); err != nil {
			return nil, fmt.Errorf("failed to update space component count: %v", err)
		}
	}
	if envID != nil && s.envStore != nil {
		if err := s.envStore.UpdateComponentCount(ctx, *envID, 1); err != nil {
			return nil, fmt.Errorf("failed to update environment component count: %v", err)
		}
	}

	return &pb.ImportInstanceResponse{
		Instance: InstanceToProto(instance),
	}, nil
}

// SyncInstanceStatus syncs a component instance's status from the plugin.
// It fetches the instance, validates existence, and returns the stored status.
func (s *Service) SyncInstanceStatus(
	ctx context.Context,
	req *pb.SyncInstanceStatusRequest,
) (*pb.SyncInstanceStatusResponse, error) {
	if req.ComponentId == "" {
		return nil, ErrInvalidID
	}

	// 1. 校验组件存在
	instance, err := s.resolveInstance(ctx, req.ComponentId)
	if err != nil {
		return nil, err
	}

	// 2. 返回当前存储的状态
	return &pb.SyncInstanceStatusResponse{
		Status:        instance.Status,
		HealthStatus:  instance.HealthStatus,
		HealthMessage: instance.HealthMessage,
		StatusMessage: instance.StatusMessage,
	}, nil
}

// HealthCheck performs a health check on a component instance.
// It validates the component exists and returns its stored health status.
func (s *Service) HealthCheck(ctx context.Context, req *pb.HealthCheckRequest) (*pb.HealthCheckResponse, error) {
	if req.ComponentId == "" {
		return nil, ErrInvalidID
	}

	// 1. 校验组件存在
	instance, err := s.resolveInstance(ctx, req.ComponentId)
	if err != nil {
		return nil, err
	}

	// 2. 返回存储的健康状态
	rsp := &pb.HealthCheckResponse{
		HealthStatus:  instance.HealthStatus,
		HealthMessage: instance.HealthMessage,
	}
	if instance.LastHealthCheckAt != nil {
		rsp.CheckedAt = timestamppb.New(*instance.LastHealthCheckAt)
	}

	return rsp, nil
}

// BatchHealthCheck performs health checks on multiple component instances.
func (s *Service) BatchHealthCheck(
	ctx context.Context,
	req *pb.BatchHealthCheckRequest,
) (*pb.BatchHealthCheckResponse, error) {
	results := make([]*pb.HealthCheckResult, 0, len(req.ComponentIds))

	for _, componentID := range req.ComponentIds {
		result := &pb.HealthCheckResult{
			ComponentId: componentID,
		}

		instance, err := s.instanceStore.GetByComponentID(ctx, componentID)
		if err != nil || instance == nil {
			result.HealthStatus = "unknown"
			result.HealthMessage = "component not found"
		} else {
			result.HealthStatus = instance.HealthStatus
			result.HealthMessage = instance.HealthMessage
			if instance.LastHealthCheckAt != nil {
				result.CheckedAt = timestamppb.New(*instance.LastHealthCheckAt)
			}
		}

		results = append(results, result)
	}

	return &pb.BatchHealthCheckResponse{
		Results: results,
	}, nil
}

// UpdateOutputValues 更新组件实例的输出值。
// 通常由 task-service 在步骤执行成功后调用。
func (s *Service) UpdateOutputValues(ctx context.Context, req *pb.UpdateOutputValuesRequest) error {
	// 1. 参数校验
	if req.ComponentId == "" {
		return ErrInvalidID
	}
	if req.OutputValues == nil {
		return status.Error(codes.InvalidArgument, "CMP-VAL-011: output_values 不能为空")
	}

	// 2. 获取组件实例
	instance, err := s.resolveInstance(ctx, req.ComponentId)
	if err != nil {
		return err
	}

	// 3. 将输出值序列化为 JSON
	outputJSON := StructToJSON(req.OutputValues)
	if outputJSON == nil {
		return errors.New("failed to serialize output_values")
	}

	// 4. 更新 DB
	if err := s.instanceStore.UpdateOutputValues(ctx, instance.ID, outputJSON); err != nil {
		return fmt.Errorf("failed to update output values: %v", err)
	}

	return nil
}

// GetOutputValues 获取组件实例的输出值。
func (s *Service) GetOutputValues(
	ctx context.Context,
	req *pb.GetOutputValuesRequest,
) (*pb.GetOutputValuesResponse, error) {
	// 1. 参数校验
	if req.ComponentId == "" {
		return nil, ErrInvalidID
	}

	// 2. 获取组件实例
	instance, err := s.resolveInstance(ctx, req.ComponentId)
	if err != nil {
		return nil, err
	}

	// 3. 返回输出值
	return &pb.GetOutputValuesResponse{
		OutputValues: JSONToStruct(instance.OutputValues),
	}, nil
}

// ListAvailableActions lists actions supported by a component instance.
func (s *Service) ListAvailableActions(
	ctx context.Context,
	req *pb.ListAvailableActionsRequest,
) (*pb.ListAvailableActionsResponse, error) {
	if req.GetComponentId() == "" {
		return nil, ErrInvalidID
	}
	var (
		instance *model.ComponentInstance
		err      error
	)
	if req.GetSpaceId() != "" {
		instance, err = s.resolveInstanceInSpace(ctx, req.GetComponentId(), req.GetSpaceId())
	} else {
		instance, err = s.resolveInstance(ctx, req.GetComponentId())
	}
	if err != nil {
		return nil, err
	}
	actions, err := s.listTemplateCustomActions(ctx, instance)
	if err != nil {
		return nil, err
	}
	return &pb.ListAvailableActionsResponse{Actions: actions}, nil
}

// ==================== Space-scoped Component ====================

// CreateSpaceScopedComponent creates a space-scoped component (environment_id empty).
func (s *Service) CreateSpaceScopedComponent(
	ctx context.Context,
	req *pb.CreateSpaceScopedComponentRequest,
) (*pb.CreateSpaceScopedComponentResponse, error) {
	createRsp, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		SpaceId:          req.SpaceId,
		EnvironmentId:    "",
		TemplateId:       req.TemplateId,
		Name:             req.Name,
		DisplayName:      req.DisplayName,
		Description:      req.Description,
		InputConfig:      req.InputConfig,
		Hooks:            req.Hooks,
		Policies:         req.Policies,
		CustomAttributes: req.CustomAttributes,
	})
	if err != nil {
		return nil, err
	}
	return &pb.CreateSpaceScopedComponentResponse{
		Instance: createRsp.Instance,
		TaskId:   createRsp.TaskId,
	}, nil
}

// GetSpaceScopedComponent retrieves a space-scoped component.
func (s *Service) GetSpaceScopedComponent(
	ctx context.Context,
	req *pb.GetSpaceScopedComponentRequest,
) (*pb.GetSpaceScopedComponentResponse, error) {
	if req.SpaceId == "" {
		return nil, ErrSpaceRequired
	}
	getRsp, err := s.GetInstance(ctx, &pb.GetInstanceRequest{ComponentId: req.ComponentId})
	if err != nil {
		return nil, err
	}
	if getRsp.Instance == nil || getRsp.Instance.SpaceId != req.SpaceId {
		return nil, ErrInstanceNotFound
	}
	if getRsp.Instance.EnvironmentId != "" {
		return nil, ErrNotSpaceScoped
	}
	return &pb.GetSpaceScopedComponentResponse{Instance: getRsp.Instance}, nil
}

// UpdateSpaceScopedComponent updates a space-scoped component.
func (s *Service) UpdateSpaceScopedComponent(
	ctx context.Context,
	req *pb.UpdateSpaceScopedComponentRequest,
) (*pb.UpdateSpaceScopedComponentResponse, error) {
	if req.SpaceId == "" {
		return nil, ErrSpaceRequired
	}
	if req.ComponentId == "" {
		return nil, ErrInvalidID
	}

	transactionStore, ok := s.instanceStore.(componentStore.ComponentUpdateTransactionStore)
	if !ok {
		return nil, status.Error(
			codes.Internal,
			"component instance store does not support transactional updates",
		)
	}

	instance, err := s.resolveInstance(ctx, req.ComponentId)
	if err != nil {
		return nil, err
	}

	var response *pb.UpdateInstanceResponse
	err = transactionStore.WithUpdateTransaction(
		ctx,
		[]uint64{instance.ID},
		func(boundStore componentStore.ComponentInstanceStore) error {
			txService := *s
			txService.instanceStore = boundStore

			locked, resolveErr := txService.resolveInstance(ctx, req.ComponentId)
			if resolveErr != nil {
				return resolveErr
			}
			// 锁内复核：请求 spaceId、真实 SpaceID、environment_id IS NULL、space:update
			if locked.SpaceID != req.SpaceId || !locked.IsSpaceScoped() {
				return ErrInstanceNotFound
			}
			if authErr := txService.authorizeResource(ctx, locked.SpaceID, auth.PermSpaceUpdate); authErr != nil {
				return authErr
			}

			response, resolveErr = txService.updateInstance(ctx, &pb.UpdateInstanceRequest{
				ComponentId:      req.ComponentId,
				DisplayName:      req.DisplayName,
				Description:      req.Description,
				InputConfig:      req.InputConfig,
				Hooks:            req.Hooks,
				Policies:         req.Policies,
				CustomAttributes: req.CustomAttributes,
				SpecVersion:      req.SpecVersion,
			}, skipResourceAuth())
			return resolveErr
		},
	)
	if err != nil {
		return nil, err
	}
	return &pb.UpdateSpaceScopedComponentResponse{
		Instance: response.Instance,
		TaskId:   response.TaskId,
	}, nil
}

// DeleteSpaceScopedComponent deletes a space-scoped component with reference/derivation guards.
func (s *Service) DeleteSpaceScopedComponent(
	ctx context.Context,
	req *pb.DeleteSpaceScopedComponentRequest,
) error {
	if req.ComponentId == "" {
		return ErrInvalidID
	}

	instance, err := s.resolveInstanceInSpace(ctx, req.ComponentId, req.SpaceId)
	if err != nil {
		return err
	}
	if !instance.IsSpaceScoped() {
		return ErrNotSpaceScoped
	}
	if len(instance.SharedRefs) > 0 {
		return ErrHasActiveReferences
	}
	derivedCount, err := s.instanceStore.CountDerivedInstances(ctx, req.ComponentId)
	if err != nil {
		return fmt.Errorf("failed to count derived instances: %v", err)
	}
	if derivedCount > 0 {
		return ErrHasDerivedInstances
	}
	_, referenceCount, err := s.instanceStore.List(ctx, &componentStore.ListOptions{
		Page: 1, PageSize: 1,
		Filters: map[string]any{"instance_type": model.InstanceTypeReference, "source_component_id": req.ComponentId},
	})
	if err != nil {
		return fmt.Errorf("failed to count reference instances: %v", err)
	}
	if referenceCount > 0 {
		return fmt.Errorf("%w: 仍有 %d 个环境引用实例绑定该组件", ErrHasActiveReferences, referenceCount)
	}
	if err := s.reclaimOrphanSubResources(ctx, instance, req.Force); err != nil {
		return err
	}

	return s.destroySpaceScopedComponent(ctx, instance, req.SkipCleanup)
}

// reclaimOrphanSubResources 检查空间级组件名下其他组件归属的子资源记录：不带 force 时拒绝删除；
// 带 force 时，若这些归属组件均已不存在（如环境被强制删除），删除其孤儿记录后继续销毁，云上资源随宿主一并删除。
func (s *Service) reclaimOrphanSubResources(ctx context.Context, instance *model.ComponentInstance, force bool) error {
	if s.subResourceStore == nil {
		return nil
	}
	rows, err := s.subResourceStore.ListByParent(ctx, instance.ComponentID)
	if err != nil {
		return fmt.Errorf("failed to list sub resources: %v", err)
	}
	var owners []string
	for _, row := range rows {
		if owner := row.Owner(); owner != instance.ComponentID && !slices.Contains(owners, owner) {
			owners = append(owners, owner)
		}
	}
	if len(owners) == 0 {
		return nil
	}
	if !force {
		return fmt.Errorf("%w: 子资源表中仍有组件 %s 归属的记录，确认这些组件已删除后可使用 force 清理",
			ErrHasActiveReferences, strings.Join(owners, "、"))
	}
	for _, owner := range owners {
		if alive, getErr := s.instanceStore.GetByComponentID(ctx, owner); getErr == nil && alive != nil {
			return fmt.Errorf("%w: 组件 %s 仍存在，不能作为孤儿记录清理", ErrHasActiveReferences, owner)
		}
	}
	for _, owner := range owners {
		if err := s.subResourceStore.DeleteByOwner(ctx, instance.ComponentID, owner); err != nil {
			return fmt.Errorf("failed to delete orphan sub resources of %s: %v", owner, err)
		}
	}
	return nil
}

// destroySpaceScopedComponent 按组件状态选择删除方式：
//   - 未部署或 skipCleanup：直接删除记录，不处理云上资源；
//   - 销毁任务进行中：幂等返回；部署任务进行中：拒绝；
//   - 其余（已部署、创建失败、上次销毁失败）：标记待删除并创建单步销毁任务，
//     任务成功后由 task-server 回调删除记录并扣减空间组件计数。
func (s *Service) destroySpaceScopedComponent(
	ctx context.Context,
	instance *model.ComponentInstance,
	skipCleanup bool,
) error {
	if skipCleanup || instance.Status == model.StatusUndeployed {
		return s.removeSpaceScopedRecord(ctx, instance)
	}
	if instance.Status == model.StatusDeploying || instance.Status == model.ComponentStatusDeleting {
		if instance.IsPendingRemove() {
			return nil
		}
		return ErrComponentBusy
	}
	if s.taskClient == nil {
		return status.Error(codes.Internal, "task client is not configured")
	}
	if !instance.IsPendingRemove() {
		if err := s.instanceStore.MarkForRemoval(ctx, instance.ID, auth.GetOperator(ctx)); err != nil {
			return fmt.Errorf("failed to mark instance for removal: %w", err)
		}
	}
	if _, err := s.startSpaceScopedTask(ctx, instance, model.TaskTypeSpaceScopedDestroy); err != nil {
		return fmt.Errorf("failed to destroy space-scoped component: %w", err)
	}
	return nil
}

// removeSpaceScopedRecord 删除空间级组件记录并扣减空间组件计数。
func (s *Service) removeSpaceScopedRecord(ctx context.Context, instance *model.ComponentInstance) error {
	if err := s.instanceStore.Delete(ctx, instance.ID); err != nil {
		return fmt.Errorf("failed to delete space-scoped component: %w", err)
	}
	if s.spaceStore != nil {
		_ = s.spaceStore.IncrementComponentCountBySpaceID(ctx, instance.SpaceID, -1)
	}
	return nil
}

// ListSpaceScopedComponents lists space-scoped components in a space.
func (s *Service) ListSpaceScopedComponents(
	ctx context.Context,
	req *pb.ListSpaceScopedComponentsRequest,
) (*pb.ListSpaceScopedComponentsResponse, error) {
	listRsp, err := s.ListInstances(ctx, &pb.ListInstancesRequest{
		SpaceId:         req.SpaceId,
		ComponentType:   req.ComponentType,
		Keyword:         req.Keyword,
		Status:          req.Status,
		Page:            req.Page,
		PageSize:        req.PageSize,
		SpaceScopedOnly: true,
	})
	if err != nil {
		return nil, err
	}
	return &pb.ListSpaceScopedComponentsResponse{
		Instances: listRsp.Instances,
		Total:     listRsp.Total,
		Page:      listRsp.Page,
		PageSize:  listRsp.PageSize,
	}, nil
}

// DeploySpaceScopedComponent deploys a space-scoped component by creating and starting a
// single-step Task, driving it through the normal component_instance action pipeline so it
// produces a real Status/OutputValues. Space-scoped components have no owning environment,
// so DeployEnvironment never orchestrates their lifecycle; this RPC is their dedicated deploy entry point.
func (s *Service) DeploySpaceScopedComponent(
	ctx context.Context,
	req *pb.DeploySpaceScopedComponentRequest,
) (*pb.DeploySpaceScopedComponentResponse, error) {
	if req.SpaceId == "" {
		return nil, ErrSpaceRequired
	}
	if req.ComponentId == "" {
		return nil, ErrInvalidID
	}

	instance, err := s.resolveInstanceInSpace(ctx, req.ComponentId, req.SpaceId)
	if err != nil {
		return nil, err
	}
	if !instance.IsSpaceScoped() {
		return nil, ErrNotSpaceScoped
	}
	if s.taskClient == nil {
		return nil, status.Error(codes.Internal, "task client is not configured")
	}

	taskID, err := s.startSpaceScopedTask(ctx, instance, model.TaskTypeSpaceScopedDeploy)
	if err != nil {
		return nil, fmt.Errorf("failed to deploy space-scoped component: %v", err)
	}

	return &pb.DeploySpaceScopedComponentResponse{
		Instance: InstanceToProto(instance),
		TaskId:   taskID,
	}, nil
}

// ==================== Shared / Derived（stub 实现）====================

// CreateSharedInstance creates a shared component instance.
//
// Deprecated: 请迁移至 SpaceScoped* 系列接口.
func (s *Service) CreateSharedInstance(
	ctx context.Context,
	req *pb.CreateSharedInstanceRequest,
) (*pb.CreateSharedInstanceResponse, error) {
	return &pb.CreateSharedInstanceResponse{}, nil
}

// ReferenceSharedInstance references a shared component instance.
func (s *Service) ReferenceSharedInstance(
	ctx context.Context,
	req *pb.ReferenceSharedInstanceRequest,
) error {
	return nil
}

// UnreferenceSharedInstance removes a shared component instance reference.
func (s *Service) UnreferenceSharedInstance(
	ctx context.Context,
	req *pb.UnreferenceSharedInstanceRequest,
) error {
	return nil
}

// ListSharedInstances lists shared component instances.
func (s *Service) ListSharedInstances(
	ctx context.Context,
	req *pb.ListSharedInstancesRequest,
) (*pb.ListSharedInstancesResponse, error) {
	return &pb.ListSharedInstancesResponse{}, nil
}

// CreateDerivedInstance creates a derived component instance.
func (s *Service) CreateDerivedInstance(
	ctx context.Context,
	req *pb.CreateDerivedInstanceRequest,
) (*pb.CreateDerivedInstanceResponse, error) {
	return &pb.CreateDerivedInstanceResponse{}, nil
}

// UpdateDerivedConfig updates the config of a derived component instance.
func (s *Service) UpdateDerivedConfig(
	ctx context.Context,
	req *pb.UpdateDerivedConfigRequest,
) (*pb.UpdateDerivedConfigResponse, error) {
	return &pb.UpdateDerivedConfigResponse{}, nil
}

// DeleteDerivedInstance deletes a derived component instance.
func (s *Service) DeleteDerivedInstance(
	ctx context.Context,
	req *pb.DeleteDerivedInstanceRequest,
) error {
	return nil
}

// ListDerivedInstances lists derived component instances.
func (s *Service) ListDerivedInstances(
	ctx context.Context,
	req *pb.ListDerivedInstancesRequest,
) (*pb.ListDerivedInstancesResponse, error) {
	return &pb.ListDerivedInstancesResponse{}, nil
}

// ListDerivableComponents lists components that can be used as derivation sources.
func (s *Service) ListDerivableComponents(
	ctx context.Context,
	req *pb.ListDerivableComponentsRequest,
) (*pb.ListDerivableComponentsResponse, error) {
	return &pb.ListDerivableComponentsResponse{}, nil
}

// ==================== 私有方法 ====================

// ensureUniqueInstanceNameInEnvironment 校验环境内实例名称唯一（忽略大小写），
// componentID 用于排除自身实例。
func (s *Service) ensureUniqueInstanceNameInEnvironment(
	ctx context.Context,
	envID uint64,
	componentID, name string,
) error {
	instances, _, err := s.instanceStore.ListByEnvironment(ctx, envID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return fmt.Errorf("failed to list instances in environment: %w", err)
	}
	for _, inst := range instances {
		if inst == nil || inst.ComponentID == componentID {
			continue
		}
		if strings.EqualFold(inst.Name, name) {
			return fmt.Errorf("%w: '%s'", ErrInstanceNameExists, name)
		}
	}
	return nil
}

// ensureUniqueSpaceScopedName 校验同空间内空间级组件名称唯一（忽略大小写）。
func (s *Service) ensureUniqueSpaceScopedName(ctx context.Context, spaceID, name string) error {
	exists, err := s.instanceStore.ExistsSpaceScopedName(ctx, spaceID, name)
	if err != nil {
		return fmt.Errorf("failed to check space-scoped name uniqueness: %w", err)
	}
	if exists {
		return fmt.Errorf("%w: '%s'", ErrSpaceScopedNameExists, name)
	}
	return nil
}

// registerTemplateForPlugin 插件幂等注册路径：按 provider+componentType 查找已有模板，
// 不存在则创建，版本相同则跳过，版本更新则更新。
func (s *Service) registerTemplateForPlugin(
	ctx context.Context,
	req *pb.RegisterTemplateRequest,
) (*pb.RegisterTemplateResponse, error) {
	// 校验 semver 版本格式
	newVer, err := semver.NewVersion(req.Version)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "CMP-REG-005: 版本格式非法，请使用 semver 格式（如 1.0.0）: %v", err)
	}

	// 插件可声明模板状态；空值默认 published。
	// 升级时按声明写回，不再无条件强制改成 published。
	declaredStatus := req.Status
	if declaredStatus == "" {
		declaredStatus = model.StatusPublished
	}
	if declaredStatus != model.StatusPublished && declaredStatus != model.StatusDeprecated {
		return nil, status.Errorf(codes.InvalidArgument, "CMP-REG-006: 模板状态非法: %s", declaredStatus)
	}

	// 查找已有模板
	existing, err := s.templateStore.GetByProviderAndComponentType(ctx, req.Provider, req.ComponentType)
	if err != nil {
		return nil, fmt.Errorf("failed to query existing template: %v", err)
	}

	// 不存在：按插件声明创建模板
	if existing == nil {
		template := &model.ComponentTemplate{
			TemplateID: idgen.TemplateID(),
			Status:     declaredStatus,
			Enabled:    true,
		}
		if err := applyTemplateFields(template, req); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "failed to marshal instance_types: %v", err)
		}
		if err := s.templateStore.Create(ctx, template); err != nil {
			return nil, fmt.Errorf("failed to create template: %v", err)
		}
		return &pb.RegisterTemplateResponse{Template: TemplateToProto(template)}, nil
	}

	// 版本相同：幂等跳过
	existingVer, err := semver.NewVersion(existing.Version)
	if err == nil && newVer.Equal(existingVer) {
		return &pb.RegisterTemplateResponse{Template: TemplateToProto(existing)}, nil
	}

	// 版本更新（或解析失败）：按声明状态写回模板
	if err := applyTemplateFields(existing, req); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "failed to marshal instance_types: %v", err)
	}
	existing.Status = declaredStatus
	if err := s.templateStore.Update(ctx, existing); err != nil {
		return nil, fmt.Errorf("failed to update template: %v", err)
	}
	return &pb.RegisterTemplateResponse{Template: TemplateToProto(existing)}, nil
}

// validateInstanceDependencies 在指定环境内校验新实例声明的依赖（DAG + 变量引用），
// 校验通过后返回转换后的模型依赖切片。
//
// 参数:
//   - spaceID: 空间业务 ID，用于构建该空间下的依赖图
//   - envID: 环境表主键 ID，限定依赖图仅包含该环境内实例
//   - componentID: 待校验新实例的组件 ID（写入依赖图节点）
//   - componentType: 新实例的组件类型（模板 component_type，用于类型级依赖规则）
//   - ref: 新实例在依赖引用中的标识，通常为实例 name
//   - protoDeps: 请求中声明的依赖列表（API proto 形式）
//   - inputConfig: 实例输入配置；用于校验配置中的变量引用是否指向已声明依赖
//
// 返回:
//   - []model.ComponentDependency: 转换后的模型依赖切片，可供落库序列化与 SharedRefs 同步使用
//   - error: 依赖图构建失败，或 DAG/变量引用校验不通过
func (s *Service) validateInstanceDependencies(
	ctx context.Context,
	spaceID string,
	envID uint64,
	componentID, componentType, ref string,
	protoDeps []*pb.ComponentDependency,
	inputConfig *structpb.Struct,
) ([]model.ComponentDependency, error) {
	graph, err := s.buildDependencyGraph(ctx, spaceID, envID)
	if err != nil {
		return nil, fmt.Errorf("failed to build dependency graph: %w", err)
	}

	newNode := &depgraph.SimpleNode{
		ID:   componentID,
		Type: componentType,
		Ref:  ref,
		Deps: convertProtoDepsToSimpleDeps(protoDeps),
	}

	var inputConfigMap map[string]any
	if inputConfig != nil {
		inputConfigMap = inputConfig.AsMap()
	}

	result := s.depValidator.Validate(graph, &depgraph.ValidateInput{
		Node:        newNode,
		InputConfig: inputConfigMap,
	})
	if !result.IsValid {
		return nil, convertValidationErrors(result.Errors)
	}
	return convertProtoDepsToModelDeps(protoDeps), nil
}

// updateDesiredConfig 处理 UpdateInstance 中的配置更新：解析模板 InputSchema，
// 对本次提交的 inputConfig 做校验、填充默认值并按需与实例现有配置合并，再把结果写回 instance。
//
// 写回 instance 的内容：
//   - instance.DesiredConfig：合并/校验后的最终配置；
//   - 若配置确有变化，一并置上 HasPendingChanges/PendingChangeType 及本次编辑信息。
//
// 入参 inputConfig 为本次提交的原始配置，调用方需保证非 nil（nil 表示不更新配置，
// 由调用方直接跳过本次调用，无需进入此函数）。
//
// 返回值是“校验并填充默认值后的配置视图”（map 形式），仅供调用方做依赖变量引用（${...}）校验。
// 它不等于写入的 DesiredConfig：合并路径下 DesiredConfig 还保留了 lifecycle hooks 等实例现有
// 配置内容；而返回值仅在已部署实例（committed）路径下会被过滤为只含 Schema 定义的字段，
// 草稿路径下则保留本次提交的全部原始字段（叠加默认值）。
func (s *Service) updateDesiredConfig(
	ctx context.Context,
	instance *model.ComponentInstance,
	inputConfig *structpb.Struct,
	userID string,
) (map[string]any, error) {
	if err := rejectNestedInputConfigHooks(inputConfig); err != nil {
		return nil, err
	}
	rawConfig := inputConfig.AsMap()
	resolvedConfig := rawConfig

	// 获取模板 InputSchema 用于校验；模板拉取失败时不阻断 Update，仅跳过基于模板的校验/合并路径
	var template *model.ComponentTemplate
	if s.templateStore != nil {
		if tpl, tplErr := s.templateStore.GetByTemplateID(ctx, instance.TemplateID); tplErr == nil {
			template = tpl
		}
	}

	// committed 表示 task 层已成功发出 create 请求（实例已进入部署流程），
	// 已 committed 的实例走 Schema 过滤 + 合并保留路径，未 committed 则按草稿全量覆盖。
	committed := instance.GetCreateCommitted()
	schemaMap, err := componentconfig.ResolveInputSchema(template, instance.InstanceType, committed)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "CMP-VAL-002: InputSchema 解析失败: %v", err)
	}

	// 已部署实例的编辑约束：无 Schema 时禁止改动配置，有 Schema 时先过滤掉非 Schema 字段
	if committed {
		if schemaMap == nil {
			// 无 Schema 的已部署实例：仅允许配置无变化，禁止编辑
			submittedJSON, err := json.Marshal(resolvedConfig)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal input_config: %w", err)
			}
			changed, err := componentconfig.HasResourceConfigChanged(instance.GetEffectiveConfig(), submittedJSON)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInputConfigInvalid, err)
			}
			if changed {
				return nil, status.Errorf(codes.FailedPrecondition, "组件 [%s] 当前实例已成功部署，不支持编辑配置或者修改依赖", instance.Name)
			}
		} else {
			resolvedConfig = componentconfig.FilterSchemaFields(resolvedConfig, schemaMap)
			// readOnly 且 required 的字段（如 UDNS base_domain）可能未随表单回传，
			// 从生效配置回填后再校验，避免误报缺少必填字段。
			resolvedConfig = componentconfig.BackfillReadOnlyFields(
				resolvedConfig, instance.GetEffectiveConfig(), schemaMap,
			)
		}
	}

	// 有 Schema 时统一填充默认值并校验（committed 与草稿路径共用）
	if schemaMap != nil {
		resolvedConfig = jsonschema.ApplyDefaults(schemaMap, resolvedConfig)
		if vr := jsonschema.ValidateData(schemaMap, resolvedConfig); !vr.Valid {
			return nil, fmt.Errorf("%w: %s", ErrInputConfigInvalid, vr.String())
		}
	}

	// 计算写入 DesiredConfig 的 JSON：已部署 + 有 Schema 走 Replace 合并（顶层 hooks 为最终集合，omitted 清空）。
	var desiredConfigJSON []byte
	if committed && schemaMap != nil {
		desiredConfigJSON, err = componentconfig.MergeSchemaFieldsReplacingLifecycleHooks(
			instance.GetEffectiveConfig(), rawConfig, schemaMap,
		)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInputConfigInvalid, err)
		}
	} else {
		desiredConfigJSON, err = json.Marshal(resolvedConfig)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal input_config: %w", err)
		}
	}

	// 写回实例：配置确有变化时置上 pending 标记与本次编辑信息
	instance.DesiredConfig = desiredConfigJSON
	if hasConfigChanged(instance.InputConfig, instance.DesiredConfig) {
		instance.HasPendingChanges = true
		if len(instance.InputConfig) > 0 {
			instance.PendingChangeType = model.PendingChangeTypeConfigUpdate
		} else {
			instance.PendingChangeType = model.PendingChangeTypeAdd
		}
		now := time.Now()
		instance.LastEditedAt = &now
		instance.LastEditedBy = userID
	}

	return resolvedConfig, nil
}

// updateDependencies 在实例所属环境内校验更新后的依赖（DAG + 变量引用）并写入 instance.Dependencies。
// resolvedInputConfig 为本次配置更新解析出的输入配置，用于依赖变量引用校验；为 nil 时回退到实例现有配置解析。
// 调用方需保证 protoDeps 非 nil 且 instance.EnvironmentID 非 nil（即实例属于某环境且本次提交了新依赖），
// 否则不应调用本函数。返回转换后的模型依赖切片，供 SharedRefs 同步使用。
func (s *Service) updateDependencies(
	ctx context.Context,
	instance *model.ComponentInstance,
	protoDeps []*pb.ComponentDependency,
	resolvedInputConfig map[string]any,
) ([]model.ComponentDependency, error) {
	graph, err := s.buildDependencyGraph(ctx, instance.SpaceID, *instance.EnvironmentID)
	if err != nil {
		return nil, fmt.Errorf("failed to build dependency graph: %v", err)
	}
	// 移除当前节点，避免自引用校验问题
	graph.RemoveNode(instance.ComponentID)

	updatedNode := &depgraph.SimpleNode{
		ID:   instance.ComponentID,
		Type: instance.ComponentType,
		Ref:  instance.Name, // Ref 使用实例 name
		Deps: convertProtoDepsToSimpleDeps(protoDeps),
	}

	// 未提供 InputConfig 时，优先从 desired_config（草稿）解析，其次 input_config（已部署）
	if resolvedInputConfig == nil {
		if effectiveConfig := instance.GetEffectiveConfig(); len(effectiveConfig) > 0 {
			if err := json.Unmarshal(effectiveConfig, &resolvedInputConfig); err != nil {
				resolvedInputConfig = nil
			}
		}
	}

	result := s.depValidator.Validate(graph, &depgraph.ValidateInput{
		Node:        updatedNode,
		InputConfig: resolvedInputConfig,
	})
	if !result.IsValid {
		return nil, convertValidationErrors(result.Errors)
	}

	newDeps := convertProtoDepsToModelDeps(protoDeps)
	depsJSON, err := json.Marshal(newDeps)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal dependencies: %v", err)
	}
	instance.Dependencies = depsJSON

	return newDeps, nil
}

// startSpaceScopedTask creates and starts a single component_instance step Task for a
// space-scoped component; the plugin action (create/update/delete) follows the instance's
// pending change. No environment_id variable is set, so environment callbacks no-op; the
// component's own Status/OutputValues are still updated by the action pipeline.
func (s *Service) startSpaceScopedTask(
	ctx context.Context,
	instance *model.ComponentInstance,
	taskType string,
) (string, error) {
	vars, err := structpb.NewStruct(s.spaceScopedTaskVars(ctx, instance))
	if err != nil {
		return "", fmt.Errorf("failed to build task variables: %w", err)
	}
	verb := "deploy"
	if taskType == model.TaskTypeSpaceScopedDestroy {
		verb = "destroy"
	}
	createResp, err := s.taskClient.CreateTask(ctx, &taskpb.CreateTaskRequest{
		Name:        verb + "-space-scoped-component-" + instance.ComponentID,
		Description: verb + " space-scoped component " + instance.Name,
		Type:        taskType,
		Steps: []*taskpb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: instance.ComponentID},
		},
		Variables: vars,
	})
	if err != nil {
		return "", fmt.Errorf("failed to create task: %w", err)
	}
	if createResp.Task == nil {
		return "", fmt.Errorf("task response is nil")
	}
	taskID := createResp.Task.TaskId

	if _, err := s.taskClient.StartTask(ctx, &taskpb.StartTaskRequest{TaskId: taskID}); err != nil {
		return "", fmt.Errorf("failed to start task %s: %w", taskID, err)
	}
	return taskID, nil
}

// spaceScopedTaskVars 构造空间级组件任务变量：space_id 与组件 ID 必填；空间绑定了蓝鲸业务时写入 bk_biz_id，
// 由 task-server 注入插件执行上下文（与环境任务的 bk_biz_id 来源一致）。
func (s *Service) spaceScopedTaskVars(ctx context.Context, instance *model.ComponentInstance) map[string]any {
	vars := map[string]any{
		"space_id":                          instance.SpaceID,
		model.TaskVarSpaceScopedComponentID: instance.ComponentID,
	}
	if s.spaceStore == nil {
		return vars
	}
	space, err := s.spaceStore.GetBySpaceID(ctx, instance.SpaceID)
	if err == nil && space != nil && space.BkBizID != nil {
		vars["bk_biz_id"] = strconv.Itoa(*space.BkBizID)
	}
	return vars
}

// buildDependencyGraph 从数据库构建依赖图
func (s *Service) buildDependencyGraph(ctx context.Context, spaceID string, envID uint64) (*depgraph.Graph, error) {
	// 1. 获取环境内所有组件实例
	opts := &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000, // 获取所有实例
		Filters: map[string]interface{}{
			"environment_id": envID,
		},
	}
	instances, _, err := s.instanceStore.ListBySpace(ctx, spaceID, opts)
	if err != nil {
		return nil, err
	}

	// 2. 获取同空间下的空间级组件（environment_id IS NULL），作为可被环境内组件依赖的
	// 外部只读节点纳入图；跨空间目标不查询、不纳入（等同"不存在"，见 DEP-REQ-001）
	spaceScopedInsts, _, err := s.instanceStore.ListSpaceScoped(ctx, spaceID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return nil, err
	}

	// 3. 构建图（使用适配器将 model.ComponentInstance 转为接口）
	// 空间级组件是否被本环境实际引用，事先未知——新增/更新实例声明的依赖可以
	// 指向该空间下任意一个空间级组件，因此这里必须把它们全部作为候选依赖目标
	// 纳入图；未被引用的组件只是图中的孤立节点，不会进入 DAG 校验的边遍历路径。
	graph := depgraph.NewGraph()
	for _, inst := range append(instances, spaceScopedInsts...) {
		adapter := depgraph.NewComponentNodeAdapter(inst)
		graph.AddNode(adapter)
	}

	return graph, nil
}

// syncSharedRefs 依据实例的依赖集合从 oldDeps 变为 newDeps，维护被依赖的空间级组件的
// SharedRefs（按环境去重的引用计数），为空间级组件的删除保护
// （ErrHasActiveReferences）提供真实引用数据。三种变更统一走此入口：
// 新增为 (nil, deps)、删除为 (deps, nil)、更新为 (oldDeps, newDeps)。处理规则：
//   - 新增目标（仅在 newDeps 中）：指向空间级组件时，为其追加一条 envID 引用。
//   - 移除目标（仅在 oldDeps 中）：指向空间级组件且本环境内已无其他实例
//     （不含 componentID 自身）依赖同一目标时，移除该目标的 envID 引用。
//   - 指向非空间级组件（即环境内依赖）的目标一律忽略。
func (s *Service) syncSharedRefs(
	ctx context.Context,
	envID uint64,
	componentID string,
	oldDeps, newDeps []model.ComponentDependency,
) error {
	addedIDs, removedIDs := diffComponentDependencies(oldDeps, newDeps)
	byID, err := s.mapInstancesByIDs(ctx, lo.Uniq(append(addedIDs, removedIDs...)))
	if err != nil {
		return err
	}

	for _, targetID := range addedIDs {
		targetComp := byID[targetID]
		if !targetComp.IsSpaceScoped() {
			continue
		}
		if err := s.instanceStore.AddSharedRef(ctx, targetComp.ID, envID); err != nil {
			return err
		}
	}

	for _, targetID := range removedIDs {
		targetComp := byID[targetID]
		if !targetComp.IsSpaceScoped() {
			continue
		}
		stillReferenced, err := s.envHasOtherDependentOn(ctx, envID, componentID, targetID)
		if err != nil {
			return err
		}
		if stillReferenced {
			continue
		}
		if err := s.instanceStore.RemoveSharedRef(ctx, targetComp.ID, envID); err != nil {
			return err
		}
	}
	return nil
}

// mapInstancesByIDs 按实例 ID 批量查询组件实例，返回 id → instance 映射。
// 空 ids 返回空 map。
func (s *Service) mapInstancesByIDs(
	ctx context.Context,
	ids []string,
) (map[string]*model.ComponentInstance, error) {
	if len(ids) == 0 {
		return map[string]*model.ComponentInstance{}, nil
	}
	instances, err := s.instanceStore.ListByComponentIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	return lo.KeyBy(instances, func(inst *model.ComponentInstance) string {
		return inst.ComponentID
	}), nil
}

// envHasOtherDependentOn 检查环境 envID 内是否存在除 excludeComponentID 外的实例，
// 其 Dependencies 中包含指向 targetComponentID 的边。
func (s *Service) envHasOtherDependentOn(
	ctx context.Context,
	envID uint64,
	excludeComponentID, targetComponentID string,
) (bool, error) {
	instances, _, err := s.instanceStore.ListByEnvironment(ctx, envID, &componentStore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil {
		return false, err
	}
	for _, inst := range instances {
		if inst.ComponentID == excludeComponentID || len(inst.Dependencies) == 0 {
			continue
		}
		deps, err := inst.GetDependencies()
		if err != nil {
			return false, fmt.Errorf("parse dependencies of instance %s: %w", inst.ComponentID, err)
		}
		for _, d := range deps {
			if d.ComponentID == targetComponentID {
				return true, nil
			}
		}
	}
	return false, nil
}

// resolveInstance 按 componentID 获取组件实例；不存在时返回 ErrInstanceNotFound。
func (s *Service) resolveInstance(ctx context.Context, componentID string) (*model.ComponentInstance, error) {
	instance, err := s.instanceStore.GetByComponentID(ctx, componentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get instance: %w", err)
	}
	if instance == nil {
		return nil, ErrInstanceNotFound
	}
	return instance, nil
}

// resolveInstanceInSpace 在 resolveInstance 基础上校验实例归属于指定空间，
// 不归属同样返回 ErrInstanceNotFound，避免跨空间探测实例是否存在。
func (s *Service) resolveInstanceInSpace(
	ctx context.Context,
	componentID string,
	spaceID string,
) (*model.ComponentInstance, error) {
	instance, err := s.resolveInstance(ctx, componentID)
	if err != nil {
		return nil, err
	}
	if instance.SpaceID != spaceID {
		return nil, ErrInstanceNotFound
	}
	return instance, nil
}
