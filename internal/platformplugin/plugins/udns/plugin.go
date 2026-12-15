// Package udns 提供 UDNS 域名组件插件实现。
//
// 通过 UDNS OpenAPI 管理内网 DNS 域名记录，支持 managed（托管创建）与 imported（导入纳管）。
package udns

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"go.uber.org/zap"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/udns"
	"github.com/Tencent/bk-env-governance/pkg/auth"
)

// importedDomainRegexp 与模板 fullDomainPattern 对齐的完整域名格式校验
var importedDomainRegexp = regexp.MustCompile(fullDomainPattern)

const maxImportedDomainLen = 253

const (
	deleteReason = "deleted by env-governance"
	defaultTTL   = 600
	defaultRoute = "0-0-0"
)

// udnsPlugin UDNS 插件实现
type udnsPlugin struct {
	*plugin.BasePlugin
	udnsClient udns.Client
	cfg        pluginconfig.UDNSServiceConfig
	logger     *zap.Logger
}

// New 创建 UDNS 插件实例
func New(udnsClient udns.Client, cfg pluginconfig.UDNSServiceConfig, logger *zap.Logger) plugin.Plugin {
	tmpl := udnsTemplate(cfg.BaseDomains)
	return &udnsPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeUDNS, tmpl),
		udnsClient: udnsClient,
		cfg:        cfg,
		logger:     logger,
	}
}

func (p *udnsPlugin) injectOwner(config map[string]interface{}, actx plugin.ActionContext) {
	plugin.InjectStringIfEmpty(config, "owner", actx.Operator)
	plugin.InjectStringIfEmpty(config, "owner", p.cfg.TestOwner)
}

func (p *udnsPlugin) EnrichConfig(action types.ActionType, config map[string]interface{}, actx plugin.ActionContext) {
	// imported：不注入 owner/operator；仅透传审计所需的 RequestContext 字段
	if plugin.IsImported(config) {
		injectImportedAuditContext(config, actx)
		return
	}
	switch action {
	case types.ActionCreate:
		p.injectOwner(config, actx)
	case types.ActionUpdate:
		plugin.InjectStringIfEmpty(config, "operator", actx.Operator)
		p.injectOwner(config, actx)
	case types.ActionDelete:
		plugin.InjectStringIfEmpty(config, "operator", actx.Operator)
	}
}

// injectImportedAuditContext 将 RequestContext 中的审计字段写入 config（不注入写侧 owner/operator）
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

// ==================== 资源操作实现 ====================

// Create 创建或导入 UDNS 域名记录（按 instance_type 分支）
func (p *udnsPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(rawConfig) {
		return p.importExisting(ctx, rawConfig)
	}

	var config types.UDNSConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := p.validateCreateConfig(&config); err != nil {
		return nil, err
	}

	fullDomain := buildFullDomain(config.BaseDomain, config.SubDomain)
	p.logger.Info("creating udns domain",
		zap.String("full_domain", fullDomain),
		zap.String("owner", config.Owner),
	)

	// 检查域名是否已存在
	resp, err := p.udnsClient.QueryDomain(ctx, &udns.QueryDomainReq{Name: []string{fullDomain}})
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("query domain before create: %w", err))
	}
	if resp.Count > 0 {
		return nil, types.ErrResourceExists("UDNS", fullDomain, "")
	}

	uttl := config.UTTL
	if uttl <= 0 {
		uttl = defaultTTL
	}
	zone := deriveZone(config.BaseDomain)

	// 根据 record_type 构建 domain configs
	domainConfigs := buildDomainConfigs(&config)

	addReq := []*udns.AddDomainReq{
		{
			Name:             fullDomain,
			Owner:            config.Owner,
			Operator:         config.Operator,
			UTTL:             uttl,
			Zone:             zone,
			Config:           domainConfigs,
			Description:      config.Description,
			BusinessName:     config.BusinessName,
			BusinessGroup:    config.BusinessGroup,
			BelongProduction: config.BelongProduction,
			Environment:      config.Environment,
		},
	}

	results, err := p.udnsClient.AddDomain(ctx, addReq)
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("add domain: %w", err))
	}
	r, ok := results[fullDomain]
	if !ok || r == nil || !r.Success {
		msg := "unknown"
		if r != nil {
			msg = r.Message
		}
		return nil, types.ErrInternal(fmt.Errorf("add domain failed: %s", msg))
	}

	p.logger.Info("udns domain created", zap.String("full_domain", fullDomain))
	return &types.UDNSOutput{
		Domain:           strings.TrimSuffix(fullDomain, "."),
		FullDomain:       fullDomain,
		Owner:            config.Owner,
		Operator:         config.Operator,
		UTTL:             uttl,
		Description:      config.Description,
		Config:           domainConfigsToOutput(domainConfigs),
		BusinessName:     config.BusinessName,
		BusinessGroup:    config.BusinessGroup,
		BelongProduction: config.BelongProduction,
		Environment:      config.Environment,
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   "creating",
			Message: "Domain created, awaiting confirmation",
		},
	}, nil
}

// Delete 删除或解除纳管 UDNS 域名记录（幂等）
// imported：方法第一行解绑，零外部删除调用
func (p *udnsPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(rawConfig) {
		p.logger.Info("unmanaging imported udns domain (not deleting external resource)")
		return nil, nil
	}

	var config types.UDNSConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := p.validateDomainIdentifier(&config); err != nil {
		return nil, err
	}

	fullDomain := buildFullDomain(config.BaseDomain, config.SubDomain)
	p.logger.Info("deleting udns domain", zap.String("full_domain", fullDomain))

	results, err := p.udnsClient.DeleteDomain(ctx, &udns.DeleteDomainReq{
		Name:   []string{fullDomain},
		Reason: deleteReason,
	})
	if err != nil {
		errText := strings.ToLower(err.Error())
		if strings.Contains(errText, "not found") || strings.Contains(errText, "not exist") {
			p.logger.Info("udns domain not found, treating as deleted", zap.String("full_domain", fullDomain))
			return nil, nil
		}
		return nil, types.ErrInternal(fmt.Errorf("delete domain: %w", err))
	}

	r, ok := results[fullDomain]
	if ok && r != nil && !r.Success {
		return nil, types.ErrInternal(fmt.Errorf("delete domain failed: %s", r.Message))
	}
	p.logger.Info("udns domain deleted", zap.String("full_domain", fullDomain))
	return nil, nil
}

// Get 获取 UDNS 域名记录
func (p *udnsPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	if plugin.IsImported(rawConfig) {
		return p.getImported(ctx, rawConfig)
	}

	var config types.UDNSConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := p.validateDomainIdentifier(&config); err != nil {
		return nil, err
	}

	fullDomain := buildFullDomain(config.BaseDomain, config.SubDomain)
	resp, err := p.udnsClient.QueryDomain(ctx, &udns.QueryDomainReq{Name: []string{fullDomain}})
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("query domain: %w", err))
	}
	if resp.Count == 0 || len(resp.Data) == 0 {
		return nil, types.ErrResourceNotFound("UDNS", fullDomain, "")
	}
	return toOutput(&resp.Data[0]), nil
}

// HealthCheck 检查 UDNS 域名记录是否存在
func (p *udnsPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	var config types.UDNSConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return &types.HealthCheckResult{Healthy: false, Status: "error", Message: err.Error()}, nil
	}
	if err := p.validateDomainIdentifier(&config); err != nil {
		return &types.HealthCheckResult{Healthy: false, Status: "error", Message: err.Error()}, nil
	}

	fullDomain := buildFullDomain(config.BaseDomain, config.SubDomain)
	resp, err := p.udnsClient.QueryDomain(ctx, &udns.QueryDomainReq{Name: []string{fullDomain}})
	if err != nil {
		return &types.HealthCheckResult{Healthy: false, Status: "error", Message: err.Error()}, nil
	}
	if resp.Count > 0 && len(resp.Data) > 0 {
		return &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "UDNS domain exists",
			Details: map[string]string{"full_domain": fullDomain},
		}, nil
	}
	return &types.HealthCheckResult{
		Healthy: false,
		Status:  "unhealthy",
		Message: "UDNS domain not found",
		Details: map[string]string{"full_domain": fullDomain},
	}, nil
}

// Update 更新 UDNS 域名记录
func (p *udnsPlugin) Update(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.UDNSConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if config.UTTL <= 0 {
		config.UTTL = defaultTTL
	}
	if err := p.validateUpdateConfig(&config); err != nil {
		return nil, err
	}

	fullDomain := buildFullDomain(config.BaseDomain, config.SubDomain)
	p.logger.Info("updating udns domain",
		zap.String("full_domain", fullDomain),
		zap.String("owner", config.Owner),
	)

	resp, err := p.udnsClient.QueryDomain(ctx, &udns.QueryDomainReq{Name: []string{fullDomain}})
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("query domain before update: %w", err))
	}
	if resp.Count == 0 || len(resp.Data) == 0 {
		return nil, types.ErrResourceNotFound("UDNS", fullDomain, "")
	}

	// 根据 record_type 构建 domain configs
	domainConfigs := buildDomainConfigs(&config)

	modReq := toModDomainReq(&config, fullDomain, domainConfigs)
	results, err := p.udnsClient.ModDomain(ctx, []*udns.ModDomainReq{modReq})
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("mod domain: %w", err))
	}
	r, ok := results[fullDomain]
	if !ok || r == nil || !r.Success {
		msg := "unknown"
		if r != nil {
			msg = r.Message
		}
		return nil, types.ErrInternal(fmt.Errorf("mod domain failed: %s", msg))
	}

	queryResp, err := p.udnsClient.QueryDomain(ctx, &udns.QueryDomainReq{Name: []string{fullDomain}})
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("query domain after update: %w", err))
	}
	if queryResp.Count == 0 || len(queryResp.Data) == 0 {
		return nil, types.ErrInternal(fmt.Errorf("domain not found after update"))
	}

	p.logger.Info("udns domain updated", zap.String("full_domain", fullDomain))
	return toOutput(&queryResp.Data[0]), nil
}

// ==================== imported 分支 ====================

// importExisting 导入已有 UDNS 域名：查询回填，存在即就绪；不存在则部署失败。
func (p *udnsPlugin) importExisting(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	fullDomain, err := validateImportedDomain(rawConfig)
	if err != nil {
		return nil, err
	}

	p.logger.Info("importing existing udns domain", zap.String("full_domain", fullDomain))

	resp, err := p.udnsClient.QueryDomain(ctx, &udns.QueryDomainReq{Name: []string{fullDomain}})
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("query domain for import: %w", err))
	}
	if resp.Count == 0 || len(resp.Data) == 0 {
		return nil, types.ErrResourceNotFound("UDNS", fullDomain, "")
	}
	if resp.Count > 1 {
		p.logger.Warn("udns query returned multiple records for imported domain, using the first",
			zap.String("full_domain", fullDomain),
			zap.Int("count", resp.Count),
		)
	}

	out := toOutput(&resp.Data[0])
	p.logImportedCreate(ctx, fullDomain, rawConfig)
	return out, nil
}

func (p *udnsPlugin) getImported(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	fullDomain, err := validateImportedDomain(rawConfig)
	if err != nil {
		return nil, err
	}

	resp, err := p.udnsClient.QueryDomain(ctx, &udns.QueryDomainReq{Name: []string{fullDomain}})
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("query imported domain: %w", err))
	}
	if resp.Count == 0 || len(resp.Data) == 0 {
		return nil, types.ErrResourceNotFound("UDNS", fullDomain, "")
	}
	return toOutput(&resp.Data[0]), nil
}

// logImportedCreate 写入导入成功审计日志；失败不得阻断返回
func (p *udnsPlugin) logImportedCreate(ctx context.Context, domain string, rawConfig map[string]interface{}) {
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
	p.logger.Info("udns imported create", fields...)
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

// validateImportedDomain 校验并归一化 imported 定位字段 full_domain（绕开 base+sub 校验）
func validateImportedDomain(rawConfig map[string]interface{}) (string, error) {
	raw, _ := rawConfig["full_domain"].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", types.ErrValidation("full_domain", "full_domain is required for imported UDNS")
	}
	if len(raw) > maxImportedDomainLen {
		return "", types.ErrValidation("full_domain",
			fmt.Sprintf("full_domain length must be <= %d", maxImportedDomainLen))
	}
	if !importedDomainRegexp.MatchString(raw) {
		return "", types.ErrValidation("full_domain", "full_domain format is invalid")
	}
	return ensureTrailingDot(raw), nil
}

// ==================== 辅助方法 ====================

func (p *udnsPlugin) validateDomainIdentifier(config *types.UDNSConfig) error {
	if config.BaseDomain == "" {
		return types.ErrValidation("base_domain", "base_domain is required")
	}
	if config.SubDomain == "" {
		return types.ErrValidation("sub_domain", "sub_domain is required")
	}
	return nil
}

func (p *udnsPlugin) validateCreateConfig(config *types.UDNSConfig) error {
	if err := p.validateDomainIdentifier(config); err != nil {
		return err
	}
	if config.Owner == "" {
		return types.ErrValidation("owner", "owner is required")
	}
	// record_type=5(CNAME) 时需要 cname；其他类型需要 config 数组
	if config.RecordType == 5 {
		if config.Cname == "" {
			return types.ErrValidation("cname", "cname is required for CNAME record type")
		}
	} else {
		if len(config.Config) == 0 {
			return types.ErrValidation("config", "config must contain at least one record for A record type")
		}
		for _, c := range config.Config {
			if c.Content == "" {
				return types.ErrValidation("config.content", "content is required in config")
			}
		}
		if err := validateRoutes(config.Config); err != nil {
			return err
		}
	}
	return nil
}

func (p *udnsPlugin) validateUpdateConfig(config *types.UDNSConfig) error {
	if err := p.validateDomainIdentifier(config); err != nil {
		return err
	}
	if config.Owner == "" {
		return types.ErrValidation("owner", "owner is required")
	}
	// record_type=5(CNAME) 时需要 cname；其他类型需要 config 数组
	if config.RecordType == 5 {
		if config.Cname == "" {
			return types.ErrValidation("cname", "cname is required for CNAME record type")
		}
	} else {
		if len(config.Config) == 0 {
			return types.ErrValidation("config", "config must contain at least one record")
		}
		for _, c := range config.Config {
			if c.Content == "" {
				return types.ErrValidation("config.content", "content is required in config")
			}
		}
		if err := validateRoutes(config.Config); err != nil {
			return err
		}
	}
	if config.UTTL <= 0 {
		return types.ErrValidation("uttl", "uttl must be greater than 0")
	}
	return nil
}

// validateRoutes 校验 A 类解析记录的线路配置：
//   - 不允许重复路由
//   - 有非默认路由时，必须同时包含默认路由（0-0-0），否则 UDNS API 报
//     "ipv6 doesn't has default rr[country-0-0]!" 错误
func validateRoutes(configs []types.UDNSDomainConfig) error {
	seen := make(map[string]bool, len(configs))
	hasDefault := false
	hasNonDefault := false
	for _, c := range configs {
		route := c.Route
		if route == "" {
			route = defaultRoute
		}
		if seen[route] {
			return types.ErrValidation("config.route",
				fmt.Sprintf("duplicate route %q: each route can only appear once", route))
		}
		seen[route] = true
		if route == defaultRoute {
			hasDefault = true
		} else {
			hasNonDefault = true
		}
	}
	if hasNonDefault && !hasDefault {
		return types.ErrValidation("config.route",
			"a default route (0-0-0) is required when using geographic routes")
	}
	return nil
}

// buildDomainConfigs 根据 record_type 将表单字段转换为 UDNS API 期望的 DomainConfig 列表。
// A/AAAA 类型：遍历 config，统一设置 uType = record_type，并确保默认线路（0-0-0）排在首位。
// CNAME 类型：从 cname 生成单条 config。
//
// UDNS API 约束：当配置中含有非默认线路时，默认线路记录必须先于其他线路被 UDNS 处理，
// 否则 UDNS 会报 "doesn't has default rr[country-0-0]" 错误。
func buildDomainConfigs(config *types.UDNSConfig) []udns.DomainConfig {
	if config.RecordType == 5 {
		return []udns.DomainConfig{
			{Content: config.Cname, Route: defaultRoute, UType: 5},
		}
	}
	uType := config.RecordType
	if uType == 0 {
		uType = 1
	}
	domainConfigs := make([]udns.DomainConfig, 0, len(config.Config))
	for _, c := range config.Config {
		route := c.Route
		if route == "" {
			route = defaultRoute
		}
		domainConfigs = append(domainConfigs, udns.DomainConfig{
			Content: c.Content,
			Route:   route,
			UType:   uType,
		})
	}
	// 默认线路必须排在首位，确保 UDNS 按正确顺序处理
	sortDefaultRouteFirst(domainConfigs)
	return domainConfigs
}

// sortDefaultRouteFirst 将 defaultRoute（0-0-0）条目移动到切片首位，其余顺序不变。
func sortDefaultRouteFirst(configs []udns.DomainConfig) {
	for i, c := range configs {
		if c.Route == defaultRoute && i != 0 {
			configs[0], configs[i] = configs[i], configs[0]
			break
		}
	}
}

// domainConfigsToOutput 将 udns.DomainConfig 转为 types.UDNSDomainConfig
func domainConfigsToOutput(configs []udns.DomainConfig) []types.UDNSDomainConfig {
	out := make([]types.UDNSDomainConfig, 0, len(configs))
	for _, c := range configs {
		out = append(out, types.UDNSDomainConfig{
			Content: c.Content,
			Route:   c.Route,
			UType:   c.UType,
		})
	}
	return out
}

// buildFullDomain 拼接完整域名并确保以 . 结尾
// baseDomain 可能为 "*.dev.example.com."，需去掉 "*." 再与 subDomain 拼接
func buildFullDomain(baseDomain, subDomain string) string {
	base := strings.TrimSpace(baseDomain)
	base = strings.TrimPrefix(base, "*.")
	base = strings.TrimSuffix(base, ".")
	sub := strings.TrimSpace(subDomain)
	sub = strings.TrimSuffix(sub, ".")
	if sub == "" {
		return ensureTrailingDot(base)
	}
	return ensureTrailingDot(sub + "." + base)
}

func ensureTrailingDot(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if !strings.HasSuffix(s, ".") {
		return s + "."
	}
	return s
}

// deriveZone 从 base_domain 解析 zone（如 example.com.）
func deriveZone(baseDomain string) string {
	base := strings.TrimPrefix(strings.TrimSpace(baseDomain), "*.")
	base = strings.TrimSuffix(base, ".")
	parts := strings.FieldsFunc(base, func(r rune) bool { return r == '.' })
	if len(parts) >= 2 {
		return parts[len(parts)-2] + "." + parts[len(parts)-1] + "."
	}
	if len(parts) == 1 {
		return parts[0] + "."
	}
	return ""
}

func toModDomainReq(config *types.UDNSConfig, fullDomain string, domainConfigs []udns.DomainConfig) *udns.ModDomainReq {
	return &udns.ModDomainReq{
		Name:             fullDomain,
		Owner:            config.Owner,
		Operator:         config.Operator,
		UTTL:             config.UTTL,
		Config:           domainConfigs,
		Description:      config.Description,
		BusinessName:     config.BusinessName,
		BusinessGroup:    config.BusinessGroup,
		BelongProduction: config.BelongProduction,
		Environment:      config.Environment,
	}
}

func toOutput(r *udns.DomainRecord) *types.UDNSOutput {
	config := make([]types.UDNSDomainConfig, 0, len(r.Config))
	for _, c := range r.Config {
		config = append(config, types.UDNSDomainConfig{
			Content: c.Content,
			Route:   c.Route,
			UType:   c.UType,
		})
	}
	return &types.UDNSOutput{
		Domain:           strings.TrimSuffix(r.Name, "."),
		FullDomain:       r.Name,
		Owner:            r.Owner,
		Operator:         r.Operator,
		UTTL:             r.UTTL,
		Description:      r.Description,
		Config:           config,
		BusinessName:     r.BusinessName,
		BusinessGroup:    r.BusinessGroup,
		BelongProduction: r.BelongProduction,
		Environment:      r.Environment,
		Status:           toUnifiedStatus(r),
	}
}

func toUnifiedStatus(r *udns.DomainRecord) types.UnifiedStatus {
	if r == nil {
		return types.UnifiedStatus{Ready: false, Phase: "unknown", Message: "no record"}
	}
	return types.UnifiedStatus{
		Ready:   true,
		Phase:   "active",
		Message: "Domain record exists",
	}
}
