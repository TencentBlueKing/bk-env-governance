package rainbow

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"strconv"
	"time"
)

const (
	signVersion   = "2020"
	signType      = "apisign"
	defaultMethod = "sha1"
)

// SignHeaders returns Rainbow Admin API signature headers.
func SignHeaders(appID, userID, userKey string) (map[string]string, error) {
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := strconv.FormatInt(time.Now().UnixNano(), 10)
	return signHeadersWithValues(appID, userID, userKey, timestamp, nonce)
}

// signHeadersWithValues builds signature headers.
func signHeadersWithValues(appID, userID, userKey, timestamp, nonce string) (map[string]string, error) {
	if userID == "" || userKey == "" {
		return nil, fmt.Errorf("user_id and user_key are required for rainbow sign")
	}

	toBeSigned := fmt.Sprintf("%s.%s.%s.%s.%s.%s.", signVersion, appID, userID, timestamp, nonce, defaultMethod)
	mac := hmac.New(sha1.New, []byte(userKey))
	if _, err := mac.Write([]byte(toBeSigned)); err != nil {
		return nil, fmt.Errorf("compute rainbow signature: %w", err)
	}
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	return map[string]string{
		"rainbow_sgn_type":   signType,
		"rainbow_version":    signVersion,
		"rainbow_app_id":     appID,
		"rainbow_user_id":    userID,
		"rainbow_timestamp":  timestamp,
		"rainbow_nonce":      nonce,
		"rainbow_sgn_method": defaultMethod,
		"rainbow_sgn_body":   "",
		"rainbow_signature":  signature,
	}, nil
}
