package configsets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	environmentapi "github.com/Tencent/bk-env-governance/internal/apiclient/environment"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

// ApplyResult 声明式应用配置集的结果。
type ApplyResult struct {
	Name           string
	Created        bool
	VersionCreated bool
	Version        int
	Changes        []map[string]any
}

// Apply 按声明创建或更新配置集：不存在则创建，存在则以当前最新版本号作为期望版本号更新。
// 文件无变化时只更新元数据，不新增版本。
func Apply(
	ctx context.Context, client *apiclient.Client, spaceID string, m *Manifest, files []ResolvedFile,
) (*ApplyResult, error) {
	envClient, err := client.EnvironmentClient()
	if err != nil {
		return nil, fmt.Errorf("creating typed environment client: %w", err)
	}
	body := make([]environmentapi.ConfigSetFile, 0, len(files))
	for i := range files {
		f := files[i]
		body = append(body, environmentapi.ConfigSetFile{Name: &f.Name, Content: &f.Content, Description: &f.Description})
	}
	name := m.Metadata.Name

	getResp, err := envClient.ConfigSetServiceGetConfigSet(ctx, spaceID, name)
	if err != nil {
		return nil, fmt.Errorf("getting configset: %w", err)
	}
	current, err := apiclient.ParseResponseRaw(getResp)
	var apiErr *apiclient.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
		resp, err := envClient.ConfigSetServiceCreateConfigSet(ctx, spaceID, environmentapi.CreateConfigSetRequest{
			Name: &name, DisplayName: &m.Metadata.DisplayName, Description: &m.Metadata.Description,
			Memo: &m.Memo, Files: &body,
		})
		if err != nil {
			return nil, fmt.Errorf("creating configset: %w", err)
		}
		data, err := apiclient.ParseResponseRaw(resp)
		if err != nil {
			return nil, err
		}
		return &ApplyResult{Name: name, Created: true, VersionCreated: true, Version: configSetVersion(data)}, nil
	}
	if err != nil {
		return nil, err
	}
	expected := int32(configSetVersion(current))
	preserveExistingGroups(current, body)
	resp, err := envClient.ConfigSetServiceUpdateConfigSet(ctx, spaceID, name, environmentapi.UpdateConfigSetRequest{
		ExpectedVersion: &expected, DisplayName: &m.Metadata.DisplayName, Description: &m.Metadata.Description,
		Memo: &m.Memo, Files: &body,
	})
	if err != nil {
		return nil, fmt.Errorf("updating configset: %w", err)
	}
	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return nil, err
	}
	result := &ApplyResult{Name: name, Version: configSetVersion(data)}
	result.VersionCreated, _ = data["versionCreated"].(bool)
	if changes, ok := data["changes"].([]any); ok {
		for _, c := range changes {
			if m, ok := c.(map[string]any); ok {
				result.Changes = append(result.Changes, m)
			}
		}
	}
	return result, nil
}

// configSetVersion 从响应中取配置集最新版本号。
func configSetVersion(data map[string]any) int {
	b, _ := data["configSet"].(map[string]any)
	if v, ok := b["latestVersion"].(float64); ok {
		return int(v)
	}
	return 0
}

// preserveExistingGroups 在 CLI 更新配置集时保留页面已维护的同名文件分组信息。
func preserveExistingGroups(data map[string]any, body []environmentapi.ConfigSetFile) {
	b, _ := data["configSet"].(map[string]any)
	rawFiles, _ := b["files"].([]any)
	if len(rawFiles) == 0 {
		return
	}
	groups := make(map[string]string, len(rawFiles))
	for _, item := range rawFiles {
		m, _ := item.(map[string]any)
		name, _ := m["name"].(string)
		group, _ := m["group"].(string)
		if name != "" && group != "" {
			groups[name] = group
		}
	}
	for i := range body {
		if body[i].Name == nil {
			continue
		}
		if g, ok := groups[*body[i].Name]; ok && (body[i].Group == nil || *body[i].Group == "") {
			groupCopy := g
			body[i].Group = &groupCopy
		}
	}
}

// RenderApplyResult 输出声明式应用结果。
func RenderApplyResult(w io.Writer, r *ApplyResult) error {
	var b strings.Builder
	switch {
	case r.Created:
		fmt.Fprintf(&b, "configset %q created.\n", r.Name)
	case r.VersionCreated:
		fmt.Fprintf(&b, "configset %q updated.\n", r.Name)
		for _, c := range r.Changes {
			op, _ := c["op"].(string)
			name, _ := c["name"].(string)
			fmt.Fprintf(&b, "  %-9s %s\n", op, name)
		}
	default:
		fmt.Fprintf(&b, "configset %q files unchanged, metadata updated.\n", r.Name)
	}
	_, err := io.WriteString(w, redact.RedactText(b.String()))
	return err
}
