// Package component provides component management service.
package component

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/componentconfig"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/idgen"
	"github.com/Tencent/bk-env-governance/pkg/jsonschema"
	"github.com/Tencent/bk-env-governance/pkg/jsonutil"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
)

// namePattern validates template names (lowercase letters, numbers, hyphens).
var namePattern = regexp.MustCompile("^[a-z][a-z0-9-]{0,61}[a-z0-9]$")

// instanceNamePattern validates instance names (letter first, then letters, numbers, or underscores).
var instanceNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// hasConfigChanged compares two JSON configs to detect changes.
func hasConfigChanged(current, desired model.JSON) bool {
	if current == nil && desired == nil {
		return false
	}
	if current == nil || desired == nil {
		return true
	}
	return !jsonutil.SemanticEqual(current, desired)
}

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
		return status.Errorf(codes.Internal, "failed to list instances in environment: %v", err)
	}
	for _, inst := range instances {
		if inst == nil || inst.ComponentID == componentID {
			continue
		}
		if strings.EqualFold(inst.Name, name) {
			return status.Errorf(codes.AlreadyExists, "instance name '%s' already exists in this environment", name)
		}
	}
	return nil
}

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

// Service provides component business logic.
type Service struct {
	templateStore componentStore.ComponentTemplateStore
	instanceStore componentStore.ComponentInstanceStore
	spaceStore    space.SpaceStore
	envStore      envStore.EnvironmentStore
	depValidator  *depgraph.Validator
}

// NewService creates a new component service.
func NewService(opts ...ServiceOption) *Service {
	s := &Service{
		depValidator: depgraph.NewValidator(), // 默认初始化依赖校验器
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// generateTemplateID generates a unique template ID.
// Format: tpl-{8 random base36 chars}, e.g., tpl-m2n5v8wx
func generateTemplateID() string {
	return idgen.TemplateID()
}

// generateComponentID generates a unique component ID.
// Format: cmp-{8 random base36 chars}, e.g., cmp-j4w6r1cd
func generateComponentID() string {
	return idgen.ComponentID()
}

// generateComponentRef generates a unique component ref within an environment.
// Format: {base} or {base}-{n} where n starts from 1
// base is componentType if not empty, otherwise provider
func generateComponentRef(componentType, provider string, existingRefs []string) string {
	base := componentType
	if base == "" {
		base = provider
	}
	if base == "" {
		base = "component"
	}
	// Convert to lowercase, replace special chars with hyphen
	base = strings.ToLower(strings.ReplaceAll(base, "_", "-"))

	// Build set of existing refs for O(1) lookup
	refSet := make(map[string]struct{}, len(existingRefs))
	for _, ref := range existingRefs {
		refSet[ref] = struct{}{}
	}

	// Try base name first
	if _, exists := refSet[base]; !exists {
		return base
	}

	// Add numeric suffix
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if _, exists := refSet[candidate]; !exists {
			return candidate
		}
	}
}

// toGRPCError converts service errors to gRPC status errors.
func toGRPCError(err error) error {
	if err == nil {
		return nil
	}

	switch err {
	case ErrTemplateNotFound, ErrInstanceNotFound, ErrSpaceNotFound, ErrEnvironmentNotFound:
		return status.Error(codes.NotFound, err.Error())
	case ErrTemplateNameExists:
		return status.Error(codes.AlreadyExists, err.Error())
	case ErrTemplateHasInstances, ErrInstanceHasDeps, ErrTemplateNotPublished:
		return status.Error(codes.FailedPrecondition, err.Error())
	case ErrTemplateNameRequired, ErrProviderRequired, ErrVersionRequired,
		ErrInstanceNameRequired, ErrTemplateIDRequired, ErrSpaceRequired, ErrInvalidID, ErrInvalidCategory:
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

// ==================== Template CRUD ====================

// RegisterTemplate registers a new component template.
func (s *Service) RegisterTemplate(
	ctx context.Context,
	req *pb.RegisterTemplateRequest,
) (*pb.RegisterTemplateResponse, error) {
	// 1. 参数校验
	if req.Name == "" {
		return nil, toGRPCError(ErrTemplateNameRequired)
	}
	if !namePattern.MatchString(req.Name) {
		return nil, status.Error(codes.InvalidArgument, "CMP-VAL-009: 模板名称格式非法")
	}
	if req.Version == "" {
		return nil, toGRPCError(ErrVersionRequired)
	}
	if req.Provider == "" {
		return nil, toGRPCError(ErrProviderRequired)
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
		spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
		}
		if spaceModel == nil {
			return nil, toGRPCError(ErrSpaceNotFound)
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
		TemplateID:    generateTemplateID(),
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

	// 6. 调用 Store.Create
	if err := s.templateStore.Create(ctx, template); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create template: %v", err)
	}

	return &pb.RegisterTemplateResponse{
		Template: TemplateToProto(template),
	}, nil
}

// applyTemplateFields 将请求中的公共字段写入模板对象，同时处理 InstanceTypes 的序列化。
// 用于创建和更新模板时共享字段赋值逻辑。
func applyTemplateFields(t *model.ComponentTemplate, req *pb.RegisterTemplateRequest) error {
	t.Name = req.Name
	t.DisplayName = req.DisplayName
	t.Description = req.Description
	t.Version = req.Version
	t.Category = req.Category
	t.Provider = req.Provider
	t.ComponentType = req.ComponentType
	t.Icon = req.Icon
	t.InputSchema = StructToJSON(req.InputSchema)
	t.OutputSchema = StructToJSON(req.OutputSchema)
	t.Tags = req.Tags
	t.Metadata = StructToJSON(req.Metadata)
	if len(req.InstanceTypes) > 0 {
		instanceTypesJSON, err := InstanceTypesProtoToJSON(req.InstanceTypes)
		if err != nil {
			return err
		}
		t.InstanceTypes = instanceTypesJSON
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

	// 查找已有模板
	existing, err := s.templateStore.GetByProviderAndComponentType(ctx, req.Provider, req.ComponentType)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to query existing template: %v", err)
	}

	// 不存在：创建新模板（状态 pending_review）
	if existing == nil {
		template := &model.ComponentTemplate{
			TemplateID: generateTemplateID(),
			Status:     model.StatusPublished,
			Enabled:    true,
		}
		if err := applyTemplateFields(template, req); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "failed to marshal instance_types: %v", err)
		}
		if err := s.templateStore.Create(ctx, template); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to create template: %v", err)
		}
		return &pb.RegisterTemplateResponse{Template: TemplateToProto(template)}, nil
	}

	// 版本相同：幂等跳过
	existingVer, err := semver.NewVersion(existing.Version)
	if err == nil && newVer.Equal(existingVer) {
		return &pb.RegisterTemplateResponse{Template: TemplateToProto(existing)}, nil
	}

	// 版本更新（或解析失败）：更新模板，回到 pending_review
	if err := applyTemplateFields(existing, req); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "failed to marshal instance_types: %v", err)
	}
	existing.Status = model.StatusPublished
	if err := s.templateStore.Update(ctx, existing); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update template: %v", err)
	}
	return &pb.RegisterTemplateResponse{Template: TemplateToProto(existing)}, nil
}

// GetTemplate retrieves a component template.
func (s *Service) GetTemplate(ctx context.Context, req *pb.GetTemplateRequest) (*pb.GetTemplateResponse, error) {
	if req.TemplateId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get template: %v", err)
	}
	if template == nil {
		return nil, toGRPCError(ErrTemplateNotFound)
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
		return nil, toGRPCError(ErrInvalidID)
	}

	// 1. 获取现有模板
	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get template: %v", err)
	}
	if template == nil {
		return nil, toGRPCError(ErrTemplateNotFound)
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
	if len(req.InstanceTypes) > 0 {
		instanceTypesJSON, err := InstanceTypesProtoToJSON(req.InstanceTypes)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "failed to marshal instance_types: %v", err)
		}
		template.InstanceTypes = instanceTypesJSON
	}

	// 4. 调用 Store.Update
	if err := s.templateStore.Update(ctx, template); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update template: %v", err)
	}

	return &pb.UpdateTemplateResponse{
		Template: TemplateToProto(template),
	}, nil
}

// DeleteTemplate deletes a component template.
func (s *Service) DeleteTemplate(ctx context.Context, req *pb.DeleteTemplateRequest) error {
	if req.TemplateId == "" {
		return toGRPCError(ErrInvalidID)
	}

	// 1. 获取模板
	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get template: %v", err)
	}
	if template == nil {
		return toGRPCError(ErrTemplateNotFound)
	}

	// 2. 检查是否有关联实例 (force=false 时)
	if !req.Force && s.instanceStore != nil {
		count, err := s.instanceStore.CountByTemplate(ctx, req.TemplateId)
		if err != nil {
			return status.Errorf(codes.Internal, "failed to count instances: %v", err)
		}
		if count > 0 {
			return toGRPCError(ErrTemplateHasInstances)
		}
	}

	// 3. 调用 Store.Delete
	if err := s.templateStore.Delete(ctx, template.ID); err != nil {
		return status.Errorf(codes.Internal, "failed to delete template: %v", err)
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
		return nil, toGRPCError(ErrSpaceRequired)
	default:
		// 通过业务 ID 获取 Space
		spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
		}
		if spaceModel == nil {
			return nil, toGRPCError(ErrSpaceNotFound)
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
		return nil, status.Errorf(codes.Internal, "failed to list templates: %v", err)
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
		return toGRPCError(ErrInvalidID)
	}

	// 1. 获取模板
	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get template: %v", err)
	}
	if template == nil {
		return toGRPCError(ErrTemplateNotFound)
	}

	// 2. 更新 enabled 字段
	template.Enabled = req.Enabled
	if err := s.templateStore.Update(ctx, template); err != nil {
		return status.Errorf(codes.Internal, "failed to update template: %v", err)
	}

	return nil
}

// SetTemplateStatus sets the status of a component template.
func (s *Service) SetTemplateStatus(ctx context.Context, req *pb.SetTemplateStatusRequest) error {
	if req.TemplateId == "" {
		return toGRPCError(ErrInvalidID)
	}

	// 1. 获取模板
	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get template: %v", err)
	}
	if template == nil {
		return toGRPCError(ErrTemplateNotFound)
	}

	// 2. 更新 status 字段
	if err := s.templateStore.UpdateStatus(ctx, template.ID, req.Status); err != nil {
		return status.Errorf(codes.Internal, "failed to update template status: %v", err)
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
	if req.Name == "" {
		return nil, toGRPCError(ErrInstanceNameRequired)
	}
	if !instanceNamePattern.MatchString(req.Name) {
		return nil, status.Error(codes.InvalidArgument, "CMP-VAL-010: 实例名称格式非法")
	}
	if req.TemplateId == "" {
		return nil, toGRPCError(ErrTemplateIDRequired)
	}
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}

	// 2. 校验 Space 存在（通过业务 ID 获取）
	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}

	// 3. 校验 Environment 存在（如果指定）
	var envID *uint64
	if req.EnvironmentId != "" {
		env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
		}
		if env == nil {
			return nil, toGRPCError(ErrEnvironmentNotFound)
		}
		envID = &env.ID
	}

	// 4. 校验 Template 存在且已发布
	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get template: %v", err)
	}
	if template == nil {
		return nil, toGRPCError(ErrTemplateNotFound)
	}
	if !template.IsPublished() {
		return nil, toGRPCError(ErrTemplateNotPublished)
	}

	// 5. 校验 InputConfig 是否符合模板的 InputSchema
	var inputConfigJSON model.JSON
	if req.InputConfig != nil {
		inputData := req.InputConfig.AsMap()
		// 如果模板定义了 InputSchema，则用 Schema 校验 InputConfig
		if template.InputSchema != nil {
			var schemaMap map[string]any
			if err := json.Unmarshal(template.InputSchema, &schemaMap); err == nil && len(schemaMap) > 0 {
				// 先填充默认值
				inputData = jsonschema.ApplyDefaults(schemaMap, inputData)
				// 再校验
				if vr := jsonschema.ValidateData(schemaMap, inputData); !vr.Valid {
					return nil, status.Errorf(codes.InvalidArgument, "CMP-VAL-004: 输入配置校验失败: %s", vr.String())
				}
			}
		}
		// 序列化为 JSON 存储（使用填充默认值后的数据）
		inputConfigBytes, err := json.Marshal(inputData)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to marshal input_config: %v", err)
		}
		inputConfigJSON = inputConfigBytes
	}

	if envID != nil {
		if err := s.ensureUniqueInstanceNameInEnvironment(ctx, *envID, "", req.Name); err != nil {
			return nil, err
		}
	}

	// 7. 生成组件 ID
	newComponentID := generateComponentID()

	// 8. 依赖校验（如果指定了依赖）
	var dependenciesJSON model.JSON
	if len(req.Dependencies) > 0 && envID != nil {
		// 构建当前环境的依赖图
		graph, err := s.buildDependencyGraph(ctx, req.SpaceId, *envID)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to build dependency graph: %v", err)
		}

		// 构建新节点（使用 SimpleNode）
		newNode := &depgraph.SimpleNode{
			ID:   newComponentID,
			Type: template.ComponentType,
			Ref:  req.Name,
			Deps: convertProtoDepsToSimpleDeps(req.Dependencies),
		}

		// 解析 InputConfig（用于变量引用校验）
		var inputConfigMap map[string]any
		if req.InputConfig != nil {
			inputConfigMap = req.InputConfig.AsMap()
		}

		// 准备校验输入
		input := &depgraph.ValidateInput{
			Node:        newNode,
			InputConfig: inputConfigMap,
		}

		// 执行两项校验：DAG、变量引用
		result := s.depValidator.Validate(graph, input)
		if !result.IsValid {
			return nil, s.convertValidationErrors(result.Errors)
		}

		// 序列化依赖关系
		deps := convertProtoDepsToModelDeps(req.Dependencies)
		depsBytes, err := json.Marshal(deps)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to marshal dependencies: %v", err)
		}
		dependenciesJSON = depsBytes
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
		DesiredConfig:     inputConfigJSON,
		InputConfig:       nil,
		Dependencies:      dependenciesJSON,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		LastEditedAt:      &now,
		LastEditedBy:      userID,
		Status:            model.StatusUndeployed,
		HealthStatus:      model.HealthStatusUnknown,
	}
	instance.CreatedBy = userID
	instance.UpdatedBy = userID

	// 11. 调用 Store.Create
	if err := s.instanceStore.Create(ctx, instance); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create instance: %v", err)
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
		return nil, toGRPCError(ErrInvalidID)
	}

	instance, err := s.instanceStore.GetByComponentID(ctx, req.ComponentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get instance: %v", err)
	}
	if instance == nil {
		return nil, toGRPCError(ErrInstanceNotFound)
	}

	return &pb.GetInstanceResponse{
		Instance: InstanceToProto(instance),
	}, nil
}

// UpdateInstance updates a component instance.
func (s *Service) UpdateInstance(
	ctx context.Context,
	req *pb.UpdateInstanceRequest,
) (*pb.UpdateInstanceResponse, error) {
	if req.ComponentId == "" {
		return nil, toGRPCError(ErrInvalidID)
	}

	// 1. 获取现有实例
	instance, err := s.instanceStore.GetByComponentID(ctx, req.ComponentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get instance: %v", err)
	}
	if instance == nil {
		return nil, toGRPCError(ErrInstanceNotFound)
	}

	// 2. 更新 ComponentRef 字段（三种语义）

	// 3. 更新其他非空字段
	if req.DisplayName != "" {
		instance.DisplayName = req.DisplayName
	}
	if req.Description != "" {
		instance.Description = req.Description
	}

	// 3. 获取用户 ID 和当前时间
	userID := auth.GetOperator(ctx)
	now := time.Now()

	// 4. 更新配置（写入 desired_config）
	var inputConfigMap map[string]any
	if req.InputConfig != nil {
		inputConfigMap = req.InputConfig.AsMap()
		// 获取模板的 InputSchema 进行校验
		var template *model.ComponentTemplate
		if s.templateStore != nil {
			tpl, tplErr := s.templateStore.GetByTemplateID(ctx, instance.TemplateID)
			if tplErr != nil {
				// 与历史行为一致：模板拉取失败时不阻断 Update，仅跳过基于模板的校验/合并路径
				template = nil
			} else {
				template = tpl
			}
		}
		committed := instance.GetCreateCommitted()
		schemaMap, err := componentconfig.ResolveInputSchema(template, instance.InstanceType, committed)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "CMP-VAL-002: InputSchema 解析失败: %v", err)
		}
		inputConfigBytes, err := json.Marshal(inputConfigMap)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to marshal input_config: %v", err)
		}
		if committed {
			if schemaMap == nil {
				if !jsonutil.SemanticEqual(instance.GetEffectiveConfig(), inputConfigBytes) {
					return nil, status.Errorf(codes.FailedPrecondition, "组件 [%s] 当前实例已成功部署，不支持编辑配置或者修改依赖", instance.Name)
				}
			} else {
				inputConfigMap = componentconfig.FilterSchemaFields(inputConfigMap, schemaMap)
			}
		}
		if schemaMap != nil {
			inputConfigMap = jsonschema.ApplyDefaults(schemaMap, inputConfigMap)
			if vr := jsonschema.ValidateData(schemaMap, inputConfigMap); !vr.Valid {
				return nil, status.Errorf(codes.InvalidArgument, "CMP-VAL-004: 输入配置校验失败: %s", vr.String())
			}
		}
		if committed && schemaMap != nil {
			inputConfigJSON, err := componentconfig.MergeSchemaFields(instance.GetEffectiveConfig(), inputConfigMap, schemaMap)
			if err != nil {
				return nil, status.Errorf(codes.InvalidArgument, "CMP-VAL-004: 输入配置解析失败: %v", err)
			}
			inputConfigBytes = inputConfigJSON
		} else {
			inputConfigBytes, err = json.Marshal(inputConfigMap)
			if err != nil {
				return nil, status.Errorf(codes.Internal, "failed to marshal input_config: %v", err)
			}
		}
		// 写入 desired_config 而非 input_config
		instance.DesiredConfig = inputConfigBytes
		// 检测配置是否变化，设置 pending 状态
		if hasConfigChanged(instance.InputConfig, inputConfigBytes) {
			instance.HasPendingChanges = true
			if len(instance.InputConfig) > 0 {
				instance.PendingChangeType = model.PendingChangeTypeConfigUpdate
			} else {
				instance.PendingChangeType = model.PendingChangeTypeAdd
			}
			instance.LastEditedAt = &now
			instance.LastEditedBy = userID
		}
	}

	// 5. 更新依赖关系（如果提供）
	if req.Dependencies != nil && instance.EnvironmentID != nil {
		// 构建当前环境的依赖图
		graph, err := s.buildDependencyGraph(ctx, instance.SpaceID, *instance.EnvironmentID)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to build dependency graph: %v", err)
		}

		// 移除当前节点（避免自引用校验问题）
		graph.RemoveNode(instance.ComponentID)

		// 获取当前的 ComponentRef
		// 构建更新后的节点
		updatedNode := &depgraph.SimpleNode{
			ID:   instance.ComponentID,
			Type: instance.ComponentType,
			Ref:  instance.Name,
			Deps: convertProtoDepsToSimpleDeps(req.Dependencies),
		}

		// 如果没有提供 InputConfig，从 desired_config 或 input_config 解析
		if inputConfigMap == nil {
			// 优先使用 desired_config（草稿），其次使用 input_config（已部署）
			effectiveConfig := instance.GetEffectiveConfig()
			if len(effectiveConfig) > 0 {
				if err := json.Unmarshal(effectiveConfig, &inputConfigMap); err != nil {
					inputConfigMap = nil
				}
			}
		}

		// 准备校验输入
		input := &depgraph.ValidateInput{
			Node:        updatedNode,
			InputConfig: inputConfigMap,
		}

		// 执行两项校验：DAG、变量引用
		result := s.depValidator.Validate(graph, input)
		if !result.IsValid {
			return nil, s.convertValidationErrors(result.Errors)
		}

		// 序列化依赖关系
		deps := convertProtoDepsToModelDeps(req.Dependencies)
		depsBytes, err := json.Marshal(deps)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to marshal dependencies: %v", err)
		}
		instance.Dependencies = depsBytes
	}

	instance.UpdatedBy = userID

	// 6. 调用 Store.Update
	if err := s.instanceStore.Update(ctx, instance); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to update instance: %v", err)
	}

	return &pb.UpdateInstanceResponse{
		Instance: InstanceToProto(instance),
	}, nil
}

// DeleteInstance marks a component instance for deletion (pending remove).
// The actual deletion is performed by DeployEnvironment or async cleanup tasks.
func (s *Service) DeleteInstance(ctx context.Context, req *pb.DeleteInstanceRequest) error {
	if req.ComponentId == "" {
		return toGRPCError(ErrInvalidID)
	}

	// 1. 获取实例
	instance, err := s.instanceStore.GetByComponentID(ctx, req.ComponentId)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get instance: %v", err)
	}
	if instance == nil {
		return toGRPCError(ErrInstanceNotFound)
	}

	// 2. 检查是否已经标记为删除
	if instance.IsPendingRemove() {
		return nil // 已标记删除，无需重复操作
	}

	// 3. 检查是否有其他组件依赖此组件 (force=false 时)
	if !req.Force && instance.EnvironmentID != nil {
		graph, err := s.buildDependencyGraph(ctx, instance.SpaceID, *instance.EnvironmentID)
		if err != nil {
			return status.Errorf(codes.Internal, "failed to build dependency graph: %v", err)
		}

		result := s.depValidator.ValidateComponentDeletion(graph, instance.ComponentID, false)
		if !result.IsValid {
			return s.convertValidationErrors(result.Errors)
		}
	}

	// 4. 获取用户 ID
	userID := auth.GetOperator(ctx)

	// 5. 标记为待删除（使用 MarkForRemoval）
	if err := s.instanceStore.MarkForRemoval(ctx, instance.ID, userID); err != nil {
		return status.Errorf(codes.Internal, "failed to mark instance for removal: %v", err)
	}

	// 注意：组件计数在 DeployEnvironment 实际删除时更新，而非此处
	return nil
}

// ListInstances lists component instances.
func (s *Service) ListInstances(ctx context.Context, req *pb.ListInstancesRequest) (*pb.ListInstancesResponse, error) {
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}

	// 通过业务 ID 获取 Space
	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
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
	if req.EnvironmentId != "" {
		// 将 string EnvironmentID 转换为 numeric ID
		env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
		}
		if env == nil {
			return nil, toGRPCError(ErrEnvironmentNotFound)
		}
		opts.Filters["environment_id"] = env.ID
	}
	if req.TemplateId != "" {
		opts.Filters["template_id"] = req.TemplateId
	}
	if req.Category != "" {
		opts.Filters["category"] = req.Category
	}
	if req.Status != "" {
		opts.Filters["status"] = req.Status
	}
	if req.Keyword != "" {
		opts.Filters["name"] = req.Keyword
	}

	// 调用 Store.ListBySpace
	instances, total, err := s.instanceStore.ListBySpace(ctx, req.SpaceId, opts)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list instances: %v", err)
	}

	return &pb.ListInstancesResponse{
		Instances: InstancesToProto(instances),
		Total:     int32(total),
		Page:      int32(opts.Page),
		PageSize:  int32(opts.PageSize),
	}, nil
}

// ==================== 以下为其他方法的 stub 实现 ====================

// ImportInstance imports an existing external component instance.
func (s *Service) ImportInstance(
	ctx context.Context,
	req *pb.ImportInstanceRequest,
) (*pb.ImportInstanceResponse, error) {
	// 1. 参数校验
	if req.Name == "" {
		return nil, toGRPCError(ErrInstanceNameRequired)
	}
	if !instanceNamePattern.MatchString(req.Name) {
		return nil, status.Error(codes.InvalidArgument, "CMP-VAL-010: 实例名称格式非法")
	}
	if req.TemplateId == "" {
		return nil, toGRPCError(ErrTemplateIDRequired)
	}
	if req.SpaceId == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if req.ExternalInfo == nil {
		return nil, status.Error(codes.InvalidArgument, "external_info is required for import")
	}

	// 2. 校验 Space 存在
	spaceModel, err := s.spaceStore.GetBySpaceID(ctx, req.SpaceId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get space: %v", err)
	}
	if spaceModel == nil {
		return nil, toGRPCError(ErrSpaceNotFound)
	}

	// 3. 校验 Environment 存在（如果指定）
	var envID *uint64
	if req.EnvironmentId != "" {
		env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "failed to get environment: %v", err)
		}
		if env == nil {
			return nil, toGRPCError(ErrEnvironmentNotFound)
		}
		envID = &env.ID
	}

	// 4. 校验 Template 存在
	template, err := s.templateStore.GetByTemplateID(ctx, req.TemplateId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get template: %v", err)
	}
	if template == nil {
		return nil, toGRPCError(ErrTemplateNotFound)
	}

	// 5. 自动生成 ComponentRef（如果有环境 ID）
	if envID != nil {
		if err := s.ensureUniqueInstanceNameInEnvironment(ctx, *envID, "", req.Name); err != nil {
			return nil, err
		}
	}

	// 6. 创建实例模型
	instance := &model.ComponentInstance{
		ComponentID:     generateComponentID(),
		SpaceID:         spaceModel.SpaceID,
		EnvironmentID:   envID,
		TemplateID:      template.TemplateID,
		TemplateVersion: template.Version,
		Name:            req.Name,
		DisplayName:     req.DisplayName,
		Description:     req.Description,
		InstanceType:    model.InstanceTypeImported,
		Category:        template.Category,
		Provider:        template.Provider,
		ComponentType:   template.ComponentType,
		Status:          model.StatusRunning,
		HealthStatus:    model.HealthStatusUnknown,
		ExternalInfo:    StructToJSON(req.ExternalInfo),
		InputConfig:     StructToJSON(req.InputConfig),
	}

	// 7. 调用 Store.Create
	if err := s.instanceStore.Create(ctx, instance); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to create instance: %v", err)
	}
	if s.spaceStore != nil {
		if err := s.spaceStore.IncrementComponentCountBySpaceID(ctx, req.SpaceId, 1); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to update space component count: %v", err)
		}
	}
	if envID != nil && s.envStore != nil {
		if err := s.envStore.UpdateComponentCount(ctx, *envID, 1); err != nil {
			return nil, status.Errorf(codes.Internal, "failed to update environment component count: %v", err)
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
		return nil, toGRPCError(ErrInvalidID)
	}

	// 1. 校验组件存在
	instance, err := s.instanceStore.GetByComponentID(ctx, req.ComponentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get instance: %v", err)
	}
	if instance == nil {
		return nil, toGRPCError(ErrInstanceNotFound)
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
		return nil, toGRPCError(ErrInvalidID)
	}

	// 1. 校验组件存在
	instance, err := s.instanceStore.GetByComponentID(ctx, req.ComponentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get instance: %v", err)
	}
	if instance == nil {
		return nil, toGRPCError(ErrInstanceNotFound)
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
		return toGRPCError(ErrInvalidID)
	}
	if req.OutputValues == nil {
		return status.Error(codes.InvalidArgument, "CMP-VAL-011: output_values 不能为空")
	}

	// 2. 获取组件实例
	instance, err := s.instanceStore.GetByComponentID(ctx, req.ComponentId)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to get instance: %v", err)
	}
	if instance == nil {
		return toGRPCError(ErrInstanceNotFound)
	}

	// 3. 将输出值序列化为 JSON
	outputJSON := StructToJSON(req.OutputValues)
	if outputJSON == nil {
		return status.Error(codes.Internal, "failed to serialize output_values")
	}

	// 4. 更新 DB
	if err := s.instanceStore.UpdateOutputValues(ctx, instance.ID, outputJSON); err != nil {
		return status.Errorf(codes.Internal, "failed to update output values: %v", err)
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
		return nil, toGRPCError(ErrInvalidID)
	}

	// 2. 获取组件实例
	instance, err := s.instanceStore.GetByComponentID(ctx, req.ComponentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get instance: %v", err)
	}
	if instance == nil {
		return nil, toGRPCError(ErrInstanceNotFound)
	}

	// 3. 返回输出值
	return &pb.GetOutputValuesResponse{
		OutputValues: JSONToStruct(instance.OutputValues),
	}, nil
}

// ExecuteAction executes a supported action against a component instance.
func (s *Service) ExecuteAction(
	ctx context.Context,
	req *pb.ExecuteActionRequest,
) (*pb.ExecuteActionResponse, error) {
	return &pb.ExecuteActionResponse{}, nil
}

// ListAvailableActions lists actions supported by a component instance.
func (s *Service) ListAvailableActions(
	ctx context.Context,
	req *pb.ListAvailableActionsRequest,
) (*pb.ListAvailableActionsResponse, error) {
	return &pb.ListAvailableActionsResponse{}, nil
}

// CreateSharedInstance creates a shared component instance.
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

// ==================== 依赖校验相关方法 ====================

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

	// 2. 构建图（使用适配器将 model.ComponentInstance 转为接口）
	graph := depgraph.NewGraph()
	for _, inst := range instances {
		adapter := depgraph.NewComponentNodeAdapter(inst)
		graph.AddNode(adapter)
	}

	return graph, nil
}

// convertValidationErrors 将依赖校验错误转换为 gRPC 错误
func (s *Service) convertValidationErrors(errors []*depgraph.ValidationError) error {
	if len(errors) == 0 {
		return nil
	}

	// 返回第一个错误
	err := errors[0]
	switch err.Code {
	case depgraph.ErrCodeCyclicDependency:
		return status.Errorf(codes.FailedPrecondition, "DEP-CYC-001: %s", err.Message)
	case depgraph.ErrCodeRequiredDepNotFound:
		return status.Errorf(codes.NotFound, "DEP-REQ-001: %s", err.Message)
	case depgraph.ErrCodeHasDependents:
		return status.Errorf(codes.FailedPrecondition, "DEP-DEL-001: %s", err.Message)
	case depgraph.ErrCodeRefSyntaxError:
		return status.Errorf(codes.InvalidArgument, "REF-SYN-001: %s", err.Message)
	case depgraph.ErrCodeRefNodeNotFound:
		return status.Errorf(codes.InvalidArgument, "REF-MIS-001: %s", err.Message)
	default:
		return status.Errorf(codes.Internal, "%s: %s", err.Code, err.Message)
	}
}
