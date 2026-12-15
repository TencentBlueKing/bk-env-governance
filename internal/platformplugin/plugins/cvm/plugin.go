// Package cvm 提供腾讯云虚拟机（CVM）插件实现。
//
// 通过 HCM WOA API 管理 CVM 的申领与回收，遵循 ticket-based 异步工单流程。
package cvm

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.uber.org/zap"

	structpb "google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	statusPending    = "pending"
	statusDelivering = "delivering"
	statusCompleted  = "completed"
	stageUncommit    = "UNCOMMIT"
	stageAudit       = "AUDIT"
	stageRunning     = "RUNNING"
	stageDone        = "DONE"
	stageConfirming  = "CONFIRMING"
	stageSuspend     = "SUSPEND"
	stageTerminate   = "TERMINATE"
	statusDeleted    = "Deleted"
	statusDeleting   = "Deleting"
	statusRunning    = "Running"

	componentPhasePending = "Pending"
)

// maxImportedCVMTargets 限制单个组件一次导入的主机数量：
// bk-hcm 列表查询单页上限 500 且不翻页，IP 路径还需逐个查询，过大批量会放大查询开销。
const maxImportedCVMTargets = 50

// ==================== 插件结构体 ====================

type cvmPlugin struct {
	*plugin.BasePlugin
	hcmClient hcm.Client
	logger    *zap.Logger
}

// New 创建 CVM 插件实例
func New(hcmClient hcm.Client, logger *zap.Logger) plugin.Plugin {
	tmpl := cvmTemplate()
	return &cvmPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeCVM, tmpl),
		hcmClient:  hcmClient,
		logger:     logger,
	}
}

// ==================== 模板定义 ====================

var cvmTemplateMeta = plugin.ComponentTemplateMeta{
	Name:          "cvm",
	DisplayName:   "腾讯云 CVM",
	Description:   "通过 HCM 平台申领/回收腾讯云虚拟机；支持按实例 ID/内网 IP 批量导入已有主机纳管。",
	Version:       "v1.3.1",
	Category:      plugin.CategoryCompute,
	ComponentType: types.ComponentTypeCVM,
	Layer:         "resource",
	Tags:          []string{"cvm", "tencent-cloud", "virtual-machine"},
}

func cvmTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		cvmTemplateMeta,
		plugin.ProviderTemplateExt{Provider: types.ProviderSystem},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeManaged: {
				Title:       "CVM 虚拟机",
				Description: "通过 HCM 平台申领腾讯云 CVM 实例",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      cvmCreateAction(),
					Get:         cvmGetAction(),
					Delete:      cvmDeleteAction(),
					HealthCheck: cvmHealthCheckAction(),
				},
			},
			types.InstanceTypeImported: {
				Title:       "导入 CVM",
				Description: "按实例 ID/内网 IP 导入已有腾讯云 CVM 主机，部署时查询回填输出值；删除时仅解除纳管，不回收云上主机",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create:      cvmImportedCreateAction(),
					Get:         cvmImportedGetAction(),
					Delete:      cvmImportedDeleteAction(),
					HealthCheck: cvmHealthCheckAction(),
				},
			},
		},
	)
}

// ==================== Action 定义 ====================

func cvmCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "create",
		Description:    "申领 CVM（提交 HCM 工单，异步轮询）",
		TimeoutSeconds: 600,
		RetryCount:     2,
		InputSchema:    buildInputSchema(),
		OutputSchema:   buildCVMOutputSchema(),
	}
}

func cvmGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "get",
		Description:    "查询 CVM 申领/回收工单状态（轮询）",
		TimeoutSeconds: 30,
		RetryCount:     1,
		OutputSchema:   buildCVMOutputSchema(),
	}
}

func cvmDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "delete",
		Description:    "回收 CVM（提交回收工单，异步轮询）",
		TimeoutSeconds: 600,
		RetryCount:     2,
		OutputSchema:   buildCVMOutputSchema(),
	}
}

func cvmHealthCheckAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "health_check",
		Description:    "CVM 健康检查（依赖 HCM API 可用性）",
		TimeoutSeconds: 30,
		RetryCount:     1,
	}
}

func cvmImportedCreateAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "create",
		Description:    "导入已有 CVM（部署时按实例 ID/内网 IP 查询回填输出值与真实状态）",
		TimeoutSeconds: 60,
		RetryCount:     1,
		InputSchema:    buildCVMImportedInputSchema(),
		OutputSchema:   buildCVMImportedOutputSchema(),
	}
}

func cvmImportedGetAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "get",
		Description:    "查询已导入 CVM 的云上状态（按实例 ID/内网 IP）",
		TimeoutSeconds: 30,
		RetryCount:     1,
		InputSchema:    buildCVMImportedInputSchema(),
		OutputSchema:   buildCVMImportedOutputSchema(),
	}
}

func cvmImportedDeleteAction() *plugin.ActionDefinitionV2 {
	return &plugin.ActionDefinitionV2{
		Action:         "delete",
		Description:    "解除 CVM 纳管（不回收云上真实主机）",
		TimeoutSeconds: 30,
		RetryCount:     1,
	}
}

// ==================== Schema 构建 ====================

func buildInputSchema() map[string]interface{} {
	return buildCVMInputSchema()
}

// ==================== 生命周期实现 ====================

// Create 申领或导入 CVM（按 instance_type 分支）
// imported + create → 按实例 ID/内网 IP 查询已有主机并回填输出值；全部未命中也成功，
// 未确认标识写入 missing_targets，已确认字段只含 HCM 命中的主机
// managed  + create → 调用 HCM WOA API 提交申领工单（异步轮询）
func (p *cvmPlugin) Create(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(config) {
		return p.importExisting(ctx, config)
	}

	// 1. 解析 config → CVMRawConfig
	raw := &CVMRawConfig{}
	if err := raw.FromConfig(config); err != nil {
		return nil, fmt.Errorf("failed to parse cvm config: %w", err)
	}

	// 2. 幂等路径：已有 order_id 时重试应继续轮询原单据，不再新建申请单。
	if raw.OrderID > 0 {
		return buildCreateResponse(raw, false), nil
	}

	// 3. 构造 HCM 请求并发起申领工单
	req, err := buildCreateRequest(config)
	if err != nil {
		return nil, fmt.Errorf("failed to build cvm apply request: %w", err)
	}

	bkBizID := raw.BkBizID
	if bkBizID == "" {
		bkBizID = extractBkBizID(config)
	}
	if bkBizID == "" {
		return nil, types.ErrValidation("bk_biz_id", "bk_biz_id is required")
	}

	resp, err := p.hcmClient.CreateCVMApplyOrder(ctx, bkBizID, req)
	if err != nil {
		return nil, fmt.Errorf("failed to create cvm apply order: %w", err)
	}

	// 4. 写入 rawConfig（order_id）
	raw.OrderID = resp.Data.OrderID
	raw.OrderStatus = statusPending
	raw.BkBizID = bkBizID

	if err := saveRawConfig(config, raw); err != nil {
		p.logger.Warn("failed to save raw config after create", zap.Error(err))
	}

	return buildCreateResponse(raw, false), nil
}

// Get 查询 CVM 状态
// imported 实例 → 按实例 ID/内网 IP 重新查询云上主机并如实映射状态
// managed  实例 → 轮询申领工单 / 回收工单
func (p *cvmPlugin) Get(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(config) {
		return p.importExisting(ctx, config)
	}

	raw := &CVMRawConfig{}
	if err := raw.FromConfig(config); err != nil {
		return nil, fmt.Errorf("failed to parse cvm config: %w", err)
	}

	// 判断当前轮询的是创建工单还是回收工单
	var orderID int
	var isRecycle bool

	if raw.RecycleOrderID > 0 {
		// Delete 流程：轮询回收工单
		orderID = raw.RecycleOrderID
		isRecycle = true
	} else if raw.OrderID > 0 {
		// Create 流程：轮询申领工单
		orderID = raw.OrderID
	} else {
		return nil, fmt.Errorf("config missing order_id and recycle_order_id")
	}

	if !isRecycle {
		return p.getApplyOrder(ctx, config, raw, orderID)
	}

	app, err := p.hcmClient.GetApplication(ctx, strconv.Itoa(orderID))
	if err != nil {
		return nil, fmt.Errorf("failed to get application: %w", err)
	}

	// 更新 rawConfig 中的状态
	raw.RecycleOrderStatus = app.Status

	// 失败终态
	if isFailedStatus(app.Status) {
		if err := saveRawConfig(config, raw); err != nil {
			p.logger.Warn("failed to save raw config after get (failed status)", zap.Error(err))
		}
		return &plugin.ExecuteComponentResponse{
			Success:        false,
			ComponentReady: false,
			ComponentPhase: "Failed",
		}, nil
	}

	// 完成态
	if isCompletedStatus(app.Status) {
		// 回收完成 → Deleted 阶段
		raw.RecycleOrderStatus = app.Status
		if err := saveRawConfig(config, raw); err != nil {
			p.logger.Warn("failed to save raw config after recycle completed", zap.Error(err))
		}
		output := map[string]interface{}{
			"recycle_order_id":     raw.RecycleOrderID,
			"recycle_order_status": app.Status,
		}
		outputStruct, _ := structpb.NewStruct(output)
		return &plugin.ExecuteComponentResponse{
			Success:        true,
			ComponentReady: false,
			ComponentPhase: statusDeleted,
			Output:         outputStruct,
		}, nil
	}

	// 进行中（pending / delivering 等）
	if err := saveRawConfig(config, raw); err != nil {
		p.logger.Warn("failed to save raw config after get (in progress)", zap.Error(err))
	}
	phase := app.Status
	if phase == "" {
		phase = statusPending
	}
	output := map[string]interface{}{
		"order_id":     raw.OrderID,
		"order_status": app.Status,
	}
	output["recycle_order_id"] = raw.RecycleOrderID
	output["recycle_order_status"] = app.Status
	if phase == statusPending || phase == stageUncommit {
		phase = statusDeleting
	}
	outputStruct, _ := structpb.NewStruct(output)
	return &plugin.ExecuteComponentResponse{
		Success:        true,
		ComponentReady: false,
		ComponentPhase: phase,
		Output:         outputStruct,
	}, nil
}

func (p *cvmPlugin) getApplyOrder(
	ctx context.Context,
	config map[string]interface{},
	raw *CVMRawConfig,
	orderID int,
) (interface{}, error) {
	bkBizID := raw.BkBizID
	if bkBizID == "" {
		bkBizID = extractBkBizID(config)
		raw.BkBizID = bkBizID
	}
	if bkBizID == "" {
		return nil, types.ErrValidation("bk_biz_id", "bk_biz_id is required")
	}

	orders, err := p.hcmClient.ListBizApplyOrders(ctx, bkBizID, &hcm.ListBizApplyOrdersReq{
		OrderIDs:    []int{orderID},
		Page:        hcm.ListBizApplyOrdersPage{Start: 0, Limit: 20},
		GetProduct:  true,
		Source:      []string{"business"},
		ProductType: []string{"business"},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list cvm apply orders: %w", err)
	}
	if len(orders) == 0 {
		return nil, fmt.Errorf("cvm apply order %d not found", orderID)
	}

	order := selectApplyOrder(orders, orderID)
	orderStatus := applyOrderLifecycleStatus(order)
	raw.OrderStatus = orderStatus

	if isFailedStatus(orderStatus) {
		if err := saveRawConfig(config, raw); err != nil {
			p.logger.Warn("failed to save raw config after get (failed status)", zap.Error(err))
		}
		output := buildApplyOrderOutput(raw, order, false, "Failed", applyOrderStatusMessage(orderStatus))
		outputStruct, _ := structpb.NewStruct(output)
		return &plugin.ExecuteComponentResponse{
			Success:        false,
			ComponentReady: false,
			ComponentPhase: "Failed",
			Output:         outputStruct,
		}, nil
	}

	if isCompletedStatus(orderStatus) {
		devices, err := p.hcmClient.ListDeviceApply(ctx, bkBizID, orderID)
		if err != nil {
			return nil, fmt.Errorf("failed to list cvm device apply results: %w", err)
		}
		assetIDs, ips := extractDeviceApplyAssets(devices)
		raw.AssetIDs = appendUniqueStrings(raw.AssetIDs, assetIDs...)
		raw.IPs = appendUniqueStrings(raw.IPs, ips...)
		raw.OrderStatus = orderStatus
		if err := saveRawConfig(config, raw); err != nil {
			p.logger.Warn("failed to save raw config after order completed", zap.Error(err))
		}

		output := buildApplyOrderOutput(raw, order, true, "Running", fmt.Sprintf("CVM 已就绪，共 %d 台", len(raw.AssetIDs)))
		p.attachDeliveredHosts(ctx, output, bkBizID, raw.IPs)
		outputStruct, err := structpb.NewStruct(output)
		if err != nil {
			p.logger.Warn("failed to create output struct", zap.Error(err))
		}
		return &plugin.ExecuteComponentResponse{
			Success:        true,
			ComponentReady: true,
			ComponentPhase: "Running",
			Output:         outputStruct,
		}, nil
	}

	if err := saveRawConfig(config, raw); err != nil {
		p.logger.Warn("failed to save raw config after get (in progress)", zap.Error(err))
	}
	phase := applyOrderComponentPhase(orderStatus)
	output := buildApplyOrderOutput(raw, order, false, phase, applyOrderStatusMessage(orderStatus))
	outputStruct, _ := structpb.NewStruct(output)
	return &plugin.ExecuteComponentResponse{
		Success:        true,
		ComponentReady: false,
		ComponentPhase: phase,
		Output:         outputStruct,
	}, nil
}

// Delete 暂不调用 HCM 回收接口，直接标记 CVM 删除成功。
// imported 实例的删除同样仅解除纳管（任务层对 imported 删除本身为 noop），不回收云上主机。
func (p *cvmPlugin) Delete(_ context.Context, _ map[string]interface{}) (interface{}, error) {
	output := map[string]interface{}{
		"recycle_order_status": statusCompleted,
	}
	outputStruct, _ := structpb.NewStruct(output)

	return &plugin.ExecuteComponentResponse{
		Success:        true,
		ComponentReady: false,
		ComponentPhase: statusDeleted,
		Output:         outputStruct,
	}, nil
}

// HealthCheck 健康检查
func (p *cvmPlugin) HealthCheck(_ context.Context, _ map[string]interface{}) (*types.HealthCheckResult, error) {
	return &types.HealthCheckResult{Status: "healthy"}, nil
}

// importExisting 导入已有 CVM：通过 bk-hcm 业务维度接口批量查询已有主机并回填输出值。
// 一个组件可纳管多台主机（上限 maxImportedCVMTargets），定位策略（对齐 CVM 查询接口契约）：
//   - 手填实例 ID 列表 → list_biz_cvm 按 cloud_id in 一次批量反查；
//     未命中的标识再逐个按 HCM 主机 ID 走 get_biz_cvm 兜底直查
//   - 手填内网 IP 列表 → list_biz_cvm 按 private_ipv4_addresses json_contains 逐个反查
//     （bk-hcm filter 表达不了嵌套 or，逐个查询同时能精确归因是哪个 IP 没找到）
//
// 标识二选一：instance_ids 非空时忽略 ips。全部未命中也返回成功：ips、cloud_ids、hosts
// 只放 HCM 已确认的主机，因此这些字段为空，标识写入 missing_targets。用户录入留在配置的
// instance_ids / ips。部分命中则纳管已找到的主机，未找到的标识同样只进 missing_targets
// 并写入状态信息，后续 Get 重查会自动补齐。
//
// 输出键名与 managed 共享 ips/status，另补充 cloud_ids 与逐台明细 hosts；
// 不输出 asset_ids —— bk-hcm 业务主机接口不返回固资号。
func (p *cvmPlugin) importExisting(ctx context.Context, config map[string]interface{}) (interface{}, error) {
	bkBizID, err := parseBizIDInt(extractBkBizID(config))
	if err != nil {
		return nil, types.ErrValidation("bk_biz_id", "bk_biz_id is required for imported CVM")
	}

	instanceIDs, ips, err := resolveImportedCVMTargets(config)
	if err != nil {
		return nil, err
	}
	accountID := stringFromInterface(config["account_id"])

	p.logger.Info("importing existing CVMs",
		zap.Int64("bk_biz_id", bkBizID),
		zap.Strings("instance_ids", instanceIDs),
		zap.Strings("ips", ips),
	)

	hosts, missing, err := p.locateImportedCVMs(ctx, bkBizID, instanceIDs, ips, accountID)
	if err != nil {
		return nil, err
	}

	status := aggregateImportedCVMStatus(hosts, missing)
	outputStruct, err := structpb.NewStruct(buildImportedCVMOutput(bkBizID, hosts, missing, status))
	if err != nil {
		p.logger.Warn("failed to create output struct for imported CVM", zap.Error(err))
	}

	return &plugin.ExecuteComponentResponse{
		Success:        true,
		ComponentReady: status.Ready,
		ComponentPhase: status.Phase,
		Output:         outputStruct,
	}, nil
}

// resolveImportedCVMTargets 读取并校验导入标识：拆分、去重、二选一（实例 ID 优先）、数量上限。
func resolveImportedCVMTargets(config map[string]interface{}) (instanceIDs, ips []string, err error) {
	instanceIDs = appendUniqueStrings(nil, parseImportedTargets(config["instance_ids"])...)
	ips = appendUniqueStrings(nil, parseImportedTargets(config["ips"])...)
	if len(instanceIDs) == 0 && len(ips) == 0 {
		return nil, nil, types.ErrValidation("instance_ids",
			"instance_ids or ips is required for imported CVM")
	}
	if len(instanceIDs) > 0 {
		ips = nil
	}

	if count := len(instanceIDs) + len(ips); count > maxImportedCVMTargets {
		return nil, nil, types.ErrValidation("instance_ids",
			fmt.Sprintf("单个组件最多导入 %d 台主机，当前填写 %d 台", maxImportedCVMTargets, count))
	}
	return instanceIDs, ips, nil
}

// parseImportedTargets 解析导入标识，支持两种输入形态：
//   - 单个文本域：多个标识用分号、逗号（含全角）、空格或换行分隔
//   - 字符串数组：数组元素内同样允许再用上述分隔符分隔
func parseImportedTargets(value interface{}) []string {
	var raw []string
	if text, ok := value.(string); ok {
		raw = []string{text}
	} else {
		raw = stringSliceFromInterface(value)
	}

	targets := make([]string, 0, len(raw))
	for _, item := range raw {
		targets = append(targets, strings.FieldsFunc(item, isImportedTargetSeparator)...)
	}
	return targets
}

// isImportedTargetSeparator 判断字符是否为导入标识的分隔符：
// 分号与逗号（含中文全角）以及任意空白（空格 / 换行 / 制表符）。
func isImportedTargetSeparator(r rune) bool {
	switch r {
	case ';', ',', '；', '，':
		return true
	default:
		return unicode.IsSpace(r)
	}
}

// locateImportedCVMs 批量定位业务下的主机，返回已找到的主机与未定位到的标识。
// 全部标识都未定位到时返回空主机列表与完整 missing，由调用方按录入保存。
func (p *cvmPlugin) locateImportedCVMs(
	ctx context.Context,
	bkBizID int64,
	instanceIDs, ips []string,
	accountID string,
) ([]hcm.CVMInfo, []string, error) {
	var (
		hosts   []hcm.CVMInfo
		missing []string
		err     error
	)
	if len(instanceIDs) > 0 {
		hosts, missing, err = p.locateCVMsByCloudIDs(ctx, bkBizID, instanceIDs, accountID)
	} else {
		hosts, missing, err = p.locateCVMsByIPs(ctx, bkBizID, ips, accountID)
	}
	if err != nil {
		return nil, nil, err
	}

	hosts = dedupCVMsByCloudID(hosts)
	return hosts, missing, nil
}

// locateCVMsByCloudIDs 按 cloud_id 批量反查，未命中的标识逐个走 get_biz_cvm 兜底。
func (p *cvmPlugin) locateCVMsByCloudIDs(
	ctx context.Context,
	bkBizID int64,
	instanceIDs []string,
	accountID string,
) ([]hcm.CVMInfo, []string, error) {
	cvms, err := p.hcmClient.ListBizCvms(ctx, bkBizID, &hcm.ListBizCvmsReq{
		CloudIDs:  instanceIDs,
		AccountID: accountID,
	})
	if err != nil {
		return nil, nil, types.ErrInternal(fmt.Errorf("failed to query CVM for import: %w", err))
	}

	byCloudID := make(map[string]hcm.CVMInfo, len(cvms))
	for _, cvm := range cvms {
		byCloudID[cvm.CloudID] = cvm
	}

	hosts := make([]hcm.CVMInfo, 0, len(instanceIDs))
	missing := make([]string, 0)
	for _, instanceID := range instanceIDs {
		if cvm, ok := byCloudID[instanceID]; ok {
			hosts = append(hosts, cvm)
			continue
		}
		// 兜底：手填的可能是 HCM 主机 ID，按 get_biz_cvm 直查
		if cvm := p.getCVMByHCMID(ctx, bkBizID, instanceID); cvm != nil {
			hosts = append(hosts, *cvm)
			continue
		}
		missing = append(missing, instanceID)
	}
	return hosts, missing, nil
}

// locateCVMsByIPs 按内网 IP 逐个反查（json_contains 只接受单值）。
func (p *cvmPlugin) locateCVMsByIPs(
	ctx context.Context,
	bkBizID int64,
	ips []string,
	accountID string,
) ([]hcm.CVMInfo, []string, error) {
	hosts := make([]hcm.CVMInfo, 0, len(ips))
	missing := make([]string, 0)
	for _, ip := range ips {
		cvms, err := p.hcmClient.ListBizCvms(ctx, bkBizID, &hcm.ListBizCvmsReq{
			IP:        ip,
			AccountID: accountID,
		})
		if err != nil {
			return nil, nil, types.ErrInternal(fmt.Errorf("failed to query CVM for import: %w", err))
		}
		if len(cvms) == 0 {
			missing = append(missing, ip)
			continue
		}
		if len(cvms) > 1 {
			p.logger.Warn("multiple hosts share the same private ip, taking the first one",
				zap.String("ip", ip),
				zap.Int("matched", len(cvms)),
			)
		}
		hosts = append(hosts, cvms[0])
	}
	return hosts, missing, nil
}

// getCVMByHCMID 按 HCM 主机 ID 直查，查不到返回 nil（由调用方计入 missing）。
func (p *cvmPlugin) getCVMByHCMID(ctx context.Context, bkBizID int64, hcmID string) *hcm.CVMInfo {
	cvm, err := p.hcmClient.GetBizCvm(ctx, bkBizID, hcmID)
	if err != nil {
		p.logger.Info("get_biz_cvm fallback did not locate host",
			zap.String("instance_id", hcmID),
			zap.Error(err),
		)
		return nil
	}
	return cvm
}

// dedupCVMsByCloudID 按 cloud_id 去重，避免同一台主机被多个标识重复命中。
func dedupCVMsByCloudID(hosts []hcm.CVMInfo) []hcm.CVMInfo {
	seen := make(map[string]struct{}, len(hosts))
	result := make([]hcm.CVMInfo, 0, len(hosts))
	for _, host := range hosts {
		if _, ok := seen[host.CloudID]; ok {
			continue
		}
		seen[host.CloudID] = struct{}{}
		result = append(result, host)
	}
	return result
}

// aggregateImportedCVMStatus 聚合多台主机状态。
//
// 导入不要求 bk-hcm 一定存在对应主机，因此始终返回就绪 + Running：一台都没确认到时
// 按录入保存；已确认到主机时，不因个别主机关机或个别标识查不到而让组件显示异常
// （否则未就绪会让部署任务白等 defaultPollTimeout 后失败）。
// 未找到的标识与非运行态主机作为提示写入 message，明细见 hosts / missing_targets 输出。
func aggregateImportedCVMStatus(hosts []hcm.CVMInfo, missing []string) types.UnifiedStatus {
	if len(hosts) == 0 {
		return types.UnifiedStatus{
			Ready:   true,
			Phase:   statusRunning,
			Message: fmt.Sprintf("已按录入保存；HCM 未找到：%s", strings.Join(missing, ", ")),
		}
	}

	abnormal := make([]string, 0, len(hosts))
	for i := range hosts {
		if hostStatus := importedCVMStatus(&hosts[i]); !hostStatus.Ready {
			abnormal = append(abnormal, fmt.Sprintf("%s(%s)", hosts[i].CloudID, hostStatus.Phase))
		}
	}

	message := fmt.Sprintf("已纳管 %d 台主机", len(hosts))
	if len(missing) > 0 {
		message += fmt.Sprintf("；%d 台未找到：%s", len(missing), strings.Join(missing, ", "))
	}
	if len(abnormal) > 0 {
		message += fmt.Sprintf("；%d 台状态异常：%s", len(abnormal), strings.Join(abnormal, ", "))
	}

	return types.UnifiedStatus{Ready: true, Phase: statusRunning, Message: message}
}

// attachDeliveredHosts 申领交付后按内网 IP 反查主机，补充 bk_biz_id 与逐台明细 hosts（供应用层载体使用）。
// 反查失败不影响交付结果，仅省略 hosts，下次 Get 会重试。
func (p *cvmPlugin) attachDeliveredHosts(
	ctx context.Context, output map[string]interface{}, bkBizID string, ips []string,
) {
	bizID, err := parseBizIDInt(bkBizID)
	if err != nil {
		return
	}
	output["bk_biz_id"] = bizID
	if len(ips) == 0 {
		return
	}
	hosts, missing, err := p.locateCVMsByIPs(ctx, bizID, ips, "")
	if err != nil {
		p.logger.Warn("failed to locate delivered cvm hosts", zap.Error(err))
		return
	}
	if len(missing) > 0 {
		p.logger.Warn("delivered cvm hosts not found in hcm", zap.Strings("ips", missing))
	}
	details := make([]interface{}, 0, len(hosts))
	for i := range hosts {
		details = append(details, cvmHostDetail(&hosts[i]))
	}
	output["hosts"] = details
}

// cvmHostDetail 逐台主机明细：原有 cloud_id / ips / status / ready，
// 及应用层载体标准字段 bk_host_id / bk_cloud_id / ip（首个内网 IPv4）/ cloud_inst_id。
func cvmHostDetail(host *hcm.CVMInfo) map[string]interface{} {
	hostStatus := importedCVMStatus(host)
	ip := ""
	if len(host.PrivateIPv4Addresses) > 0 {
		ip = host.PrivateIPv4Addresses[0]
	}
	return map[string]interface{}{
		"cloud_id":      host.CloudID,
		"ips":           stringsToInterfaces(host.PrivateIPv4Addresses),
		"status":        hostStatus.Phase,
		"ready":         hostStatus.Ready,
		"bk_host_id":    host.BkHostID,
		"bk_cloud_id":   host.BkCloudID,
		"ip":            ip,
		"cloud_inst_id": host.CloudID,
	}
}

// buildImportedCVMOutput 构造导入 CVM 的输出值：聚合列表 + 逐台明细 + 未找到的标识。
func buildImportedCVMOutput(
	bkBizID int64,
	hosts []hcm.CVMInfo,
	missing []string,
	status types.UnifiedStatus,
) map[string]interface{} {
	cloudIDs := make([]interface{}, 0, len(hosts))
	allIPs := make([]string, 0, len(hosts))
	details := make([]interface{}, 0, len(hosts))
	for i := range hosts {
		host := &hosts[i]
		cloudIDs = append(cloudIDs, host.CloudID)
		allIPs = appendUniqueStrings(allIPs, host.PrivateIPv4Addresses...)
		details = append(details, cvmHostDetail(host))
	}

	output := map[string]interface{}{
		"bk_biz_id": bkBizID,
		"cloud_ids": cloudIDs,
		"ips":       stringsToInterfaces(allIPs),
		"hosts":     details,
		"status": map[string]interface{}{
			"ready":   status.Ready,
			"phase":   status.Phase,
			"message": status.Message,
		},
	}
	// 仅在确有未找到的标识时输出，避免恒空的占位字段
	if len(missing) > 0 {
		output["missing_targets"] = stringsToInterfaces(missing)
	}
	return output
}

// importedCVMStatus 将云上主机状态如实映射为统一状态。
// 腾讯云 CVM 状态 RUNNING 视为就绪；回收中/已回收与其他状态原样透传 Phase 且不就绪。
func importedCVMStatus(cvm *hcm.CVMInfo) types.UnifiedStatus {
	if cvm.RecycleStatus != "" && !strings.EqualFold(cvm.RecycleStatus, "normal") {
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   cvm.RecycleStatus,
			Message: fmt.Sprintf("CVM 处于回收状态：%s", cvm.RecycleStatus),
		}
	}

	switch strings.ToUpper(strings.TrimSpace(cvm.Status)) {
	case "", "RUNNING":
		return types.UnifiedStatus{
			Ready:   true,
			Phase:   "Running",
			Message: "CVM imported and verified",
		}
	default:
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   cvm.Status,
			Message: fmt.Sprintf("CVM 云上状态：%s", cvm.Status),
		}
	}
}

// parseBizIDInt 将 bk_biz_id 字符串解析为 int64（bk-hcm 业务维度接口路径参数）。
func parseBizIDInt(bkBizID string) (int64, error) {
	if bkBizID == "" {
		return 0, fmt.Errorf("bk_biz_id is empty")
	}
	return strconv.ParseInt(bkBizID, 10, 64)
}

// ==================== helpers ====================

// FromConfig 从 config map 解析字段到 CVMRawConfig
func (raw *CVMRawConfig) FromConfig(config map[string]interface{}) error {
	if nested, ok := config["rawConfig"]; ok {
		if rawConfig, ok := nested.(map[string]interface{}); ok {
			if err := raw.FromConfig(rawConfig); err != nil {
				return err
			}
		}
	}

	if v, ok := config["order_id"]; ok {
		raw.OrderID = intFromInterface(v)
	}
	if v, ok := config["order_status"]; ok {
		if s, ok := v.(string); ok {
			raw.OrderStatus = s
		}
	}
	if v, ok := config["bk_biz_id"]; ok {
		raw.BkBizID = stringFromInterface(v)
	}
	if v, ok := config["recycle_order_id"]; ok {
		raw.RecycleOrderID = intFromInterface(v)
	}
	if v, ok := config["recycle_order_status"]; ok {
		if s, ok := v.(string); ok {
			raw.RecycleOrderStatus = s
		}
	}
	if v, ok := config["asset_ids"]; ok {
		raw.AssetIDs = append(raw.AssetIDs, stringSliceFromInterface(v)...)
	}
	if v, ok := config["ips"]; ok {
		raw.IPs = append(raw.IPs, stringSliceFromInterface(v)...)
	}
	return nil
}

func intFromInterface(value interface{}) int {
	switch v := value.(type) {
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

func stringFromInterface(value interface{}) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case int:
		if v > 0 {
			return strconv.Itoa(v)
		}
	case int32:
		if v > 0 {
			return strconv.Itoa(int(v))
		}
	case int64:
		if v > 0 {
			return strconv.FormatInt(v, 10)
		}
	case float64:
		if v > 0 {
			return strconv.FormatInt(int64(v), 10)
		}
	}
	return ""
}

type cvmCreateConfig struct {
	RequireType  int              `json:"require_type"`
	ExpectTime   interface{}      `json:"expect_time"`
	Replicas     int              `json:"replicas"`
	Region       string           `json:"region"`
	DeviceType   string           `json:"device_type"`
	ImageID      string           `json:"image_id"`
	ChargeType   string           `json:"charge_type"`
	ChargeMonths int              `json:"charge_months"`
	SystemDisk   hcm.DiskObject   `json:"system_disk"`
	DataDisk     []hcm.DiskObject `json:"data_disk"`
}

// buildCreateRequest 从 config 构造 CreateCVMApplyOrderReq
func buildCreateRequest(config map[string]interface{}) (*hcm.CreateCVMApplyOrderReq, error) {
	var cfg cvmCreateConfig
	if err := types.ParseConfig(config, &cfg); err != nil {
		return nil, err
	}

	if cfg.SystemDisk.DiskNum == 0 {
		cfg.SystemDisk.DiskNum = 1
	}
	for index := range cfg.DataDisk {
		if cfg.DataDisk[index].DiskNum == 0 {
			cfg.DataDisk[index].DiskNum = 1
		}
	}
	expectTime, err := normalizeExpectTime(cfg.ExpectTime)
	if err != nil {
		return nil, err
	}
	chargeMonths := cfg.ChargeMonths
	if cfg.ChargeType != "PREPAID" {
		chargeMonths = 0
	}

	return &hcm.CreateCVMApplyOrderReq{
		RequireType: cfg.RequireType,
		ExpectTime:  expectTime,
		Suborders: []hcm.CVMSuborder{
			{
				ResourceType:      "QCLOUDCVM",
				Replicas:          cfg.Replicas,
				AntiAffinityLevel: "ANTI_NONE",
				Spec: hcm.CVMSpec{
					Region:       cfg.Region,
					DeviceType:   cfg.DeviceType,
					ImageID:      cfg.ImageID,
					NetworkType:  "TENTHOUSAND",
					ChargeType:   cfg.ChargeType,
					ChargeMonths: chargeMonths,
					SystemDisk:   cfg.SystemDisk,
					DataDisk:     cfg.DataDisk,
					Zones:        []string{"all"},
					ResAssign:    1,
				},
			},
		},
	}, nil
}

func normalizeExpectTime(value interface{}) (string, error) {
	switch v := value.(type) {
	case string:
		return normalizeExpectTimeString(v)
	case time.Time:
		return v.Format("2006-01-02 15:04:05"), nil
	default:
		return "", fmt.Errorf("expect_time must be string or time, got %T", value)
	}
}

func normalizeExpectTimeString(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", nil
	}
	const hcmTimeLayout = "2006-01-02 15:04:05"
	if parsed, err := time.ParseInLocation(hcmTimeLayout, trimmed, time.Local); err == nil {
		return parsed.Format(hcmTimeLayout), nil
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02T15:04:05Z07:00"} {
		parsed, err := time.Parse(layout, trimmed)
		if err == nil {
			return parsed.Local().Format(hcmTimeLayout), nil
		}
	}
	return trimmed, nil
}

func parseDeliveryDetail(raw json.RawMessage) ([]string, []string) {
	if len(raw) == 0 {
		return nil, nil
	}

	var detail map[string]interface{}
	if err := json.Unmarshal(raw, &detail); err == nil {
		return stringSliceFromInterface(detail["asset_ids"]), stringSliceFromInterface(detail["ips"])
	}

	var items []map[string]interface{}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, nil
	}

	assetIDs := make([]string, 0, len(items))
	ips := make([]string, 0, len(items))
	for _, item := range items {
		if assetID, ok := item["asset_id"].(string); ok && assetID != "" {
			assetIDs = append(assetIDs, assetID)
		}
		if ip, ok := item["private_ip"].(string); ok && ip != "" {
			ips = append(ips, ip)
			continue
		}
		if ip, ok := item["ip"].(string); ok && ip != "" {
			ips = append(ips, ip)
		}
	}
	return assetIDs, ips
}

func selectApplyOrder(orders []hcm.BizApplyOrderInfo, orderID int) hcm.BizApplyOrderInfo {
	for _, order := range orders {
		if order.OrderID == orderID {
			return order
		}
	}
	return orders[0]
}

func applyOrderLifecycleStatus(order hcm.BizApplyOrderInfo) string {
	if isCompletedStatus(order.Status) || isFailedStatus(order.Status) {
		return order.Status
	}
	if strings.TrimSpace(order.Stage) != "" {
		return order.Stage
	}
	return order.Status
}

func extractDeviceApplyAssets(devices []hcm.DeviceApplyInfo) ([]string, []string) {
	assetIDs := make([]string, 0, len(devices))
	ips := make([]string, 0, len(devices))
	for _, device := range devices {
		if device.AssetID != "" {
			assetIDs = append(assetIDs, device.AssetID)
		}
		if device.IP != "" {
			ips = append(ips, device.IP)
		}
	}
	return assetIDs, ips
}

func buildApplyOrderOutput(
	raw *CVMRawConfig,
	order hcm.BizApplyOrderInfo,
	ready bool,
	phase, message string,
) map[string]interface{} {
	output := map[string]interface{}{
		"order_id":     raw.OrderID,
		"order_status": raw.OrderStatus,
		"asset_ids":    stringsToInterfaces(raw.AssetIDs),
		"ips":          stringsToInterfaces(raw.IPs),
		"status": map[string]interface{}{
			"ready":   ready,
			"phase":   phase,
			"message": message,
		},
	}
	if order.SuborderID != "" {
		output["suborder_id"] = order.SuborderID
	}
	if order.Status != "" {
		output["hcm_status"] = order.Status
	}
	return output
}

func stringsToInterfaces(values []string) []interface{} {
	result := make([]interface{}, 0, len(values))
	for _, value := range values {
		result = append(result, value)
	}
	return result
}

func appendUniqueStrings(base []string, values ...string) []string {
	seen := make(map[string]struct{}, len(base)+len(values))
	result := make([]string, 0, len(base)+len(values))
	for _, value := range base {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func stringSliceFromInterface(value interface{}) []string {
	if items, ok := value.([]string); ok {
		return items
	}
	items, ok := value.([]interface{})
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			result = append(result, s)
		}
	}
	return result
}

// saveRawConfig 将 raw 序列化写回 config["rawConfig"]
func saveRawConfig(config map[string]interface{}, raw *CVMRawConfig) error {
	m := map[string]interface{}{
		"order_id":             raw.OrderID,
		"order_status":         raw.OrderStatus,
		"bk_biz_id":            raw.BkBizID,
		"asset_ids":            raw.AssetIDs,
		"ips":                  raw.IPs,
		"recycle_order_id":     raw.RecycleOrderID,
		"recycle_order_status": raw.RecycleOrderStatus,
	}
	config["rawConfig"] = m
	return nil
}

// buildCreateResponse 构造 Create 操作的响应
func buildCreateResponse(raw *CVMRawConfig, ready bool) *plugin.ExecuteComponentResponse {
	output := map[string]interface{}{
		"order_id":     raw.OrderID,
		"order_status": raw.OrderStatus,
		"status": map[string]interface{}{
			"ready":   ready,
			"phase":   componentPhasePending,
			"message": "申领工单已提交，等待审批",
		},
	}
	outputStruct, _ := structpb.NewStruct(output)

	return &plugin.ExecuteComponentResponse{
		Success:        true,
		ComponentReady: ready,
		ComponentPhase: componentPhasePending,
		Output:         outputStruct,
	}
}

// extractBkBizID 从 config 提取 bk_biz_id（由框架自动注入）
func extractBkBizID(config map[string]interface{}) string {
	if v, ok := config["bk_biz_id"]; ok {
		return stringFromInterface(v)
	}
	return ""
}

// isFailedStatus 判断 HCM 工单是否为失败终态
func isFailedStatus(status string) bool {
	failed := []string{
		"failed",
		"rejected",
		"cancelled",
		"error",
		"deliver_error",
		"deliver_partial",
		stageSuspend,
		stageTerminate,
	}
	for _, f := range failed {
		if strings.EqualFold(status, f) {
			return true
		}
	}
	return false
}

func isCompletedStatus(status string) bool {
	return strings.EqualFold(status, statusCompleted) || strings.EqualFold(status, stageDone)
}

func applyOrderComponentPhase(stage string) string {
	switch strings.ToUpper(strings.TrimSpace(stage)) {
	case stageRunning:
		return "Creating"
	case stageDone:
		return "Running"
	case stageUncommit, stageAudit, stageConfirming:
		return componentPhasePending
	}
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case statusDelivering:
		return "Creating"
	case statusPending, "pass":
		return componentPhasePending
	case "":
		return componentPhasePending
	default:
		return stage
	}
}

func applyOrderStatusMessage(stage string) string {
	switch strings.ToUpper(strings.TrimSpace(stage)) {
	case stageUncommit:
		return "申领工单未提交"
	case stageAudit:
		return "申领工单审核中"
	case stageRunning:
		return "资源正在生产中"
	case stageDone:
		return "CVM 已就绪"
	case stageConfirming:
		return "待用户确认"
	case stageSuspend:
		return "备货异常"
	case stageTerminate:
		return "已终止"
	}
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case statusPending:
		return "申领工单已提交，等待审批"
	case "pass":
		return "工单已审批通过，等待交付"
	case statusDelivering:
		return "资源正在交付中"
	case statusCompleted:
		return "CVM 已就绪"
	case "rejected":
		return "申领工单被拒绝"
	case "cancelled":
		return "工单已取消"
	case "deliver_error":
		return "资源交付失败"
	case "deliver_partial":
		return "资源部分交付失败"
	default:
		if strings.TrimSpace(stage) == "" {
			return "申领工单状态未知"
		}
		return fmt.Sprintf("申领工单状态：%s", stage)
	}
}
