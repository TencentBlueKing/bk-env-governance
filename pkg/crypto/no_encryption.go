package crypto

// noEncryptionID 是 NoEncryption 的算法标识与 key id。
const noEncryptionID = "none"

// NoEncryption 不加密，原样存取明文；encrypt.algorithm 为空时使用，正式部署须配置加密算法。
type NoEncryption struct{}

// NewNoEncryption creates a NoEncryption.
func NewNoEncryption() *NoEncryption {
	return &NoEncryption{}
}

// Encrypt 原样返回明文。
func (NoEncryption) Encrypt(plaintext string) (string, string, error) {
	return plaintext, noEncryptionID, nil
}

// Decrypt 原样返回数据；keyID 须为 "none"，避免把其它算法写入的密文当作明文返回。
func (NoEncryption) Decrypt(ciphertext string, keyID string) (string, error) {
	if keyID != noEncryptionID {
		return "", ErrDecryptionFailed
	}
	return ciphertext, nil
}

// GetCurrentKeyID 返回固定 key id "none"。
func (NoEncryption) GetCurrentKeyID() string {
	return noEncryptionID
}

// RotateKey 为 no-op。
func (NoEncryption) RotateKey() (string, error) {
	return noEncryptionID, nil
}

// Algorithm 返回 "none"。
func (NoEncryption) Algorithm() string {
	return noEncryptionID
}
