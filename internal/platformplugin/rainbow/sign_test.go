package rainbow

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSignHeaders_ComputesCorrectSignature(t *testing.T) {
	appID := ""
	userID := "rb_bk_env_gov"
	userKey := "test-secret-key"
	timestamp := "1700000000"
	nonce := "123456789"

	toBeSigned := fmt.Sprintf("2020.%s.%s.%s.%s.sha1.", appID, userID, timestamp, nonce)
	mac := hmac.New(sha1.New, []byte(userKey))
	_, err := mac.Write([]byte(toBeSigned))
	require.NoError(t, err)
	expectedSig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	headers, err := signHeadersWithValues(appID, userID, userKey, timestamp, nonce)
	require.NoError(t, err)
	assert.Equal(t, signType, headers["rainbow_sgn_type"])
	assert.Equal(t, signVersion, headers["rainbow_version"])
	assert.Equal(t, appID, headers["rainbow_app_id"])
	assert.Equal(t, userID, headers["rainbow_user_id"])
	assert.Equal(t, timestamp, headers["rainbow_timestamp"])
	assert.Equal(t, nonce, headers["rainbow_nonce"])
	assert.Equal(t, defaultMethod, headers["rainbow_sgn_method"])
	assert.Equal(t, "", headers["rainbow_sgn_body"])
	assert.Equal(t, expectedSig, headers["rainbow_signature"])
}

func TestSignHeaders_RequiresCredentials(t *testing.T) {
	_, err := SignHeaders("", "user", "")
	assert.Error(t, err)
}
