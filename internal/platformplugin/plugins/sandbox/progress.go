package sandbox

import (
	"context"
	"fmt"
	"strconv"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func failedOperation(mode string, err error, items []unstructured.Unstructured) *plugin.ExecuteComponentResponse {
	response := deletingResponse(items)
	response.Success, response.ComponentPhase = false, phaseFailed
	out := response.Output.(map[string]any)
	out["sandbox_operation"] = mode
	out["status"] = map[string]any{"ready": false, "phase": phaseFailed, "message": err.Error()}
	return response
}

func deletingResponse(items []unstructured.Unstructured) *plugin.ExecuteComponentResponse {
	hosts := make([]any, 0, len(items))
	for i := range items {
		state, _ := loadDelivery(&items[i])
		hosts = append(hosts, map[string]any{"name": items[i].GetName(), "ip": state.IP,
			"asset_id": state.AssetID, "status": state.Stage, "ready": false, "agent_status": agentStatus(state.Stage),
			"task_id": state.TaskID, "task_url": state.TaskURL})
	}
	return &plugin.ExecuteComponentResponse{Success: true, ComponentPhase: "Deleting", Output: map[string]any{
		"sandbox_operation": modeDelete, "hosts": hosts, "status": map[string]any{
			"ready": false, "phase": "Deleting", "message": "等待沙箱资产及资源回收"}}}
}

func agentStatus(stage string) string {
	switch stage {
	case stageInstalling:
		return agentInstalling
	case stageReady:
		return agentInstalled
	case stageSopsFailed:
		return agentFailed
	default:
		return agentPending
	}
}

func isValidationError(err error) bool {
	return types.GetErrorCode(err) == types.ErrCodeValidationError
}

// runManaged 推进各实例的交付或回收（advance=false 时只读），再按资源与交付状态聚合输出。
func (p *sandboxPlugin) runManaged(
	ctx context.Context, c *clients, t *target, cfg *managedConfig, advance bool,
) (any, error) {
	items, err := listComponentInstances(ctx, c, t)
	if err != nil {
		return nil, err
	}
	resetMsg := ""
	if advance {
		if resetMsg, err = p.advanceResets(ctx, c, t, cfg, items); err != nil {
			if isValidationError(err) {
				return failedOperation(modeDeliver, err, items), nil
			}
			return nil, err
		}
		// advanceResets 已把进度写回 items；重置中的实例下方跳过，无需重新列出。
		for i := range items {
			state, err := loadDelivery(&items[i])
			if err != nil {
				return nil, err
			}
			switch state.Mode {
			case modeReset:
				continue
			case modeRecycle:
				err = p.advanceRecycle(ctx, c, t, &items[i], &state)
			default:
				err = p.advanceDelivery(ctx, c, t, cfg, &items[i], &state)
			}
			if err != nil {
				if isValidationError(err) {
					return failedOperation(modeDeliver, err, items), nil
				}
				return nil, err
			}
		}
		if items, err = listComponentInstances(ctx, c, t); err != nil {
			return nil, err
		}
	}
	obs := observeInstances(items, cfg.Replicas)
	ready := 0
	stage := phaseCreating
	pendingMsg := ""
	var bizID int64
	for i := range obs.Hosts {
		state, err := loadDelivery(&items[i])
		if err != nil {
			return nil, err
		}
		if id, err := strconv.ParseInt(state.BizID, 10, 64); err == nil && id > 0 && bizID == 0 {
			bizID = id
		}
		host := &obs.Hosts[i]
		host.AssetID, host.TaskID, host.TaskURL = state.AssetID, state.TaskID, state.TaskURL
		host.AgentStatus = agentStatus(state.Stage)
		if state.Mode == modeRecycle {
			host.Ready, host.Phase, stage = false, state.Stage, "Recycling"
			continue
		}
		if state.Mode == modeReset {
			host.Ready, host.Phase, stage = false, state.Stage, phaseResettingRootDisk
			host.AgentStatus = agentPending
			continue
		}
		if state.ExpandingDisks {
			host.Ready, host.Phase, stage = false, phaseExpandingDisks, phaseExpandingDisks
			if pendingMsg == "" {
				pendingMsg = fmt.Sprintf("正在等待底层云盘 PVC 扩容完成：%s", host.Name)
			}
			continue
		}
		if state.RestartFromPodUID != "" {
			host.Ready, host.Phase, stage = false, phaseRestarting, phaseRestarting
			if pendingMsg == "" {
				pendingMsg = fmt.Sprintf("正在等待实例重启就绪：%s", host.Name)
			}
			continue
		}
		if state.Stage == stageSopsFailed {
			obs.Phase, obs.Failed = phaseFailed, true
			obs.Message = fmt.Sprintf("沙箱交付失败（已自动重试 %d 次），请核查标准运维任务", state.Retries)
		}
		resourceReady := host.Ready
		host.Ready = resourceReady && state.Stage == stageReady
		if host.Ready {
			ready++
		} else if state.Stage != "" && resourceReady {
			stage, host.Phase = state.Stage, state.Stage
		}
	}
	obs.Ready = !obs.Failed && len(items) == cfg.Replicas && ready == cfg.Replicas && resetMsg == ""
	if advance && obs.Ready {
		if err := cleanupPackageVolumes(ctx, c, t, cfg.Volumes); err != nil {
			return nil, err
		}
		clean, err := packageVolumesClean(ctx, c, t, cfg.Volumes)
		if err != nil {
			return nil, err
		}
		if !clean {
			obs.Ready, stage = false, "CleaningVolumes"
		}
	}
	if !obs.Failed {
		obs.Phase = stage
		obs.Message = fmt.Sprintf("沙箱交付完成 %d/%d", ready, cfg.Replicas)
		if pendingMsg != "" {
			obs.Message = pendingMsg
		}
		if resetMsg != "" {
			obs.Phase, obs.Message = phaseResettingRootDisk, resetMsg
		}
		if obs.Ready {
			obs.Phase = phaseRunning
		}
	}
	response := buildResponse(obs)
	out := response.Output.(map[string]any)
	out["sandbox_operation"] = modeDeliver
	// 交付业务：应用经 JOB 在沙箱上执行时作为作业所属业务（载体上下文 bk_biz_id）
	if bizID > 0 {
		out["bk_biz_id"] = bizID
	}
	return response, nil
}
