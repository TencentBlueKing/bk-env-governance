// Package clb 提供腾讯云负载均衡（CLB）插件实现。
//
// 通过 bk-hcm API 网关异步创建 CLB 实例，支持内网（INTERNAL）和公网（OPEN）两种类型。
// 支持创建、状态查询、健康检查和删除。
package clb

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"strings"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

const (
	hcmAppStatusPending        = "pending"
	hcmAppStatusPass           = "pass"
	hcmAppStatusDelivering     = "delivering"
	hcmAppStatusCompleted      = "completed"
	hcmAppStatusRejected       = "rejected"
	hcmAppStatusCancelled      = "cancelled"
	hcmAppStatusDeliverError   = "deliver_error"
	hcmAppStatusDeliverPartial = "deliver_partial"
	clbTypeInternal            = "INTERNAL"
	clbTypeOpen                = "OPEN"
	clbPhasePending            = hcmAppStatusPending
	clbPhaseRunning            = "running"
	clbPhaseFailed             = "failed"
	clbPhaseUnknown            = "unknown"

	// clbRequireCount 固定写死为 1：本期不做多实例支持
	clbRequireCount = 1

	ipVersionIPv4          = "IPV4"
	ipVersionIPv6NAT64     = "IPV6"
	ipVersionIPv6FullChain = "IPv6FullChain"

	chargeTypeBandwidthPackage = "BANDWIDTH_PACKAGE"

	vipIspBGP  = "BGP"
	vipIspCMCC = "CMCC"
	vipIspCUCC = "CUCC"
	vipIspCTCC = "CTCC"
)

// clbPlugin CLB 插件实现
type clbPlugin struct {
	*plugin.BasePlugin
	hcmClient hcm.Client
	logger    *zap.Logger
}

// New 创建 CLB 插件实例
func New(hcmClient hcm.Client, logger *zap.Logger) plugin.Plugin {
	tmpl := clbTemplate()
	return &clbPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeCLB, tmpl),
		hcmClient:  hcmClient,
		logger:     logger,
	}
}

func (p *clbPlugin) EnrichConfig(action types.ActionType, config map[string]interface{}, actx plugin.ActionContext) {
	if action != types.ActionCreate {
		return
	}
	plugin.InjectStringIfEmpty(config, "applicant", actx.Operator)
}

// ==================== 资源操作实现 ====================

// Create 创建或导入 CLB 实例（按 instance_type 分支）；携带 _platform 且 CLB 已就绪时同时按 SubPlan 执行子资源操作。
// imported + create → 查询已有实例存在性并回填 VIP 等输出值，不存在则报错（部署失败）
// managed  + create → 提交 CLB 创建申请（异步，支持 INTERNAL/OPEN）
func (p *clbPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	return p.withSubPlan(ctx, rawConfig, p.create)
}

// Update 不修改 CLB 本体：查询 CLB 后执行子资源计划。基础配置中只允许修改仅供平台使用的默认端口池。
func (p *clbPlugin) Update(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	pc, err := platformContext(rawConfig)
	if err != nil {
		return nil, err
	}
	if pc == nil || !onlyPlatformFieldsChanged(pc) {
		return nil, types.ErrValidation("base_op", "不支持修改 CLB 基础配置")
	}
	return p.withSubPlan(ctx, rawConfig, p.get)
}

func onlyPlatformFieldsChanged(pc *pkgplugin.PlatformContext) bool {
	switch pc.BaseOp {
	case pkgplugin.BaseOpNone, "":
		return true
	case pkgplugin.BaseOpUpdate:
		return len(pc.ChangedPaths) > 0 &&
			!slices.ContainsFunc(pc.ChangedPaths, func(p string) bool { return p != fieldDefaultPortRange })
	}
	return false
}

// Get 查询 CLB 状态；携带 _platform 且 CLB 已就绪时执行或续查子资源操作。
func (p *clbPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	return p.withSubPlan(ctx, rawConfig, p.get)
}

// withSubPlan 执行本体操作；携带 SubPlan 且 CLB 已就绪时，再按 SubPlan 执行子资源操作。
func (p *clbPlugin) withSubPlan(
	ctx context.Context,
	rawConfig map[string]interface{},
	baseOp func(context.Context, map[string]interface{}) (interface{}, error),
) (interface{}, error) {
	pc, err := platformContext(rawConfig)
	if err != nil {
		return nil, err
	}
	output, err := baseOp(ctx, rawConfig)
	if err != nil || pc == nil || len(pc.SubPlan) == 0 {
		return output, err
	}
	if out, ok := output.(*types.CLBOutput); ok && out != nil && out.Status.Ready {
		out.SubResults = p.executeSubPlan(ctx, extractBkBizID(rawConfig), out.LoadBalancerID, pc.SubPlan, pc.References)
	}
	return output, nil
}

func platformContext(rawConfig map[string]interface{}) (*pkgplugin.PlatformContext, error) {
	pc, err := pkgplugin.PlatformContextFromConfig(rawConfig)
	if err != nil {
		return nil, types.ErrValidation(pkgplugin.ConfigKeyPlatform, err.Error())
	}
	return pc, nil
}

func (p *clbPlugin) create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if attachesExisting(rawConfig) {
		output, err := p.importExisting(ctx, rawConfig)
		if err != nil {
			return nil, err
		}
		return output, nil
	}

	var config types.CLBConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	config.RequireCount = clbRequireCount

	if err := p.validateCreateConfig(&config); err != nil {
		return nil, err
	}

	lbType := config.LoadBalancerType
	if lbType == "" {
		lbType = clbTypeInternal
	}

	p.logger.Info("creating CLB application",
		zap.String("type", lbType),
		zap.String("region", config.Region),
		zap.String("name", config.Name),
		zap.Int64("bk_biz_id", config.BkBizID),
	)

	// 如果存在 application_id，则代表已存在审批单，则直接返回
	if appID := extractString(rawConfig, "application_id"); appID != "" {
		output, err := p.recoverExistingApplication(ctx, rawConfig, appID)
		if err == nil {
			return output, nil
		}
		p.logger.Warn("failed to reuse existing CLB application, will create a new one",
			zap.String("application_id", appID),
			zap.Error(err),
		)
	}

	req := p.buildCreateRequest(&config)

	appID, err := p.hcmClient.CreateBizApplicationForCreateLoadBalancer(ctx, req)
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to create CLB application: %w", err))
	}

	p.logger.Info("CLB application submitted",
		zap.String("application_id", appID),
	)

	return &types.CLBOutput{
		ApplicationID:     appID,
		ApplicationStatus: hcmAppStatusPending,
		Status:            mapToUnifiedStatus(hcmAppStatusPending),
	}, nil
}

// attachesExisting 判断实例是否挂接到已存在的 CLB：导入实例与环境引用实例都按 load_balancer_id 查询云上实例，
// 不创建 CLB。
func attachesExisting(rawConfig map[string]interface{}) bool {
	return plugin.IsImported(rawConfig) || plugin.IsReference(rawConfig)
}

// get 查询 CLB 状态
// imported / reference 实例 → 直接按 cloud_id 查询云上实例并如实映射状态
// managed 实例 → 两阶段确认：Application completed → ListBizLoadBalancers 验证实例存在
func (p *clbPlugin) get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if attachesExisting(rawConfig) {
		output, err := p.importExisting(ctx, rawConfig)
		if err != nil {
			return nil, err
		}
		return output, nil
	}

	appID, currentStatus, err := p.extractApplicationInfo(rawConfig)
	if err != nil {
		return nil, err
	}

	// Already confirmed (hcm_lb_id populated from previous run)
	if hcmID := extractString(rawConfig, "hcm_lb_id"); hcmID != "" {
		return p.buildOutputFromExisting(rawConfig, currentStatus), nil
	}
	// Failed terminal — no need to re-query
	if isFailedStatus(currentStatus) {
		return p.buildOutputFromExisting(rawConfig, currentStatus), nil
	}

	app, err := p.hcmClient.GetApplication(ctx, appID)
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to get application: %w", err))
	}

	output := &types.CLBOutput{
		ApplicationID:     app.ID,
		ApplicationStatus: app.Status,
	}

	if app.Status == hcmAppStatusCompleted {
		p.parseDeliveryDetailSuccess(app.DeliveryDetail, output)
		p.verifyDeliveredCLB(ctx, rawConfig, output)
		return output, nil
	}

	if app.Status == hcmAppStatusDeliverError || app.Status == hcmAppStatusDeliverPartial {
		p.parseDeliveryDetailError(app.DeliveryDetail, output)
	}
	output.Status = mapToUnifiedStatus(app.Status)
	return output, nil
}

// HealthCheck CLB 健康检查
// imported 实例通过 cloud_id 远程验证；managed 实例通过申请单状态验证
func (p *clbPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	if attachesExisting(rawConfig) {
		return p.healthCheckImported(ctx, rawConfig), nil
	}

	appID, currentStatus, err := p.extractApplicationInfo(rawConfig)
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
		}, nil
	}

	if currentStatus == hcmAppStatusCompleted {
		return &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "CLB delivered successfully",
			Details: map[string]string{"application_id": appID},
		}, nil
	}

	if isFailedStatus(currentStatus) {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "unhealthy",
			Message: fmt.Sprintf("CLB application in failed state: %s", currentStatus),
			Details: map[string]string{"application_id": appID, "application_status": currentStatus},
		}, nil
	}

	app, err := p.hcmClient.GetApplication(ctx, appID)
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: fmt.Sprintf("failed to query application: %v", err),
		}, nil
	}

	if app.Status == hcmAppStatusCompleted {
		return &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "CLB delivered successfully",
			Details: map[string]string{"application_id": appID},
		}, nil
	}

	return &types.HealthCheckResult{
		Healthy: false,
		Status:  "unhealthy",
		Message: fmt.Sprintf("CLB application status: %s", app.Status),
		Details: map[string]string{"application_id": appID, "application_status": app.Status},
	}, nil
}

// Delete 删除或解除纳管 CLB 实例（按 instance_type 分支）。
// imported + delete → 仅解除纳管，不调用云上删除接口。
// managed  + delete → 真实删除已交付的 CLB 实例：
// 优先使用 OutputValues merge 进来的 hcm_lb_id（bk-hcm 内部 ID）。
// 兜底：通过 load_balancer_id（cloud_id）查 list API 获取 hcm 内部 ID。
// 携带 SubPlan 时先回收子资源（监听器、规则、目标组），全部完成后再删除 CLB。
func (p *clbPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(rawConfig) {
		p.logger.Info("unmanaging imported CLB instance (not deleting cloud resource)",
			zap.String("load_balancer_id", extractString(rawConfig, "load_balancer_id")),
		)
		return nil, nil
	}

	bkBizID := extractBkBizID(rawConfig)
	if bkBizID == 0 {
		return nil, types.ErrValidation("bk_biz_id", "bk_biz_id is required for CLB deletion")
	}

	pc, err := platformContext(rawConfig)
	if err != nil {
		return nil, err
	}
	reference := plugin.IsReference(rawConfig)
	if pc == nil || len(pc.SubPlan) == 0 {
		if reference {
			return nil, nil
		}
		return nil, p.deleteLoadBalancer(ctx, rawConfig, bkBizID)
	}
	out := &types.CLBOutput{
		LoadBalancerID: extractAnyString(rawConfig, "load_balancer_id", "load_balancer_ids"),
		Status:         types.UnifiedStatus{Phase: clbPhasePending, Message: "正在回收 CLB 监听器与规则"},
	}
	out.SubResults = p.executeSubPlan(ctx, bkBizID, out.LoadBalancerID, pc.SubPlan, pc.References)
	if slices.ContainsFunc(out.SubResults, func(r pkgplugin.SubResult) bool { return r.State != pkgplugin.SubStateDone }) {
		return out, nil
	}
	// 环境引用实例只回收本实例创建的监听器与规则，共享 CLB 由空间级公共组件管理
	if reference {
		out.Status = types.UnifiedStatus{Ready: true, Phase: "deleted", Message: "已回收本环境在公共 CLB 上的监听器与规则"}
		return out, nil
	}
	if err := p.deleteLoadBalancer(ctx, rawConfig, bkBizID); err != nil {
		return nil, err
	}
	out.Status = types.UnifiedStatus{Ready: true, Phase: "deleted", Message: "CLB 已删除"}
	return out, nil
}

func (p *clbPlugin) deleteLoadBalancer(ctx context.Context, rawConfig map[string]interface{}, bkBizID int64) error {
	hcmIDs := extractAnyStringSlice(rawConfig, "hcm_lb_id", "hcm_lb_ids")

	// Fallback: look up hcm internal IDs via cloud_ids
	if len(hcmIDs) == 0 {
		cloudIDs := extractAnyStringSlice(rawConfig, "load_balancer_id", "load_balancer_ids")
		if len(cloudIDs) > 0 {
			lbs, err := p.hcmClient.ListBizLoadBalancers(ctx, bkBizID, cloudIDs)
			if err != nil {
				return types.ErrInternal(fmt.Errorf("failed to query CLB for deletion: %w", err))
			}
			for _, lb := range lbs {
				hcmIDs = append(hcmIDs, lb.ID)
			}
		}
	}

	if len(hcmIDs) == 0 {
		p.logger.Info("no delivered CLB instances to delete, treating as success")
		return nil
	}

	p.logger.Info("deleting delivered CLB instances",
		zap.Int64("bk_biz_id", bkBizID),
		zap.Strings("hcm_lb_ids", hcmIDs),
	)

	if err := p.hcmClient.BatchDeleteLoadBalancer(ctx, bkBizID, hcmIDs); err != nil {
		return types.ErrInternal(fmt.Errorf("failed to delete CLB: %w", err))
	}

	p.logger.Info("CLB instances deleted successfully",
		zap.Strings("hcm_lb_ids", hcmIDs),
	)

	return nil
}

// importExisting 导入已有 CLB 实例：
// 按 cloud_id 查询云上实例，存在则回填 hcm_lb_id、VIP 等输出值并如实映射真实状态；
// 不存在或无权限访问则返回错误，使部署任务失败，不生成无效纳管记录。
func (p *clbPlugin) importExisting(
	ctx context.Context,
	rawConfig map[string]any,
) (*types.CLBOutput, error) {
	cloudID := extractString(rawConfig, "load_balancer_id")
	if cloudID == "" {
		return nil, types.ErrValidation("load_balancer_id", "load_balancer_id is required for imported CLB")
	}
	bkBizID := extractBkBizID(rawConfig)
	if bkBizID == 0 {
		return nil, types.ErrValidation("bk_biz_id", "bk_biz_id is required for imported CLB")
	}

	p.logger.Info("importing existing CLB instance",
		zap.Int64("bk_biz_id", bkBizID),
		zap.String("load_balancer_id", cloudID),
	)

	lbs, err := p.hcmClient.ListBizLoadBalancers(ctx, bkBizID, []string{cloudID})
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to query CLB for import: %w", err))
	}
	if len(lbs) == 0 {
		return nil, types.ErrResourceNotFound("CLB", cloudID, "")
	}

	lb := lbs[0]
	output := &types.CLBOutput{
		LoadBalancerID: cloudID,
		HCMLBID:        lb.ID,
		Status:         importedCLBStatus(lb.Status),
	}
	if len(lb.PrivateIPv4Addresses) > 0 {
		output.PrivateIPv4Address = lb.PrivateIPv4Addresses[0]
	}
	if len(lb.PublicIPv4Addresses) > 0 {
		output.PublicIPv4Address = lb.PublicIPv4Addresses[0]
	}
	return output, nil
}

// healthCheckImported 已导入 CLB 的健康检查：按 cloud_id 远程验证实例存在且就绪
func (p *clbPlugin) healthCheckImported(
	ctx context.Context,
	rawConfig map[string]any,
) *types.HealthCheckResult {
	output, err := p.importExisting(ctx, rawConfig)
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "unhealthy",
			Message: err.Error(),
		}
	}

	details := map[string]string{"load_balancer_id": output.LoadBalancerID}
	if output.Status.Ready {
		return &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "CLB is available",
			Details: details,
		}
	}
	return &types.HealthCheckResult{
		Healthy: false,
		Status:  "unhealthy",
		Message: output.Status.Message,
		Details: details,
	}
}

// importedCLBStatus 将云上 CLB 实例状态如实映射为统一状态。
// bk-hcm 同步的 CLB status 通常为空或运行态标识；未知状态原样透传 Phase 供上层展示。
func importedCLBStatus(cloudStatus string) types.UnifiedStatus {
	switch strings.ToLower(strings.TrimSpace(cloudStatus)) {
	case "", "1", "running", "active", "normal", "success":
		return types.UnifiedStatus{
			Ready:   true,
			Phase:   clbPhaseRunning,
			Message: "CLB imported and verified",
		}
	case "0", "creating", hcmAppStatusPending:
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   clbPhasePending,
			Message: fmt.Sprintf("CLB is not ready, cloud status: %s", cloudStatus),
		}
	default:
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   cloudStatus,
			Message: fmt.Sprintf("CLB cloud status: %s", cloudStatus),
		}
	}
}

// ==================== 辅助方法 ====================

func (p *clbPlugin) validateCreateConfig(config *types.CLBConfig) error {
	if config.BkBizID <= 0 {
		return types.ErrValidation("bk_biz_id", "bk_biz_id is required and must be positive")
	}
	if config.Region == "" {
		return types.ErrValidation("region", "region is required")
	}
	if config.Name == "" {
		return types.ErrValidation("name", "name is required")
	}
	if config.CloudVpcID == "" {
		return types.ErrValidation("cloud_vpc_id", "cloud_vpc_id is required")
	}

	lbType := config.LoadBalancerType
	if lbType == "" {
		lbType = clbTypeInternal
	}
	if lbType != clbTypeInternal && lbType != clbTypeOpen {
		return types.ErrValidation("load_balancer_type", "load_balancer_type must be INTERNAL or OPEN")
	}

	if lbType == clbTypeInternal {
		if config.CloudSubnetID == "" {
			return types.ErrValidation("cloud_subnet_id", "cloud_subnet_id is required for INTERNAL CLB")
		}
		return nil
	}

	// 公网 CLB 校验与联动规则
	if config.InternetChargeType == "" {
		return types.ErrValidation("internet_charge_type", "internet_charge_type is required for OPEN CLB")
	}
	if vipIsp := strings.TrimSpace(config.VipIsp); vipIsp != "" {
		if !isValidVipIsp(vipIsp) {
			return types.ErrValidation("vip_isp", "vip_isp must be one of BGP, CMCC, CUCC, CTCC")
		}
		if vipIsp != vipIspBGP && config.InternetChargeType != chargeTypeBandwidthPackage {
			return types.ErrValidation("internet_charge_type",
				"internet_charge_type must be BANDWIDTH_PACKAGE when vip_isp is a static single-ISP line")
		}
	}
	if config.InternetChargeType == chargeTypeBandwidthPackage && strings.TrimSpace(config.BandwidthPackageID) == "" {
		return types.ErrValidation("bandwidth_package_id",
			"bandwidth_package_id is required when internet_charge_type is BANDWIDTH_PACKAGE")
	}

	ipVersion := strings.TrimSpace(config.AddressIPVersion)
	if ipVersion == "" {
		ipVersion = ipVersionIPv4
	}
	if vip := strings.TrimSpace(config.Vip); vip != "" {
		if ipVersion == ipVersionIPv6NAT64 {
			return types.ErrValidation("vip", "vip is not supported when address_ip_version is IPV6 (IPv6 NAT64)")
		}
		if net.ParseIP(vip) == nil {
			return types.ErrValidation("vip", fmt.Sprintf("invalid vip address %q", config.Vip))
		}
	}
	if ipVersion != ipVersionIPv4 && len(cleanStringSlice(config.BackupZones)) > 0 {
		return types.ErrValidation("backup_zones", "backup_zones is only supported for IPv4")
	}
	if strings.TrimSpace(config.CloudEipID) != "" {
		return types.ErrValidation("cloud_eip_id", "cloud_eip_id is only supported for INTERNAL CLB")
	}

	return nil
}

// buildCreateRequest 构建 HCM 创建请求，根据 load_balancer_type 动态填充字段，省略未填写的可选字段。
func (p *clbPlugin) buildCreateRequest(config *types.CLBConfig) *hcm.CreateCLBApplicationReq {
	lbType := config.LoadBalancerType
	if lbType == "" {
		lbType = clbTypeInternal
	}

	req := &hcm.CreateCLBApplicationReq{
		Applicant:                strings.TrimSpace(config.Applicant),
		BkBizID:                  config.BkBizID,
		Region:                   strings.TrimSpace(config.Region),
		Name:                     strings.TrimSpace(config.Name),
		LoadBalancerType:         lbType,
		CloudVpcID:               strings.TrimSpace(config.CloudVpcID),
		LoadBalancerPassToTarget: config.LoadBalancerPassToTarget,
		RequireCount:             clbRequireCount,
		Memo:                     strings.TrimSpace(config.Memo),
		Remark:                   strings.TrimSpace(config.Remark),
		AutoRenew:                config.AutoRenew,
		TGWGroupName:             strings.TrimSpace(config.TGWGroupName),
	}

	if zones := cleanStringSlice(config.Zones); len(zones) > 0 {
		req.Zones = zones
	}
	if slaType := strings.TrimSpace(config.SLAType); slaType != "" {
		req.SLAType = slaType
	}
	if config.InternetMaxBandwidthOut > 0 {
		req.InternetMaxBandwidthOut = config.InternetMaxBandwidthOut
	}

	if lbType == clbTypeInternal {
		req.CloudSubnetID = strings.TrimSpace(config.CloudSubnetID)
		req.CloudEipID = strings.TrimSpace(config.CloudEipID)
		if backupZones := cleanStringSlice(config.BackupZones); len(backupZones) > 0 {
			req.BackupZones = backupZones
		}
		return req
	}

	ipVersion := strings.TrimSpace(config.AddressIPVersion)
	if ipVersion == "" {
		ipVersion = ipVersionIPv4
	}
	req.AddressIPVersion = ipVersion
	req.InternetChargeType = strings.TrimSpace(config.InternetChargeType)
	req.ZhiTong = config.ZhiTong
	req.VipIsp = strings.TrimSpace(config.VipIsp)

	if req.InternetChargeType == chargeTypeBandwidthPackage {
		req.BandwidthPackageID = strings.TrimSpace(config.BandwidthPackageID)
		req.BandwidthpkgSubType = strings.TrimSpace(config.BandwidthpkgSubType)
	}
	if ipVersion != ipVersionIPv6NAT64 {
		req.Vip = strings.TrimSpace(config.Vip)
	}
	if ipVersion == ipVersionIPv4 {
		if backupZones := cleanStringSlice(config.BackupZones); len(backupZones) > 0 {
			req.BackupZones = backupZones
		}
	}

	return req
}

func isValidVipIsp(vipIsp string) bool {
	switch vipIsp {
	case vipIspBGP, vipIspCMCC, vipIspCUCC, vipIspCTCC:
		return true
	default:
		return false
	}
}

func cleanStringSlice(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (p *clbPlugin) extractApplicationInfo(rawConfig map[string]interface{}) (string, string, error) {
	appID := extractString(rawConfig, "application_id")
	if appID == "" {
		return "", "", types.ErrValidation("application_id", "application_id is required")
	}
	currentStatus := extractString(rawConfig, "application_status")
	return appID, currentStatus, nil
}

// verifyDeliveredCLB 对 application completed 的 CLB 进行二次确认：
// 调用 ListBizLoadBalancers 验证实例存在，提取 hcm 内部 ID 和 VIP。
func (p *clbPlugin) verifyDeliveredCLB(ctx context.Context, rawConfig map[string]interface{}, output *types.CLBOutput) {
	if output.LoadBalancerID == "" {
		output.Status = types.UnifiedStatus{
			Ready:   false,
			Phase:   clbPhasePending,
			Message: "CLB application completed but no cloud_id in delivery_detail",
		}
		return
	}

	bkBizID := extractBkBizID(rawConfig)
	if bkBizID == 0 {
		p.logger.Warn("bk_biz_id not available, skipping CLB verification")
		output.Status = mapToUnifiedStatus(hcmAppStatusCompleted)
		return
	}

	lbs, err := p.hcmClient.ListBizLoadBalancers(ctx, bkBizID, []string{output.LoadBalancerID})
	if err != nil {
		p.logger.Warn("failed to verify CLB via list API, treating as pending", zap.Error(err))
		output.Status = types.UnifiedStatus{
			Ready:   false,
			Phase:   clbPhasePending,
			Message: "CLB delivered, awaiting sync verification",
		}
		return
	}

	if len(lbs) == 0 {
		output.Status = types.UnifiedStatus{
			Ready:   false,
			Phase:   clbPhasePending,
			Message: "CLB application completed, awaiting resource sync",
		}
		return
	}

	lb := lbs[0]
	output.HCMLBID = lb.ID
	if len(lb.PrivateIPv4Addresses) > 0 {
		output.PrivateIPv4Address = lb.PrivateIPv4Addresses[0]
	}
	if len(lb.PublicIPv4Addresses) > 0 {
		output.PublicIPv4Address = lb.PublicIPv4Addresses[0]
	}
	output.Status = types.UnifiedStatus{Ready: true, Phase: clbPhaseRunning, Message: "CLB delivered and verified"}
}

func (p *clbPlugin) buildOutputFromExisting(rawConfig map[string]interface{}, status string) *types.CLBOutput {
	output := &types.CLBOutput{
		ApplicationID:      extractString(rawConfig, "application_id"),
		ApplicationStatus:  status,
		LoadBalancerID:     extractAnyString(rawConfig, "load_balancer_id", "load_balancer_ids"),
		HCMLBID:            extractAnyString(rawConfig, "hcm_lb_id", "hcm_lb_ids"),
		PrivateIPv4Address: extractAnyString(rawConfig, "private_ipv4_address", "private_ipv4_addresses"),
		PublicIPv4Address:  extractAnyString(rawConfig, "public_ipv4_address", "public_ipv4_addresses"),
		Status:             mapToUnifiedStatus(status),
	}

	if errMsg, ok := rawConfig["error"].(string); ok {
		output.Error = errMsg
	}

	return output
}

func (p *clbPlugin) recoverExistingApplication(
	ctx context.Context,
	rawConfig map[string]interface{},
	appID string,
) (*types.CLBOutput, error) {
	app, err := p.hcmClient.GetApplication(ctx, appID)
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to get application: %w", err))
	}

	output := &types.CLBOutput{
		ApplicationID:     app.ID,
		ApplicationStatus: app.Status,
	}

	if app.Status == hcmAppStatusCompleted {
		p.parseDeliveryDetailSuccess(app.DeliveryDetail, output)
		p.verifyDeliveredCLB(ctx, rawConfig, output)
		return output, nil
	}

	if app.Status == hcmAppStatusDeliverError || app.Status == hcmAppStatusDeliverPartial {
		p.parseDeliveryDetailError(app.DeliveryDetail, output)
	}
	output.Status = mapToUnifiedStatus(app.Status)
	return output, nil
}

func (p *clbPlugin) parseDeliveryDetailSuccess(raw json.RawMessage, output *types.CLBOutput) {
	if len(raw) == 0 {
		return
	}
	decoded := unwrapJSONString(raw)
	var detail hcm.DeliveryDetailSuccess
	if err := json.Unmarshal(decoded, &detail); err != nil {
		p.logger.Warn("failed to parse delivery_detail for success",
			zap.Error(err), zap.String("raw", string(raw)))
		return
	}
	if len(detail.LoadBalancerID) > 0 {
		output.LoadBalancerID = detail.LoadBalancerID[0]
	}
}

func (p *clbPlugin) parseDeliveryDetailError(raw json.RawMessage, output *types.CLBOutput) {
	if len(raw) == 0 {
		return
	}
	decoded := unwrapJSONString(raw)
	var detail hcm.DeliveryDetailError
	if err := json.Unmarshal(decoded, &detail); err != nil {
		p.logger.Warn("failed to parse delivery_detail for error",
			zap.Error(err), zap.String("raw", string(raw)))
		return
	}
	output.Error = detail.Error
}

func mapToUnifiedStatus(hcmStatus string) types.UnifiedStatus {
	switch hcmStatus {
	case hcmAppStatusCompleted:
		return types.UnifiedStatus{Ready: true, Phase: clbPhaseRunning, Message: "CLB delivered successfully"}
	case hcmAppStatusPending:
		return types.UnifiedStatus{Ready: false, Phase: clbPhasePending, Message: "CLB application pending approval"}
	case hcmAppStatusPass:
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   clbPhasePending,
			Message: "CLB application approved, awaiting delivery",
		}
	case hcmAppStatusDelivering:
		return types.UnifiedStatus{Ready: false, Phase: clbPhasePending, Message: "CLB delivering"}
	case hcmAppStatusRejected:
		return types.UnifiedStatus{Ready: false, Phase: clbPhaseFailed, Message: "CLB application rejected"}
	case hcmAppStatusCancelled:
		return types.UnifiedStatus{Ready: false, Phase: clbPhaseFailed, Message: "CLB application cancelled"}
	case hcmAppStatusDeliverError, hcmAppStatusDeliverPartial:
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   clbPhaseFailed,
			Message: fmt.Sprintf("CLB delivery error: %s", hcmStatus),
		}
	default:
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   clbPhaseUnknown,
			Message: fmt.Sprintf("Unknown status: %s", hcmStatus),
		}
	}
}

func isFailedStatus(status string) bool {
	switch status {
	case hcmAppStatusRejected, hcmAppStatusCancelled, hcmAppStatusDeliverError, hcmAppStatusDeliverPartial:
		return true
	default:
		return false
	}
}

func extractStringSlice(rawConfig map[string]interface{}, key string) []string {
	for _, source := range configSources(rawConfig) {
		value, ok := source[key]
		if !ok {
			continue
		}
		if result := normalizeStringSlice(value); len(result) > 0 {
			return result
		}
	}
	return nil
}

func normalizeStringSlice(value interface{}) []string {
	switch ids := value.(type) {
	case string:
		if ids == "" {
			return nil
		}
		return []string{ids}
	case []string:
		result := make([]string, 0, len(ids))
		for _, id := range ids {
			if id != "" {
				result = append(result, id)
			}
		}
		if len(result) == 0 {
			return nil
		}
		return result
	case []interface{}:
		if len(ids) == 0 {
			return nil
		}
		result := make([]string, 0, len(ids))
		for _, id := range ids {
			if s, ok := id.(string); ok && s != "" {
				result = append(result, s)
			}
		}
		if len(result) == 0 {
			return nil
		}
		return result
	default:
		return nil
	}
}

func extractString(rawConfig map[string]interface{}, key string) string {
	values := extractStringSlice(rawConfig, key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func extractAnyString(rawConfig map[string]interface{}, keys ...string) string {
	values := extractAnyStringSlice(rawConfig, keys...)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func extractAnyStringSlice(rawConfig map[string]interface{}, keys ...string) []string {
	for _, key := range keys {
		if values := extractStringSlice(rawConfig, key); len(values) > 0 {
			return values
		}
	}
	return nil
}

func extractBkBizID(rawConfig map[string]interface{}) int64 {
	if v, ok := rawConfig["bk_biz_id"].(float64); ok && v > 0 {
		return int64(v)
	}
	if v, ok := rawConfig["bk_biz_id"].(int64); ok && v > 0 {
		return v
	}
	return 0
}

func configSources(rawConfig map[string]interface{}) []map[string]interface{} {
	sources := []map[string]interface{}{rawConfig}
	for _, outputKey := range []string{"output_values", "outputValues"} {
		outputs, ok := rawConfig[outputKey].(map[string]interface{})
		if ok {
			sources = append(sources, outputs)
		}
	}
	return sources
}

// unwrapJSONString 处理双重编码的 JSON 字符串。
// HCM API 的某些字段（如 delivery_detail）返回的是 JSON 字符串而非 JSON 对象，
// 例如: "{\"load_balancer_id\": [\"lb-xxx\"]}" 而非 {"load_balancer_id": ["lb-xxx"]}
// 此函数检测 raw 是否为 JSON 字符串，如果是则解引用为原始 JSON 对象。
func unwrapJSONString(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	// 如果首字符是引号，说明这是一个 JSON 字符串，需要双重解码
	if raw[0] == '"' {
		var unwrapped string
		if err := json.Unmarshal(raw, &unwrapped); err != nil {
			return raw
		}
		return json.RawMessage(unwrapped)
	}
	return raw
}
