package mysqldbm

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/dbm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

var (
	_ pkgplugin.SubResourceExpander = (*dbmMySQLPlugin)(nil)

	accountNameRegexp = regexp.MustCompile(accountNamePattern)
)

// AccountGrant 表示规范化后的单条库级授权规则。
type AccountGrant struct {
	AccessDB string   `json:"access_db"`
	DML      []string `json:"dml"`
	DDL      []string `json:"ddl"`
	Glob     []string `json:"glob"`
}

// ExpandSubResources 将 policies.accounts[] 展开为 account 子资源期望集合。
func (p *dbmMySQLPlugin) ExpandSubResources(
	_ context.Context,
	req *pkgplugin.ExpandRequest,
) (*pkgplugin.ExpandResult, error) {
	resources := []pkgplugin.DesiredSub{}
	if req == nil || len(req.Policies) == 0 {
		return &pkgplugin.ExpandResult{Resources: resources}, nil
	}

	seenAccounts := make(map[string]struct{}, len(req.Policies))
	for i, pol := range req.Policies {
		if pol.Field != policyFieldAccounts {
			return nil, types.ErrValidation(
				"policies."+pol.Field,
				fmt.Sprintf("unsupported policy field %q for mysql", pol.Field),
			)
		}
		sub, name, err := expandAccountPolicy(i, pol)
		if err != nil {
			return nil, err
		}
		if _, exists := seenAccounts[name]; exists {
			return nil, types.ErrValidation(
				fmt.Sprintf("policies.accounts[%d].name", i),
				fmt.Sprintf("duplicate account name %q", name),
			)
		}
		seenAccounts[name] = struct{}{}
		resources = append(resources, sub)
	}

	return &pkgplugin.ExpandResult{Resources: resources}, nil
}

func expandAccountPolicy(index int, pol pkgplugin.ResolvedPolicy) (pkgplugin.DesiredSub, string, error) {
	pathPrefix := fmt.Sprintf("policies.accounts[%d]", index)
	if len(pol.Item) == 0 {
		return pkgplugin.DesiredSub{}, "", types.ErrValidation(pathPrefix, "account item must not be empty")
	}

	for key := range pol.Item {
		switch key {
		case fieldName, fieldPassword, fieldGrants, fieldSourceIPs:
		default:
			return pkgplugin.DesiredSub{}, "", types.ErrValidation(
				pathPrefix+"."+key,
				fmt.Sprintf("unknown field %q in account policy", key),
			)
		}
	}

	rawName, ok := pol.Item[fieldName].(string)
	if !ok || strings.TrimSpace(rawName) == "" {
		return pkgplugin.DesiredSub{}, "", types.ErrValidation(pathPrefix+"."+fieldName, "account name is required")
	}
	name := strings.TrimSpace(rawName)
	if !accountNameRegexp.MatchString(name) {
		return pkgplugin.DesiredSub{}, "", types.ErrValidation(
			pathPrefix+"."+fieldName,
			fmt.Sprintf("account name %q must match %s", name, accountNamePattern),
		)
	}

	password, err := validateAccountPassword(pathPrefix+"."+fieldPassword, pol.Item[fieldPassword])
	if err != nil {
		return pkgplugin.DesiredSub{}, "", err
	}

	grants, err := parseAndNormalizeGrants(pathPrefix+"."+fieldGrants, pol.Item[fieldGrants])
	if err != nil {
		return pkgplugin.DesiredSub{}, "", err
	}

	sourceIPs, err := parseSourceIPs(pathPrefix+"."+fieldSourceIPs, pol.Item[fieldSourceIPs])
	if err != nil {
		return pkgplugin.DesiredSub{}, "", err
	}

	slotKey := subResourceTypeAccount + "/" + name
	policyKey := pol.Key
	if policyKey == "" {
		policyKey = slotKey
	}

	grantMaps := make([]map[string]any, 0, len(grants))
	for _, g := range grants {
		grantMaps = append(grantMaps, map[string]any{
			fieldAccessDB: g.AccessDB,
			fieldDML:      g.DML,
			fieldDDL:      g.DDL,
			fieldGlob:     g.Glob,
		})
	}

	spec := map[string]any{
		fieldName:     name,
		fieldPassword: password,
		fieldGrants:   grantMaps,
	}
	if len(sourceIPs) > 0 {
		spec[fieldSourceIPs] = sourceIPsToMaps(sourceIPs)
	}

	return pkgplugin.DesiredSub{
		SubType:   subResourceTypeAccount,
		SlotKey:   slotKey,
		PolicyKey: policyKey,
		Spec:      spec,
	}, name, nil
}

// parseSourceIPs 解析并规范化访问来源机器：校验 IP 格式、按 IP 去重并排序，保证比对稳定。
// 字段缺省或为空列表时返回 nil。
func parseSourceIPs(path string, raw any) ([]dbm.AuthorizeSourceIP, error) {
	if raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, types.ErrValidation(path, "source_ips must be an array")
	}

	byIP := make(map[string]dbm.AuthorizeSourceIP, len(items))
	for i, item := range items {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		m, ok := item.(map[string]any)
		if !ok {
			return nil, types.ErrValidation(itemPath, "source ip item must be an object")
		}
		for key := range m {
			if key != fieldIP && key != fieldBkHostID {
				return nil, types.ErrValidation(itemPath+"."+key, fmt.Sprintf("unknown field %q in source ip", key))
			}
		}
		rawIP, _ := m[fieldIP].(string)
		ip := strings.TrimSpace(rawIP)
		if ip == "" {
			return nil, types.ErrValidation(itemPath+"."+fieldIP, "ip is required")
		}
		if net.ParseIP(ip) == nil {
			return nil, types.ErrValidation(itemPath+"."+fieldIP, fmt.Sprintf("invalid ip %q", ip))
		}
		hostID := anyToInt(m[fieldBkHostID])
		if hostID < 0 {
			return nil, types.ErrValidation(itemPath+"."+fieldBkHostID, "bk_host_id must not be negative")
		}
		if existing, dup := byIP[ip]; dup && existing.BkHostID != 0 && hostID == 0 {
			continue
		}
		byIP[ip] = dbm.AuthorizeSourceIP{IP: ip, BkHostID: hostID}
	}
	if len(byIP) == 0 {
		return nil, nil
	}

	result := make([]dbm.AuthorizeSourceIP, 0, len(byIP))
	for _, s := range byIP {
		result = append(result, s)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].IP < result[j].IP })
	return result, nil
}

func sourceIPsToMaps(sourceIPs []dbm.AuthorizeSourceIP) []map[string]any {
	out := make([]map[string]any, 0, len(sourceIPs))
	for _, s := range sourceIPs {
		m := map[string]any{fieldIP: s.IP}
		if s.BkHostID > 0 {
			m[fieldBkHostID] = s.BkHostID
		}
		out = append(out, m)
	}
	return out
}

// validateAccountPassword 校验密码非空（格式已在保存加密前按 Schema 校验）。
func validateAccountPassword(path string, raw any) (string, error) {
	password, ok := raw.(string)
	if !ok || password == "" {
		return "", types.ErrValidation(path, "account password is required")
	}
	return password, nil
}

func parseAndNormalizeGrants(path string, raw any) ([]AccountGrant, error) {
	items, err := toGrantItemSlice(path, raw)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, types.ErrValidation(path, "grants must not be empty")
	}

	grants := make([]AccountGrant, 0, len(items))
	seenDBs := make(map[string]struct{}, len(items))
	for i, item := range items {
		grantPath := fmt.Sprintf("%s[%d]", path, i)
		for key := range item {
			switch key {
			case fieldAccessDB, fieldDML, fieldDDL, fieldGlob:
			default:
				return nil, types.ErrValidation(
					grantPath+"."+key,
					fmt.Sprintf("unknown field %q in grant item", key),
				)
			}
		}

		rawDB, ok := item[fieldAccessDB].(string)
		if !ok || strings.TrimSpace(rawDB) == "" {
			return nil, types.ErrValidation(grantPath+"."+fieldAccessDB, "access_db is required")
		}
		accessDB := strings.TrimSpace(rawDB)
		if _, dup := seenDBs[accessDB]; dup {
			return nil, types.ErrValidation(
				grantPath+"."+fieldAccessDB,
				fmt.Sprintf("duplicate access_db %q in grants", accessDB),
			)
		}
		seenDBs[accessDB] = struct{}{}

		dml, err := normalizePrivilegeList(grantPath+"."+fieldDML, item[fieldDML])
		if err != nil {
			return nil, err
		}
		ddl, err := normalizePrivilegeList(grantPath+"."+fieldDDL, item[fieldDDL])
		if err != nil {
			return nil, err
		}
		glob, err := normalizePrivilegeList(grantPath+"."+fieldGlob, item[fieldGlob])
		if err != nil {
			return nil, err
		}

		grants = append(grants, AccountGrant{
			AccessDB: accessDB,
			DML:      dml,
			DDL:      ddl,
			Glob:     glob,
		})
	}

	sort.Slice(grants, func(i, j int) bool {
		return grants[i].AccessDB < grants[j].AccessDB
	})
	return grants, nil
}

func toGrantItemSlice(path string, raw any) ([]map[string]any, error) {
	switch v := raw.(type) {
	case nil:
		return nil, types.ErrValidation(path, "grants is required")
	case []any:
		out := make([]map[string]any, 0, len(v))
		for i, elem := range v {
			m, ok := elem.(map[string]any)
			if !ok {
				return nil, types.ErrValidation(fmt.Sprintf("%s[%d]", path, i), "grant item must be an object")
			}
			out = append(out, m)
		}
		return out, nil
	default:
		return nil, types.ErrValidation(path, "grants must be an array")
	}
}

func normalizePrivilegeList(path string, raw any) ([]string, error) {
	if raw == nil {
		return []string{}, nil
	}

	items, ok := raw.([]any)
	if !ok {
		return nil, types.ErrValidation(path, "privilege list must be an array of strings")
	}
	values := make([]string, 0, len(items))
	for i, elem := range items {
		s, ok := elem.(string)
		if !ok {
			return nil, types.ErrValidation(fmt.Sprintf("%s[%d]", path, i), "privilege item must be a string")
		}
		values = append(values, s)
	}

	seen := make(map[string]struct{}, len(values))
	normalized := make([]string, 0, len(values))
	for _, item := range values {
		cleaned := strings.ToLower(strings.TrimSpace(item))
		if cleaned == "" {
			continue
		}
		if _, exists := seen[cleaned]; exists {
			continue
		}
		seen[cleaned] = struct{}{}
		normalized = append(normalized, cleaned)
	}
	sort.Strings(normalized)
	return normalized, nil
}
