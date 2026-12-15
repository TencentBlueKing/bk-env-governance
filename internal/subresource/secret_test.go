package subresource_test

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
)

// fakeCipher 是可逆的测试加密：每次加密附带递增序号，模拟真实算法的随机 IV（同文不同密）。
type fakeCipher struct {
	seq int
}

func (c *fakeCipher) Encrypt(plaintext string) (string, string, error) {
	c.seq++
	raw := strings.Repeat("#", c.seq) + "|" + plaintext
	return base64.StdEncoding.EncodeToString([]byte(raw)), "k1", nil
}

func (c *fakeCipher) Decrypt(ciphertext, keyID string) (string, error) {
	if keyID != "k1" {
		return "", errors.New("unknown key")
	}
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}
	_, plain, ok := strings.Cut(string(raw), "|")
	if !ok {
		return "", errors.New("bad ciphertext")
	}
	return plain, nil
}

func accountDecls(t *testing.T) *subresource.Declarations {
	t.Helper()
	itemSchema, err := structpb.NewStruct(map[string]any{"properties": map[string]any{
		"name": map[string]any{"type": "string"},
		"password": map[string]any{
			"type": "string", "x-secret": true, "minLength": 6, "maxLength": 30, "pattern": "^[A-Za-z0-9_!]+$",
		},
	}})
	require.NoError(t, err)
	return &subresource.Declarations{
		Contracts: []*componentpb.PolicyContractDefinition{{
			Field: "accounts", UniqueBy: []string{"name"}, KeyFormat: "account/{name}",
			SubResourceTypes: []string{"account"}, ItemSchema: itemSchema,
		}},
		SubTypes: map[string]*componentpb.SubResourceTypeDefinition{"account": {Name: "account"}},
	}
}

func accountConfig(items ...map[string]any) map[string]any {
	list := make([]any, 0, len(items))
	for _, item := range items {
		list = append(list, item)
	}
	return map[string]any{"policies": map[string]any{"accounts": list}}
}

func firstAccount(t *testing.T, config map[string]any) map[string]any {
	t.Helper()
	items, err := subresource.PolicyItems(config["policies"].(map[string]any), "accounts")
	require.NoError(t, err)
	require.NotEmpty(t, items)
	return items[0]
}

func TestSealPolicySecrets_Plaintext_ShouldEncryptInPlace(t *testing.T) {
	// 测试场景：首次保存时策略条目中的明文密码被替换为可解密的密文
	c := &fakeCipher{}
	config := accountConfig(map[string]any{"name": "app_user", "password": "Secr3t_Pwd"})

	changed, err := subresource.SealPolicySecrets(accountDecls(t), config, nil, c)

	require.NoError(t, err)
	assert.True(t, changed)
	sealed := firstAccount(t, config)["password"].(string)
	assert.True(t, subresource.IsSealed(sealed))
	assert.NotContains(t, sealed, "Secr3t_Pwd")
	plain, err := subresource.Open(c, sealed)
	require.NoError(t, err)
	assert.Equal(t, "Secr3t_Pwd", plain)
}

func TestSealPolicySecrets_SamePlaintextAsPrevious_ShouldReuseCiphertext(t *testing.T) {
	// 测试场景：再次提交相同明文时沿用旧密文，避免同文不同密导致规划误判为修改
	c := &fakeCipher{}
	previous := accountConfig(map[string]any{"name": "app_user", "password": "Secr3t_Pwd"})
	_, err := subresource.SealPolicySecrets(accountDecls(t), previous, nil, c)
	require.NoError(t, err)
	oldSealed := firstAccount(t, previous)["password"]

	config := accountConfig(map[string]any{"name": "app_user", "password": "Secr3t_Pwd"})
	_, err = subresource.SealPolicySecrets(accountDecls(t), config, previous, c)

	require.NoError(t, err)
	assert.Equal(t, oldSealed, firstAccount(t, config)["password"])
}

func TestSealPolicySecrets_AlreadySealed_ShouldKeepUnchanged(t *testing.T) {
	// 测试场景：前端原样回传的密文保持不变，changed 为 false
	c := &fakeCipher{}
	sealed, err := subresource.Seal(c, "Secr3t_Pwd")
	require.NoError(t, err)
	config := accountConfig(map[string]any{"name": "app_user", "password": sealed})

	changed, err := subresource.SealPolicySecrets(accountDecls(t), config, nil, c)

	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, sealed, firstAccount(t, config)["password"])
}

func TestSealPolicySecrets_ForgedCiphertext_ShouldReturnValidationError(t *testing.T) {
	// 测试场景：伪造的密文前缀无法解密时拒绝保存
	config := accountConfig(map[string]any{"name": "app_user", "password": "enc:v1:k1:not-base64!"})

	_, err := subresource.SealPolicySecrets(accountDecls(t), config, nil, &fakeCipher{})

	var verr *subresource.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "policies.accounts[0].password", verr.Path)
}

func TestSealPolicySecrets_ConstraintViolation_ShouldReturnValidationError(t *testing.T) {
	// 测试场景：加密前按条目 Schema 校验长度与字符集
	cases := map[string]string{"too short": "Ab1", "unsupported char": "Secr3t Pwd"}
	for name, password := range cases {
		t.Run(name, func(t *testing.T) {
			config := accountConfig(map[string]any{"name": "app_user", "password": password})
			_, err := subresource.SealPolicySecrets(accountDecls(t), config, nil, &fakeCipher{})
			var verr *subresource.ValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, "policies.accounts[0].password", verr.Path)
		})
	}
}

func TestSealPolicySecrets_Reference_ShouldLeaveForValidateDraft(t *testing.T) {
	// 测试场景：{{ }} 引用不加密，由 ValidateDraft 按 x-ref / immutable 判定
	config := accountConfig(map[string]any{"name": "app_user", "password": "{{ .other.secret }}"})

	changed, err := subresource.SealPolicySecrets(accountDecls(t), config, nil, &fakeCipher{})

	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, "{{ .other.secret }}", firstAccount(t, config)["password"])
}

func TestSealPolicySecrets_MissingCipher_ShouldReturnError(t *testing.T) {
	// 测试场景：填写了敏感字段但未注入加密服务
	config := accountConfig(map[string]any{"name": "app_user", "password": "Secr3t_Pwd"})

	_, err := subresource.SealPolicySecrets(accountDecls(t), config, nil, nil)

	require.ErrorIs(t, err, subresource.ErrSecretCipherMissing)
}

func TestRevealPlatformContext_ShouldDecryptCopyOnly(t *testing.T) {
	// 测试场景：插件请求使用解密副本，原执行上下文（写回子资源表的来源）保持密文
	c := &fakeCipher{}
	sealed, err := subresource.Seal(c, "Secr3t_Pwd")
	require.NoError(t, err)
	pc := &plugin.PlatformContext{SubPlan: []plugin.SubOp{{
		Op: plugin.SubOpCreate, SubType: "account", SlotKey: "account/app_user",
		Spec: map[string]any{"name": "app_user", "password": sealed},
	}}}

	revealed, err := subresource.RevealPlatformContext(pc, c)

	require.NoError(t, err)
	assert.Equal(t, "Secr3t_Pwd", revealed.SubPlan[0].Spec["password"])
	assert.Equal(t, "app_user", revealed.SubPlan[0].Spec["name"])
	assert.Equal(t, sealed, pc.SubPlan[0].Spec["password"])
}

func TestRevealPolicyOutputs_ShouldDecryptCopyOnly(t *testing.T) {
	// 测试场景：渲染上下文中 __policies 的密文被解密，原数据保持密文
	c := &fakeCipher{}
	sealed, err := subresource.Seal(c, "Secr3t_Pwd")
	require.NoError(t, err)
	data := map[string]any{
		"mysql": map[string]any{
			"domain": "db.local",
			"__policies": map[string]any{"accounts": map[string]any{
				"app_user": map[string]any{"user": "app_user", "password": sealed},
			}},
		},
		"plain": "value",
	}

	revealed, err := subresource.RevealPolicyOutputs(data, c)

	require.NoError(t, err)
	account := revealed["mysql"].(map[string]any)["__policies"].(map[string]any)["accounts"].(map[string]any)["app_user"]
	assert.Equal(t, "Secr3t_Pwd", account.(map[string]any)["password"])
	assert.Equal(t, "db.local", revealed["mysql"].(map[string]any)["domain"])
	assert.Equal(t, "value", revealed["plain"])
	original := data["mysql"].(map[string]any)["__policies"].(map[string]any)["accounts"].(map[string]any)["app_user"]
	assert.Equal(t, sealed, original.(map[string]any)["password"])
}

func TestRevealPolicyOutputs_SealedWithoutCipher_ShouldReturnError(t *testing.T) {
	// 测试场景：上游输出含密文但 task-server 未注入解密服务
	data := map[string]any{"mysql": map[string]any{"__policies": map[string]any{"accounts": map[string]any{
		"app_user": map[string]any{"password": "enc:v1:k1:abc"},
	}}}}

	_, err := subresource.RevealPolicyOutputs(data, nil)

	require.ErrorIs(t, err, subresource.ErrSecretCipherMissing)
}
