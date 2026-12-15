package clb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"regexp"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

var (
	_ pkgplugin.SubResourceExpander = (*clbPlugin)(nil)

	instanceIDRegexp = regexp.MustCompile(`^ins-[0-9a-z]+$`)
	// listenerNameRegexp 限定监听器逻辑名可直接用于模板引用路径（__policies.listeners.<name>.port）
	listenerNameRegexp = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,62}$`)
)

// 子资源配置（DesiredSub.Spec / SubOp.Spec），展开与执行共用。
type listenerSpec struct {
	Protocol string `json:"protocol"`
	// Port 仅固定端口监听器写入；动态端口由平台预占，经 SubOp.AllocValue 传入
	Port        int                 `json:"port,omitempty"`
	Certificate *hcm.CertificateReq `json:"certificate,omitempty"`
}

type ruleSpec struct {
	Domain    string `json:"domain"`
	Path      string `json:"path"`
	Scheduler string `json:"scheduler"`
}

type targetGroupSpec struct {
	Protocol    string         `json:"protocol"`
	Scheduler   string         `json:"scheduler,omitempty"`
	HealthCheck map[string]any `json:"health_check,omitempty"`
}

// rsSpec 是单个后端：实例后端以云实例 ID 标识，IP 后端以 IP 标识。
type rsSpec struct {
	CloudInstID string `json:"cloud_inst_id,omitempty"`
	IP          string `json:"ip,omitempty"`
	Port        int    `json:"port"`
	Weight      int    `json:"weight"`
}

func (s rsSpec) isIP() bool {
	return s.IP != "" && s.CloudInstID == ""
}

// 策略条目（ResolvedPolicy.Item）。
type listenerItem struct {
	Name        string              `json:"name"`
	Protocol    string              `json:"protocol"`
	Port        int                 `json:"port"`
	PortRange   *portRange          `json:"port_range"`
	Certificate *hcm.CertificateReq `json:"certificate"`
}

type portRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

func (r *portRange) validate() error {
	if r.Min < 1 || r.Max > 65535 || r.Min > r.Max {
		return fmt.Errorf("port range must satisfy 1 <= min <= max <= 65535, got [%d, %d]", r.Min, r.Max)
	}
	return nil
}

type ruleItem struct {
	Listener    string         `json:"listener"`
	Domain      string         `json:"domain"`
	Path        string         `json:"path"`
	Scheduler   string         `json:"scheduler"`
	HealthCheck map[string]any `json:"health_check"`
	BackendType string         `json:"backend_type"`
	Backends    backendList    `json:"backends"`
	BackendPort int            `json:"backend_port"`
	Weight      *int           `json:"weight"`
}

type backendItem struct {
	CloudInstID string `json:"cloud_inst_id"`
	IP          string `json:"ip"`
	Port        int    `json:"port"`
	Weight      *int   `json:"weight"`
	// token 来自逗号分隔写法，按 backend_type 解释为云实例 ID（INSTANCE）或 IP（IP）
	token string
}

// backendList 兼容两种后端写法：逗号分隔的字符串（引用应用 instance_ids 或沙箱 ips 渲染而来）与对象列表。
type backendList []backendItem

func (b *backendList) UnmarshalJSON(data []byte) error {
	var tokens string
	if err := json.Unmarshal(data, &tokens); err == nil {
		for _, token := range strings.Split(tokens, ",") {
			if token = strings.TrimSpace(token); token != "" {
				*b = append(*b, backendItem{token: token})
			}
		}
		return nil
	}
	var items []backendItem
	if err := json.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("backends must be a comma separated string or an array of objects")
	}
	*b = items
	return nil
}

// 后端类型（用户配置值）：INSTANCE 按云实例 ID 挂载，IP 按 IP 挂载（如沙箱 IP，须与 CLB 在同一 VPC）。
const (
	backendTypeInstance = "INSTANCE"
	backendTypeIP       = "IP"
)

// bk-hcm 后端目标类型（inst_type）。
const (
	hcmInstTypeCVM = "CVM"
	hcmInstTypeENI = "ENI"
)

// listenerRef 是规则可挂载的监听器：本实例声明的监听器，或物理宿主继承的公共监听器。
type listenerRef struct {
	slot      string
	protocol  string
	inherited bool
}

// ExpandSubResources 将 policies.listeners[] / rules[] 展开为 listener / rule / target_group / rs 子资源期望集合：
// 七层规则展开 rule → target_group → rs，四层规则直接在监听器下展开 target_group → rs。
// 监听器身份键为 {owner_component_id}/{监听器键}，规则、目标组与后端以所属监听器身份键为前缀，
// 使多个组件共用同一台 CLB 时身份键互不冲突。
func (p *clbPlugin) ExpandSubResources(
	_ context.Context,
	req *pkgplugin.ExpandRequest,
) (*pkgplugin.ExpandResult, error) {
	resources := []pkgplugin.DesiredSub{}
	if req == nil {
		return &pkgplugin.ExpandResult{Resources: resources}, nil
	}
	owner := strings.TrimSpace(req.OwnerComponentID)
	if owner == "" {
		return nil, types.ErrValidation("owner_component_id", "owner_component_id is required")
	}
	defaultRange, err := defaultPortRange(req.BaseSpec)
	if err != nil {
		return nil, err
	}

	inherited := inheritedListeners(req.InheritedResources)
	own := make(map[string]listenerRef)
	ownIndex := make(map[string]int)
	ports := make(map[string]int)
	var rules []pkgplugin.ResolvedPolicy
	for i, pol := range req.Policies {
		switch pol.Field {
		case policyListeners:
			sub, key, err := expandListener(i, pol, owner, defaultRange)
			if err != nil {
				return nil, err
			}
			path := fmt.Sprintf("policies.listeners[%d]", i)
			if prev, dup := ownIndex[key]; dup {
				return nil, types.ErrValidation(path, fmt.Sprintf("duplicate listener %q (policies.listeners[%d])", key, prev))
			}
			if sub.Claim.Value > 0 {
				portID := fmt.Sprintf("%s:%d", sub.Claim.Pool, sub.Claim.Value)
				if prev, dup := ports[portID]; dup {
					return nil, types.ErrValidation(path,
						fmt.Sprintf("port %d is already used by policies.listeners[%d]", sub.Claim.Value, prev))
				}
				ports[portID] = i
			}
			own[key] = listenerRef{slot: sub.SlotKey, protocol: sub.Spec[fieldProtocol].(string)}
			ownIndex[key] = i
			resources = append(resources, sub)
		case policyRules:
			rules = append(rules, pol)
		default:
			return nil, types.ErrValidation("policies."+pol.Field, fmt.Sprintf("unsupported policy field %q for clb", pol.Field))
		}
	}

	lookup := func(key string) (listenerRef, bool) {
		if ref, ok := own[key]; ok {
			return ref, true
		}
		ref, ok := inherited[key]
		return ref, ok
	}
	seen := make(map[string]struct{})
	covered := make(map[string]struct{})
	// layer4Backends 记录四层监听器后端的占用方：腾讯云不允许同一后端绑定同一台 CLB 上同协议的多个四层监听器
	layer4Backends := make(map[string]int)
	for i, pol := range rules {
		subs, listener, err := expandRule(i, pol, lookup)
		if err != nil {
			return nil, err
		}
		covered[listener] = struct{}{}
		lis, _ := lookup(listener)
		if err := claimLayer4Backends(i, subs, lis, layer4Backends); err != nil {
			return nil, err
		}
		for _, s := range subs {
			key := s.SubType + "/" + s.SlotKey
			if _, dup := seen[key]; dup {
				return nil, types.ErrValidation(fmt.Sprintf("policies.rules[%d]", i), "duplicate "+key)
			}
			seen[key] = struct{}{}
		}
		resources = append(resources, subs...)
	}
	for key, i := range ownIndex {
		if _, ok := covered[key]; !ok {
			return nil, types.ErrValidation(fmt.Sprintf("policies.listeners[%d]", i), fmt.Sprintf(
				"listener %q requires at least one rule: bk-hcm binds a target group when creating a listener", key))
		}
	}
	return &pkgplugin.ExpandResult{Resources: resources}, nil
}

// expandListener 展开单个监听器，返回期望子资源与监听器键（name，未填时为 {protocol}-{port}）。
func expandListener(
	index int,
	pol pkgplugin.ResolvedPolicy,
	owner string,
	defaultRange *portRange,
) (pkgplugin.DesiredSub, string, error) {
	path := fmt.Sprintf("policies.listeners[%d]", index)
	var item listenerItem
	if err := decodeItem(pol.Item, &item); err != nil {
		return pkgplugin.DesiredSub{}, "", types.ErrValidation(path, err.Error())
	}
	switch item.Protocol {
	case protocolTCP, protocolUDP, protocolHTTP, protocolHTTPS:
	default:
		return pkgplugin.DesiredSub{}, "", types.ErrValidation(path+"."+fieldProtocol,
			fmt.Sprintf("protocol must be one of TCP/UDP/HTTP/HTTPS, got %q", item.Protocol))
	}

	key := item.Name
	switch {
	case key != "" && !listenerNameRegexp.MatchString(key):
		return pkgplugin.DesiredSub{}, "", types.ErrValidation(path+"."+fieldName,
			fmt.Sprintf("name must match %s, got %q", listenerNameRegexp, key))
	case key == "" && item.Port == 0:
		return pkgplugin.DesiredSub{}, "", types.ErrValidation(path+"."+fieldName,
			"name is required when port is omitted (port is allocated by the platform)")
	case key == "":
		key = listenerKey(item.Protocol, item.Port)
	}

	claim := &pkgplugin.Claim{Pool: portPool(item.Protocol)}
	switch {
	case item.Port != 0 && item.PortRange != nil:
		return pkgplugin.DesiredSub{}, "", types.ErrValidation(path, "port and port_range are mutually exclusive")
	case item.Port != 0:
		if item.Port < 1 || item.Port > 65535 {
			return pkgplugin.DesiredSub{}, "", types.ErrValidation(path+"."+fieldPort, "port must be between 1 and 65535")
		}
		claim.Value = item.Port
	case item.PortRange != nil:
		if err := item.PortRange.validate(); err != nil {
			return pkgplugin.DesiredSub{}, "", types.ErrValidation(path+"."+fieldPortRange, err.Error())
		}
		claim.Min, claim.Max = item.PortRange.Min, item.PortRange.Max
	case defaultRange != nil:
		claim.Min, claim.Max = defaultRange.Min, defaultRange.Max
	default:
		return pkgplugin.DesiredSub{}, "", types.ErrValidation(path+"."+fieldPort,
			"port is required: set port or port_range, or configure default_port_range on the CLB")
	}

	if item.Protocol == protocolHTTPS && (item.Certificate == nil || len(item.Certificate.CertCloudIDs) == 0) {
		return pkgplugin.DesiredSub{}, "", types.ErrValidation(path+"."+fieldCertificate,
			"certificate.cert_cloud_ids is required for HTTPS listener")
	}
	spec := listenerSpec{Protocol: item.Protocol, Port: item.Port}
	if item.Protocol == protocolHTTPS {
		spec.Certificate = item.Certificate
	}
	return pkgplugin.DesiredSub{
		SubType:   subListener,
		SlotKey:   owner + "/" + key,
		PolicyKey: pol.Key,
		Spec:      toSpecMap(spec),
		Claim:     claim,
	}, key, nil
}

// expandRule 展开单条规则，返回期望子资源与所挂载的监听器键。
func expandRule(
	index int,
	pol pkgplugin.ResolvedPolicy,
	lookup func(string) (listenerRef, bool),
) ([]pkgplugin.DesiredSub, string, error) {
	path := fmt.Sprintf("policies.rules[%d]", index)
	var item ruleItem
	if err := decodeItem(pol.Item, &item); err != nil {
		return nil, "", types.ErrValidation(path, err.Error())
	}
	lis, ok := lookup(item.Listener)
	if !ok {
		return nil, "", types.ErrValidation(path+"."+fieldListener,
			fmt.Sprintf("listener %q is neither declared in policies.listeners nor inherited from the host CLB", item.Listener))
	}
	if lis.inherited && !isLayer7(lis.protocol) {
		return nil, "", types.ErrValidation(path+"."+fieldListener, fmt.Sprintf(
			"layer-4 listener %q of the host CLB cannot be shared; declare a dedicated listener in policies.listeners",
			item.Listener))
	}
	backendType := item.BackendType
	switch backendType {
	case "":
		backendType = backendTypeInstance
	case backendTypeInstance, backendTypeIP:
	default:
		return nil, "", types.ErrValidation(path+"."+fieldBackendType,
			fmt.Sprintf("backend_type must be INSTANCE or IP, got %q", item.BackendType))
	}
	scheduler := item.Scheduler
	if scheduler == "" {
		scheduler = schedulerWRR
	}

	var subs []pkgplugin.DesiredSub
	tg := pkgplugin.DesiredSub{SubType: subTargetGroup, PolicyKey: pol.Key}
	tgSpec := targetGroupSpec{Protocol: lis.protocol, HealthCheck: item.HealthCheck}
	if isLayer7(lis.protocol) {
		if item.Domain == "" || !strings.HasPrefix(item.Path, "/") {
			return nil, "", types.ErrValidation(path, "layer-7 rule requires domain and a path starting with /")
		}
		rule := pkgplugin.DesiredSub{
			SubType:    subRule,
			SlotKey:    lis.slot + "/" + item.Domain + item.Path,
			ParentType: subListener,
			ParentKey:  lis.slot,
			PolicyKey:  pol.Key,
			Spec:       toSpecMap(ruleSpec{Domain: item.Domain, Path: item.Path, Scheduler: scheduler}),
		}
		tg.SlotKey, tg.ParentType, tg.ParentKey = rule.SlotKey, subRule, rule.SlotKey
		subs = append(subs, rule)
	} else {
		if item.Domain != "" || item.Path != "" {
			return nil, "", types.ErrValidation(path, "layer-4 rule must not set domain or path")
		}
		tg.SlotKey, tg.ParentType, tg.ParentKey = lis.slot+defaultSlotSuffix, subListener, lis.slot
		tgSpec.Scheduler = scheduler
	}
	tg.Spec = toSpecMap(tgSpec)
	subs = append(subs, tg)

	ruleWeight := defaultWeight
	if item.Weight != nil {
		ruleWeight = *item.Weight
	}
	for i, b := range item.Backends {
		backendPath := fmt.Sprintf("%s.backends[%d]", path, i)
		rs, err := backendSpec(b, backendType, item.BackendPort, ruleWeight)
		if err != nil {
			return nil, "", types.ErrValidation(backendPath, err.Error())
		}
		identity := rs.CloudInstID
		if rs.isIP() {
			identity = rs.IP
		}
		subs = append(subs, pkgplugin.DesiredSub{
			SubType:    subRS,
			SlotKey:    fmt.Sprintf("%s/%s:%d", tg.SlotKey, identity, rs.Port),
			ParentType: subTargetGroup,
			ParentKey:  tg.SlotKey,
			PolicyKey:  pol.Key,
			Spec:       toSpecMap(rs),
		})
	}
	return subs, item.Listener, nil
}

// claimLayer4Backends 校验四层监听器的后端未被本实例其他同协议四层监听器占用。
// 腾讯云约束：同一 IP:端口（或实例:端口）不能绑定到同一台 CLB 上同协议的多个四层监听器，
// 提交后 bk-hcm 任务会部分失败（deliver_partial）。七层规则按域名路径分流，不受此限。
// 只能拦截本实例内的冲突；与同一台公共 CLB 上其他环境的冲突仍由云端拒绝。
func claimLayer4Backends(index int, subs []pkgplugin.DesiredSub, lis listenerRef, owners map[string]int) error {
	if isLayer7(lis.protocol) {
		return nil
	}
	backend := 0
	for _, s := range subs {
		if s.SubType != subRS {
			continue
		}
		var rs rsSpec
		if err := decodeSubMap(s.Spec, &rs); err != nil {
			return types.ErrValidation(fmt.Sprintf("policies.rules[%d]", index), err.Error())
		}
		identity := rs.CloudInstID
		if rs.isIP() {
			identity = rs.IP
		}
		endpoint := fmt.Sprintf("%s:%d", identity, rs.Port)
		key := portPool(lis.protocol) + "/" + endpoint
		if prev, dup := owners[key]; dup && prev != index {
			return types.ErrValidation(fmt.Sprintf("policies.rules[%d].backends[%d]", index, backend), fmt.Sprintf(
				"backend %s is already bound to another layer-4 listener by policies.rules[%d]; "+
					"a backend can only serve one %s listener on the same CLB, use a different backend port",
				endpoint, prev, lis.protocol))
		}
		owners[key] = index
		backend++
	}
	return nil
}

// backendSpec 按后端类型校验并归一化单个后端。
func backendSpec(b backendItem, backendType string, defaultPort, defaultWeight int) (rsSpec, error) {
	rs := rsSpec{Port: defaultPort, Weight: defaultWeight}
	if b.Port > 0 {
		rs.Port = b.Port
	}
	if b.Weight != nil {
		rs.Weight = *b.Weight
	}
	if backendType == backendTypeIP {
		rs.IP = b.IP
		if b.token != "" {
			rs.IP = b.token
		}
		if b.CloudInstID != "" {
			return rs, fmt.Errorf("cloud_inst_id is not allowed for IP backends, use ip")
		}
		if net.ParseIP(rs.IP) == nil {
			return rs, fmt.Errorf("invalid backend ip %q", rs.IP)
		}
	} else {
		rs.CloudInstID = b.CloudInstID
		if b.token != "" {
			rs.CloudInstID = b.token
		}
		if b.IP != "" {
			return rs, fmt.Errorf("ip is only allowed for IP backends, set backend_type: IP")
		}
		if !instanceIDRegexp.MatchString(rs.CloudInstID) {
			return rs, fmt.Errorf("invalid cloud instance id %q", rs.CloudInstID)
		}
	}
	if rs.Port < 1 || rs.Port > 65535 {
		return rs, fmt.Errorf("backend port is required (set port or backend_port)")
	}
	if rs.Weight < 0 || rs.Weight > 100 {
		return rs, fmt.Errorf("weight must be between 0 and 100")
	}
	return rs, nil
}

// defaultPortRange 解析物理宿主 CLB 基础配置中的默认端口池；未配置时返回 nil。
func defaultPortRange(base map[string]any) (*portRange, error) {
	raw, ok := base[fieldDefaultPortRange]
	if !ok || raw == nil {
		return nil, nil
	}
	var r portRange
	data, err := json.Marshal(raw)
	if err == nil {
		err = json.Unmarshal(data, &r)
	}
	if err != nil {
		return nil, types.ErrValidation("inputConfig."+fieldDefaultPortRange, "must be an object {min, max}")
	}
	if err := r.validate(); err != nil {
		return nil, types.ErrValidation("inputConfig."+fieldDefaultPortRange, err.Error())
	}
	return &r, nil
}

// inheritedListeners 按监听器键索引物理宿主继承的公共监听器。
func inheritedListeners(subs []pkgplugin.InheritedSub) map[string]listenerRef {
	out := make(map[string]listenerRef)
	for _, s := range subs {
		if s.SubType != subListener {
			continue
		}
		var spec listenerSpec
		if decodeSubMap(s.Spec, &spec) != nil {
			continue
		}
		_, key, _ := strings.Cut(s.SlotKey, "/")
		out[key] = listenerRef{slot: s.SlotKey, protocol: spec.Protocol, inherited: true}
	}
	return out
}

// listenerKey 是未命名固定端口监听器的键。
func listenerKey(protocol string, port int) string {
	return fmt.Sprintf("%s-%d", protocol, port)
}

// 监听器端口所在的分配池：UDP 独立，其余（TCP / HTTP / HTTPS）共用 TCP 端口。
const (
	portPoolTCP = "port/tcp"
	portPoolUDP = "port/udp"
)

func portPool(protocol string) string {
	if protocol == protocolUDP {
		return portPoolUDP
	}
	return portPoolTCP
}

func isLayer7(protocol string) bool {
	return protocol == protocolHTTP || protocol == protocolHTTPS
}

// decodeItem 严格解码策略条目，拒绝未声明字段。
func decodeItem(item map[string]any, dst any) error {
	data, err := json.Marshal(item)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func toSpecMap(v any) map[string]any {
	data, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	return m
}
