package binaryapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	app "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp/spec"
)

// pushConfig 将已渲染的配置文件原子写入全部主机；产物只记录 sha256，不含内容。
func (r *stepRun) pushConfig(ctx context.Context) (map[string]any, error) {
	files := make([]FileSpec, 0, len(r.cfg.ConfigTemplates))
	summary := make([]any, 0, len(r.cfg.ConfigTemplates))
	for _, t := range r.cfg.ConfigTemplates {
		content := []byte(t.Content)
		files = append(files, FileSpec{Path: t.Path, Mode: t.Mode, Content: content})
		sum := sha256.Sum256(content)
		summary = append(summary, map[string]any{"path": t.Path, "mode": t.Mode, "sha256": hex.EncodeToString(sum[:])})
	}
	if err := r.exec.WriteFiles(ctx, r.step.Step, r.carrier.Hosts, files); err != nil {
		return nil, err
	}
	out := map[string]any{"files": summary}
	if r.step.Action != app.ActionDelete {
		out["app_runtime_state"] = appRuntimeStateRunning
	}
	return out, nil
}
