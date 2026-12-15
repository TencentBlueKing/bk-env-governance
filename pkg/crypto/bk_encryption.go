package crypto

import (
	"fmt"

	"github.com/Tencent/bk-bcs/bcs-common/common/encryptv2"
)

// defaultBKKeyID 是 BKEncryption 返回的固定占位 key id。
//
// encryptv2 没有多密钥选钥概念。该常量仅为兼容 EncryptionService 与
// credentials.data_encryption_key_id 列而保留；在单一配置密钥下无真实选钥语义。
// Decrypt 仅接受该占位值，其它 keyID 一律拒绝。
const defaultBKKeyID = "default"

// BKEncryption adapts BlueKing encryptv2.Cryptor (SM4 / AES-GCM / Normal via
// crypto-golang-sdk) to EncryptionService.
type BKEncryption struct {
	cryptor   encryptv2.Cryptor
	algorithm string
}

// NewBKEncryption creates a BKEncryption from encryptv2 config.
func NewBKEncryption(conf *encryptv2.Config) (*BKEncryption, error) {
	if conf == nil {
		return nil, fmt.Errorf("BKEncryption config is nil")
	}
	cryptor, err := encryptv2.NewCrypto(conf)
	if err != nil {
		return nil, fmt.Errorf("init BKEncryption cryptor: %w", err)
	}
	return &BKEncryption{
		cryptor:   cryptor,
		algorithm: conf.Algorithm.String(),
	}, nil
}

// Algorithm returns the configured encryptv2 algorithm name.
func (e *BKEncryption) Algorithm() string {
	return e.algorithm
}

// Encrypt encrypts plaintext via encryptv2 and returns the fixed key id placeholder.
func (e *BKEncryption) Encrypt(plaintext string) (string, string, error) {
	ciphertext, err := e.cryptor.Encrypt(plaintext)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}
	return ciphertext, defaultBKKeyID, nil
}

// Decrypt decrypts ciphertext. keyID must be the compatibility placeholder "default".
func (e *BKEncryption) Decrypt(ciphertext string, keyID string) (string, error) {
	if keyID != defaultBKKeyID {
		return "", ErrDecryptionFailed
	}
	plaintext, err := e.cryptor.Decrypt(ciphertext)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDecryptionFailed, err)
	}
	return plaintext, nil
}

// GetCurrentKeyID 返回固定的兼容性占位 key id。
func (e *BKEncryption) GetCurrentKeyID() string {
	return defaultBKKeyID
}

// RotateKey 对 BKEncryption 为 no-op：encryptv2 不支持密钥轮转。
// 返回固定 key id，以保持与 EncryptionService 调用方的兼容。
func (e *BKEncryption) RotateKey() (string, error) {
	return defaultBKKeyID, nil
}
