package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/config"
)

func TestNewEncryptionFromConfig_None(t *testing.T) {
	t.Parallel()

	for _, algo := range []string{"", "  ", "none", "NONE"} {
		enc, err := NewEncryptionFromConfig(config.EncryptConfig{Algorithm: algo})
		require.NoError(t, err)
		_, ok := enc.(*NoEncryption)
		assert.True(t, ok, "algo=%q", algo)
		assert.Equal(t, "none", enc.Algorithm())
	}
}

func TestNoEncryption_RoundTripAcrossInstances(t *testing.T) {
	t.Parallel()

	ct, keyID, err := NewNoEncryption().Encrypt("secret-at")
	require.NoError(t, err)
	assert.Equal(t, "none", keyID)
	assert.Equal(t, "secret-at", ct)

	pt, err := NewNoEncryption().Decrypt(ct, keyID)
	require.NoError(t, err)
	assert.Equal(t, "secret-at", pt)
}

func TestNoEncryption_RejectsOtherKeyID(t *testing.T) {
	t.Parallel()

	ct, keyID, err := NewSimpleEncryption().Encrypt("secret-at")
	require.NoError(t, err)

	_, err = NewNoEncryption().Decrypt(ct, keyID)
	require.ErrorIs(t, err, ErrDecryptionFailed)
	_, err = NewNoEncryption().Decrypt(ct, "default")
	require.ErrorIs(t, err, ErrDecryptionFailed)
}

func TestNewEncryptionFromConfig_Simple(t *testing.T) {
	t.Parallel()

	for _, algo := range []string{"simple", "SIMPLE"} {
		enc, err := NewEncryptionFromConfig(config.EncryptConfig{Algorithm: algo})
		require.NoError(t, err)
		_, ok := enc.(*SimpleEncryption)
		assert.True(t, ok, "algo=%q", algo)
		assert.Equal(t, "simple", enc.Algorithm())
	}
}

func TestNewEncryptionFromConfig_SM4(t *testing.T) {
	t.Parallel()

	// key only → encryptv2 random IV/Nonce per encrypt (prepended to ciphertext)
	enc, err := NewEncryptionFromConfig(config.EncryptConfig{
		Algorithm: "SM4",
		Key:       testSM4Key,
	})
	require.NoError(t, err)
	assert.Equal(t, "SM4", enc.Algorithm())

	ct, keyID, err := enc.Encrypt("roundtrip")
	require.NoError(t, err)
	assert.Equal(t, "default", keyID)
	pt, err := enc.Decrypt(ct, keyID)
	require.NoError(t, err)
	assert.Equal(t, "roundtrip", pt)

	ct2, _, err := enc.Encrypt("roundtrip")
	require.NoError(t, err)
	assert.NotEqual(t, ct, ct2, "random IV should yield different ciphertext for same plaintext")
}

func TestNewEncryptionFromConfig_SM4MissingKey(t *testing.T) {
	t.Parallel()

	_, err := NewEncryptionFromConfig(config.EncryptConfig{Algorithm: "SM4"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "encrypt.key")
	assert.NotContains(t, err.Error(), testSM4Key)
}

func TestNewEncryptionFromConfig_NormalMissingKey(t *testing.T) {
	t.Parallel()

	_, err := NewEncryptionFromConfig(config.EncryptConfig{Algorithm: "normal"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "encrypt.key")
}

func TestNewEncryptionFromConfig_UnknownAlgorithm(t *testing.T) {
	t.Parallel()

	_, err := NewEncryptionFromConfig(config.EncryptConfig{Algorithm: "RSA"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported")
}
