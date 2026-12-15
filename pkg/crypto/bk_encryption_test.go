package crypto

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-bcs/bcs-common/common/encryptv2"
)

// SM4 requires a 16-byte key; IV is left empty so encryptv2 generates it per encrypt.
const testSM4Key = "0123456789abcdef"

func newTestSM4Config() *encryptv2.Config {
	return &encryptv2.Config{
		Enabled:   true,
		Algorithm: encryptv2.Sm4,
		Sm4: &encryptv2.Sm4Conf{
			Key: testSM4Key,
		},
	}
}

func TestBKEncryption_EncryptDecryptRoundTrip(t *testing.T) {
	t.Parallel()

	enc, err := NewBKEncryption(newTestSM4Config())
	require.NoError(t, err)

	plaintext := "credential-secret-value"
	ciphertext, keyID, err := enc.Encrypt(plaintext)
	require.NoError(t, err)
	assert.Equal(t, "default", keyID)
	assert.NotEqual(t, plaintext, ciphertext)

	got, err := enc.Decrypt(ciphertext, "default")
	require.NoError(t, err)
	assert.Equal(t, plaintext, got)
}

func TestBKEncryption_KeyIDAlwaysDefault(t *testing.T) {
	t.Parallel()

	enc, err := NewBKEncryption(newTestSM4Config())
	require.NoError(t, err)

	assert.Equal(t, "default", enc.GetCurrentKeyID())

	_, keyID, err := enc.Encrypt("x")
	require.NoError(t, err)
	assert.Equal(t, "default", keyID)
}

func TestBKEncryption_RotateKeyNoOp(t *testing.T) {
	t.Parallel()

	enc, err := NewBKEncryption(newTestSM4Config())
	require.NoError(t, err)

	before := enc.GetCurrentKeyID()
	newKeyID, err := enc.RotateKey()
	require.NoError(t, err)
	assert.Equal(t, "default", newKeyID)
	assert.Equal(t, before, enc.GetCurrentKeyID())

	// After RotateKey, encrypt/decrypt still uses the configured secret.
	ciphertext, keyID, err := enc.Encrypt("after-rotate")
	require.NoError(t, err)
	assert.Equal(t, "default", keyID)
	got, err := enc.Decrypt(ciphertext, keyID)
	require.NoError(t, err)
	assert.Equal(t, "after-rotate", got)
}

func TestBKEncryption_DefaultKeyIDCommentPresent(t *testing.T) {
	t.Parallel()

	_, thisFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	srcPath := filepath.Join(filepath.Dir(thisFile), "bk_encryption.go")
	src, err := os.ReadFile(srcPath)
	require.NoError(t, err)

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, srcPath, src, parser.ParseComments)
	require.NoError(t, err)

	var found bool
	for _, cg := range file.Comments {
		text := cg.Text()
		if strings.Contains(text, "default") &&
			(strings.Contains(text, "兼容") || strings.Contains(text, "选钥") || strings.Contains(text, "key")) {
			found = true
			break
		}
	}
	assert.True(t, found, "bk_encryption.go must document that key id \"default\" is a compatibility placeholder")
}
