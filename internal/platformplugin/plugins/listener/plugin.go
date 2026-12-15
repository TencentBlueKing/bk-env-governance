// Package listener 提供 CLB 监听器插件实现。
package listener

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	listenerPhasePending = "pending"
	listenerPhaseRunning = "running"
)

type listenerPlugin struct {
	*plugin.BasePlugin
	hcmClient hcm.Client
	logger    *zap.Logger
}

type listenerActionDebugInfo struct {
	Action           string `json:"action"`
	BkBizID          int64  `json:"bk_biz_id"`
	HCMLBID          string `json:"hcm_lb_id,omitempty"`
	ListenerID       string `json:"listener_id,omitempty"`
	CloudID          string `json:"cloud_id,omitempty"`
	TargetGroupID    string `json:"target_group_id,omitempty"`
	Name             string `json:"name,omitempty"`
	Protocol         string `json:"protocol,omitempty"`
	Port             int    `json:"port,omitempty"`
	EndPort          int    `json:"end_port,omitempty"`
	Scheduler        string `json:"scheduler,omitempty"`
	SessionType      string `json:"session_type,omitempty"`
	SessionExpire    int    `json:"session_expire"`
	DefaultDomain    string `json:"default_domain,omitempty"`
	DefaultURL       string `json:"default_url,omitempty"`
	SniSwitch        int    `json:"sni_switch,omitempty"`
	RuleCount        int    `json:"rule_count"`
	HasCertificate   bool   `json:"has_certificate"`
	HasOutputValues  bool   `json:"has_output_values"`
	TaskManagementID string `json:"task_management_id,omitempty"`
}

// New 创建监听器插件实例。
func New(hcmClient hcm.Client, logger *zap.Logger) plugin.Plugin {
	tmpl := listenerTemplate()
	return &listenerPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeListener, tmpl),
		hcmClient:  hcmClient,
		logger:     logger,
	}
}

// Create 创建监听器与规则。
func (p *listenerPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	normalizeRawCertCloudIDs(rawConfig)
	var config types.ListenerConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	normalizeListenerConfig(&config)
	p.logActionInputs("create", rawConfig, &config)
	existingListenerID := strings.TrimSpace(extractString(rawConfig, "listener_id"))
	existingCloudListenerID := strings.TrimSpace(extractString(rawConfig, "cloud_id"))
	if existingListenerID != "" || existingCloudListenerID != "" {
		return attachTaskID(&types.ListenerOutput{
			ListenerID:    existingListenerID,
			CloudID:       existingCloudListenerID,
			Name:          config.Name,
			Protocol:      config.Protocol,
			Port:          config.Port,
			TargetGroupID: config.TargetGroupID,
			RuleCount:     0,
			Status: types.UnifiedStatus{
				Ready:   false,
				Phase:   listenerPhasePending,
				Message: "监听器已存在，跳过重复创建",
			},
			BindingStatus: "",
		}, extractString(rawConfig, "task_management_id")), nil
	}
	if err := validateCreateConfig(&config); err != nil {
		return nil, err
	}
	if err := p.ensureLoadBalancerReady(ctx, &config); err != nil {
		return nil, err
	}

	listenerID, err := p.hcmClient.CreateBizListener(ctx, config.BkBizID, config.HCMLBID, buildCreateListenerReq(&config))
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to create listener: %w", err))
	}

	return attachTaskID(&types.ListenerOutput{
		ListenerID:    "",
		CloudID:       listenerID,
		Name:          config.Name,
		Protocol:      config.Protocol,
		Port:          config.Port,
		TargetGroupID: config.TargetGroupID,
		RuleCount:     0,
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   listenerPhasePending,
			Message: "监听器已创建，等待绑定完成",
		},
		BindingStatus: "",
	}, ""), nil
}

// Get 查询监听器与规则状态。
func (p *listenerPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	normalizeRawCertCloudIDs(rawConfig)
	var config types.ListenerConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	normalizeListenerConfig(&config)
	p.logActionInputs("get", rawConfig, &config)
	cloudID := strings.TrimSpace(extractString(rawConfig, "cloud_id"))
	p.logger.Info("listener get listing listeners by cloud id",
		zap.Int64("bk_biz_id", config.BkBizID),
		zap.String("hcm_lb_id", config.HCMLBID),
		zap.String("cloud_id", cloudID),
		zap.String("name", config.Name),
		zap.String("protocol", config.Protocol),
		zap.Int("port", config.Port),
		zap.Int("end_port", config.EndPort),
		zap.String("target_group_id", config.TargetGroupID),
	)
	listener, err := p.findReadyListenerByCloudID(ctx, &config, cloudID)
	if err != nil {
		return nil, err
	}
	if listener == nil {
		p.logger.Info("listener get did not find ready listener yet, returning pending",
			zap.Int64("bk_biz_id", config.BkBizID),
			zap.String("hcm_lb_id", config.HCMLBID),
			zap.String("cloud_id", cloudID),
			zap.String("name", config.Name),
			zap.String("protocol", config.Protocol),
			zap.Int("port", config.Port),
			zap.Int("end_port", config.EndPort),
			zap.String("target_group_id", config.TargetGroupID),
		)
		return attachTaskID(p.buildPendingOutput(&config), extractString(rawConfig, "task_management_id")), nil
	}

	detail, err := p.hcmClient.GetBizListener(ctx, config.BkBizID, listener.ID)
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to get listener detail for output: %w", err))
	}
	return p.buildOutputFromListener(ctx, &config, listener, detail, extractString(rawConfig, "task_management_id")), nil
}

func (p *listenerPlugin) findReadyListenerByCloudID(
	ctx context.Context,
	config *types.ListenerConfig,
	cloudID string,
) (*hcm.ListenerInfo, error) {
	if cloudID == "" {
		return nil, nil
	}

	listeners, err := p.hcmClient.ListBizListeners(ctx, config.BkBizID, config.HCMLBID)
	if err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to list listeners: %w", err))
	}

	p.logger.Info("listener get listed listeners for cloud id lookup",
		zap.Int64("bk_biz_id", config.BkBizID),
		zap.String("hcm_lb_id", config.HCMLBID),
		zap.String("cloud_id", cloudID),
		zap.Int("listener_count", len(listeners)),
	)

	for _, listener := range listeners {
		p.logger.Info("listener get evaluating cloud id candidate",
			zap.Int64("bk_biz_id", config.BkBizID),
			zap.String("hcm_lb_id", config.HCMLBID),
			zap.String("cloud_id", cloudID),
			zap.String("candidate_listener_id", listener.ID),
			zap.String("candidate_cloud_id", listener.CloudID),
			zap.String("candidate_binding_status", listener.BindingStatus),
		)
		if listener.CloudID != cloudID {
			continue
		}
		if !shouldTreatListenerAsReady(listener) {
			return nil, nil
		}
		listenerCopy := listener
		return &listenerCopy, nil
	}

	return nil, nil
}

func shouldTreatListenerAsReady(listener hcm.ListenerInfo) bool {
	if isLayer7(listener.Protocol) {
		return true
	}
	return strings.EqualFold(listener.BindingStatus, "success")
}

// resolveListenerIDByCloudID 根据 CloudID 在指定负载均衡下查找监听器的内部 ID。
// 若找不到则返回空字符串，调用方应将此情况视为监听器已删除（幂等）。
func (p *listenerPlugin) resolveListenerIDByCloudID(
	ctx context.Context,
	config *types.ListenerConfig,
	cloudID string,
) (string, error) {
	listeners, err := p.hcmClient.ListBizListeners(ctx, config.BkBizID, config.HCMLBID)
	if err != nil {
		return "", types.ErrInternal(fmt.Errorf("failed to list listeners: %w", err))
	}
	p.logger.Info("listener delete listed listeners for cloud id lookup",
		zap.Int64("bk_biz_id", config.BkBizID),
		zap.String("hcm_lb_id", config.HCMLBID),
		zap.String("cloud_id", cloudID),
		zap.Int("listener_count", len(listeners)),
	)
	for _, listener := range listeners {
		if listener.CloudID == cloudID {
			return listener.ID, nil
		}
	}
	return "", nil
}

func (p *listenerPlugin) Update(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	return nil, types.ErrOperationNotSupported(string(types.ComponentTypeListener), "update")
}

// Delete 删除监听器。
func (p *listenerPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	normalizeRawCertCloudIDs(rawConfig)
	var config types.ListenerConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	normalizeListenerConfig(&config)
	p.logActionInputs("delete", rawConfig, &config)
	listenerID := strings.TrimSpace(extractString(rawConfig, "listener_id"))
	cloudID := strings.TrimSpace(extractString(rawConfig, "cloud_id"))
	if listenerID == "" {
		if cloudID == "" {
			return nil, types.ErrValidation("listener_id", "listener_id or cloud_id is required")
		}
		resolvedID, err := p.resolveListenerIDByCloudID(ctx, &config, cloudID)
		if err != nil {
			return nil, err
		}
		if resolvedID == "" {
			p.logger.Info("listener delete skipped: listener not found by cloud_id, treating as already deleted",
				zap.Int64("bk_biz_id", config.BkBizID),
				zap.String("hcm_lb_id", config.HCMLBID),
				zap.String("cloud_id", cloudID),
			)
			return nil, nil
		}
		listenerID = resolvedID
	}

	if _, err := p.hcmClient.BatchDeleteListener(ctx, config.BkBizID, []string{listenerID}); err != nil {
		return nil, types.ErrInternal(fmt.Errorf("failed to delete listener: %w", err))
	}
	return nil, nil
}

func (p *listenerPlugin) buildOutputFromListener(
	ctx context.Context,
	config *types.ListenerConfig,
	listener *hcm.ListenerInfo,
	detail *hcm.ListenerDetail,
	taskID string,
) *types.ListenerOutput {
	actualRuleCount := 0
	if isLayer7(listener.Protocol) {
		rules, err := p.hcmClient.ListTCloudBizListenerRules(ctx, config.BkBizID, listener.ID)
		if err != nil {
			p.logger.Warn("failed to list listener rules when building output",
				zap.Int64("bk_biz_id", config.BkBizID),
				zap.String("listener_id", listener.ID),
				zap.Error(err),
			)
		} else {
			actualRuleCount = len(rules)
		}
	}

	name := listener.Name
	protocol := listener.Protocol
	port := listener.Port
	targetGroupID := listener.TargetGroupID
	cloudID := listener.CloudID
	listenerID := listener.ID
	if detail != nil {
		if strings.TrimSpace(detail.Name) != "" {
			name = detail.Name
		}
		if strings.TrimSpace(detail.Protocol) != "" {
			protocol = detail.Protocol
		}
		if detail.Port != 0 {
			port = detail.Port
		}
		if strings.TrimSpace(detail.TargetGroupID) != "" {
			targetGroupID = detail.TargetGroupID
		}
		if strings.TrimSpace(detail.CloudID) != "" {
			cloudID = detail.CloudID
		}
		if strings.TrimSpace(detail.ID) != "" {
			listenerID = detail.ID
		}
	}

	return attachTaskID(&types.ListenerOutput{
		ListenerID:    listenerID,
		CloudID:       cloudID,
		Name:          name,
		Protocol:      protocol,
		Port:          port,
		TargetGroupID: targetGroupID,
		BindingStatus: listener.BindingStatus,
		RuleCount:     actualRuleCount,
		Status: types.UnifiedStatus{
			Ready:   true,
			Phase:   phaseFromReady(true),
			Message: "监听器已就绪",
		},
	}, taskID)
}

func validateCreateConfig(config *types.ListenerConfig) error {
	if config.BkBizID <= 0 {
		return types.ErrValidation("bk_biz_id", "bk_biz_id is required")
	}
	if strings.TrimSpace(config.HCMLBID) == "" {
		return types.ErrValidation("hcm_lb_id", "hcm_lb_id is required")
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
	if strings.TrimSpace(config.Scheduler) == "" {
		return types.ErrValidation("scheduler", "scheduler is required")
	}
	if strings.TrimSpace(config.SessionType) == "" {
		return types.ErrValidation("session_type", "session_type is required")
	}
	if config.SessionExpire < 0 {
		return types.ErrValidation("session_expire", "session_expire must be greater than or equal to 0")
	}
	if strings.TrimSpace(config.TargetGroupID) == "" {
		return types.ErrValidation("target_group_id", "target_group_id is required")
	}
	if isLayer7(config.Protocol) {
		if strings.TrimSpace(config.DefaultDomain) == "" {
			return types.ErrValidation("default_domain", "default_domain is required for HTTP/HTTPS listener")
		}
		if strings.TrimSpace(config.DefaultURL) == "" {
			return types.ErrValidation("default_url", "default_url is required for HTTP/HTTPS listener")
		}
	}
	return nil
}

func (p *listenerPlugin) buildPendingOutput(config *types.ListenerConfig) *types.ListenerOutput {
	return &types.ListenerOutput{
		ListenerID:    "",
		CloudID:       "",
		Name:          config.Name,
		Protocol:      config.Protocol,
		Port:          config.Port,
		TargetGroupID: config.TargetGroupID,
		RuleCount:     0,
		Status: types.UnifiedStatus{
			Ready:   false,
			Phase:   listenerPhasePending,
			Message: "监听器创建已提交，等待云端生成监听器实例",
		},
		BindingStatus: "",
	}
}

func buildCreateListenerReq(config *types.ListenerConfig) *hcm.CreateListenerReq {
	normalizeListenerConfig(config)
	certificate := (*hcm.CertificateReq)(nil)
	if strings.EqualFold(config.Protocol, "HTTPS") {
		certificate = buildCertificateReq(config.Certificate)
	}
	endPort := config.EndPort
	if endPort == config.Port {
		endPort = 0
	}

	return &hcm.CreateListenerReq{
		Name:          config.Name,
		Protocol:      config.Protocol,
		Port:          config.Port,
		EndPort:       endPort,
		Scheduler:     config.Scheduler,
		SessionType:   config.SessionType,
		SessionExpire: config.SessionExpire,
		TargetGroupID: config.TargetGroupID,
		Domain:        config.DefaultDomain,
		URL:           config.DefaultURL,
		SniSwitch:     config.SniSwitch,
		Certificate:   certificate,
	}
}

func buildCertificateReq(cert *types.ListenerCertConfig) *hcm.CertificateReq {
	if cert == nil {
		return nil
	}
	return &hcm.CertificateReq{
		SSLMode:      cert.SSLMode,
		CACloudID:    cert.CACloudID,
		CertCloudIDs: cert.CertCloudIDs,
	}
}

func isLayer7(protocol string) bool {
	return protocol == "HTTP" || protocol == "HTTPS"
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

func phaseFromReady(ready bool) string {
	if ready {
		return listenerPhaseRunning
	}
	return listenerPhasePending
}

func attachTaskID(output *types.ListenerOutput, taskID string) *types.ListenerOutput {
	if strings.TrimSpace(taskID) != "" {
		output.Status.Reason = taskID
	}
	return output
}

// normalizeRawCertCloudIDs 兼容历史数据中 cert_cloud_ids 可能存储为逗号分隔字符串的情况，
// 将其转换为 []interface{} 以确保 ParseConfig (json.Unmarshal) 能正确反序列化为 []string。
func normalizeRawCertCloudIDs(rawConfig map[string]interface{}) {
	certRaw, ok := rawConfig["certificate"]
	if !ok {
		return
	}
	cert, ok := certRaw.(map[string]interface{})
	if !ok {
		return
	}
	idsRaw, ok := cert["cert_cloud_ids"]
	if !ok {
		return
	}
	if s, ok := idsRaw.(string); ok {
		var ids []interface{}
		for _, id := range strings.Split(s, ",") {
			id = strings.TrimSpace(id)
			if id != "" {
				ids = append(ids, id)
			}
		}
		cert["cert_cloud_ids"] = ids
	}
}

func normalizeListenerConfig(config *types.ListenerConfig) {
	if config == nil {
		return
	}

	if !supportsPortRange(config.Protocol) {
		config.EndPort = 0
	}

	if isLayer7(config.Protocol) {
		config.Rules = nil
	} else {
		config.DefaultDomain = ""
		config.DefaultURL = ""
		config.SniSwitch = 0
		config.Certificate = nil
	}

	if !strings.EqualFold(config.Protocol, "HTTPS") {
		config.SniSwitch = 0
		config.Certificate = nil
	}
}

func (p *listenerPlugin) ensureLoadBalancerReady(ctx context.Context, config *types.ListenerConfig) error {
	loadBalancers, err := p.hcmClient.ListBizLoadBalancers(ctx, config.BkBizID, nil)
	if err != nil {
		return types.ErrInternal(fmt.Errorf("failed to list load balancers before listener creation: %w", err))
	}

	for _, lb := range loadBalancers {
		if lb.ID != config.HCMLBID {
			continue
		}
		if lb.Status != "1" {
			return types.ErrValidation("hcm_lb_id", fmt.Sprintf(
				"load balancer status must be 1 before creating listener, current status=%s, resID=%s is processing",
				lb.Status, lb.ID,
			))
		}
		return nil
	}

	return types.ErrValidation("hcm_lb_id", fmt.Sprintf("load balancer %s not found", config.HCMLBID))
}

func (p *listenerPlugin) logActionInputs(
	action string,
	rawConfig map[string]interface{},
	config *types.ListenerConfig,
) {
	p.logger.Info("listener action input",
		zap.Any("debug", buildActionDebugInfo(action, rawConfig, config)),
	)
}

func buildActionDebugInfo(
	action string,
	rawConfig map[string]interface{},
	config *types.ListenerConfig,
) listenerActionDebugInfo {
	info := listenerActionDebugInfo{
		Action:           action,
		BkBizID:          config.BkBizID,
		HCMLBID:          strings.TrimSpace(extractString(rawConfig, "hcm_lb_id")),
		ListenerID:       strings.TrimSpace(extractString(rawConfig, "listener_id")),
		CloudID:          strings.TrimSpace(extractString(rawConfig, "cloud_id")),
		TargetGroupID:    strings.TrimSpace(extractString(rawConfig, "target_group_id")),
		Name:             config.Name,
		Protocol:         config.Protocol,
		Port:             config.Port,
		EndPort:          config.EndPort,
		Scheduler:        config.Scheduler,
		SessionType:      config.SessionType,
		SessionExpire:    config.SessionExpire,
		DefaultDomain:    config.DefaultDomain,
		DefaultURL:       config.DefaultURL,
		SniSwitch:        config.SniSwitch,
		RuleCount:        len(config.Rules),
		HasCertificate:   config.Certificate != nil,
		HasOutputValues:  hasOutputValues(rawConfig),
		TaskManagementID: strings.TrimSpace(extractString(rawConfig, "task_management_id")),
	}
	if info.HCMLBID == "" {
		info.HCMLBID = strings.TrimSpace(config.HCMLBID)
	}
	if info.TargetGroupID == "" {
		info.TargetGroupID = strings.TrimSpace(config.TargetGroupID)
	}
	return info
}

func hasOutputValues(rawConfig map[string]interface{}) bool {
	for _, outputKey := range []string{"output_values", "outputValues"} {
		if outputs, ok := rawConfig[outputKey].(map[string]interface{}); ok && len(outputs) > 0 {
			return true
		}
	}
	return false
}

func supportsPortRange(protocol string) bool {
	return protocol == "TCP" || protocol == "UDP"
}
