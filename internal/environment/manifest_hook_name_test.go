package environment

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestManifestHookNameRoundTrip(t *testing.T) {
	content := `version: "1"
kind: Environment
metadata:
  name: demo
components:
  - name: mysql
    componentRef: mysql
    provider: system
    instanceType: managed
    hooks:
      - name: notify-after-create
        hookEvent: afterCreate
        templateRef: http-hook
        futureExtension: accepted
        inputConfig:
          token: manifest-round-trip
`
	manifest, err := ParseApplyManifest(content)
	if err != nil {
		t.Fatalf("解析 name Manifest: %v", err)
	}
	if got := manifest.Components[0].Hooks[0].Name; got != "notify-after-create" {
		t.Fatalf("Hook name = %q", got)
	}
	output, err := MarshalApplyManifest(manifest)
	if err != nil {
		t.Fatalf("导出 Manifest: %v", err)
	}
	if !strings.Contains(output, "name: notify-after-create") ||
		!strings.Contains(output, "token: manifest-round-trip") {
		t.Fatalf("显式 export 未保持原配置:\n%s", output)
	}

	tests := []struct {
		name    string
		replace string
		wantKey string
	}{
		{
			name:    "pure hookId",
			replace: "hookId: legacy",
			wantKey: "hookId",
		},
		{
			name:    "mixed name and hookId",
			replace: "name: notify-after-create\n        hookId: legacy",
			wantKey: "hookId",
		},
		{
			name:    "mixed name and hook_id",
			replace: "name: notify-after-create\n        hook_id: legacy",
			wantKey: "hook_id",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			legacy := strings.Replace(content, "name: notify-after-create", test.replace, 1)
			_, err := ParseApplyManifest(legacy)
			require.Error(t, err)
			require.Contains(t, err.Error(), test.wantKey)
			require.Contains(t, err.Error(), "legacy hook key")
		})
	}
}
