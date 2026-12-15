// Package targetgroup 提供 CLB 目标组插件实现。
package targetgroup

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	targetGroupPhasePending = "pending"
	targetGroupPhaseRunning = "running"
	targetGroupPhaseFailed  = "failed"
)

// rsPortBatchLimit 是 HCM UpdateTargetGroupRSPort 的单次目标上限。
const rsPortBatchLimit = 20

type targetGroupPlugin struct {
	*plugin.BasePlugin
	hcmClient hcm.Client
	logger    *zap.Logger
}

// New 创建目标组插件实例。
func New(hcmClient hcm.Client, logger *zap.Logger) plugin.Plugin {
	tmpl := targetGroupTemplate()
	return &targetGroupPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeTargetGroup, tmpl),
		hcmClient:  hcmClient,
		logger:     logger,
	}
}

// Create 创建目标组，并在需要时同步 RS。
func (p *targetGroupPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.TargetGroupConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := validateTargetGroupCreateConfig(&config); err != nil {
		return nil, err
	}

	if detail, reused := p.findReusableTargetGroup(ctx, &config, rawConfig); reused {
		return p.createRSForExistingTargetGroup(ctx, &config, detail)
	}

	ids, err := p.hcmClient.CreateTargetGroup(ctx, config.BkBizID, &hcm.CreateTargetGroupReq{
		Name:       config.Name,
		Protocol:   config.Protocol,
		Port:       config.Port,
		Region:     config.Region,
		CloudVpcID: config.CloudVpcID,
		Memo:       config.Memo,
	})
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to create target group: %w", err))
	}
	targetGroupID := ids[0]
	partialOutput := &types.TargetGroupOutput{
		TargetGroupID: targetGroupID,
		Name:          config.Name,
		Protocol:      config.Protocol,
		Port:          config.Port,
		RSCount:       len(config.RSList),
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   targetGroupPhasePending,
			Message: "目标组已创建，等待 RS 同步完成",
		},
	}

	flowID, err := p.createTargetGroupRS(ctx, config.BkBizID, targetGroupID, config.RSList)
	if err != nil {
		partialOutput.Status.Message = "目标组已创建，但 RS 同步失败，请重试以继续收敛"
		return partialOutput, types.ErrInternal(fmt.Errorf("failed to create target group rs: %w", err))
	}
	partialOutput.FlowID = flowID

	p.logger.Info("target group created",
		zap.Int64("bk_biz_id", config.BkBizID),
		zap.String("target_group_id", targetGroupID),
		zap.String("flow_id", flowID),
	)

	return partialOutput, nil
}

// Get 查询目标组与 RS 状态。
func (p *targetGroupPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.TargetGroupConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	targetGroupID := strings.TrimSpace(extractString(rawConfig, "target_group_id"))
	if targetGroupID == "" {
		return nil, types.ErrValidation("target_group_id", "target_group_id is required")
	}

	detail, err := p.hcmClient.GetTargetGroup(ctx, config.BkBizID, targetGroupID)
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to get target group: %w", err))
	}

	return buildTargetGroupOutput(detail, len(config.RSList), extractString(rawConfig, "flow_id")), nil
}

// Update 更新目标组备注与 RS 差异。
func (p *targetGroupPlugin) Update(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.TargetGroupConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	targetGroupID := strings.TrimSpace(extractString(rawConfig, "target_group_id"))
	if targetGroupID == "" {
		return nil, types.ErrValidation("target_group_id", "target_group_id is required")
	}

	detail, err := p.hcmClient.GetTargetGroup(ctx, config.BkBizID, targetGroupID)
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to get target group before update: %w", err))
	}
	if err := validateTargetGroupUpdateConfig(&config, detail); err != nil {
		return nil, err
	}

	hasWrite := false
	lastFlowID := ""

	if config.Memo != detail.Memo {
		p.logger.Info("updating target group memo",
			zap.Int64("bk_biz_id", config.BkBizID),
			zap.String("target_group_id", targetGroupID),
		)
		if err := p.hcmClient.UpdateTargetGroup(ctx, config.BkBizID, targetGroupID, &hcm.UpdateTargetGroupReq{
			Name:       detail.Name,
			Protocol:   detail.Protocol,
			Port:       detail.Port,
			Region:     detail.Region,
			CloudVpcID: []string{detail.CloudVpcID},
			Memo:       config.Memo,
		}); err != nil {
			return nil, types.ErrInternal(fmt.Errorf("failed to update target group memo: %w", err))
		}
		hasWrite = true
	}

	rsPlan := buildRSDiffPlan(detail.TargetList, config.RSList)
	p.logger.Info("calculated target group rs diff",
		zap.Int64("bk_biz_id", config.BkBizID),
		zap.String("target_group_id", targetGroupID),
		zap.Int("delete_count", len(rsPlan.toDelete)),
		zap.Int("create_count", len(rsPlan.toCreate)),
		zap.Int("port_update_group_count", len(rsPlan.toUpdatePort)),
		zap.Int("weight_update_group_count", len(rsPlan.toUpdateWeight)),
	)

	if len(rsPlan.toDelete) > 0 {
		taskID, err := p.hcmClient.BatchDeleteRS(ctx, config.BkBizID, rsPlan.toDelete)
		if err != nil {
			return nil, types.ErrInternal(fmt.Errorf("failed to delete target group rs: %w", err))
		}
		lastFlowID = firstNonEmpty(taskID, lastFlowID)
		hasWrite = true
	}

	for newPort, targetIDs := range rsPlan.toUpdatePort {
		for _, batch := range chunkStrings(targetIDs, rsPortBatchLimit) {
			flowID, err := p.hcmClient.UpdateTargetGroupRSPort(ctx, config.BkBizID, targetGroupID, &hcm.UpdateRSPortReq{
				TargetIDs: batch,
				NewPort:   newPort,
			})
			if err != nil {
				return nil, types.ErrInternal(fmt.Errorf("failed to update target group rs port: %w", err))
			}
			lastFlowID = firstNonEmpty(flowID, lastFlowID)
			hasWrite = true
		}
	}

	for newWeight, targetIDs := range rsPlan.toUpdateWeight {
		flowID, err := p.hcmClient.UpdateTargetGroupRSWeight(ctx, config.BkBizID, &hcm.UpdateRSWeightReq{
			TargetIDs: targetIDs,
			NewWeight: newWeight,
		})
		if err != nil {
			return nil, types.ErrInternal(fmt.Errorf("failed to update target group rs weight: %w", err))
		}
		lastFlowID = firstNonEmpty(flowID, lastFlowID)
		hasWrite = true
	}

	if len(rsPlan.toCreate) > 0 {
		flowID, err := p.hcmClient.BatchCreateTargetGroupRS(ctx, config.BkBizID, &hcm.BatchCreateTargetGroupRSReq{
			TargetGroups: []hcm.CreateRSTargetGroup{
				{
					TargetGroupID: targetGroupID,
					Targets:       rsPlan.toCreate,
				},
			},
		})
		if err != nil {
			return nil, types.ErrInternal(fmt.Errorf("failed to create target group rs: %w", err))
		}
		lastFlowID = firstNonEmpty(flowID, lastFlowID)
		hasWrite = true
	}

	if !hasWrite {
		return buildTargetGroupOutput(detail, len(config.RSList), extractString(rawConfig, "flow_id")), nil
	}

	return &types.TargetGroupOutput{
		TargetGroupID:      targetGroupID,
		CloudTargetGroupID: detail.CloudID,
		Name:               detail.Name,
		Protocol:           detail.Protocol,
		Port:               detail.Port,
		RSCount:            len(config.RSList),
		FlowID:             lastFlowID,
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   targetGroupPhasePending,
			Message: "目标组更新已提交，等待云端状态收敛",
		},
	}, nil
}

// Delete 删除目标组。
func (p *targetGroupPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	bkBizID := extractBkBizID(rawConfig)
	if bkBizID == 0 {
		return nil, types.ErrValidation("bk_biz_id", "bk_biz_id is required")
	}
	targetGroupID := strings.TrimSpace(extractString(rawConfig, "target_group_id"))
	if targetGroupID == "" {
		return nil, types.ErrValidation("target_group_id", "target_group_id is required")
	}

	p.logger.Info("deleting target group",
		zap.Int64("bk_biz_id", bkBizID),
		zap.String("target_group_id", targetGroupID),
	)

	if err := p.hcmClient.BatchDeleteTargetGroup(ctx, bkBizID, []string{targetGroupID}); err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to delete target group: %w", err))
	}
	return nil, nil
}

func validateTargetGroupCreateConfig(config *types.TargetGroupConfig) error {
	if config.BkBizID <= 0 {
		return types.ErrValidation("bk_biz_id", "bk_biz_id is required")
	}
	if strings.TrimSpace(config.Name) == "" {
		return types.ErrValidation("name", "name is required")
	}
	if strings.TrimSpace(config.Protocol) == "" {
		return types.ErrValidation("protocol", "protocol is required")
	}
	if config.Port <= 0 {
		return types.ErrValidation("port", "port must be greater than 0")
	}
	if strings.TrimSpace(config.Region) == "" {
		return types.ErrValidation("region", "region is required")
	}
	if strings.TrimSpace(config.CloudVpcID) == "" {
		return types.ErrValidation("cloud_vpc_id", "cloud_vpc_id is required")
	}
	return validateRSList(config.RSList)
}

func validateTargetGroupUpdateConfig(config *types.TargetGroupConfig, detail *hcm.TargetGroupDetail) error {
	if err := validateTargetGroupCreateConfig(config); err != nil {
		return err
	}
	if config.Name != detail.Name {
		return types.ErrValidation("name", "name is create-only and cannot be changed")
	}
	if config.Protocol != detail.Protocol {
		return types.ErrValidation("protocol", "protocol is create-only and cannot be changed")
	}
	if config.Port != detail.Port {
		return types.ErrValidation("port", "port is create-only and cannot be changed")
	}
	if config.Region != detail.Region {
		return types.ErrValidation("region", "region is create-only and cannot be changed")
	}
	if config.CloudVpcID != detail.CloudVpcID {
		return types.ErrValidation("cloud_vpc_id", "cloud_vpc_id is create-only and cannot be changed")
	}
	return nil
}

func validateRSList(rsList []types.TargetGroupRSConfig) error {
	for index, rs := range rsList {
		if strings.TrimSpace(rs.CloudInstID) == "" {
			return types.ErrValidation(fmt.Sprintf("rs_list[%d].cloud_inst_id", index), "cloud_inst_id is required")
		}
		if rs.Port <= 0 {
			return types.ErrValidation(fmt.Sprintf("rs_list[%d].port", index), "port must be greater than 0")
		}
		if rs.Weight < 0 || rs.Weight > 100 {
			return types.ErrValidation(fmt.Sprintf("rs_list[%d].weight", index), "weight must be between 0 and 100")
		}
	}
	return nil
}

func buildTargetGroupOutput(
	detail *hcm.TargetGroupDetail,
	expectedRSCount int,
	flowID string,
) *types.TargetGroupOutput {
	ready := len(detail.TargetList) == expectedRSCount
	message := "目标组与 RS 已就绪"
	if !ready {
		message = fmt.Sprintf("目标组已存在，等待 RS 同步完成（期望 %d，当前 %d）", expectedRSCount, len(detail.TargetList))
	}

	return &types.TargetGroupOutput{
		TargetGroupID:      detail.ID,
		CloudTargetGroupID: detail.CloudID,
		Name:               detail.Name,
		Protocol:           detail.Protocol,
		Port:               detail.Port,
		RSCount:            len(detail.TargetList),
		FlowID:             flowID,
		Status: types.UnifiedStatus{
			Ready:   ready,
			Phase:   ternaryPhase(ready),
			Message: message,
		},
	}
}

func (p *targetGroupPlugin) findReusableTargetGroup(
	ctx context.Context,
	config *types.TargetGroupConfig,
	rawConfig map[string]interface{},
) (*hcm.TargetGroupDetail, bool) {
	if targetGroupID := strings.TrimSpace(extractString(rawConfig, "target_group_id")); targetGroupID != "" {
		detail, err := p.hcmClient.GetTargetGroup(ctx, config.BkBizID, targetGroupID)
		if err == nil {
			p.logger.Info("reusing existing target group during create retry",
				zap.Int64("bk_biz_id", config.BkBizID),
				zap.String("target_group_id", targetGroupID),
			)
			return detail, true
		}
		p.logger.Warn("failed to reuse existing target group, will recreate",
			zap.Int64("bk_biz_id", config.BkBizID),
			zap.String("target_group_id", targetGroupID),
			zap.Error(err),
		)
	}

	targetGroups, err := p.hcmClient.ListBizTargetGroups(ctx, config.BkBizID, "")
	if err != nil {
		p.logger.Warn("failed to list target groups during create retry detection",
			zap.Int64("bk_biz_id", config.BkBizID),
			zap.String("name", config.Name),
			zap.Error(err),
		)
		return nil, false
	}

	for _, item := range targetGroups {
		if item.Name != config.Name || item.Protocol != config.Protocol || item.Port != config.Port {
			continue
		}

		detail, getErr := p.hcmClient.GetTargetGroup(ctx, config.BkBizID, item.ID)
		if getErr != nil {
			p.logger.Warn("failed to get candidate target group detail during create retry detection",
				zap.Int64("bk_biz_id", config.BkBizID),
				zap.String("target_group_id", item.ID),
				zap.Error(getErr),
			)
			continue
		}
		if detail.Region != config.Region || detail.CloudVpcID != config.CloudVpcID {
			continue
		}

		p.logger.Info("reusing target group discovered by create retry detection",
			zap.Int64("bk_biz_id", config.BkBizID),
			zap.String("target_group_id", detail.ID),
			zap.String("name", config.Name),
		)
		return detail, true
	}

	return nil, false
}

func (p *targetGroupPlugin) createRSForExistingTargetGroup(
	ctx context.Context,
	config *types.TargetGroupConfig,
	detail *hcm.TargetGroupDetail,
) (interface{}, error) {
	flowID, err := p.createTargetGroupRS(ctx, config.BkBizID, detail.ID, config.RSList)
	if err != nil {
		output := buildTargetGroupOutput(detail, len(config.RSList), "")
		output.Status.Message = "目标组已存在，但 RS 同步失败，请重试以继续收敛"
		return output, types.ErrInternal(fmt.Errorf("failed to create target group rs for reused target group: %w", err))
	}

	return buildTargetGroupOutput(detail, len(config.RSList), flowID), nil
}

func (p *targetGroupPlugin) createTargetGroupRS(
	ctx context.Context,
	bkBizID int64,
	targetGroupID string,
	rsList []types.TargetGroupRSConfig,
) (string, error) {
	if len(rsList) == 0 {
		return "", nil
	}

	rsTargets := make([]hcm.CreateRSTarget, 0, len(rsList))
	for _, rs := range rsList {
		rsTargets = append(rsTargets, hcm.CreateRSTarget{
			InstType:    defaultInstType(rs.InstType),
			CloudInstID: rs.CloudInstID,
			IP:          rs.IP,
			Port:        rs.Port,
			Weight:      rs.Weight,
		})
	}

	return p.hcmClient.BatchCreateTargetGroupRS(ctx, bkBizID, &hcm.BatchCreateTargetGroupRSReq{
		TargetGroups: []hcm.CreateRSTargetGroup{
			{
				TargetGroupID: targetGroupID,
				Targets:       rsTargets,
			},
		},
	})
}

type rsDiffPlan struct {
	toDelete       []string
	toCreate       []hcm.CreateRSTarget
	toUpdatePort   map[int][]string
	toUpdateWeight map[int][]string
}

func buildRSDiffPlan(existing []hcm.TargetGroupTarget, desired []types.TargetGroupRSConfig) *rsDiffPlan {
	existingMap := make(map[string]hcm.TargetGroupTarget, len(existing))
	for _, item := range existing {
		existingMap[item.CloudInstID] = item
	}

	desiredKeys := make(map[string]struct{}, len(desired))
	plan := &rsDiffPlan{
		toUpdatePort:   make(map[int][]string),
		toUpdateWeight: make(map[int][]string),
	}

	for _, rs := range desired {
		desiredKeys[rs.CloudInstID] = struct{}{}
		current, ok := existingMap[rs.CloudInstID]
		if !ok {
			plan.toCreate = append(plan.toCreate, hcm.CreateRSTarget{
				InstType:    defaultInstType(rs.InstType),
				CloudInstID: rs.CloudInstID,
				IP:          rs.IP,
				Port:        rs.Port,
				Weight:      rs.Weight,
			})
			continue
		}
		if current.Port != rs.Port {
			plan.toUpdatePort[rs.Port] = append(plan.toUpdatePort[rs.Port], current.ID)
		}
		if current.Weight != rs.Weight {
			plan.toUpdateWeight[rs.Weight] = append(plan.toUpdateWeight[rs.Weight], current.ID)
		}
	}

	for _, item := range existing {
		if _, ok := desiredKeys[item.CloudInstID]; !ok {
			plan.toDelete = append(plan.toDelete, item.ID)
		}
	}

	sort.Strings(plan.toDelete)
	for key := range plan.toUpdatePort {
		sort.Strings(plan.toUpdatePort[key])
	}
	for key := range plan.toUpdateWeight {
		sort.Strings(plan.toUpdateWeight[key])
	}

	return plan
}

func extractBkBizID(rawConfig map[string]interface{}) int64 {
	var config types.TargetGroupConfig
	if err := types.ParseConfig(rawConfig, &config); err == nil {
		return config.BkBizID
	}
	return 0
}

func extractString(rawConfig map[string]interface{}, key string) string {
	if value, _ := rawConfig[key].(string); strings.TrimSpace(value) != "" {
		return value
	}
	return extractOutputString(rawConfig, key)
}

func extractOutputString(rawConfig map[string]interface{}, key string) string {
	for _, outputKey := range []string{"output_values", "outputValues"} {
		outputs, ok := rawConfig[outputKey].(map[string]interface{})
		if !ok {
			continue
		}
		if value, _ := outputs[key].(string); strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func defaultInstType(instType string) string {
	if strings.TrimSpace(instType) == "" {
		return "CVM"
	}
	return instType
}

func chunkStrings(items []string, chunkSize int) [][]string {
	if len(items) == 0 {
		return nil
	}
	if chunkSize <= 0 {
		return [][]string{items}
	}

	result := make([][]string, 0, (len(items)+chunkSize-1)/chunkSize)
	for start := 0; start < len(items); start += chunkSize {
		end := start + chunkSize
		if end > len(items) {
			end = len(items)
		}
		result = append(result, items[start:end])
	}
	return result
}

func firstNonEmpty(primary, fallback string) string {
	if strings.TrimSpace(primary) != "" {
		return primary
	}
	return fallback
}

func ternaryPhase(ready bool) string {
	if ready {
		return targetGroupPhaseRunning
	}
	return targetGroupPhasePending
}
