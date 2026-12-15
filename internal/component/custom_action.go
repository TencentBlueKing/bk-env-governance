package component

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/customaction"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// taskTypeComponentAction 是自定义动作任务的类型；任务层不为该类型注册环境回调。
const taskTypeComponentAction = "component_action"

// outputKeyActiveAction 是组件 OutputValues 中记录当前进行中自定义动作的保留键。
const outputKeyActiveAction = "_active_action"

const stepTimeoutSlackSeconds int32 = customaction.DefaultStepTimeoutSlackSeconds

// ExecuteAction 触发组件模板声明的自定义动作：校验通过后创建并启动单步操作任务，返回任务 ID。
// 鉴权由中间件按 spaceId 校验 component:operate，此处再校验组件归属该空间。
// 组件解析成功后的触发结果（含校验拒绝）均记录审计。
func (s *Service) ExecuteAction(
	ctx context.Context,
	req *pb.ExecuteActionRequest,
) (resp *pb.ExecuteActionResponse, retErr error) {
	if req.SpaceId == "" {
		return nil, ErrSpaceRequired
	}
	if req.ComponentId == "" {
		return nil, ErrInvalidID
	}
	if req.ActionName == "" {
		return nil, ErrActionNameRequired
	}

	instance, err := s.resolveInstanceInSpace(ctx, req.ComponentId, req.SpaceId)
	if err != nil {
		return nil, err
	}
	defer func() { s.recordActionAudit(ctx, instance, req.ActionName, req.GetInputParams(), resp, retErr) }()

	action, err := s.findCustomAction(ctx, instance, req.ActionName)
	if err != nil {
		return nil, err
	}
	paramsMap, err := validateActionInputParams(action, req.GetInputParams())
	if err != nil {
		return nil, err
	}
	if err := s.validateCustomActionConfigSetRef(ctx, instance, paramsMap); err != nil {
		return nil, err
	}
	if err := s.ensureEnvironmentReadyForOperation(ctx, instance); err != nil {
		return nil, err
	}
	if s.taskClient == nil {
		return nil, status.Error(codes.Internal, "task client is not configured")
	}
	if err := s.checkActionApplicable(ctx, instance, action); err != nil {
		return nil, err
	}

	taskID, err := s.startComponentActionTask(ctx, instance, action, req.GetInputParams(), paramsMap)
	if err != nil {
		return nil, fmt.Errorf("failed to execute component action: %w", err)
	}
	s.recordActiveAction(ctx, instance, action.GetName(), taskID)
	return &pb.ExecuteActionResponse{Success: true, TaskId: taskID}, nil
}

// listTemplateCustomActions 读取组件实例类型声明的全部自定义动作。
func (s *Service) listTemplateCustomActions(
	ctx context.Context,
	instance *model.ComponentInstance,
) ([]*pb.CustomAction, error) {
	template, err := s.templateStore.GetByTemplateID(ctx, instance.TemplateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get template: %w", err)
	}
	if template == nil {
		return nil, ErrTemplateNotFound
	}
	return customaction.ListInTemplate(template, instance.InstanceType)
}

// findCustomAction 在组件实例类型的生命周期中查找自定义动作声明。
func (s *Service) findCustomAction(
	ctx context.Context,
	instance *model.ComponentInstance,
	name string,
) (*pb.CustomAction, error) {
	template, err := s.templateStore.GetByTemplateID(ctx, instance.TemplateID)
	if err != nil {
		return nil, fmt.Errorf("failed to get template: %w", err)
	}
	if template == nil {
		return nil, ErrTemplateNotFound
	}
	action, err := customaction.FindInTemplate(template, instance.InstanceType, name)
	if err != nil {
		if errors.Is(err, customaction.ErrActionNotDeclared) {
			return nil, fmt.Errorf("%w: %s", ErrActionNotDeclared, name)
		}
		return nil, err
	}
	return action, nil
}

func validateActionInputParams(action *pb.CustomAction, inputParams *structpb.Struct) (map[string]any, error) {
	paramsMap, err := customaction.ValidateInputParams(action, inputParams)
	if err != nil {
		switch {
		case errors.Is(err, customaction.ErrActionParamsNotSupported):
			return nil, ErrActionParamsNotSupported
		case errors.Is(err, customaction.ErrActionParamsInvalid):
			detail := strings.TrimPrefix(err.Error(), customaction.ErrActionParamsInvalid.Error()+": ")
			return nil, fmt.Errorf("%w: %s", ErrActionParamsInvalid, detail)
		default:
			return nil, err
		}
	}
	return paramsMap, nil
}

func (s *Service) validateCustomActionConfigSetRef(
	ctx context.Context,
	instance *model.ComponentInstance,
	paramsMap map[string]any,
) error {
	if len(paramsMap) == 0 || s.configSetSource == nil {
		return nil
	}
	csName, _ := paramsMap["configset"].(string)
	fileName, _ := paramsMap["file"].(string)
	csName = strings.TrimSpace(csName)
	fileName = strings.TrimSpace(fileName)
	if csName == "" || fileName == "" {
		return nil
	}
	cs, ver, err := s.configSetSource.GetVersion(ctx, instance.SpaceID, csName, 0)
	if err != nil {
		return fmt.Errorf("读取配置集 %s 失败: %w", csName, err)
	}
	if cs == nil || ver == nil {
		return fmt.Errorf("%w: 当前空间不存在配置集 %s", ErrActionParamsInvalid, csName)
	}
	if _, ok := ver.Files.Find(fileName); !ok {
		return fmt.Errorf("%w: 配置集 %s 中不存在文件 %s", ErrActionParamsInvalid, csName, fileName)
	}
	return nil
}

// checkActionApplicable 校验组件状态在动作允许范围内、输出状态不处于进行中、且无进行中的自定义动作任务。
// 仅当输出显式含 status 对象时才校验 status.ready/phase（兼容无 status 字段的动态应用）；
// status.phase=failed 时放行以便重试恢复。
func (s *Service) checkActionApplicable(
	ctx context.Context,
	instance *model.ComponentInstance,
	action *pb.CustomAction,
) error {
	if err := customaction.ValidateApplicable(instance, action); err != nil {
		if errors.Is(err, customaction.ErrActionNotApplicable) {
			detail := strings.TrimPrefix(err.Error(), customaction.ErrActionNotApplicable.Error()+": ")
			return fmt.Errorf("%w: %s", ErrActionNotApplicable, detail)
		}
		return err
	}
	var rawOutput map[string]any
	if err := json.Unmarshal(instance.OutputValues, &rawOutput); err != nil {
		return fmt.Errorf("failed to parse output_values: %w", err)
	}
	if activeMap, ok := rawOutput[outputKeyActiveAction].(map[string]any); ok {
		activeTaskID, _ := activeMap["task_id"].(string)
		if activeTaskID != "" && s.taskClient != nil {
			resp, err := s.taskClient.GetTask(ctx, &taskpb.GetTaskRequest{TaskId: activeTaskID})
			if err == nil && resp.GetTask() != nil {
				st := strings.ToLower(resp.GetTask().GetStatus())
				if st == "pending" || st == "running" {
					return fmt.Errorf("%w: 组件已有进行中的自定义动作（任务 %s），请等待完成后再触发",
						ErrActionNotApplicable, activeTaskID)
				}
			}
		}
	}
	return nil
}

func (s *Service) recordActiveAction(
	ctx context.Context,
	instance *model.ComponentInstance,
	actionName string,
	taskID string,
) {
	if s.instanceStore == nil || instance == nil || taskID == "" {
		return
	}
	merged := map[string]any{}
	if len(instance.OutputValues) > 0 {
		_ = json.Unmarshal(instance.OutputValues, &merged)
	}
	merged[outputKeyActiveAction] = map[string]any{
		"task_id":    taskID,
		"action":     actionName,
		"started_at": time.Now().UTC().Format(time.RFC3339),
	}
	encoded, err := json.Marshal(merged)
	if err != nil {
		return
	}
	_ = s.instanceStore.UpdateOutputValues(ctx, instance.ID, model.JSON(encoded))
}

// componentActionTaskVars 构造操作任务的 variables，与环境部署任务一致：
// space_id 供任务详情展示归属，bk_biz_id / environment_id / bcs_project_code 注入插件执行上下文，均仅在有值时写入。
// component_action 类型不注册环境回调，写入 environment_id 不会改动环境状态。
func (s *Service) componentActionTaskVars(ctx context.Context, instance *model.ComponentInstance) map[string]any {
	vars := map[string]any{"space_id": instance.SpaceID}
	if s.spaceStore != nil {
		if sp, _ := s.spaceStore.GetBySpaceID(ctx, instance.SpaceID); sp != nil && sp.BkBizID != nil {
			vars["bk_biz_id"] = fmt.Sprintf("%d", *sp.BkBizID)
		}
	}
	if s.envStore != nil && instance.EnvironmentID != nil {
		if env, _ := s.envStore.Get(ctx, *instance.EnvironmentID); env != nil {
			vars["environment_id"] = env.EnvironmentID
			if env.BcsProjectCode != "" {
				vars["bcs_project_code"] = env.BcsProjectCode
			}
		}
	}
	return vars
}

func (s *Service) recordActionAudit(
	ctx context.Context,
	instance *model.ComponentInstance,
	actionName string,
	inputParams *structpb.Struct,
	resp *pb.ExecuteActionResponse,
	err error,
) {
	meta := map[string]interface{}{"action": actionName}
	if inputParams != nil {
		pm := inputParams.AsMap()
		if cs, ok := pm["configset"].(string); ok && cs != "" {
			meta["configset"] = cs
		}
		if f, ok := pm["file"].(string); ok && f != "" {
			meta["file"] = f
		}
		if ips, ok := pm["target_ips"]; ok {
			meta["target_ips"] = ips
		}
	}
	opts := audithelper.RecordOptions{
		SpaceID:      instance.SpaceID,
		Category:     audithelper.CategoryComponent,
		Action:       audithelper.ActionExecute,
		ResourceType: audithelper.ResourceTypeComponent,
		ResourceID:   instance.ComponentID,
		ResourceName: instance.Name,
		Metadata:     maps.Clone(meta),
	}
	if instance.EnvironmentID != nil {
		opts.Labels = map[string]string{audithelper.LabelEnvironmentID: fmt.Sprint(*instance.EnvironmentID)}
	}
	if err != nil {
		s.auditHelper.RecordFailure(ctx, opts, err, nil, nil)
		return
	}
	if opts.Labels == nil {
		opts.Labels = map[string]string{}
	}
	opts.Labels[audithelper.LabelTaskID] = resp.GetTaskId()
	s.auditHelper.RecordSuccess(ctx, opts, nil, nil)
}

func resolveOperationTaskTimeout(action *pb.CustomAction, paramsMap map[string]any) int32 {
	return customaction.ResolveTaskTimeout(action, paramsMap, stepTimeoutSlackSeconds)
}

// startComponentActionTask 创建并启动执行自定义动作的单步任务。
func (s *Service) startComponentActionTask(
	ctx context.Context,
	instance *model.ComponentInstance,
	action *pb.CustomAction,
	inputParams *structpb.Struct,
	paramsMap map[string]any,
) (string, error) {
	variables, err := structpb.NewStruct(s.componentActionTaskVars(ctx, instance))
	if err != nil {
		return "", fmt.Errorf("failed to build task variables: %w", err)
	}
	createResp, err := s.taskClient.CreateTask(ctx, &taskpb.CreateTaskRequest{
		Name:        fmt.Sprintf("component-action-%s-%s", action.GetName(), instance.ComponentID),
		Description: fmt.Sprintf("Execute action %s on component %s", action.GetName(), instance.Name),
		Type:        taskTypeComponentAction,
		Variables:   variables,
		Steps: []*taskpb.TaskStepSpec{{
			ActionType:     "component_instance",
			ResourceId:     instance.ComponentID,
			Operation:      action.GetName(),
			TimeoutSeconds: resolveOperationTaskTimeout(action, paramsMap),
			ActionParams:   inputParams,
		}},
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
