package template

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestRegistry_RegisterAndResolveGlobalTemplate(t *testing.T) {
	registry := NewRegistry()
	tpl := httpTemplate()

	require.NoError(t, registry.Register(tpl))

	got, err := registry.Resolve("http-hook", "mysql", model.HookEventAfterCreate)
	require.NoError(t, err)
	require.Equal(t, "http-hook", got.Name)
	require.Equal(t, "builtin-http", got.Implementation)
}

func TestRegistry_RegisterForComponent(t *testing.T) {
	registry := NewRegistry()
	tpl := httpTemplate()
	tpl.Name = "mysql-http-hook"
	tpl.ComponentType = "mysql"

	require.NoError(t, registry.RegisterForComponent("mysql", tpl))

	got, err := registry.Resolve("mysql-http-hook", "mysql", model.HookEventAfterCreate)
	require.NoError(t, err)
	require.Equal(t, "mysql", got.ComponentType)
}

func TestRegistry_ResolveErrors(t *testing.T) {
	registry := NewRegistry()
	tpl := httpTemplate()
	tpl.ComponentType = "mysql"
	require.NoError(t, registry.RegisterForComponent("mysql", tpl))

	_, err := registry.Resolve("missing", "mysql", model.HookEventAfterCreate)
	require.ErrorIs(t, err, ErrTemplateNotFound)

	_, err = registry.Resolve("http-hook", "mysql", model.HookEventBeforeDelete)
	require.ErrorIs(t, err, ErrUnsupportedEvent)

	_, err = registry.Resolve("http-hook", "redis", model.HookEventAfterCreate)
	require.ErrorIs(t, err, ErrComponentTypeMismatch)
}

func TestLoadDirectory(t *testing.T) {
	dir := t.TempDir()
	content := `
name: http-hook
display_name: 通用 HTTP 调用
input_schema:
  url:
    type: string
    required: true
  method:
    type: string
    enum: [GET, POST, PUT, DELETE, PATCH]
default_bindings: {}
allow_user_edit_fields: []
supported_events: [beforeCreate, afterCreate, beforeUpdate, afterUpdate, beforeDelete, afterDelete]
implementation: builtin-http
version: v1
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "http-hook.yaml"), []byte(content), 0o644))

	registry := NewRegistry()
	require.NoError(t, LoadDirectory(registry, dir))

	got, err := registry.Resolve("http-hook", "mysql", model.HookEventBeforeDelete)
	require.NoError(t, err)
	require.Equal(t, "v1", got.Version)
	require.Contains(t, got.SupportedEvents, model.HookEventAfterDelete)
}

func httpTemplate() model.HookTemplate {
	return model.HookTemplate{
		Name:            "http-hook",
		DisplayName:     "通用 HTTP 调用",
		InputSchema:     map[string]any{"url": map[string]any{"type": "string", "required": true}},
		SupportedEvents: []string{model.HookEventAfterCreate},
		Implementation:  "builtin-http",
	}
}
