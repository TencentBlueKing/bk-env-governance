package environment

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/internal/envdag"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	"github.com/Tencent/bk-env-governance/pkg/server"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// WithAuthorizer 注入有序部署中组件动作的权限校验器。
func WithAuthorizer(authorizer auth.Authorizer) ServiceOption {
	return func(s *Service) { s.authorizer = authorizer }
}

func (s *Service) deployOrdered(
	ctx context.Context, req *pb.DeployEnvironmentRequest,
) (_ *pb.DeployEnvironmentResponse, retErr error) {
	if strings.TrimSpace(req.SpaceId) == "" {
		return nil, toGRPCError(ErrSpaceRequired)
	}
	if strings.TrimSpace(req.EnvironmentId) == "" {
		return nil, toGRPCError(ErrInvalidID)
	}
	if len(req.Changes) > 0 || len(req.ComponentIds) > 0 || req.IncludeDependencies || req.Force {
		return nil, status.Error(codes.InvalidArgument,
			"orderedSteps 不能与 changes、componentIds、includeDependencies 或 force 同时使用")
	}
	spaceID, err := s.resolveSpaceBusinessID(ctx, req.SpaceId)
	if err != nil {
		return nil, err
	}
	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get environment: %s", redact.SafeErrorMessage(err))
	}
	if env == nil {
		return nil, toGRPCError(ErrEnvironmentNotFound)
	}
	if env.SpaceID != spaceID {
		return nil, toGRPCError(ErrSpaceMismatch)
	}

	opts := makeEnvironmentAuditOptions(env.SpaceID, audithelper.ActionDeploy, env)
	before := environmentAuditSnapshot(env)
	var after any
	defer func() {
		if retErr != nil {
			s.auditHelper.RecordFailure(ctx, opts, retErr, before, after)
		} else {
			s.auditHelper.RecordSuccess(ctx, opts, before, after)
		}
	}()

	if !orderedDeployAllowed(env) {
		return nil, status.Errorf(codes.FailedPrecondition, "%v: 环境 %s 当前状态为 %s 或已有活跃任务，不允许有序部署",
			ErrCannotDeployState, env.EnvironmentID, env.Status)
	}
	plan, err := makeOrderedDeployPlan(req.OrderedSteps)
	if err != nil {
		return nil, err
	}
	if plan.hasOperation {
		if s.authorizer == nil {
			return nil, status.Error(codes.Internal, "component action authorizer is not configured")
		}
		if err := auth.Authorize(ctx, s.authorizer, env.SpaceID, auth.PermComponentOperate, "space", ""); err != nil {
			return nil, err
		}
	}
	if err := s.validateOrderedDeployComponents(ctx, env, plan); err != nil {
		return nil, err
	}
	taskID, err := s.createOrderedDeployTask(ctx, req, env, plan)
	if err != nil {
		return nil, err
	}
	opts.Labels = environmentAuditLabels(env.EnvironmentID, taskID, "")
	envCopy := *env
	fallbackStatus := env.Status
	active := model.ActiveTask{TaskID: taskID, TaskType: model.TaskTypeSync, CountDeployment: len(plan.deployAt) > 0}
	if err := s.acquireEnvironmentTask(ctx, &envCopy, model.StatusDeploying, active); err != nil {
		return nil, err
	}
	if err := s.startEnvironmentTask(ctx, &envCopy, taskID, fallbackStatus); err != nil {
		return nil, err
	}
	after = environmentAuditSnapshot(&envCopy)
	return &pb.DeployEnvironmentResponse{TaskId: taskID, Environment: EnvironmentToProto(&envCopy)}, nil
}

func orderedDeployAllowed(env *model.Environment) bool {
	if len(env.ActiveTasks) > 0 {
		return false
	}
	switch env.Status {
	case model.StatusRunning, model.StatusOutOfSync, model.StatusFailed:
		return true
	default:
		return false
	}
}

type orderedDeployPlan struct {
	steps        []*taskpb.TaskStepSpec
	componentIDs []string
	deployAt     map[string]int
	hasOperation bool
	summary      []any
}

func makeOrderedDeployPlan(items []*pb.OrderedDeployStep) (*orderedDeployPlan, error) {
	plan := &orderedDeployPlan{deployAt: make(map[string]int)}
	seen := make(map[string]bool)
	for i, item := range items {
		id := item.GetComponentId()
		if strings.TrimSpace(id) == "" {
			return nil, status.Errorf(codes.InvalidArgument, "orderedSteps[%d].componentId 必填", i)
		}
		if !seen[id] {
			seen[id] = true
			plan.componentIDs = append(plan.componentIDs, id)
		}
		operation := item.GetOperation()
		deploy := item.GetDeploy()
		if (operation == "") == (deploy == nil) || (operation != "" && strings.TrimSpace(operation) != operation) {
			return nil, status.Errorf(codes.InvalidArgument, "orderedSteps[%d] 必须且只能指定 operation 或 deploy", i)
		}
		if item.GetTimeoutSeconds() < 0 {
			return nil, status.Errorf(codes.InvalidArgument, "orderedSteps[%d].timeoutSeconds 不能为负数", i)
		}
		step := &taskpb.TaskStepSpec{
			ActionType: "component_instance", ResourceId: id, Operation: operation,
			ActionParams: item.GetActionParams(), TimeoutSeconds: item.GetTimeoutSeconds(),
		}
		summary := map[string]any{"component_id": id}
		if deploy == nil {
			plan.hasOperation = true
			summary["operation"] = operation
		} else {
			if item.GetActionParams() != nil {
				return nil, status.Errorf(codes.InvalidArgument, "orderedSteps[%d].actionParams 仅支持动作项", i)
			}
			if _, duplicate := plan.deployAt[id]; duplicate {
				return nil, status.Errorf(codes.InvalidArgument, "组件 %s 在同一计划中最多部署一次", id)
			}
			if expected := deploy.GetExpectedAction(); expected != "" && expected != "update" {
				return nil, status.Errorf(codes.InvalidArgument, "orderedSteps[%d].deploy.expectedAction 仅支持 update", i)
			}
			if deploy.GetExpectedSpecVersion() < 0 {
				return nil, status.Errorf(codes.InvalidArgument, "orderedSteps[%d].deploy.expectedSpecVersion 不能为负数", i)
			}
			step.ExpectedAction, step.ExpectedSpecVersion = "update", deploy.GetExpectedSpecVersion()
			plan.deployAt[id] = i
			summary["deploy"] = "update"
		}
		plan.steps = append(plan.steps, step)
		plan.summary = append(plan.summary, summary)
	}
	return plan, nil
}

func (s *Service) validateOrderedDeployComponents(
	ctx context.Context, env *model.Environment, plan *orderedDeployPlan,
) error {
	selected, err := s.componentInstanceStore.ListByComponentIDs(ctx, plan.componentIDs)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to query component instances: %s", redact.SafeErrorMessage(err))
	}
	byID := indexOrderedComponents(selected)
	for _, id := range plan.componentIDs {
		inst := byID[id]
		if inst == nil {
			return status.Errorf(codes.NotFound, "组件 %s 不存在", id)
		}
		if inst.SpaceID != env.SpaceID || inst.IsSpaceScoped() || inst.EnvironmentID == nil || *inst.EnvironmentID != env.ID {
			return status.Errorf(codes.InvalidArgument, "组件 %s 不属于环境 %s，禁止跨环境或空间级组件混编",
				inst.ComponentID, env.EnvironmentID)
		}
		if len(inst.InputConfig) == 0 || inst.IsPendingAdd() || inst.IsPendingRemove() {
			return status.Errorf(codes.FailedPrecondition, "组件 [%s] 必须已部署且不能待新增或待删除", inst.Name)
		}
		if _, deploy := plan.deployAt[id]; deploy && !inst.IsPendingConfigUpdate() &&
			(!inst.HasPendingChanges || inst.GetAfterHookPendingEvent() != model.HookEventAfterUpdate) {
			return status.Errorf(codes.FailedPrecondition, "组件 [%s] 没有待发布的更新", inst.Name)
		}
	}
	if err := s.validateSpaceScopedDependenciesReady(ctx, selected); err != nil {
		return err
	}
	if err := s.validateReferenceSourcesReady(ctx, selected); err != nil {
		return err
	}
	if len(plan.deployAt) == 0 {
		return nil
	}
	return s.validateOrderedDeployUpstreams(ctx, env, plan, byID)
}

func indexOrderedComponents(instances []*model.ComponentInstance) map[string]*model.ComponentInstance {
	byID := make(map[string]*model.ComponentInstance, len(instances))
	for _, inst := range instances {
		if inst != nil {
			byID[inst.ComponentID] = inst
		}
	}
	return byID
}

func (s *Service) validateOrderedDeployUpstreams(
	ctx context.Context, env *model.Environment, plan *orderedDeployPlan, byID map[string]*model.ComponentInstance,
) error {
	all, _, err := s.componentInstanceStore.ListByEnvironment(ctx, env.ID, &componentstore.ListOptions{
		Page: 1, PageSize: 10000,
	})
	if err != nil {
		return status.Errorf(codes.Internal, "failed to list component instances: %s", redact.SafeErrorMessage(err))
	}
	for _, inst := range all {
		if inst != nil && byID[inst.ComponentID] == nil {
			byID[inst.ComponentID] = inst
		}
	}
	// 保留待删除节点以识别指向它的配置引用；就绪校验仍使用原始实例状态。
	graphInstances := make([]*model.ComponentInstance, 0, len(byID))
	idByName := make(map[string]string, len(byID))
	expander := configsetref.NewInstanceExpander(s.configSetSource)
	for id, inst := range byID {
		graphInst := *inst
		if _, deploy := plan.deployAt[id]; !deploy {
			graphInst.HasPendingChanges, graphInst.DesiredConfig = false, nil
		} else {
			if inst.GetAfterHookPendingEvent() == model.HookEventAfterUpdate {
				graphInst.DesiredConfig = nil
			}
			expanded, err := expander.ExpandInstance(ctx, &graphInst)
			if err != nil {
				return status.Errorf(codes.FailedPrecondition, "%s", redact.SafeErrorMessage(err))
			}
			graphInst = *expanded.Instance
		}
		graphInstances = append(graphInstances, &graphInst)
		idByName[inst.Name] = id
	}
	graph := envdag.FromInstances(graphInstances)
	for i, step := range plan.steps {
		if step.Operation != "" {
			continue
		}
		visited := make(map[string]uint8)
		if err := s.checkOrderedUpstream(ctx, env, plan, byID, idByName, graph, step.ResourceId, i, visited); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) checkOrderedUpstream(
	ctx context.Context, env *model.Environment, plan *orderedDeployPlan,
	byID map[string]*model.ComponentInstance, idByName map[string]string, graph *envdag.Graph,
	id string, position int, visited map[string]uint8,
) error {
	if visited[id] == 1 {
		return status.Errorf(codes.FailedPrecondition, "组件 [%s] 的上游依赖存在循环", byID[id].Name)
	}
	if visited[id] == 2 {
		return nil
	}
	visited[id] = 1
	inst := byID[id]
	deps, err := inst.GetDependencies()
	if err != nil {
		return status.Errorf(codes.Internal, "%v: 组件 [%s] 依赖数据无法解析", ErrDependencyDataCorrupted, inst.Name)
	}
	upstreamIDs := make([]string, 0, len(deps))
	for _, dep := range deps {
		if dep.ComponentID == "" {
			return status.Errorf(codes.Internal, "%v: 组件 [%s] 存在空的依赖目标 ID", ErrDependencyDataCorrupted, inst.Name)
		}
		upstreamIDs = append(upstreamIDs, dep.ComponentID)
	}
	if inst.EnvironmentID != nil && *inst.EnvironmentID == env.ID {
		for _, name := range graph.Upstreams(inst.Name) {
			upstreamIDs = append(upstreamIDs, idByName[name])
		}
	}
	for _, upstreamID := range upstreamIDs {
		up := byID[upstreamID]
		if up == nil {
			up, err = s.componentInstanceStore.GetByComponentID(ctx, upstreamID)
			if err != nil {
				return status.Errorf(codes.Internal, "failed to load upstream component %s: %s",
					upstreamID, redact.SafeErrorMessage(err))
			}
			if up == nil {
				return status.Errorf(codes.FailedPrecondition, "组件 [%s] 需要先发布上游组件 [%s]", inst.Name, upstreamID)
			}
			byID[upstreamID] = up
		}
		if up.SpaceID != env.SpaceID || (!up.IsSpaceScoped() && (up.EnvironmentID == nil || *up.EnvironmentID != env.ID)) {
			return status.Errorf(codes.FailedPrecondition, "组件 [%s] 的依赖 [%s] 不属于当前环境或空间", inst.Name, up.Name)
		}
		if at, selected := plan.deployAt[upstreamID]; selected {
			if at >= position {
				return status.Errorf(codes.FailedPrecondition, "顺序与组件依赖冲突：[%s] 的上游组件 [%s] 必须先发布", inst.Name, up.Name)
			}
			// 已由前面的发布项独立检查过其上游。
			continue
		}
		if up.IsPendingAdd() || up.IsPendingRemove() || up.Status == model.StatusFailed ||
			len(up.InputConfig) == 0 || len(up.OutputValues) == 0 {
			return status.Errorf(codes.FailedPrecondition, "组件 [%s] 需要先发布上游组件 [%s]", inst.Name, up.Name)
		}
		if err := s.checkOrderedUpstream(ctx, env, plan, byID, idByName, graph, upstreamID, position, visited); err != nil {
			return err
		}
	}
	visited[id] = 2
	return nil
}

func (s *Service) createOrderedDeployTask(
	ctx context.Context, req *pb.DeployEnvironmentRequest, env *model.Environment, plan *orderedDeployPlan,
) (string, error) {
	if s.taskClient == nil {
		return "", status.Error(codes.Internal, "task client is not configured")
	}
	vars := withEnvironmentTaskMeta(s.environmentTaskVars(ctx, env), model.TaskTypeSync, model.StatusDeploying)
	vars["ordered_steps_summary"] = plan.summary
	taskVars, err := structpb.NewStruct(vars)
	if err != nil {
		return "", status.Errorf(codes.Internal, "failed to build task variables: %s", redact.SafeErrorMessage(err))
	}
	description := req.GetDeployMessage()
	if description == "" {
		description = fmt.Sprintf("环境 %s 有序部署（%d 步）", env.Name, len(plan.steps))
	}
	resp, err := s.taskClient.CreateTask(ctx, &taskpb.CreateTaskRequest{
		Name: "ordered-deploy-" + env.EnvironmentID, Description: description, Type: "component_instance",
		Steps: plan.steps, Variables: taskVars, Ordering: taskpb.TaskOrdering_TASK_ORDERING_SEQUENTIAL,
	})
	if err != nil {
		if code, desc := server.GRPCStatus(err); code != codes.Unknown && code != codes.OK {
			return "", status.Error(code, desc)
		}
		return "", status.Errorf(codes.Internal, "failed to create ordered deploy task: %s", redact.SafeErrorMessage(err))
	}
	if id := resp.GetTask().GetTaskId(); id != "" {
		return id, nil
	}
	return "", status.Error(codes.Internal, "task service did not return a task ID")
}
