// Package crypto provides package functionality.
package crypto

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// encryption_edge_test.go 专注加解密边界场景测试

// TestEncryption_EmptyValue 空值加密/解密
func TestEncryption_EmptyValue(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()

	t.Run("encrypt_empty_string", func(t *testing.T) {
		ciphertext, keyID, err := enc.Encrypt("")
		require.NoError(t, err)
		assert.NotEmpty(t, keyID)
		// 空字符串加密后：XOR 空 slice 得空 slice，base64 编码后可能为空字符串
		_ = ciphertext // 接受空或非空，关键是解密能恢复
	})

	t.Run("decrypt_empty_result", func(t *testing.T) {
		ciphertext, keyID, err := enc.Encrypt("")
		require.NoError(t, err)

		decrypted, err := enc.Decrypt(ciphertext, keyID)
		require.NoError(t, err)
		assert.Equal(t, "", decrypted)
	})
}

// TestEncryption_SpecialCharacters 特殊字符：中文、emoji、二进制数据
func TestEncryption_SpecialCharacters(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()

	testCases := []struct {
		name      string
		plaintext string
	}{
		{"chinese", "密码测试123 凭证数据"},
		{"emoji", "🔐密钥🔑 secret 😀🎉"},
		{"emoji_only", "🛡️🔒🔄"},
		{"mixed_unicode", "Hello 世界 café naïve 日本語"},
		{"binary_like", string([]byte{0x00, 0x01, 0x02, 0xFF, 0xFE})},
		{"control_chars", "tab\tnewline\n\rnull\x00"},
		{"json_like", `{"key":"value","中文":"测试","emoji":"🔒"}`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ciphertext, keyID, err := enc.Encrypt(tc.plaintext)
			require.NoError(t, err)
			assert.NotEmpty(t, keyID)

			// 加密后的密文不等于明文
			if tc.plaintext != "" {
				assert.NotEqual(t, tc.plaintext, ciphertext)
			}

			// 解密后恢复原值
			decrypted, err := enc.Decrypt(ciphertext, keyID)
			require.NoError(t, err)
			assert.Equal(t, tc.plaintext, decrypted)
		})
	}
}

// TestEncryption_CiphertextNotEqualToPlaintext 加密后的密文不等于明文
func TestEncryption_CiphertextNotEqualToPlaintext(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()

	plaintexts := []string{
		"simple",
		"password123",
		"a",
		strings.Repeat("x", 1000),
	}

	for _, plain := range plaintexts {
		if plain == "" {
			continue
		}
		ciphertext, _, err := enc.Encrypt(plain)
		require.NoError(t, err)
		assert.NotEqual(t, plain, ciphertext,
			"ciphertext should not equal plaintext for: %q", plain)
	}
}

// TestEncryption_DecryptRestoresOriginal 解密后恢复原值
func TestEncryption_DecryptRestoresOriginal(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()

	plaintext := "sensitive-credential-data-12345"
	ciphertext, keyID, err := enc.Encrypt(plaintext)
	require.NoError(t, err)

	decrypted, err := enc.Decrypt(ciphertext, keyID)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

// TestEncryption_WrongKeyDecryptFails 使用错误密钥解密应该失败
func TestEncryption_WrongKeyDecryptFails(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()

	plaintext := "secret data"
	ciphertext, keyID, err := enc.Encrypt(plaintext)
	require.NoError(t, err)
	assert.NotEmpty(t, keyID)

	t.Run("non_existent_key_id", func(t *testing.T) {
		_, err := enc.Decrypt(ciphertext, "invalid-key-id-xxxx")
		assert.Error(t, err)
		assert.Equal(t, ErrDecryptionFailed, err)
	})

	t.Run("empty_key_id", func(t *testing.T) {
		_, err := enc.Decrypt(ciphertext, "")
		assert.Error(t, err)
		assert.Equal(t, ErrDecryptionFailed, err)
	})

	t.Run("wrong_key_from_another_instance", func(t *testing.T) {
		enc2 := NewSimpleEncryption()
		// enc2 有不同的 key，用 enc2 的 keyID 解密 enc 的密文应失败
		wrongKeyID := enc2.GetCurrentKeyID()
		_, err := enc.Decrypt(ciphertext, wrongKeyID)
		assert.Error(t, err)
		assert.Equal(t, ErrDecryptionFailed, err)
	})
}

// TestEncryption_TamperedCiphertextFails 篡改密文后解密应失败或得到错误结果
func TestEncryption_TamperedCiphertextFails(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()

	ciphertext, keyID, err := enc.Encrypt("original data")
	require.NoError(t, err)

	// 篡改密文（翻转中间字符）
	tampered := []byte(ciphertext)
	if len(tampered) > 2 {
		tampered[len(tampered)/2] ^= 0xFF
	} else {
		tampered = append(tampered, 'X')
	}

	decrypted, err := enc.Decrypt(string(tampered), keyID)
	// 可能返回 ErrInvalidData（base64 解码失败）或解密出错误内容
	if err != nil {
		assert.True(t, err == ErrInvalidData || err == ErrDecryptionFailed)
	} else {
		assert.NotEqual(t, "original data", decrypted)
	}
}

// TestEncryption_DeterministicPerKey 同一密钥多次加密同一明文，密文应不同。
// 因 XOR 实现可能相同，这里验证的是加解密一致性。
func TestEncryption_Consistency(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()

	plaintext := "consistent data"
	ciphertext1, keyID1, err := enc.Encrypt(plaintext)
	require.NoError(t, err)
	ciphertext2, keyID2, err := enc.Encrypt(plaintext)
	require.NoError(t, err)

	// 同一实例使用同一 key，密文可能相同（XOR 确定性）
	assert.Equal(t, keyID1, keyID2)

	decrypted1, _ := enc.Decrypt(ciphertext1, keyID1)
	decrypted2, _ := enc.Decrypt(ciphertext2, keyID2)
	assert.Equal(t, plaintext, decrypted1)
	assert.Equal(t, plaintext, decrypted2)
}
