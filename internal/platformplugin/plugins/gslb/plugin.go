// Package gslb 提供 GSLB 公网域名组件插件实现。
//
// 通过 GSLB HTTP API 管理公网域名记录，支持 managed（托管创建）与 imported（导入纳管）。
package gslb

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.uber.org/zap"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/gslb"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/auth"
)

// importedDomainRegexp 与模板 fullDomainPattern 对齐的完整域名格式校验
var importedDomainRegexp = regexp.MustCompile(fullDomainPattern)

const (
	maxImportedDomainLen = 253
	fallbackCountry      = "1"
	fallbackISP          = "0-0"
	countryBlockIP       = "0.0.0.1"
	countryBlockIdcID    = 3215
)

// 制裁国家编码：伊朗 / 朝鲜 / 古巴 / 叙利亚 / 克里米亚 / 顿涅茨克 / 卢甘斯克
var countryBlockCountries = [...]int{33, 46, 47, 48, 49, 53, 54}

// gslbPlugin GSLB 插件实现
type gslbPlugin struct {
	*plugin.BasePlugin
	client             gslb.Client
	zones              []pluginconfig.ZoneConfig
	zoneMap            map[string]pluginconfig.ZoneConfig
	defaultIdcId       int
	enableCountryBlock bool
	logger             *zap.Logger
}

// New 创建 GSLB 插件实例
func New(client gslb.Client, cfg pluginconfig.GSLBServiceConfig, logger *zap.Logger) plugin.Plugin {
	zoneMap := make(map[string]pluginconfig.ZoneConfig, len(cfg.Zones))
	for _, z := range cfg.Zones {
		zoneMap[z.Name] = z
	}

	tmpl := gslbTemplate(cfg.Zones)
	return &gslbPlugin{
		BasePlugin:         plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeGSLB, tmpl),
		client:             client,
		zones:              cfg.Zones,
		zoneMap:            zoneMap,
		defaultIdcId:       cfg.DefaultIdcId,
		enableCountryBlock: cfg.EnableCountryBlock,
		logger:             logger,
	}
}

func (p *gslbPlugin) EnrichConfig(action types.ActionType, config map[string]interface{}, actx plugin.ActionContext) {
	// imported：不注入 proposer/owner；仅透传审计所需的 RequestContext 字段
	if plugin.IsImported(config) {
		injectImportedAuditContext(config, actx)
		return
	}
	switch action {
	case types.ActionCreate, types.ActionUpdate:
		plugin.InjectStringIfEmpty(config, "proposer", actx.Operator)
		plugin.InjectStringIfEmpty(config, "owner", actx.Operator)
	case types.ActionDelete:
		plugin.InjectStringIfEmpty(config, "proposer", actx.Operator)
	}
}

// ==================== 资源操作实现 ====================

// Create 创建或导入 GSLB 公网域名记录（按 instance_type 分支）
func (p *gslbPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(rawConfig) {
		return p.importExisting(ctx, rawConfig)
	}

	var config types.GSLBConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := p.validateCreateConfig(&config); err != nil {
		return nil, err
	}

	zone, err := p.lookupZone(config.ZoneName)
	if err != nil {
		return nil, err
	}
	domainName := buildDomainName(config.SubDomain, zone.BaseDomain)

	p.logger.Info("creating gslb domain",
		zap.String("domain_name", domainName),
		zap.String("zone_name", config.ZoneName),
		zap.String("proposer", config.Proposer),
	)

	// 检查域名是否已存在
	existing, err := p.client.GetDomainConf(ctx, &gslb.GetDomainConfReq{SDomainName: domainName})
	if err != nil && !errors.Is(err, gslb.ErrDomainNotFound) {
		return nil, types.ErrInternal(fmt.Errorf("check domain exists: %w", err))
	}
	if err == nil && existing != nil && existing.UDomainID > 0 {
		return nil, types.ErrResourceExists("GSLB", domainName, "")
	}

	// 根据 record_type 构建 RR 列表和 IDC 列表
	rrList, idcList, err := p.buildRRAndIDC(ctx, &config)
	if err != nil {
		return nil, err
	}
	config.RRList = rrList
	config.IdcList = idcList

	// 推导外层 sCountry/sISP（从第一条 RR 提取）
	applyCountryISPFromRR(&config)

	addReq := &gslb.AddDomainReq{
		SProposer:        config.Proposer,
		SDomainName:      domainName,
		SOwner:           config.Owner,
		SRespon:          config.Respon,
		UZoneID:          zone.ID,
		SZoneName:        config.ZoneName,
		UTTL:             config.TTL,
		SCountry:         config.Country,
		SISP:             config.ISP,
		SDepart:          config.Department,
		SBussiness1:      config.Business1,
		SBussiness2:      config.Business2,
		SRemark:          config.Remark,
		SComment:         config.Comment,
		UCooperationFlag: config.CooperationFlag,
		Idc:              toGSLBIdcRecords(config.IdcList),
		RR:               toGSLBRRRecords(config.RRList),
	}
	if err := p.client.AddDomain(ctx, addReq); err != nil {
		return nil, types.ErrInternal(fmt.Errorf("add domain: %w", err))
	}

	p.logger.Info("gslb domain created, awaiting async confirmation", zap.String("domain_name", domainName))
	return &types.GSLBOutput{
		Domain:     strings.TrimSuffix(domainName, "."),
		DomainName: domainName,
		ZoneName:   config.ZoneName,
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   "creating",
			Message: "Domain created, awaiting confirmation",
		},
	}, nil
}

// Update 修改 GSLB 公网域名记录
func (p *gslbPlugin) Update(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.GSLBConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := p.validateUpdateConfig(&config); err != nil {
		return nil, err
	}

	p.logger.Info("updating gslb domain",
		zap.String("domain_name", config.DomainName),
		zap.String("proposer", config.Proposer),
	)

	// 确认域名存在
	existing, err := p.client.GetDomainConf(ctx, &gslb.GetDomainConfReq{SDomainName: config.DomainName})
	if err != nil {
		if errors.Is(err, gslb.ErrDomainNotFound) {
			return nil, types.ErrResourceNotFound("GSLB", config.DomainName, "")
		}
		return nil, types.ErrInternal(fmt.Errorf("get domain conf: %w", err))
	}

	// 根据 record_type 构建 RR 列表和 IDC 列表
	rrList, idcList, err := p.buildRRAndIDC(ctx, &config)
	if err != nil {
		return nil, err
	}
	config.RRList = rrList
	config.IdcList = idcList

	// 推导外层 sCountry/sISP
	applyCountryISPFromRR(&config)

	modReq := &gslb.ModDomainReq{
		SProposer:   config.Proposer,
		SDomainName: config.DomainName,
		SOwner:      config.Owner,
		SRespon:     config.Respon,
		UZoneID:     existing.UZoneID,
		SZoneName:   existing.SZoneName,
		UTTL:        config.TTL,
		SCountry:    config.Country,
		SISP:        config.ISP,
		SDepart:     config.Department,
		SBussiness1: config.Business1,
		SBussiness2: config.Business2,
		SRemark:     config.Remark,
		SComment:    config.Comment,
		Idc:         toGSLBIdcRecords(config.IdcList),
		RR:          toGSLBRRRecords(config.RRList),
	}
	if err := p.client.ModDomain(ctx, modReq); err != nil {
		return nil, types.ErrInternal(fmt.Errorf("mod domain: %w", err))
	}

	// 查询最新数据
	resp, err := p.client.GetDomainConf(ctx, &gslb.GetDomainConfReq{SDomainName: config.DomainName})
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("get domain after update: %w", err))
	}

	p.logger.Info("gslb domain updated", zap.String("domain_name", config.DomainName))
	return toOutput(resp), nil
}

// Delete 删除或解除纳管 GSLB 公网域名记录（幂等）
// imported：方法第一行解绑，零外部删除调用
func (p *gslbPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(rawConfig) {
		p.logger.Info("unmanaging imported gslb domain (not deleting external resource)")
		return nil, nil
	}

	var config types.GSLBConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := p.validateDomainIdentifier(&config); err != nil {
		return nil, err
	}

	p.logger.Info("deleting gslb domain", zap.String("domain_name", config.DomainName))

	err := p.client.DeleteDomain(ctx, &gslb.DeleteDomainReq{
		SProposer: config.Proposer,
		SDomain:   config.DomainName,
	})
	if err != nil {
		errLower := strings.ToLower(err.Error())
		if strings.Contains(errLower, "not found") || strings.Contains(errLower, "not exist") {
			p.logger.Info("gslb domain not found, treating as deleted", zap.String("domain_name", config.DomainName))
			return nil, nil
		}
		return nil, types.ErrInternal(fmt.Errorf("delete domain: %w", err))
	}

	p.logger.Info("gslb domain deleted", zap.String("domain_name", config.DomainName))
	return nil, nil
}

// Get 查询 GSLB 公网域名配置
func (p *gslbPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(rawConfig) {
		return p.getImported(ctx, rawConfig)
	}

	var config types.GSLBConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := p.validateDomainIdentifier(&config); err != nil {
		return nil, err
	}

	resp, err := p.client.GetDomainConf(ctx, &gslb.GetDomainConfReq{SDomainName: config.DomainName})
	if err != nil {
		if errors.Is(err, gslb.ErrDomainNotFound) {
			return nil, types.ErrResourceNotFound("GSLB", config.DomainName, "")
		}
		return nil, types.ErrInternal(fmt.Errorf("get domain conf: %w", err))
	}
	return toOutput(resp), nil
}

// HealthCheck 检查 GSLB 公网域名是否存在
func (p *gslbPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	var config types.GSLBConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return &types.HealthCheckResult{Healthy: false, Status: "error", Message: err.Error()}, nil
	}
	if err := p.resolveDomainName(&config); err != nil {
		return &types.HealthCheckResult{Healthy: false, Status: "error", Message: err.Error()}, nil
	}

	resp, err := p.client.GetDomainConf(ctx, &gslb.GetDomainConfReq{SDomainName: config.DomainName})
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
			Details: map[string]string{"domain_name": config.DomainName},
		}, nil
	}
	if resp.UDomainID > 0 {
		return &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "GSLB domain exists",
			Details: map[string]string{
				"domain_name": resp.SDomainName,
				"zone_name":   resp.SZoneName,
			},
		}, nil
	}
	return &types.HealthCheckResult{
		Healthy: false,
		Status:  "unhealthy",
		Message: "GSLB domain not found",
		Details: map[string]string{"domain_name": config.DomainName},
	}, nil
}

// ==================== imported 分支 ====================

// importExisting 导入已有 GSLB 域名：查询回填，存在即就绪；不存在或 domain_id=0 则失败。
func (p *gslbPlugin) importExisting(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	domainName, err := validateImportedDomainName(rawConfig)
	if err != nil {
		return nil, err
	}

	p.logger.Info("importing existing gslb domain", zap.String("domain_name", domainName))

	resp, err := p.client.GetDomainConf(ctx, &gslb.GetDomainConfReq{SDomainName: domainName})
	if err != nil {
		if errors.Is(err, gslb.ErrDomainNotFound) {
			return nil, types.ErrResourceNotFound("GSLB", domainName, "")
		}
		return nil, types.ErrInternal(fmt.Errorf("get domain conf for import: %w", err))
	}
	if resp == nil || resp.UDomainID == 0 {
		return nil, types.ErrResourceNotFound("GSLB", domainName, "")
	}

	out := toOutput(resp)
	p.logImportedCreate(ctx, domainName, rawConfig)
	return out, nil
}

func (p *gslbPlugin) getImported(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	domainName, err := validateImportedDomainName(rawConfig)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.GetDomainConf(ctx, &gslb.GetDomainConfReq{SDomainName: domainName})
	if err != nil {
		if errors.Is(err, gslb.ErrDomainNotFound) {
			return nil, types.ErrResourceNotFound("GSLB", domainName, "")
		}
		return nil, types.ErrInternal(fmt.Errorf("get imported domain conf: %w", err))
	}
	if resp == nil || resp.UDomainID == 0 {
		return nil, types.ErrResourceNotFound("GSLB", domainName, "")
	}
	return toOutput(resp), nil
}

// logImportedCreate 写入导入成功审计日志；失败不得阻断返回
func (p *gslbPlugin) logImportedCreate(ctx context.Context, domain string, rawConfig map[string]interface{}) {
	if p.logger == nil {
		return
	}
	fields := []zap.Field{
		zap.String("operator", auth.GetOperator(ctx)),
		zap.String("domain", domain),
	}
	if v, ok := stringFromConfig(rawConfig, "space_id"); ok {
		fields = append(fields, zap.String("space_id", v))
	}
	if v, ok := stringFromConfig(rawConfig, "environment_id"); ok {
		fields = append(fields, zap.String("environment_id", v))
	}
	if v, ok := stringFromConfig(rawConfig, "component"); ok {
		fields = append(fields, zap.String("component", v))
	}
	p.logger.Info("gslb imported create", fields...)
}

func stringFromConfig(config map[string]interface{}, key string) (string, bool) {
	if config == nil {
		return "", false
	}
	v, ok := config[key].(string)
	if !ok || strings.TrimSpace(v) == "" {
		return "", false
	}
	return v, true
}

// validateImportedDomainName 校验 imported 定位字段 domain_name（格式/长度；不触发 zone 白名单）
func validateImportedDomainName(rawConfig map[string]interface{}) (string, error) {
	raw, _ := rawConfig["domain_name"].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", types.ErrValidation("domain_name", "domain_name is required for imported GSLB")
	}
	if len(raw) > maxImportedDomainLen {
		return "", types.ErrValidation("domain_name",
			fmt.Sprintf("domain_name length must be <= %d", maxImportedDomainLen))
	}
	if !importedDomainRegexp.MatchString(raw) {
		return "", types.ErrValidation("domain_name", "domain_name format is invalid")
	}
	return raw, nil
}

// injectImportedAuditContext 将 RequestContext 中的审计字段写入 config（不注入写侧 owner/proposer）
func injectImportedAuditContext(config map[string]interface{}, actx plugin.ActionContext) {
	if config == nil || actx.RequestContext == nil {
		return
	}
	for _, key := range []string{"space_id", "environment_id", "component"} {
		if v := strings.TrimSpace(actx.RequestContext[key]); v != "" {
			if existing, _ := config[key].(string); strings.TrimSpace(existing) == "" {
				config[key] = v
			}
		}
	}
}

// ==================== 辅助方法 ====================

func (p *gslbPlugin) lookupZone(zoneName string) (pluginconfig.ZoneConfig, error) {
	z, ok := p.zoneMap[zoneName]
	if !ok {
		return pluginconfig.ZoneConfig{}, types.ErrValidation("zone_name",
			fmt.Sprintf("zone %q not found in configuration", zoneName))
	}
	return z, nil
}

// buildDomainName 拼接完整域名：sub_domain + "." + base_domain，确保以 "." 结尾
func buildDomainName(subDomain, baseDomain string) string {
	sub := strings.TrimSpace(subDomain)
	sub = strings.TrimSuffix(sub, ".")
	base := strings.TrimSpace(baseDomain)
	base = strings.TrimSuffix(base, ".")

	var domain string
	if sub == "" {
		domain = base
	} else {
		domain = sub + "." + base
	}

	if domain != "" && !strings.HasSuffix(domain, ".") {
		domain += "."
	}
	return domain
}

// applyCountryISPFromRR 从所有 RR 推导外层 sCountry/sISP（分号拼接）。
// 遍历最终 RR 列表（含 CNAME 默认线路与封禁国家线路），将每条 RR 的 uCountry / uISP-uProvince 用分号拼接；
// RR 列表为空时回退默认值。
func applyCountryISPFromRR(config *types.GSLBConfig) {
	if len(config.RRList) == 0 {
		if config.Country == "" {
			config.Country = fallbackCountry
		}
		if config.ISP == "" {
			config.ISP = fallbackISP
		}
		return
	}
	countries := make([]string, 0, len(config.RRList))
	isps := make([]string, 0, len(config.RRList))
	for _, rr := range config.RRList {
		countries = append(countries, fmt.Sprintf("%d", rr.UCountry))
		isps = append(isps, fmt.Sprintf("%d-%d", rr.UISP, rr.UProvince))
	}
	config.Country = strings.Join(countries, ";")
	config.ISP = strings.Join(isps, ";")
}

// buildRRAndIDC 根据 record_type 将表单字段转换为完整的 RR 列表和 IDC 列表。
// A 类型：校验 RR 唯一性和 IDC 唯一性，调用 autorun_idc_by_ip 推导 IDC（含 IDCFlag）。
// CNAME 类型：生成单条默认 RR，使用全局配置的占位 IDC。
// 两条路径在开启制裁国家封禁解析时，均在默认线路之外追加封禁国家 A 记录。
func (p *gslbPlugin) buildRRAndIDC(
	ctx context.Context,
	config *types.GSLBConfig,
) ([]types.GSLBRRConfig, []types.GSLBIdcConfig, error) {
	switch config.RecordType {
	case 5: // CNAME
		cname := config.Cname
		// CNAME 目标写成 IP 时公共解析跟不到 A 记录，仅告警留痕，由使用方为自己的写法负责
		if ip := net.ParseIP(strings.TrimSuffix(strings.TrimSpace(cname), ".")); ip != nil {
			p.logger.Warn("cname target is an IP address, public resolution may not follow",
				zap.String("cname", cname),
				zap.String("domain_name", config.DomainName),
			)
		}
		if cname != "" && !strings.HasSuffix(cname, ".") {
			cname += "."
		}
		rrList := []types.GSLBRRConfig{
			{
				UCountry:     1,
				UISP:         0,
				UProvince:    0,
				UType:        5,
				SMasterList:  cname,
				SMasterIDCID: "0",
				UTTL:         config.TTL,
				SLocalDns:    "0.0.0.0",
			},
		}
		idcList := buildCnameIdcList(p.defaultIdcId)
		if p.countryBlockEnabled(config) {
			occupied := map[rrRouteKey]struct{}{{country: 1}: {}}
			if blockRRs := p.buildCountryBlockRRs(config.TTL, occupied); len(blockRRs) > 0 {
				rrList = append(rrList, blockRRs...)
				idcList = p.mergeCountryBlockIdc(idcList)
			}
		}
		return rrList, idcList, nil

	default: // A 类型 (record_type=1 或未设置)
		if len(config.RRList) == 0 {
			return nil, nil, types.ErrValidation("rr_list", "rr_list is required for A type record")
		}

		// 校验 RR 中国家-省份-运营商组合不允许重复
		rrKeySeen := make(map[rrRouteKey]int, len(config.RRList))
		for i, rr := range config.RRList {
			k := rrRouteKey{rr.UCountry, rr.UISP, rr.UProvince}
			if prev, dup := rrKeySeen[k]; dup {
				return nil, nil, types.ErrValidation("rr_list",
					fmt.Sprintf("rr_list[%d] 与 rr_list[%d] 的 country/ISP/province 组合重复（%d/%d/%d），GSLB 不允许重复路由",
						i, prev, rr.UCountry, rr.UISP, rr.UProvince))
			}
			rrKeySeen[k] = i
		}

		// 收集所有 IP（封禁占位 IP 的 IDC 固定，无需送 autorun_idc_by_ip 推导）
		ips := make([]string, 0, len(config.RRList))
		for _, rr := range config.RRList {
			if rr.IP != "" && !isCountryBlockIP(rr.IP) {
				ips = append(ips, rr.IP)
			}
		}

		// 调用 autorun_idc_by_ip 获取 IP → {IDC ID, IDC Flag} 映射
		idcByIP := make(map[string]ipIDCInfo, len(ips))
		if len(ips) > 0 {
			autorunResp, err := p.client.AutorunIdcByIP(ctx, &gslb.AutorunIdcByIPReq{
				Flag:           0,
				IP:             strings.Join(ips, ";"),
				IsMergedByCity: 1,
				IPType:         "ipv4",
			})
			if err != nil {
				return nil, nil, types.ErrInternal(fmt.Errorf("autorun_idc_by_ip: %w", err))
			}
			for _, idc := range autorunResp.IDCConfigs {
				idcByIP[idc.StrIPList] = ipIDCInfo{idcID: idc.IDCID, idcFlag: idc.IDCFlag}
			}
		}

		// 校验不同 IP 对应的 IDC ID 不允许重复；封禁占位 IP 允许被多条 RR 共用
		idcIDSeen := make(map[int]string, len(ips))
		for _, rr := range config.RRList {
			if rr.IP == "" || isCountryBlockIP(rr.IP) {
				continue
			}
			info, ok := idcByIP[rr.IP]
			if !ok {
				continue
			}
			if prevIP, dup := idcIDSeen[info.idcID]; dup {
				return nil, nil, types.ErrValidation("rr_list",
					fmt.Sprintf("IP %s 与 %s 属于同一 IDC（%d），GSLB 要求每条 RR 对应唯一 IDC",
						rr.IP, prevIP, info.idcID))
			}
			idcIDSeen[info.idcID] = rr.IP
		}

		// 构建 RR 列表
		rrList := make([]types.GSLBRRConfig, 0, len(config.RRList))
		for _, rr := range config.RRList {
			masterIDCID := ""
			if idcID, ok := resolveIdcID(rr.IP, idcByIP); ok {
				masterIDCID = strconv.Itoa(idcID)
			}
			rrList = append(rrList, types.GSLBRRConfig{
				UCountry:     rr.UCountry,
				UISP:         rr.UISP,
				UProvince:    rr.UProvince,
				UType:        1,
				UTTL:         config.TTL,
				SMasterList:  rr.IP,
				SMasterIDCID: masterIDCID,
				SLocalDns:    "0.0.0.0",
			})
		}

		// 构建 IDC 列表（使用 autorun 返回的 IDCFlag，不再固定为 0）
		type idcEntry struct {
			id   int
			flag int
			ips  []string
		}
		idcOrder := make([]int, 0, len(config.RRList))
		idcMap := make(map[int]*idcEntry, len(config.RRList))
		for _, rr := range config.RRList {
			if rr.IP == "" {
				continue
			}
			idcID, ok := resolveIdcID(rr.IP, idcByIP)
			if !ok {
				continue
			}
			entry, exists := idcMap[idcID]
			if !exists {
				entry = &idcEntry{id: idcID, flag: resolveIdcFlag(rr.IP, idcByIP)}
				idcMap[idcID] = entry
				idcOrder = append(idcOrder, idcID)
			}
			if !slices.Contains(entry.ips, rr.IP) {
				entry.ips = append(entry.ips, rr.IP)
			}
		}
		idcList := make([]types.GSLBIdcConfig, 0, len(idcOrder))
		for _, idcID := range idcOrder {
			e := idcMap[idcID]
			idcList = append(idcList, types.GSLBIdcConfig{
				UIdcId:   e.id,
				UIdcFlag: e.flag,
				SIPList:  strings.Join(e.ips, ";"),
			})
		}

		if p.countryBlockEnabled(config) {
			occupied := make(map[rrRouteKey]struct{}, len(rrKeySeen))
			for k := range rrKeySeen {
				occupied[k] = struct{}{}
			}
			blockRRs := p.buildCountryBlockRRs(config.TTL, occupied)
			if len(blockRRs) > 0 {
				rrList = append(rrList, blockRRs...)
				idcList = p.mergeCountryBlockIdc(idcList)
			}
		}
		return rrList, idcList, nil
	}
}

// rrRouteKey GSLB 路由维度唯一键（国家 / 运营商 / 省份）
type rrRouteKey struct{ country, isp, province int }

// ipIDCInfo autorun_idc_by_ip 推导出的 IP 归属信息
type ipIDCInfo struct {
	idcID   int
	idcFlag int
}

// isCountryBlockIP 判断 IP 是否为封禁解析占位 IP
func isCountryBlockIP(ip string) bool {
	return ip == countryBlockIP
}

// resolveIdcID 解析 IP 归属的 IDC ID：封禁占位 IP 直接使用占位 IDC，其余取 autorun 推导结果
func resolveIdcID(ip string, idcByIP map[string]ipIDCInfo) (int, bool) {
	if isCountryBlockIP(ip) {
		return countryBlockIdcID, true
	}
	info, ok := idcByIP[ip]
	return info.idcID, ok
}

// resolveIdcFlag 解析 IP 归属 IDC 的 IDCFlag，封禁占位 IDC 固定为 1
func resolveIdcFlag(ip string, idcByIP map[string]ipIDCInfo) int {
	if isCountryBlockIP(ip) {
		return 1
	}
	return idcByIP[ip].idcFlag
}

// countryBlockEnabled 判定是否需要补齐制裁国家封禁解析。
// 组件显式设置 enable_country_block 时优先生效，未设置时回退平台配置 gslb.enable_country_block。
func (p *gslbPlugin) countryBlockEnabled(config *types.GSLBConfig) bool {
	if config.EnableCountryBlock != nil {
		return *config.EnableCountryBlock
	}
	return p.enableCountryBlock
}

// buildCountryBlockRRs 生成制裁国家封禁 A 记录，全部指向占位 IP。
// occupied 中已存在的路由（业务自行声明了同国家线路）跳过，避免触发 GSLB 的重复路由限制。
func (p *gslbPlugin) buildCountryBlockRRs(ttl int, occupied map[rrRouteKey]struct{}) []types.GSLBRRConfig {
	idcID := strconv.Itoa(countryBlockIdcID)
	blockRRs := make([]types.GSLBRRConfig, 0, len(countryBlockCountries))
	for _, country := range countryBlockCountries {
		key := rrRouteKey{country: country}
		if _, exists := occupied[key]; exists {
			p.logger.Info("skip country block rr, route already declared",
				zap.Int("country", country))
			continue
		}
		occupied[key] = struct{}{}
		blockRRs = append(blockRRs, types.GSLBRRConfig{
			UCountry:     country,
			UISP:         0,
			UProvince:    0,
			UType:        1,
			UTTL:         ttl,
			SMasterList:  countryBlockIP,
			SMasterIDCID: idcID,
			SLocalDns:    "0.0.0.0",
		})
	}
	return blockRRs
}

// mergeCountryBlockIdc 将封禁占位 IP 并入 IDC 列表：占位 IDC 已存在则合并 IP，否则追加一条
func (p *gslbPlugin) mergeCountryBlockIdc(idcList []types.GSLBIdcConfig) []types.GSLBIdcConfig {
	for i, idc := range idcList {
		if idc.UIdcId != countryBlockIdcID {
			continue
		}
		if slices.Contains(strings.Split(idc.SIPList, ";"), countryBlockIP) {
			return idcList
		}
		if idc.SIPList == "" {
			idcList[i].SIPList = countryBlockIP
		} else {
			idcList[i].SIPList = idc.SIPList + ";" + countryBlockIP
		}
		return idcList
	}
	return append(idcList, types.GSLBIdcConfig{
		UIdcId:   countryBlockIdcID,
		UIdcFlag: 1,
		SIPList:  countryBlockIP,
	})
}

func (p *gslbPlugin) validateCreateConfig(config *types.GSLBConfig) error {
	if config.ZoneName == "" {
		return types.ErrValidation("zone_name", "zone_name is required")
	}
	if config.SubDomain == "" {
		return types.ErrValidation("sub_domain", "sub_domain is required")
	}
	if config.Owner == "" {
		return types.ErrValidation("owner", "owner is required")
	}
	if config.TTL <= 0 {
		return types.ErrValidation("ttl", "ttl must be greater than 0")
	}
	if config.Department == "" {
		return types.ErrValidation("department", "department is required")
	}
	if config.Business1 == "" {
		return types.ErrValidation("business1", "business1 is required")
	}
	if config.Business2 == "" {
		return types.ErrValidation("business2", "business2 is required")
	}
	if config.Remark == "" {
		return types.ErrValidation("remark", "remark is required")
	}
	// record_type=5(CNAME) 时需要 cname 字段；其他情况需要 rr_list
	if config.RecordType == 5 {
		if config.Cname == "" {
			return types.ErrValidation("cname", "cname is required for CNAME record type")
		}
	} else {
		if len(config.RRList) == 0 {
			return types.ErrValidation("rr_list", "rr_list is required and must not be empty for A record type")
		}
	}
	return nil
}

func (p *gslbPlugin) validateUpdateConfig(config *types.GSLBConfig) error {
	if err := p.resolveDomainName(config); err != nil {
		return err
	}
	if config.Owner == "" {
		return types.ErrValidation("owner", "owner is required")
	}
	if config.TTL <= 0 {
		return types.ErrValidation("ttl", "ttl must be greater than 0")
	}
	if config.Department == "" {
		return types.ErrValidation("department", "department is required")
	}
	if config.Business1 == "" {
		return types.ErrValidation("business1", "business1 is required")
	}
	if config.Business2 == "" {
		return types.ErrValidation("business2", "business2 is required")
	}
	if config.Remark == "" {
		return types.ErrValidation("remark", "remark is required")
	}
	// record_type=5(CNAME) 时需要 cname 字段；其他情况需要 rr_list
	if config.RecordType == 5 {
		if config.Cname == "" {
			return types.ErrValidation("cname", "cname is required for CNAME record type")
		}
	} else {
		if len(config.RRList) == 0 {
			return types.ErrValidation("rr_list", "rr_list is required and must not be empty for A record type")
		}
	}
	return nil
}

// resolveDomainName 当 domain_name 为空时，尝试从 zone_name + sub_domain 推导并回填。
// 用于 Create 后续生命周期操作复用原始配置的场景。
func (p *gslbPlugin) resolveDomainName(config *types.GSLBConfig) error {
	if config.DomainName != "" {
		return nil
	}
	if config.ZoneName == "" || config.SubDomain == "" {
		return types.ErrValidation("domain_name",
			"domain_name is required (or provide zone_name + sub_domain)")
	}
	zone, err := p.lookupZone(config.ZoneName)
	if err != nil {
		return err
	}
	config.DomainName = buildDomainName(config.SubDomain, zone.BaseDomain)
	return nil
}

func (p *gslbPlugin) validateDomainIdentifier(config *types.GSLBConfig) error {
	return p.resolveDomainName(config)
}

func toOutput(resp *gslb.GetDomainConfResp) *types.GSLBOutput {
	out := &types.GSLBOutput{
		Domain:     strings.TrimSuffix(resp.SDomainName, "."),
		DomainID:   resp.UDomainID,
		DomainName: resp.SDomainName,
		ZoneID:     resp.UZoneID,
		ZoneName:   resp.SZoneName,
		TTL:        resp.UTTL,
		Country:    resp.SCountry,
		ISP:        resp.SISP,
		Comment:    resp.SComment,
		IdcCount:   resp.UIDCCount,
		RRCount:    resp.URRCount,
		Status: types.UnifiedStatus{
			Ready:   resp.UDomainID > 0,
			Phase:   "active",
			Message: "GSLB domain is active",
		},
	}
	out.IdcList = make([]types.GSLBIdcConfig, 0, len(resp.Idc))
	for _, idc := range resp.Idc {
		out.IdcList = append(out.IdcList, types.GSLBIdcConfig{
			UIdcId:   idc.UIdcId,
			UIdcFlag: idc.UIdcFlag,
			SIPList:  idc.SIPList,
		})
	}
	out.RRList = make([]types.GSLBRRConfig, 0, len(resp.RR))
	for _, rr := range resp.RR {
		out.RRList = append(out.RRList, types.GSLBRRConfig{
			UCountry:     rr.UCountry,
			UISP:         rr.UISP,
			UProvince:    rr.UProvince,
			UTTL:         rr.UTTL,
			UType:        rr.UType,
			SLocalDns:    rr.SLocalDns,
			SMasterIDCID: rr.SMasterIDCID,
			SMasterList:  rr.SMasterList,
			SSlaveIDCID:  rr.SSlaveIDCID,
			SSlaveList:   rr.SSlaveList,
			UFlag:        rr.UFlag,
		})
	}
	return out
}

// buildCnameIdcList 为 CNAME 类型域名构建占位 IDC 列表。
// GSLB API 要求 Idc 列表不为空，CNAME 类型使用全局配置的 default_idc_id，IP 固定为 0.0.0.0。
func buildCnameIdcList(defaultIdcId int) []types.GSLBIdcConfig {
	return []types.GSLBIdcConfig{
		{
			UIdcId:   defaultIdcId,
			UIdcFlag: 1,
			SIPList:  "0.0.0.1",
		},
	}
}

func toGSLBIdcRecords(configs []types.GSLBIdcConfig) []gslb.IdcRecord {
	records := make([]gslb.IdcRecord, 0, len(configs))
	for _, c := range configs {
		records = append(records, gslb.IdcRecord{
			UIdcId:   c.UIdcId,
			UIdcFlag: c.UIdcFlag,
			SIPList:  c.SIPList,
		})
	}
	return records
}

func toGSLBRRRecords(configs []types.GSLBRRConfig) []gslb.RRRecord {
	records := make([]gslb.RRRecord, 0, len(configs))
	for _, c := range configs {
		records = append(records, gslb.RRRecord{
			UCountry:     c.UCountry,
			UISP:         c.UISP,
			UProvince:    c.UProvince,
			UTTL:         c.UTTL,
			UType:        c.UType,
			SLocalDns:    c.SLocalDns,
			SMasterIDCID: c.SMasterIDCID,
			SMasterList:  c.SMasterList,
			SSlaveIDCID:  c.SSlaveIDCID,
			SSlaveList:   c.SSlaveList,
			UFlag:        c.UFlag,
		})
	}
	return records
}
