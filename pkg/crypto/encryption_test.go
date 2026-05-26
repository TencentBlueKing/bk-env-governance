// Package crypto provides package functionality.
package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSimpleEncryption_EncryptDecrypt(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()

	tests := []struct {
		name      string
		plaintext string
	}{
		{
			name:      "simple text",
			plaintext: "hello world",
		},
		{
			name:      "empty string",
			plaintext: "",
		},
		{
			name:      "special characters",
			plaintext: "p@ssw0rd!#$%^&*()",
		},
		{
			name:      "unicode",
			plaintext: "密码测试123",
		},
		{
			name: "long text",
			plaintext: "This is a very long text that should be encrypted and decrypted " +
				"correctly even when it exceeds the key length multiple times.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ciphertext, keyID, err := enc.Encrypt(tt.plaintext)
			require.NoError(t, err)
			assert.NotEmpty(t, keyID)

			if tt.plaintext != "" {
				assert.NotEqual(t, tt.plaintext, ciphertext)
			}

			decrypted, err := enc.Decrypt(ciphertext, keyID)
			require.NoError(t, err)
			assert.Equal(t, tt.plaintext, decrypted)
		})
	}
}

func TestSimpleEncryption_RotateKey(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()

	// Get initial key ID
	initialKeyID := enc.GetCurrentKeyID()
	assert.NotEmpty(t, initialKeyID)

	// Encrypt with initial key
	plaintext := "test data"
	ciphertext1, keyID1, err := enc.Encrypt(plaintext)
	require.NoError(t, err)
	assert.Equal(t, initialKeyID, keyID1)

	// Rotate key
	newKeyID, err := enc.RotateKey()
	require.NoError(t, err)
	assert.NotEqual(t, initialKeyID, newKeyID)
	assert.Equal(t, newKeyID, enc.GetCurrentKeyID())

	// Encrypt with new key
	ciphertext2, keyID2, err := enc.Encrypt(plaintext)
	require.NoError(t, err)
	assert.Equal(t, newKeyID, keyID2)
	assert.NotEqual(t, ciphertext1, ciphertext2)

	// Old ciphertext should still decrypt with old key
	decrypted1, err := enc.Decrypt(ciphertext1, keyID1)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted1)

	// New ciphertext should decrypt with new key
	decrypted2, err := enc.Decrypt(ciphertext2, keyID2)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted2)
}

func TestSimpleEncryption_DecryptWithWrongKey(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()

	plaintext := "secret data"
	ciphertext, _, err := enc.Encrypt(plaintext)
	require.NoError(t, err)

	// Try to decrypt with non-existent key
	_, err = enc.Decrypt(ciphertext, "invalid-key-id")
	assert.Error(t, err)
	assert.Equal(t, ErrDecryptionFailed, err)
}

func TestSimpleEncryption_DecryptInvalidBase64(t *testing.T) {
	t.Parallel()

	enc := NewSimpleEncryption()
	keyID := enc.GetCurrentKeyID()

	// Try to decrypt invalid base64
	_, err := enc.Decrypt("not-valid-base64!!!", keyID)
	assert.Error(t, err)
	assert.Equal(t, ErrInvalidData, err)
}

func TestMaskSecret(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		secret   string
		expected string
	}{
		{
			name:     "normal secret",
			secret:   "my-secret-password",
			expected: "******",
		},
		{
			name:     "short secret",
			secret:   "abc",
			expected: "******",
		},
		{
			name:     "empty secret",
			secret:   "",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MaskSecret(tt.secret)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGenerateKeyID(t *testing.T) {
	t.Parallel()

	// Generate multiple key IDs and ensure they are unique
	ids := make(map[string]bool)
	for i := 0; i < 100; i++ {
		id := GenerateKeyID()
		assert.NotEmpty(t, id)
		assert.Len(t, id, 16) // 8 bytes = 16 hex chars
		assert.False(t, ids[id], "duplicate key ID generated")
		ids[id] = true
	}
}
