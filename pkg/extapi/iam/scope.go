package iam

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"text/template"
)

//go:embed scope/bcs/admin.json
var bcsAdminFS embed.FS

var bcsAdminTmpl = template.Must(template.New("bcs-admin").Parse(string(mustReadBCSAdminJSON())))

func mustReadBCSAdminJSON() []byte {
	raw, err := bcsAdminFS.ReadFile("scope/bcs/admin.json")
	if err != nil {
		panic(err)
	}
	return raw
}

// BCSAdminScopeVars 渲染内建 BCS 项目管理员授权范围。
type BCSAdminScopeVars struct {
	BCSSystemID string
	ProjectID   string
	ProjectName string
}

// RenderBCSAdminScopes 渲染 BCS admin.json，集群与命名空间 paths 只到 project 一层。
func RenderBCSAdminScopes(vars BCSAdminScopeVars) ([]AuthorizationScope, error) {
	if vars.BCSSystemID == "" || vars.ProjectID == "" || vars.ProjectName == "" {
		return nil, fmt.Errorf("iam: bcs admin scope requires system_id, project_id and project_name")
	}
	var buf bytes.Buffer
	if err := bcsAdminTmpl.Execute(&buf, vars); err != nil {
		return nil, fmt.Errorf("iam: render bcs admin scope: %w", err)
	}
	var scopes []AuthorizationScope
	if err := json.Unmarshal(buf.Bytes(), &scopes); err != nil {
		return nil, fmt.Errorf("iam: decode bcs admin scope: %w", err)
	}
	return scopes, nil
}
