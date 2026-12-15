package subresource

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
)

// sealedPrefix 是密文前缀，格式为 enc:v1:<keyID>:<ciphertext>。
const sealedPrefix = "enc:v1:"

const annotationSecret = "x-secret"

// ErrSecretCipherMissing 表示模板声明了敏感字段，但调用方未注入加密服务。
var ErrSecretCipherMissing = errors.New("组件策略声明了敏感字段，但未配置加密服务")

// SecretCipher 定义敏感字段加解密接口（由 pkg/crypto.EncryptionService 实现）。
type SecretCipher interface {
	Encrypt(plaintext string) (ciphertext string, keyID string, err error)
	Decrypt(ciphertext string, keyID string) (string, error)
}

// IsSealed 判断 v 是否为平台加密后的密文值。
func IsSealed(v string) bool {
	return strings.HasPrefix(v, sealedPrefix)
}

// Seal 加密 plaintext 并编码为带前缀的密文值。
func Seal(c SecretCipher, plaintext string) (string, error) {
	ciphertext, keyID, err := c.Encrypt(plaintext)
	if err != nil {
		return "", fmt.Errorf("加密敏感字段失败: %w", err)
	}
	return sealedPrefix + keyID + ":" + ciphertext, nil
}

// Open 解密 Seal 生成的密文值。
func Open(c SecretCipher, sealed string) (string, error) {
	rest, ok := strings.CutPrefix(sealed, sealedPrefix)
	if !ok {
		return "", errors.New("不是平台加密的密文值")
	}
	keyID, ciphertext, ok := strings.Cut(rest, ":")
	if !ok || keyID == "" || ciphertext == "" {
		return "", errors.New("密文值格式非法")
	}
	plaintext, err := c.Decrypt(ciphertext, keyID)
	if err != nil {
		return "", fmt.Errorf("解密敏感字段失败: %w", err)
	}
	return plaintext, nil
}

// SealPolicySecrets 原地加密策略条目中的 x-secret 字段：
//   - 密文：校验可解密后保留；
//   - {{ }} 引用：保留原值，交由 ValidateDraft 校验；
//   - 明文：校验 Schema 约束后加密；与 previous 同 key 条目明文相同时沿用旧密文。
func SealPolicySecrets(d *Declarations, config, previous map[string]any, c SecretCipher) (changed bool, err error) {
	if d == nil {
		return false, nil
	}
	_, policies := SplitConfig(config)
	_, previousPolicies := SplitConfig(previous)
	for _, contract := range d.Contracts {
		schema := contract.GetItemSchema().AsMap()
		secretFields := secretFieldNames(schema)
		if len(secretFields) == 0 {
			continue
		}
		items, err := PolicyItems(policies, contract.GetField())
		if err != nil {
			return false, violation("policies."+contract.GetField(), "%v", err)
		}
		previousItems, _ := PolicyItems(previousPolicies, contract.GetField())
		previousByKey := make(map[string]map[string]any, len(previousItems))
		for _, item := range previousItems {
			previousByKey[PolicyKey(contract, item)] = item
		}
		props := schemaProperties(schema)
		for i, item := range items {
			path := fmt.Sprintf("policies.%s[%d]", contract.GetField(), i)
			prev := previousByKey[PolicyKey(contract, item)]
			for _, field := range secretFields {
				sealed, err := sealField(path+"."+field, props[field], item, prev, field, c)
				if err != nil {
					return false, err
				}
				changed = changed || sealed
			}
		}
	}
	return changed, nil
}

// RevealPlatformContext 返回解密 SubPlan Spec/Applied 后的执行上下文副本。
func RevealPlatformContext(pc *plugin.PlatformContext, c SecretCipher) (*plugin.PlatformContext, error) {
	if pc == nil {
		return nil, nil
	}
	out := *pc
	out.SubPlan = make([]plugin.SubOp, len(pc.SubPlan))
	for i, op := range pc.SubPlan {
		spec, err := openSealedFields(op.Spec, c)
		if err != nil {
			return nil, fmt.Errorf("%s spec: %w", subIdent(op.SubType, op.SlotKey), err)
		}
		applied, err := openSealedFields(op.Applied, c)
		if err != nil {
			return nil, fmt.Errorf("%s applied: %w", subIdent(op.SubType, op.SlotKey), err)
		}
		op.Spec, op.Applied = spec, applied
		out.SubPlan[i] = op
	}
	return &out, nil
}

// RevealPolicyOutputs 返回解密各组件 __policies 密文输出后的渲染上下文副本。
func RevealPolicyOutputs(data map[string]any, c SecretCipher) (map[string]any, error) {
	out := make(map[string]any, len(data))
	for name, raw := range data {
		out[name] = raw
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		ns, ok := entry[NamespacePolicies].(map[string]any)
		if !ok || !containsSealed(ns) {
			continue
		}
		revealed, err := openSealedDeep(ns, c)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", name, NamespacePolicies, err)
		}
		copied := maps.Clone(entry)
		copied[NamespacePolicies] = revealed
		out[name] = copied
	}
	return out, nil
}

// sealField 加密 item[field] 中的明文，返回是否改写了该字段。
func sealField(path string, def, item, prev map[string]any, field string, c SecretCipher) (bool, error) {
	value, ok := item[field].(string)
	if !ok || value == "" || containsRef(value) {
		return false, nil
	}
	if c == nil {
		return false, ErrSecretCipherMissing
	}
	if IsSealed(value) {
		if _, err := Open(c, value); err != nil {
			return false, violation(path, "密文无法解密，请重新填写: %v", err)
		}
		return false, nil
	}
	if err := checkSecretConstraints(path, def, value); err != nil {
		return false, err
	}
	if old, ok := prev[field].(string); ok && IsSealed(old) {
		if plain, err := Open(c, old); err == nil && plain == value {
			item[field] = old
			return true, nil
		}
	}
	sealed, err := Seal(c, value)
	if err != nil {
		return false, err
	}
	item[field] = sealed
	return true, nil
}

// checkSecretConstraints 加密前按字段 Schema 校验明文长度与正则。
func checkSecretConstraints(path string, def map[string]any, value string) error {
	n := utf8.RuneCountInString(value)
	if minLen, ok := def["minLength"].(float64); ok && n < int(minLen) {
		return violation(path, "长度不能少于 %d 个字符", int(minLen))
	}
	if maxLen, ok := def["maxLength"].(float64); ok && n > int(maxLen) {
		return violation(path, "长度不能超过 %d 个字符", int(maxLen))
	}
	if pattern, ok := def["pattern"].(string); ok && pattern != "" {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return fmt.Errorf("%s 的 pattern 非法: %w", path, err)
		}
		if !re.MatchString(value) {
			return violation(path, "包含不支持的字符")
		}
	}
	return nil
}

func secretFieldNames(schema map[string]any) []string {
	props := schemaProperties(schema)
	var names []string
	for _, name := range sortedNames(props) {
		if secret, _ := props[name][annotationSecret].(bool); secret {
			names = append(names, name)
		}
	}
	return names
}

func openSealedFields(m map[string]any, c SecretCipher) (map[string]any, error) {
	if m == nil {
		return nil, nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		s, ok := v.(string)
		if !ok || !IsSealed(s) {
			out[k] = v
			continue
		}
		if c == nil {
			return nil, ErrSecretCipherMissing
		}
		plain, err := Open(c, s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		out[k] = plain
	}
	return out, nil
}

func openSealedDeep(v any, c SecretCipher) (any, error) {
	switch t := v.(type) {
	case string:
		if !IsSealed(t) {
			return t, nil
		}
		if c == nil {
			return nil, ErrSecretCipherMissing
		}
		return Open(c, t)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			opened, err := openSealedDeep(item, c)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
			out[k] = opened
		}
		return out, nil
	default:
		return v, nil
	}
}

func containsSealed(v any) bool {
	switch t := v.(type) {
	case string:
		return IsSealed(t)
	case map[string]any:
		for _, item := range t {
			if containsSealed(item) {
				return true
			}
		}
	}
	return false
}
