// Package task provides package functionality.
package task

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/internal/task/action"
	"github.com/Tencent/bk-env-governance/internal/task/callback"
	"github.com/Tencent/bk-env-governance/internal/task/engine"
	"github.com/Tencent/bk-env-governance/internal/task/engine/fastflowdev"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const (
	pluginActionCreate = "create"
	pluginActionUpdate = "update"
	pluginActionDelete = "delete"
	pluginActionGet    = "get"
)

var createRetryOutputFields = map[string]struct{}{
	"cluster_id":     {},
	"task_id":        {},
	"project_id":     {},
	"business_id":    {},
	"cluster_name":   {},
	"region":         {},
	"vpc_id":         {},
	"application_id": {},
	"ticket_id":      {},
	"ticket_url":     {},
}

// Service implements task business logic.
// All task state is managed by FastFlow (MySQL), no separate TaskStore needed.
type Service struct {
	taskService     *taskservice.TaskService
	fastflowManager *taskservice.FastFlowManager
	pluginClient    plugin.Client
	componentStore  componentstore.ComponentInstanceStore
	envStore        environment.EnvironmentStore // optional: for workflow-end callback to update environment status
	logger          *zap.Logger
	initErr         error

	// dsn is used when building FastFlowManager after all options are applied
	dsn string

	// onWorkflowEnd is invoked when a workflow reaches terminal state.
	// FastFlow v2's model.HookDagInstance hooks are dead code (never called by the parser),
	// so we use a polling fallback in GetTask to detect terminal status and dispatch callbacks.
	onWorkflowEnd func(dagInsID, taskType, status, reason string, vars map[string]interface{})
	// notifiedWorkflowIDs deduplicates onWorkflowEnd for legacy tasks (no task_engine_metadata row).
	notifiedWorkflowIDs sync.Map
	// taskMetadataStore backs persistent callback_notified CAS for develop-engine tasks; optional.
	taskMetadataStore taskengine.MetadataStore

	developAdapter *fastflowdev.Adapter
}

// ServiceOption configures Service.
type ServiceOption func(*Service)

// WithLogger sets the logger.
func WithLogger(logger *zap.Logger) ServiceOption {
	return func(s *Service) {
		s.logger = logger
	}
}

// WithFastFlowManager sets the FastFlow manager.
func WithFastFlowManager(manager *taskservice.FastFlowManager) ServiceOption {
	return func(s *Service) {
		s.fastflowManager = manager
	}
}

// WithPluginClient sets the plugin client.
func WithPluginClient(client plugin.Client) ServiceOption {
	return func(s *Service) {
		s.pluginClient = client
	}
}

// WithComponentStore sets the component instance store for resolving component data.
func WithComponentStore(store componentstore.ComponentInstanceStore) ServiceOption {
	return func(s *Service) {
		s.componentStore = store
	}
}

// WithEnvironmentStore sets the environment store for workflow-end callback to update environment status.
// Optional; when nil, component_instance OnWorkflowEnd will not update the environment table.
func WithEnvironmentStore(store environment.EnvironmentStore) ServiceOption {
	return func(s *Service) {
		s.envStore = store
	}
}

// WithDatabaseDSN sets DSN for creating a real FastFlow manager; the manager is created after all options are applied.
func WithDatabaseDSN(dsn string) ServiceOption {
	return func(s *Service) {
		s.dsn = dsn
	}
}

// WithTaskMetadataStore sets the store used for task_engine_metadata.callback_notified CAS dedupe on GetTask fallback.
// When nil, NewService may still open a store from WithDatabaseDSN when the DSN is valid MySQL.
func WithTaskMetadataStore(store taskengine.MetadataStore) ServiceOption {
	return func(s *Service) {
		s.taskMetadataStore = store
	}
}

// NewService creates a new task service.
func NewService(opts ...ServiceOption) *Service {
	svc := &Service{}

	// Apply options
	for _, opt := range opts {
		opt(svc)
	}

	// Set defaults if not provided
	if svc.pluginClient == nil {
		svc.pluginClient = plugin.NewMockClient()
	}

	if svc.taskMetadataStore == nil && svc.dsn != "" {
		if db, err := gorm.Open(mysql.Open(svc.dsn), &gorm.Config{}); err == nil {
			svc.taskMetadataStore = taskengine.NewMySQLMetadataStore(db)
		} else if svc.logger != nil {
			svc.logger.Warn("failed to open DB for task_engine_metadata; GetTask workflow-end uses in-memory dedupe only",
				zap.Error(err))
		}
	}

	resolvePreferStarter := func() callback.TaskWorkflowStarter {
		if svc.taskService != nil {
			return callback.FuncTaskStarter(func(ctx context.Context, taskID string) error {
				return svc.taskService.StartTask(ctx, &taskservice.StartTaskRequest{TaskID: taskID})
			})
		}
		return nil
	}

	if svc.fastflowManager == nil {
		if svc.dsn != "" {
			disp := callback.NewWorkflowEndDispatcher(svc.logger, svc.envStore, svc.componentStore,
				func() *taskservice.FastFlowManager { return svc.fastflowManager },
				resolvePreferStarter,
			)
			svc.onWorkflowEnd = disp

			cfg := &taskservice.FastFlowConfig{
				DatabaseDSN:   svc.dsn,
				Logger:        svc.logger,
				OnWorkflowEnd: disp,
				DryRun:        true, // develop adapter handles all new tasks; legacy manager runs in dry-run
			}

			fastflowMgr, err := taskservice.NewFastFlowManager(cfg)
			if err != nil {
				if svc.logger != nil {
					svc.logger.Warn("failed to create legacy query reader; historical task read fallback disabled", zap.Error(err))
				}
			}
			svc.fastflowManager = fastflowMgr
		} else {
			fastflowMgr, _ := taskservice.NewFastFlowManager(&taskservice.FastFlowConfig{
				DatabaseDSN: "mock:mock@tcp(127.0.0.1:3306)/mock",
				DryRun:      true,
			})
			svc.fastflowManager = fastflowMgr
		}
	}

	if svc.logger == nil {
		logger, _ := zap.NewProduction()
		svc.logger = logger
	}

	if svc.onWorkflowEnd == nil {
		svc.onWorkflowEnd = callback.NewWorkflowEndDispatcher(
			svc.logger,
			svc.envStore,
			svc.componentStore,
			nil,
			resolvePreferStarter,
		)
	}

	if svc.dsn != "" {
		dev := fastflowdev.NewAdapter()
		initCtx := context.Background()
		engCfg := engine.EngineConfig{
			DatabaseDSN:   svc.dsn,
			ServerName:    "task-server",
			OnWorkflowEnd: svc.onWorkflowEnd,
			DryRun:        false,
		}
		if err := dev.Init(initCtx, engCfg); err != nil {
			svc.initErr = fmt.Errorf("task service init failed: %w", err)
			if svc.logger != nil {
				svc.logger.Error("failed to init fastflow develop adapter; task service is unavailable",
					zap.Error(err))
			}
			dev = nil
		}
		svc.developAdapter = dev
	}

	var wfEng engine.WorkflowEngine
	if svc.developAdapter != nil {
		wfEng = svc.developAdapter
	} else if svc.initErr != nil {
		wfEng = taskservice.NewUnavailableWorkflowEngine(svc.initErr)
	} else {
		wfEng = taskservice.NewLocalDryRunWorkflowEngine()
	}

	if err := action.RegisterActions(svc.pluginClient, svc.componentStore); err != nil {
		svc.logger.Error("register fastflow actions failed", zap.Error(err))
	}

	svc.taskService, _ = taskservice.NewTaskService(&taskservice.TaskServiceConfig{
		WorkflowEngine: wfEng,
		LegacyQueryReader: func() taskservice.LegacyQueryReader {
			if svc.fastflowManager == nil {
				return nil
			}
			return svc.fastflowManager.LegacyReader()
		}(),
		PluginClient: svc.pluginClient,
		Logger:       svc.logger,
	})

	return svc
}

// Close releases develop engine resources (legacy FastFlowManager is unchanged here).
func (s *Service) Close(ctx context.Context) error {
	if s == nil || s.developAdapter == nil {
		return nil
	}
	return s.developAdapter.Close(ctx)
}

func (s *Service) ensureReady() error {
	if s == nil {
		return fmt.Errorf("task service is nil")
	}
	return s.initErr
}

// CreateTask creates a new task. Steps are resolved from DB based on action_type + resource_id.
func (s *Service) CreateTask(ctx context.Context, req *pb.CreateTaskRequest) (*pb.CreateTaskResponse, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if req == nil {
		return nil, fmt.Errorf("CreateTaskRequest is required")
	}

	if len(req.Steps) == 0 {
		return nil, fmt.Errorf("at least one step is required")
	}

	if s.logger != nil {
		s.logger.Info("Service.CreateTask called",
			zap.String("name", req.Name),
			zap.String("type", req.Type),
			zap.Int("step_count", len(req.Steps)),
		)
	}

	// Resolve proto steps to fully-populated StepSpec via DB lookup
	steps, err := s.resolveSteps(ctx, req.Steps, protoStructToMap(req.Variables))
	if err != nil {
		if s.logger != nil {
			s.logger.Error("Failed to resolve steps", zap.Error(err))
		}
		return nil, fmt.Errorf("failed to resolve steps: %w", err)
	}

	// Build variables: task_type for callback dispatch and environment_id
	// for component_instance callback to update environment status.
	variables := protoStructToMap(req.Variables)
	if variables == nil {
		variables = make(map[string]any)
	}
	if req.Type != "" {
		variables["task_type"] = req.Type
	}

	// Build TaskService request
	taskReq := &taskservice.CreateTaskRequest{
		Name:        req.Name,
		Description: req.Description,
		Steps:       steps,
		Variables:   variables,
		Operator:    auth.GetOperator(ctx),
	}

	// Create task via TaskService
	taskResp, err := s.taskService.CreateTask(ctx, taskReq)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("Failed to create task", zap.Error(err))
		}
		return nil, fmt.Errorf("failed to create task: %w", err)
	}

	if s.logger != nil {
		s.logger.Info("Task created successfully",
			zap.String("task_id", taskResp.TaskID),
			zap.String("status", taskResp.Status),
		)
	}

	return &pb.CreateTaskResponse{
		Task: &pb.Task{
			TaskId:      taskResp.TaskID,
			Name:        req.Name,
			Description: req.Description,
			Type:        req.Type,
			Status:      taskResp.Status,
			Priority:    req.Priority,
			CreatedAt:   timestamppb.New(taskResp.CreatedAt),
			CreatedBy:   auth.GetOperator(ctx),
		},
	}, nil
}

// resolveSteps dispatches step resolution based on action_type.
func (s *Service) resolveSteps(
	ctx context.Context,
	protoSteps []*pb.TaskStepSpec,
	taskVars map[string]any,
) ([]*taskservice.StepSpec, error) {
	// Group steps by action_type
	componentSteps := make([]*pb.TaskStepSpec, 0)
	for _, step := range protoSteps {
		switch step.ActionType {
		case taskservice.ActionTypeComponentInstance:
			componentSteps = append(componentSteps, step)
		default:
			return nil, fmt.Errorf("unsupported action_type: %s", step.ActionType)
		}
	}

	var result []*taskservice.StepSpec

	if len(componentSteps) > 0 {
		resolved, err := s.resolveComponentInstanceSteps(ctx, componentSteps, taskVars)
		if err != nil {
			return nil, err
		}
		result = append(result, resolved...)
	}

	return result, nil
}

// resolveComponentInstanceSteps resolves component_instance steps by querying ComponentInstance table.
// It auto-fills: step_key, name, action (from PendingChangeType), target, config (DesiredConfig),
// and depends_on (from Dependencies JSON).
func (s *Service) resolveComponentInstanceSteps(
	ctx context.Context,
	protoSteps []*pb.TaskStepSpec,
	taskVars ...map[string]any,
) ([]*taskservice.StepSpec, error) {
	if s.componentStore == nil {
		return nil, fmt.Errorf("componentStore is required for action_type=component_instance")
	}

	operatorContext := auth.ExecutionContextFromUserInfo(auth.GetUserInfo(ctx))

	// Inject bk_biz_id from task variables (set by environment deploy from space.BkBizID)
	var vars map[string]any
	if len(taskVars) > 0 {
		vars = taskVars[0]
	}
	if bkBizID := stringFromAny(vars["bk_biz_id"]); bkBizID != "" {
		if operatorContext == nil {
			operatorContext = make(map[string]string)
		}
		operatorContext["business_id"] = bkBizID
	}

	// 1. Collect all resource_ids and batch-query ComponentInstance
	resourceIDs := make([]string, 0, len(protoSteps))
	for _, step := range protoSteps {
		if step.ResourceId == "" {
			return nil, fmt.Errorf("resource_id is required for component_instance step")
		}
		resourceIDs = append(resourceIDs, step.ResourceId)
	}

	instances, err := s.batchGetComponentInstances(ctx, resourceIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query component instances: %w", err)
	}

	// 2. Build componentID → ComponentInstance and componentID → instance-name mappings
	instanceMap := make(map[string]*model.ComponentInstance, len(instances))
	idToRef := make(map[string]string, len(instances))
	for _, inst := range instances {
		instanceMap[inst.ComponentID] = inst
		idToRef[inst.ComponentID] = componentNamespace(inst)
	}

	// 3. Build the set of instance namespaces in this task (for dependency filtering)
	taskRefSet := make(map[string]bool, len(instances))
	for _, ref := range idToRef {
		taskRefSet[ref] = true
	}

	// 3b. Pre-compute forward and reverse dependency maps for delete ordering.
	// For create/update/get, steps use forward dependencies (A depends on B → A waits for B).
	// For delete, steps use reverse dependencies (A depends on B → B waits for A, so A is deleted first).
	forwardDeps := make(map[string][]string, len(instances))
	for _, inst := range instances {
		ref := componentNamespace(inst)
		forwardDeps[ref] = s.resolveDependencies(inst.Dependencies, idToRef, taskRefSet)
	}
	reverseDeps := buildReverseDependencies(forwardDeps)

	// 4. Convert each step
	result := make([]*taskservice.StepSpec, 0, len(protoSteps))
	for _, protoStep := range protoSteps {
		inst, ok := instanceMap[protoStep.ResourceId]
		if !ok {
			return nil, fmt.Errorf("component instance not found: %s", protoStep.ResourceId)
		}

		// Derive action from pending-change state (with compatibility fallback for dirty data).
		pluginAction, fallbackUsed, err := resolvePluginAction(inst)
		if err != nil {
			return nil, fmt.Errorf("component %s: %w", inst.ComponentID, err)
		}
		if fallbackUsed && s.logger != nil {
			s.logger.Warn("Fallback plugin action derived from component state",
				zap.String("component_id", inst.ComponentID),
				zap.String("component_ref", componentNamespace(inst)),
				zap.String("component_type", inst.ComponentType),
				zap.Bool("has_pending_changes", inst.HasPendingChanges),
				zap.String("pending_change_type", inst.PendingChangeType),
				zap.String("resolved_action", pluginAction),
			)
		}

		// Parse config as params.config.
		// delete 操作始终读取 input_config（已部署配置），避免使用草稿配置。
		configBytes := configForAction(inst, pluginAction)
		config, err := jsonToMap(configBytes)
		if err != nil {
			return nil, fmt.Errorf("failed to parse config for %s: %w", inst.ComponentID, err)
		}

		// Merge OutputValues into config so plugins can access fields produced by
		// previous executions (e.g., application_id, ticket_id for DBM retry recovery).
		// For create: only merge when the component previously failed, providing the
		// plugin with ticket_id to resume polling instead of creating a new ticket.
		shouldMergeOutput := pluginAction == pluginActionDelete || pluginAction == pluginActionGet ||
			(pluginAction == pluginActionCreate && inst.Status == model.StatusFailed)
		if shouldMergeOutput && len(inst.OutputValues) > 0 {
			if outputMap, outErr := jsonToMap(inst.OutputValues); outErr == nil {
				mergeOutputIntoConfig(config, outputMap, pluginAction)
			}
		}

		// Merge override_params if provided
		if protoStep.OverrideParams != nil {
			overrides := protoStep.OverrideParams.AsMap()
			for k, v := range overrides {
				config[k] = v
			}
		}

		// Inject provider into config for Handler routing via (provider, component_type)
		if inst.Provider != "" {
			config["provider"] = inst.Provider
		}

		// Build params map
		params := map[string]any{
			"config": config,
		}
		if len(operatorContext) > 0 {
			params["context"] = mapsClone(operatorContext)
		}

		// Parse dependencies, only keep direct refs that exist in this task.
		// For delete, reverse the dependency direction so dependents are removed first.
		// Display dependencies always use forward (original) deps for frontend topology consistency.
		stepRef := componentNamespace(inst)
		var dependsOn []string
		var displayDeps []string
		if pluginAction == pluginActionDelete {
			dependsOn = reverseDeps[stepRef]
			displayDeps = forwardDeps[stepRef]
		} else {
			dependsOn = forwardDeps[stepRef]
			displayDeps = forwardDeps[stepRef]
		}
		renderDeps := s.resolveRenderDependencies(ctx, inst.ComponentID, instanceMap, idToRef)
		renderData := s.buildRenderData(ctx, inst.ComponentID, instanceMap, idToRef)

		// Determine timeout
		timeout := protoStep.TimeoutSeconds
		if timeout == 0 {
			timeout = 600 // default 10 minutes
		}

		spec := &taskservice.StepSpec{
			StepKey:    componentNamespace(inst),
			Name:       inst.DisplayName,
			ActionType: taskservice.ActionTypeComponentInstance,
			Action:     pluginAction,
			Target: &taskservice.StepTarget{
				ResourceType:  "component",
				ResourceID:    inst.ComponentID,
				ResourceName:  inst.Name,
				ComponentType: inst.ComponentType,
				PluginService: resolvePluginService(inst),
				ProviderType:  inst.Provider,
				InstanceType:  inst.InstanceType,
			},
			Params:       params,
			Dependencies: dependsOn,
			Timeout:      timeout,
		}
		if len(displayDeps) > 0 {
			spec.Params["display_dependencies"] = displayDeps
		}
		if len(renderDeps) > 0 {
			spec.Params["render_dependencies"] = renderDeps
		}
		if len(renderData) > 0 {
			spec.Params["render_data"] = renderData
		}

		result = append(result, spec)
	}

	return result, nil
}

func mergeOutputIntoConfig(config map[string]any, outputMap map[string]any, action string) {
	if action == pluginActionCreate {
		for k, v := range outputMap {
			if _, ok := createRetryOutputFields[k]; ok {
				config[k] = v
			}
		}
		return
	}

	for k, v := range outputMap {
		config[k] = v
	}
}

func mapsClone(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// buildReverseDependencies reverses the forward dependency map.
// If forwardDeps[A] = [B] (A depends on B), then reverseDeps[B] = [A] (B is depended on by A).
// Used for delete ordering: dependents should be deleted before their dependencies.
func buildReverseDependencies(forwardDeps map[string][]string) map[string][]string {
	reverse := make(map[string][]string, len(forwardDeps))
	for node, deps := range forwardDeps {
		for _, dep := range deps {
			reverse[dep] = append(reverse[dep], node)
		}
	}
	return reverse
}

// batchGetComponentInstances queries ComponentInstance by component_id list.
func (s *Service) batchGetComponentInstances(
	ctx context.Context,
	componentIDs []string,
) ([]*model.ComponentInstance, error) {
	instances := make([]*model.ComponentInstance, 0, len(componentIDs))
	for _, id := range componentIDs {
		inst, err := s.componentStore.GetByComponentID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("failed to get component instance %s: %w", id, err)
		}
		instances = append(instances, inst)
	}
	return instances, nil
}

// pendingChangeTypeToAction maps ComponentInstance.PendingChangeType to plugin action.
func pendingChangeTypeToAction(changeType string) (string, error) {
	switch changeType {
	case model.PendingChangeTypeAdd:
		return pluginActionCreate, nil
	case model.PendingChangeTypeConfigUpdate:
		return pluginActionUpdate, nil
	case model.PendingChangeTypeRemove:
		return pluginActionDelete, nil
	default:
		return "", fmt.Errorf("unsupported or empty pending_change_type: %q", changeType)
	}
}

// resolvePluginAction resolves plugin action from instance state.
// 规则：
// 1) 无待部署变更时返回 get（占位节点，Run 阶段会直接跳过插件调用并发布已有输出）。
// 2) 有待部署变更时优先按 pending_change_type 映射。
// 3) 对脏数据（例如 pending_change_type 被误写为 "\"）按 input/desired 配置推断动作。
func resolvePluginAction(inst *model.ComponentInstance) (action string, fallbackUsed bool, err error) {
	if inst == nil {
		return "", false, fmt.Errorf("component instance is nil")
	}

	if !inst.HasPendingChanges {
		return pluginActionGet, true, nil
	}

	normalizedType := normalizePendingChangeType(inst.PendingChangeType)
	action, err = pendingChangeTypeToAction(normalizedType)
	if err == nil {
		return action, false, nil
	}

	inferredAction, ok := inferActionFromConfigState(inst.InputConfig, inst.DesiredConfig)
	if ok {
		return inferredAction, true, nil
	}

	return "", false, fmt.Errorf(
		"unsupported pending_change_type: raw=%q normalized=%q",
		inst.PendingChangeType,
		normalizedType,
	)
}

// normalizePendingChangeType normalizes dirty pending_change_type values.
// Examples:
//   - "\"            -> ""
//   - "\"config_update\"" -> config_update
func normalizePendingChangeType(changeType string) string {
	normalized := changeType
	for {
		prev := normalized
		normalized = strings.TrimSpace(normalized)
		normalized = strings.Trim(normalized, `"'`)
		normalized = strings.Trim(normalized, `\`)
		if normalized == prev {
			break
		}
	}
	return normalized
}

// inferActionFromConfigState infers action from config state for dirty pending_change_type.
func inferActionFromConfigState(inputConfig, desiredConfig model.JSON) (string, bool) {
	hasInput := len(inputConfig) > 0
	hasDesired := len(desiredConfig) > 0

	switch {
	case !hasInput && hasDesired:
		return pluginActionCreate, true
	case hasInput && !hasDesired:
		return pluginActionDelete, true
	case hasDesired:
		return pluginActionUpdate, true
	default:
		// both empty: not enough information to infer safely
		return "", false
	}
}

// configForAction returns the config payload used by task execution.
// For delete actions, prefer input_config (deployed config); fallback to
// desired_config when input_config is empty (e.g. component never succeeded).
func configForAction(inst *model.ComponentInstance, action string) model.JSON {
	if action == pluginActionDelete {
		if len(inst.InputConfig) > 0 {
			return inst.InputConfig
		}
		return inst.DesiredConfig
	}
	return inst.DesiredConfig
}

// resolveDependencies parses ComponentInstance.Dependencies JSON and returns
// a list of component_refs that exist in the current task.
func (s *Service) resolveDependencies(
	depsJSON model.JSON,
	idToRef map[string]string,
	taskRefSet map[string]bool,
) []string {
	if len(depsJSON) == 0 {
		return nil
	}

	var deps []model.ComponentDependency
	if err := json.Unmarshal(depsJSON, &deps); err != nil {
		if s.logger != nil {
			s.logger.Warn("Failed to parse component dependencies", zap.Error(err))
		}
		return nil
	}

	var result []string
	for _, dep := range deps {
		// 实例级 component_ref 已废弃：优先使用 component_id 映射到实例名称，
		// 仅在缺少 component_id 的兼容场景回退到依赖中的 component_ref。
		ref := idToRef[dep.ComponentID]
		if ref == "" {
			ref = dep.ComponentRef
		}
		if ref != "" && taskRefSet[ref] {
			result = append(result, ref)
		}
	}
	return result
}

// resolveRenderDependencies returns all reachable upstream component refs.
// It includes both direct and transitive dependencies and keeps traversal order stable.
func (s *Service) resolveRenderDependencies(
	ctx context.Context,
	componentID string,
	instanceMap map[string]*model.ComponentInstance,
	idToRef map[string]string,
) []string {
	visited := make(map[string]bool)
	result := make([]string, 0)

	var walk func(string)
	walk = func(currentID string) {
		inst := s.loadInstanceForRender(ctx, currentID, instanceMap, idToRef)
		if inst == nil || len(inst.Dependencies) == 0 {
			return
		}

		var deps []model.ComponentDependency
		if err := json.Unmarshal(inst.Dependencies, &deps); err != nil {
			if s.logger != nil {
				s.logger.Warn("Failed to parse component dependencies for render resolution",
					zap.String("component_id", currentID),
					zap.Error(err),
				)
			}
			return
		}

		for _, dep := range deps {
			ref, depInst := s.resolveDependencyRefAndInstance(ctx, dep, instanceMap, idToRef)
			if ref == "" || visited[ref] {
				continue
			}
			visited[ref] = true
			result = append(result, ref)
			if depInst != nil && depInst.ComponentID != "" {
				walk(depInst.ComponentID)
			}
		}
	}

	walk(componentID)
	return result
}

func (s *Service) buildRenderData(
	ctx context.Context,
	componentID string,
	instanceMap map[string]*model.ComponentInstance,
	idToRef map[string]string,
) map[string]any {
	renderData := make(map[string]any)
	visited := make(map[string]bool)

	var walk func(string)
	walk = func(currentID string) {
		inst := s.loadInstanceForRender(ctx, currentID, instanceMap, idToRef)
		if inst == nil || len(inst.Dependencies) == 0 {
			return
		}

		var deps []model.ComponentDependency
		if err := json.Unmarshal(inst.Dependencies, &deps); err != nil {
			if s.logger != nil {
				s.logger.Warn("Failed to parse component dependencies for render data",
					zap.String("component_id", currentID),
					zap.Error(err),
				)
			}
			return
		}

		for _, dep := range deps {
			ref, depInst := s.resolveDependencyRefAndInstance(ctx, dep, instanceMap, idToRef)
			if ref == "" || depInst == nil || visited[ref] {
				continue
			}
			visited[ref] = true
			if depData, ok := componentRenderData(depInst); ok {
				renderData[ref] = depData
			}
			if depInst.ComponentID != "" {
				walk(depInst.ComponentID)
			}
		}
	}

	walk(componentID)
	return renderData
}

func (s *Service) loadInstanceForRender(
	ctx context.Context,
	componentID string,
	instanceMap map[string]*model.ComponentInstance,
	idToRef map[string]string,
) *model.ComponentInstance {
	if componentID == "" {
		return nil
	}
	if inst, ok := instanceMap[componentID]; ok && inst != nil {
		return inst
	}
	if s.componentStore == nil {
		return nil
	}
	inst, err := s.componentStore.GetByComponentID(ctx, componentID)
	if err != nil || inst == nil {
		if err != nil && s.logger != nil {
			s.logger.Warn("Failed to load dependency component for render context",
				zap.String("component_id", componentID),
				zap.Error(err),
			)
		}
		return nil
	}
	instanceMap[componentID] = inst
	idToRef[componentID] = componentNamespace(inst)
	return inst
}

func (s *Service) resolveDependencyRefAndInstance(
	ctx context.Context,
	dep model.ComponentDependency,
	instanceMap map[string]*model.ComponentInstance,
	idToRef map[string]string,
) (string, *model.ComponentInstance) {
	depInst := s.loadInstanceForRender(ctx, dep.ComponentID, instanceMap, idToRef)
	if depInst != nil {
		ref := componentNamespace(depInst)
		if ref == "" {
			ref = idToRef[dep.ComponentID]
		}
		if ref != "" {
			return ref, depInst
		}
	}

	legacyRef := strings.TrimSpace(dep.ComponentRef)
	if legacyRef == "" {
		return "", depInst
	}
	for _, inst := range instanceMap {
		if componentNamespace(inst) == legacyRef {
			return legacyRef, inst
		}
	}
	return legacyRef, depInst
}

func componentRenderData(inst *model.ComponentInstance) (map[string]any, bool) {
	if inst == nil {
		return nil, false
	}

	data := make(map[string]any)
	baseConfig := inst.InputConfig
	if len(baseConfig) == 0 {
		baseConfig = inst.DesiredConfig
	}
	if len(baseConfig) > 0 {
		baseMap, err := jsonToMap(baseConfig)
		if err == nil {
			for k, v := range baseMap {
				data[k] = v
			}
		}
	}
	if len(inst.OutputValues) > 0 {
		outputMap, err := jsonToMap(inst.OutputValues)
		if err == nil {
			for k, v := range outputMap {
				data[k] = v
			}
		}
	}
	if len(data) == 0 {
		return nil, false
	}
	return data, true
}

func componentNamespace(inst *model.ComponentInstance) string {
	if inst == nil {
		return ""
	}
	return strings.TrimSpace(inst.Name)
}

// resolvePluginService reads the plugin service name from the component instance metadata.
// Templates write metadata["source"] = "platform-plugin" at registration time.
func resolvePluginService(inst *model.ComponentInstance) string {
	if len(inst.Metadata) > 0 {
		var meta map[string]any
		if err := json.Unmarshal(inst.Metadata, &meta); err == nil {
			if src, ok := meta["source"].(string); ok && src != "" {
				return src
			}
		}
	}
	return "platform-plugin"
}

// jsonToMap parses model.JSON into map[string]any.
func jsonToMap(data model.JSON) (map[string]any, error) {
	if len(data) == 0 {
		return make(map[string]any), nil
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// GetTask retrieves task details.
func (s *Service) GetTask(ctx context.Context, req *pb.GetTaskRequest) (*pb.GetTaskResponse, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if req == nil || req.TaskId == "" {
		return nil, fmt.Errorf("task_id is required")
	}

	if s.logger != nil {
		s.logger.Debug("Service.GetTask called", zap.String("task_id", req.TaskId))
	}

	taskResp, err := s.taskService.GetTask(ctx, &taskservice.GetTaskRequest{TaskID: req.TaskId})
	if err != nil {
		if s.logger != nil {
			s.logger.Error("Failed to get task", zap.String("task_id", req.TaskId), zap.Error(err))
		}
		return nil, fmt.Errorf("failed to get task: %w", err)
	}

	effectiveStatus := s.deriveTaskStatus(ctx, taskResp)

	pbTask := &pb.Task{
		TaskId:    taskResp.TaskID,
		Status:    effectiveStatus,
		CreatedAt: timestamppb.New(taskResp.CreatedAt),
		UpdatedAt: timestamppb.New(taskResp.UpdatedAt),
	}
	applyTaskFieldsFromVariables(pbTask, taskResp.Variables)

	if taskResp.CompletedAt != nil {
		pbTask.FinishedAt = timestamppb.New(*taskResp.CompletedAt)
	}

	if taskErr := s.buildTaskError(ctx, taskResp.TaskID, effectiveStatus); taskErr != nil {
		pbTask.Error = taskErr
	}

	if len(taskResp.Variables) > 0 {
		vars, err := structpb.NewStruct(taskResp.Variables)
		if err == nil {
			pbTask.InputParams = vars
		}
	}

	if len(taskResp.Output) > 0 {
		output, err := structpb.NewStruct(taskResp.Output)
		if err == nil {
			pbTask.OutputResult = output
		}
	}

	var pbSteps []*pb.TaskStep
	if req.IncludeSteps && !strings.EqualFold(taskResp.Status, "init") {
		stepsResp, err := s.taskService.GetTaskSteps(ctx, &taskservice.GetTaskStepsRequest{TaskID: taskResp.TaskID})
		if err != nil {
			if s.logger != nil {
				s.logger.Error("Failed to get task steps",
					zap.String("task_id", taskResp.TaskID),
					zap.Error(err),
				)
			}
			return nil, fmt.Errorf("failed to get task steps: %w", err)
		}
		pbSteps = taskStepsToProto(taskResp.TaskID, stepsResp.Steps, s.logger)
	}

	adjustedTaskResp := *taskResp
	adjustedTaskResp.Status = effectiveStatus
	s.dispatchWorkflowEndIfNeeded(ctx, &adjustedTaskResp)

	return &pb.GetTaskResponse{Task: pbTask, Steps: pbSteps}, nil
}

// deriveTaskStatus aligns stale workflow-level "running" status with task step facts.
// FastFlow may keep workflow status as "running" when steps have all completed and one failed.
func (s *Service) deriveTaskStatus(ctx context.Context, taskResp *taskservice.GetTaskResponse) string {
	if taskResp == nil {
		return ""
	}
	status := taskResp.Status
	if !strings.EqualFold(status, "running") || s == nil || s.taskService == nil || taskResp.TaskID == "" {
		return status
	}

	stepsResp, err := s.taskService.GetTaskSteps(ctx, &taskservice.GetTaskStepsRequest{TaskID: taskResp.TaskID})
	if err != nil {
		return status
	}
	return deriveTaskStatusFromSteps(status, stepsResp.Steps)
}

func deriveTaskStatusFromSteps(currentStatus string, steps []*taskservice.TaskStepInfo) string {
	if !strings.EqualFold(currentStatus, "running") || len(steps) == 0 {
		return currentStatus
	}

	allTerminal := true
	hasFailed := false
	for _, step := range steps {
		if step == nil {
			continue
		}
		if strings.EqualFold(step.Status, model.StatusFailed) {
			hasFailed = true
		}
		if !isStepTerminalForDerive(step.Status) {
			allTerminal = false
		}
	}

	if allTerminal && hasFailed {
		return model.StatusFailed
	}
	return currentStatus
}

// isStepTerminalForDerive determines whether a step status is terminal
// for the purpose of deriving the overall task status.
// "init" is treated as terminal because in a running workflow it represents
// a virtual root node whose status may not be updated by FastFlow after
// other branches fail.
func isStepTerminalForDerive(status string) bool {
	switch status {
	case "success", model.StatusFailed, "finished", "rolledBack", "canceled", "init":
		return true
	default:
		return false
	}
}

// ListTasks lists tasks.
// Request: page, page_size default to 1 and 20.
// Response: tasks, total, page, page_size must all be set per proto.
func (s *Service) ListTasks(ctx context.Context, req *pb.ListTasksRequest) (*pb.ListTasksResponse, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if req == nil {
		return nil, fmt.Errorf("ListTasksRequest is required")
	}

	page := req.Page
	if page <= 0 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}

	if s.logger != nil {
		s.logger.Debug("ListTasks",
			zap.String("environment_id", req.EnvironmentId),
			zap.String("status", req.Status),
			zap.Int32("page", page),
			zap.Int32("page_size", pageSize),
		)
	}

	// TODO: Implement actual task listing via FastFlow workflow list or store when API is available.
	// FastFlow currently exposes GetWorkflowInstanceByID / GetTaskList(by WorkflowID) but no list-by-space.
	// For now return empty list with correct pagination fields.
	return &pb.ListTasksResponse{
		Tasks:    []*pb.Task{},
		Total:    0,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// StartTask starts a task that was created with CreateTask (workflow in "init" state).
func (s *Service) StartTask(ctx context.Context, req *pb.StartTaskRequest) error {
	if err := s.ensureReady(); err != nil {
		return err
	}
	if req == nil || req.TaskId == "" {
		return fmt.Errorf("task_id is required")
	}
	return s.taskService.StartTask(ctx, &taskservice.StartTaskRequest{TaskID: req.TaskId})
}

// CancelTask cancels a running or pending task.
func (s *Service) CancelTask(ctx context.Context, req *pb.CancelTaskRequest) error {
	if err := s.ensureReady(); err != nil {
		return err
	}
	if req == nil || req.TaskId == "" {
		return fmt.Errorf("task_id is required")
	}
	return s.taskService.CancelTask(ctx, &taskservice.CancelTaskRequest{TaskID: req.TaskId})
}

// PauseTask blocks (pauses) a running task.
func (s *Service) PauseTask(ctx context.Context, req *pb.PauseTaskRequest) error {
	if err := s.ensureReady(); err != nil {
		return err
	}
	if req == nil || req.TaskId == "" {
		return fmt.Errorf("task_id is required")
	}
	return s.taskService.PauseTask(ctx, &taskservice.PauseTaskRequest{TaskID: req.TaskId})
}

// ResumeTask resumes a blocked (paused) task.
func (s *Service) ResumeTask(ctx context.Context, req *pb.ResumeTaskRequest) error {
	if err := s.ensureReady(); err != nil {
		return err
	}
	if req == nil || req.TaskId == "" {
		return fmt.Errorf("task_id is required")
	}
	return s.taskService.ResumeTask(ctx, &taskservice.ResumeTaskRequest{TaskID: req.TaskId})
}

// RetryTask retries a failed task (same task_id, FastFlow RetryWorkflow).
func (s *Service) RetryTask(ctx context.Context, req *pb.RetryTaskRequest) (*pb.RetryTaskResponse, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if req == nil || req.TaskId == "" {
		return nil, fmt.Errorf("task_id is required")
	}
	if err := s.taskService.RetryTask(ctx, &taskservice.RetryTaskRequest{TaskID: req.TaskId}); err != nil {
		return nil, err
	}
	return &pb.RetryTaskResponse{
		NewTaskId: req.TaskId,
	}, nil
}

// RollbackTask rolls back a task.
func (s *Service) RollbackTask(ctx context.Context, req *pb.RollbackTaskRequest) (*pb.RollbackTaskResponse, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if req == nil || req.TaskId == "" {
		return nil, fmt.Errorf("task_id is required")
	}
	if err := s.taskService.RollbackTask(ctx, &taskservice.RollbackTaskRequest{TaskID: req.TaskId}); err != nil {
		return nil, err
	}
	getResp, err := s.taskService.GetTask(ctx, &taskservice.GetTaskRequest{TaskID: req.TaskId})
	if err != nil {
		return &pb.RollbackTaskResponse{
			RollbackTask: &pb.Task{TaskId: req.TaskId, Status: "rollback"},
		}, nil
	}
	pbTask := &pb.Task{
		TaskId: getResp.TaskID,
		Status: getResp.Status,
	}
	if getResp.Output != nil {
		if out, err := structpb.NewStruct(getResp.Output); err == nil {
			pbTask.OutputResult = out
		}
	}
	if getResp.CompletedAt != nil {
		pbTask.FinishedAt = timestamppb.New(*getResp.CompletedAt)
	}
	return &pb.RollbackTaskResponse{
		RollbackTask: pbTask,
	}, nil
}

// ==================== Helper Functions ====================

// protoStructToMap converts proto Struct to map[string]any.
func protoStructToMap(s *structpb.Struct) map[string]any {
	if s == nil {
		return nil
	}
	return s.AsMap()
}

func taskStepsToProto(taskID string, steps []*taskservice.TaskStepInfo, logger *zap.Logger) []*pb.TaskStep {
	if len(steps) == 0 {
		return nil
	}

	levels := deriveStepLevels(steps)
	sequences := deriveStepSequences(steps, levels)
	result := make([]*pb.TaskStep, 0, len(steps))
	for _, step := range steps {
		if step == nil {
			continue
		}

		pbStep := &pb.TaskStep{
			Id:       step.InstanceID,
			StepId:   step.StepID,
			TaskId:   taskID,
			Name:     deriveStepDisplayName(step),
			Action:   stringFromMap(step.Input, "action"),
			Status:   step.Status,
			Level:    int32(levels[step.StepID]),
			Sequence: int32(sequences[step.StepID]),
		}
		pbStep.Target = deriveStepTarget(step)

		if len(step.Input) > 0 {
			input, err := structpb.NewStruct(step.Input)
			if err != nil {
				if logger != nil {
					logger.Warn("Failed to convert task step input to protobuf struct",
						zap.String("task_id", taskID),
						zap.String("step_id", step.StepID),
						zap.String("step_instance_id", step.InstanceID),
						zap.Error(err),
					)
				}
			} else {
				pbStep.InputParams = input
			}
		}

		if step.StartedAt != nil {
			pbStep.StartedAt = timestamppb.New(*step.StartedAt)
		}
		if step.CompletedAt != nil {
			pbStep.FinishedAt = timestamppb.New(*step.CompletedAt)
		}

		if strings.EqualFold(step.Status, model.StatusFailed) {
			msg := strings.TrimSpace(step.Error)
			if msg != "" {
				pbStep.Error = &pb.StepError{Message: msg}
			}
		}

		if len(step.Output) > 0 {
			output, err := structpb.NewStruct(step.Output)
			if err != nil {
				if logger != nil {
					logger.Warn("Failed to convert task step output to protobuf struct",
						zap.String("task_id", taskID),
						zap.String("step_id", step.StepID),
						zap.String("step_instance_id", step.InstanceID),
						zap.Error(err),
					)
				}
			} else {
				pbStep.OutputResult = output
			}
		}

		result = append(result, pbStep)
	}

	if len(result) == 0 {
		return nil
	}
	return result
}

func deriveStepDisplayName(step *taskservice.TaskStepInfo) string {
	if step == nil {
		return ""
	}
	if name := stringFromMap(step.Input, "component_ref"); name != "" {
		return name
	}
	if name := stringFromMap(step.Input, "instance_id"); name != "" {
		return name
	}
	return step.StepID
}

func deriveStepTarget(step *taskservice.TaskStepInfo) *pb.StepTarget {
	if step == nil {
		return nil
	}

	componentID := stringFromMap(step.Input, "component_id")
	componentType := stringFromMap(step.Input, "component_type")
	componentRef := stringFromMap(step.Input, "component_ref")
	provider := stringFromMap(step.Input, "provider_type")
	if provider == "" {
		provider = stringFromMap(step.Input, "plugin_service")
	}

	if componentID == "" && componentType == "" && componentRef == "" && provider == "" {
		return nil
	}

	return &pb.StepTarget{
		Type:     "component",
		Id:       componentID,
		Name:     componentRef,
		Provider: provider,
	}
}

func deriveStepLevels(steps []*taskservice.TaskStepInfo) map[string]int {
	levels := make(map[string]int, len(steps))
	stepMap := make(map[string]*taskservice.TaskStepInfo, len(steps))
	for _, step := range steps {
		if step == nil || step.StepID == "" {
			continue
		}
		stepMap[step.StepID] = step
	}

	visiting := make(map[string]bool, len(stepMap))
	var dfs func(stepID string) int
	dfs = func(stepID string) int {
		if level, ok := levels[stepID]; ok {
			return level
		}
		if visiting[stepID] {
			return 0
		}
		visiting[stepID] = true
		defer delete(visiting, stepID)

		step := stepMap[stepID]
		if step == nil {
			return 0
		}

		maxLevel := 0
		for _, dep := range dependencyStepIDs(step.Input) {
			if _, ok := stepMap[dep]; !ok {
				continue
			}
			depLevel := dfs(dep) + 1
			if depLevel > maxLevel {
				maxLevel = depLevel
			}
		}
		levels[stepID] = maxLevel
		return maxLevel
	}

	for stepID := range stepMap {
		dfs(stepID)
	}
	return levels
}

func deriveStepSequences(steps []*taskservice.TaskStepInfo, levels map[string]int) map[string]int {
	sequences := make(map[string]int, len(steps))
	type indexedStep struct {
		step  *taskservice.TaskStepInfo
		index int
		level int
	}

	ordered := make([]indexedStep, 0, len(steps))
	for idx, step := range steps {
		if step == nil || step.StepID == "" {
			continue
		}
		ordered = append(ordered, indexedStep{
			step:  step,
			index: idx,
			level: levels[step.StepID],
		})
	}

	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].level != ordered[j].level {
			return ordered[i].level < ordered[j].level
		}
		return ordered[i].index < ordered[j].index
	})

	for seq, item := range ordered {
		sequences[item.step.StepID] = seq
	}
	return sequences
}

func dependencyStepIDs(input map[string]any) []string {
	if len(input) == 0 {
		return nil
	}
	raw, ok := input["dependencies"]
	if !ok || raw == nil {
		return nil
	}
	switch deps := raw.(type) {
	case []string:
		out := make([]string, 0, len(deps))
		for _, dep := range deps {
			dep = strings.TrimSpace(dep)
			if dep != "" {
				out = append(out, dep)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(deps))
		for _, dep := range deps {
			if s := stringFromAny(dep); strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func stringFromMap(m map[string]any, key string) string {
	if len(m) == 0 {
		return ""
	}
	return stringFromAny(m[key])
}

func applyTaskFieldsFromVariables(task *pb.Task, vars map[string]any) {
	if task == nil || len(vars) == 0 {
		return
	}
	task.SpaceId = stringFromAny(vars["space_id"])
	task.Type = stringFromAny(vars["task_type"])
}

func stringFromAny(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case fmt.Stringer:
		return x.String()
	default:
		return ""
	}
}

// buildTaskError extracts task-level error details from failed task steps.
func (s *Service) buildTaskError(ctx context.Context, taskID, status string) *pb.TaskError {
	if !strings.EqualFold(status, model.StatusFailed) || taskID == "" || s == nil || s.taskService == nil {
		return nil
	}

	stepsResp, err := s.taskService.GetTaskSteps(ctx, &taskservice.GetTaskStepsRequest{TaskID: taskID})
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("Failed to query task steps for task error",
				zap.String("task_id", taskID),
				zap.Error(err),
			)
		}
		return nil
	}

	return taskErrorFromSteps(status, stepsResp.Steps)
}

// taskErrorFromSteps converts failed step detail to task-level error.
func taskErrorFromSteps(status string, steps []*taskservice.TaskStepInfo) *pb.TaskError {
	if !strings.EqualFold(status, model.StatusFailed) {
		return nil
	}

	for _, step := range steps {
		if step == nil || !strings.EqualFold(step.Status, model.StatusFailed) {
			continue
		}
		msg := strings.TrimSpace(step.Error)
		if msg == "" {
			continue
		}
		return &pb.TaskError{
			Code:         "TASK_FAILED",
			Message:      msg,
			FailedStepId: step.StepID,
		}
	}

	return nil
}

// dispatchWorkflowEndIfNeeded triggers workflow-end callback once when task reaches terminal status.
func (s *Service) dispatchWorkflowEndIfNeeded(ctx context.Context, taskResp *taskservice.GetTaskResponse) {
	if s == nil || taskResp == nil || s.onWorkflowEnd == nil {
		return
	}
	if !isTerminalTaskStatus(taskResp.Status) {
		return
	}

	taskType := ""
	if taskResp.Variables != nil {
		if v, ok := taskResp.Variables["task_type"]; ok && v != nil {
			taskType = fmt.Sprint(v)
		}
	}

	if s.taskMetadataStore != nil {
		row, err := s.taskMetadataStore.GetByTaskID(ctx, taskResp.TaskID)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("GetTask workflow-end: task_engine_metadata query failed; using in-memory dedupe only",
					zap.String("task_id", taskResp.TaskID),
					zap.Error(err),
				)
			}
		} else if row != nil {
			_, err := fastflowdev.NotifyWorkflowEndIfUnclaimed(
				ctx,
				s.taskMetadataStore,
				row.ProjectID,
				row.TaskID,
				func(taskID, tt, st, reason string, vars map[string]any) {
					s.onWorkflowEnd(taskID, tt, st, reason, fastflowdev.VarsAnyToInterface(vars))
				},
				taskType,
				taskResp.Status,
				"",
				taskResp.Variables,
			)
			if err != nil {
				if s.logger != nil {
					s.logger.Warn("GetTask workflow-end: TryClaimCallbackNotified failed",
						zap.String("task_id", taskResp.TaskID),
						zap.Error(err),
					)
				}
				return
			}
			return
		}
	}

	if _, loaded := s.notifiedWorkflowIDs.LoadOrStore(taskResp.TaskID, true); loaded {
		return
	}

	s.onWorkflowEnd(taskResp.TaskID, taskType, taskResp.Status, "", fastflowdev.VarsAnyToInterface(taskResp.Variables))
}

func isTerminalTaskStatus(status string) bool {
	switch status {
	case "success", model.StatusFailed, "finished", "rolledBack", "canceled":
		return true
	default:
		return false
	}
}
