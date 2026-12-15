package redact

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedactRecursive(t *testing.T) {
	t.Parallel()

	original := map[string]any{
		"name":          "keep-me",
		"password":      "plain-password",
		"PASS_WD":       "should-not-match-unless-canonical",
		"api_key":       "key-1",
		"X-API-Key":     "header-key",
		"access-token":  "tok-1",
		"refreshToken":  "tok-2",
		"authorization": "Bearer secret",
		"Set-Cookie":    "sid=1",
		"cookie":        "c=1",
		"private_key":   "pk",
		"clientSecret":  "cs",
		"passwd":        "pw",
		"pwd":           "p",
		"secret":        "s",
		"token":         "t",
		"operator":      "alice",
		"nested": map[string]any{
			"Authorization": "Bearer nested",
			"safe":          "ok",
			"list": []any{
				map[string]any{"password": "list-secret", "name": "row"},
				"plain",
			},
		},
		"headers": http.Header{
			"Authorization": []string{"Bearer hdr"},
			"X-Api-Key":     []string{"hdr-key"},
			"Accept":        []string{"application/json"},
		},
		"kvRows": []any{
			map[string]any{"key": "Authorization", "value": "Bearer row"},
			map[string]any{"key": "X-API-Key", "value": "row-key"},
			map[string]any{"key": "Content-Type", "value": "application/json"},
		},
	}

	copied, err := CopyAndRedact(original, Options{Scope: ScopeDefault})
	require.NoError(t, err)
	out, ok := copied.(map[string]any)
	require.True(t, ok)

	require.Equal(t, "keep-me", out["name"])
	require.Equal(t, "******", out["password"])
	require.Equal(t, "******", out["api_key"])
	require.Equal(t, "******", out["X-API-Key"])
	require.Equal(t, "******", out["access-token"])
	require.Equal(t, "******", out["refreshToken"])
	require.Equal(t, "******", out["authorization"])
	require.Equal(t, "******", out["Set-Cookie"])
	require.Equal(t, "******", out["cookie"])
	require.Equal(t, "******", out["private_key"])
	require.Equal(t, "******", out["clientSecret"])
	require.Equal(t, "******", out["passwd"])
	require.Equal(t, "******", out["pwd"])
	require.Equal(t, "******", out["secret"])
	require.Equal(t, "******", out["token"])
	require.Equal(t, "alice", out["operator"], "默认全局集合不含 operator")

	nested := out["nested"].(map[string]any)
	require.Equal(t, "******", nested["Authorization"])
	require.Equal(t, "ok", nested["safe"])
	list := nested["list"].([]any)
	require.Equal(t, "******", list[0].(map[string]any)["password"])
	require.Equal(t, "row", list[0].(map[string]any)["name"])
	require.Equal(t, "plain", list[1])

	headers := out["headers"].(http.Header)
	require.Equal(t, []string{"******"}, headers["Authorization"])
	require.Equal(t, []string{"******"}, headers["X-Api-Key"])
	require.Equal(t, []string{"application/json"}, headers["Accept"])

	rows := out["kvRows"].([]any)
	require.Equal(t, "******", rows[0].(map[string]any)["value"])
	require.Equal(t, "******", rows[1].(map[string]any)["value"])
	require.Equal(t, "application/json", rows[2].(map[string]any)["value"])

	// 深拷贝：修改结果不影响原对象
	out["password"] = "mutated"
	out["nested"].(map[string]any)["safe"] = "mutated-nested"
	require.Equal(t, "plain-password", original["password"])
	require.Equal(t, "ok", original["nested"].(map[string]any)["safe"])
	require.Equal(t, "alice", original["operator"])
}

func TestRedactHookOperatorScope(t *testing.T) {
	payload := map[string]any{
		"operator": "audit-alice",
		"hooks": []any{
			map[string]any{
				"name": "h1",
				"inputConfig": map[string]any{
					"operator": "hook-op-secret",
					"url":      "https://example.invalid",
					"token":    "hook-token",
				},
			},
		},
		"plugin": map[string]any{
			"operator": "plugin-alice",
		},
	}

	// 默认作用域：自动识别 hooks[].inputConfig 路径进入 HookInput
	copied, err := CopyAndRedact(payload, Options{Scope: ScopeDefault})
	require.NoError(t, err)
	out := copied.(map[string]any)
	require.Equal(t, "audit-alice", out["operator"])
	require.Equal(t, "plugin-alice", out["plugin"].(map[string]any)["operator"])
	hookIC := out["hooks"].([]any)[0].(map[string]any)["inputConfig"].(map[string]any)
	require.Equal(t, "******", hookIC["operator"])
	require.Equal(t, "******", hookIC["token"])

	// InputSnapshot 作用域：整棵树的 operator 脱敏
	snapshot := map[string]any{
		"operator": "snap-op",
		"headers": map[string]any{
			"Authorization": "Bearer snap",
		},
		"nested": map[string]any{"operator": "nested-snap-op"},
	}
	snapCopy, err := CopyAndRedact(snapshot, Options{Scope: ScopeHookInput})
	require.NoError(t, err)
	snapOut := snapCopy.(map[string]any)
	require.Equal(t, "******", snapOut["operator"])
	require.Equal(t, "******", snapOut["nested"].(map[string]any)["operator"])
	require.Equal(t, "******", snapOut["headers"].(map[string]any)["Authorization"])

	// 显式敏感路径：非 Hook 树中指定路径的 operator
	explicit := map[string]any{
		"template": map[string]any{
			"config": map[string]any{
				"operator": "explicit-op",
				"name":     "keep",
			},
		},
		"operator": "top-alice",
	}
	expCopy, err := CopyAndRedact(explicit, Options{
		Scope:         ScopeDefault,
		ExplicitPaths: []string{"template.config.operator"},
	})
	require.NoError(t, err)
	expOut := expCopy.(map[string]any)
	require.Equal(t, "top-alice", expOut["operator"])
	require.Equal(t, "******", expOut["template"].(map[string]any)["config"].(map[string]any)["operator"])
	require.Equal(t, "keep", expOut["template"].(map[string]any)["config"].(map[string]any)["name"])
}

func TestApplySensitiveKeysAreRedactedInStructuresAndText(t *testing.T) {
	t.Parallel()
	keys := []string{
		"account_password",
		"SECRET-ID",
		"secret_key",
		"AppSecret",
		"bk_app_secret",
	}
	payload := make(map[string]any, len(keys))
	for _, key := range keys {
		payload[key] = "plain-" + key
	}
	copied, err := CopyAndRedact(payload, Options{})
	require.NoError(t, err)
	for _, key := range keys {
		require.Equal(t, Masked, copied.(map[string]any)[key])
		text := RedactText(key + "=plain-value")
		require.NotContains(t, text, "plain-value")
		require.Contains(t, text, Masked)
	}
}

func TestRedactTextMasksHookOperatorKV(t *testing.T) {
	in := `debug token=api-token-canary header=Bearer api-header-canary operator=api-hook-operator-canary nonHookOperator=plain-operator-visible`
	out := RedactText(in)
	require.NotContains(t, out, "api-token-canary")
	require.NotContains(t, out, "api-header-canary")
	require.NotContains(t, out, "api-hook-operator-canary")
	require.Contains(t, out, "plain-operator-visible")
	require.Contains(t, out, "******")
}

func TestRedactTextMasksEntireSensitiveSchemaErrorValue(t *testing.T) {
	t.Parallel()
	input := "validation failed: secret_id=multi word canary value is not one of [first, second]; field=kept"

	output := RedactText(input)

	require.NotContains(t, output, "multi word canary")
	require.NotContains(t, output, "first")
	require.NotContains(t, output, "second")
	require.Contains(t, output, "secret_id=******")
	require.Contains(t, output, "field=kept")
}

func TestRedactTextMasksEveryBearerCredential(t *testing.T) {
	t.Parallel()
	input := "Bearer first-canary, bEaReR second-canary] BEARER third-canary."

	output := RedactText(input)

	require.NotContains(t, output, "first-canary")
	require.NotContains(t, output, "second-canary")
	require.NotContains(t, output, "third-canary")
	require.Equal(t, 3, strings.Count(output, Masked))
	require.Contains(t, output, ",")
	require.Contains(t, output, "]")
	require.Contains(t, output, ".")
}

func TestRedactTextMasksSingleJWTBearerCredential(t *testing.T) {
	t.Parallel()
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJqd3Qtc2VjcmV0LWNhbmFyeSJ9.signature-canary"

	output := RedactText("request Bearer " + jwt)

	require.Equal(t, "request Bearer ******", output)
	require.NotContains(t, output, "signature-canary")
}

func TestRedactTextMasksMultipleJWTBearerCredentials(t *testing.T) {
	t.Parallel()
	first := "header-one.payload-one.signature-one"
	second := "header-two.payload-two.signature-two"

	output := RedactText("Bearer " + first + ", bEaReR " + second)

	require.NotContains(t, output, first)
	require.NotContains(t, output, second)
	require.NotContains(t, output, "signature-one")
	require.NotContains(t, output, "signature-two")
	require.Equal(t, 2, strings.Count(output, Masked))
}

func TestRedactTextPreservesSentencePunctuationAfterJWT(t *testing.T) {
	t.Parallel()
	first := "header-one.payload-one.signature-one"
	second := "header-two.payload-two.signature-two"

	output := RedactText("Bearer " + first + ". Retry with Bearer " + second + ", please.")

	require.Equal(t, "Bearer ******. Retry with Bearer ******, please.", output)
}

func TestRedactTextMasksBearerCredentialsAfterMultipleSpaces(t *testing.T) {
	first := "header-one.payload-one.signature-one"
	second := "header-two.payload-two.signature-two"

	output := RedactText("Bearer   " + first + ", bEaReR  " + second + ".")

	require.Equal(t, "Bearer   ******, bEaReR  ******.", output)
	require.NotContains(t, output, "signature-one")
	require.NotContains(t, output, "signature-two")
	require.Equal(t, 2, strings.Count(output, Masked))
}
