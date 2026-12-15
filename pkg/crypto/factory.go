package crypto

import (
	"fmt"
	"strings"

	"github.com/Tencent/bk-bcs/bcs-common/common/encryptv2"

	"github.com/Tencent/bk-env-governance/pkg/config"
)

// NewEncryptionFromConfig builds an EncryptionService from encrypt config.
// Empty or "none" algorithm → NoEncryption (plaintext, no key required).
// "simple" algorithm → SimpleEncryption (no key required).
// SM4 / AES-GCM / Normal → BKEncryption (fail-fast on missing key).
// IV/Nonce are always left empty so encryptv2 generates a random value per
// encrypt and prepends it to the ciphertext.
func NewEncryptionFromConfig(cfg config.EncryptConfig) (EncryptionService, error) {
	algo := strings.TrimSpace(cfg.Algorithm)
	switch {
	case algo == "" || strings.EqualFold(algo, noEncryptionID):
		return NewNoEncryption(), nil
	case strings.EqualFold(algo, "simple"):
		return NewSimpleEncryption(), nil
	case strings.EqualFold(algo, encryptv2.Sm4.String()):
		if err := validateEncryptKey(cfg.Key, encryptv2.Sm4); err != nil {
			return nil, err
		}
		return NewBKEncryption(&encryptv2.Config{
			Enabled:   true,
			Algorithm: encryptv2.Sm4,
			Sm4: &encryptv2.Sm4Conf{
				Key: cfg.Key,
				Iv:  "",
			},
		})
	case strings.EqualFold(algo, encryptv2.AesGcm.String()):
		if err := validateEncryptKey(cfg.Key, encryptv2.AesGcm); err != nil {
			return nil, err
		}
		return NewBKEncryption(&encryptv2.Config{
			Enabled:   true,
			Algorithm: encryptv2.AesGcm,
			AesGcm: &encryptv2.AesGcmConf{
				Key:   cfg.Key,
				Nonce: "",
			},
		})
	case strings.EqualFold(algo, encryptv2.Normal.String()):
		if err := validateEncryptKey(cfg.Key, encryptv2.Normal); err != nil {
			return nil, err
		}
		return NewBKEncryption(&encryptv2.Config{
			Enabled:   true,
			Algorithm: encryptv2.Normal,
			Normal: &encryptv2.NormalConf{
				PriKey: cfg.Key,
			},
		})
	default:
		return nil, fmt.Errorf("unsupported encrypt algorithm %q", cfg.Algorithm)
	}
}

// validateEncryptKey checks key material for BKEncryption algorithms.
// All algorithms require encrypt.key. IV/Nonce are not configurable.
func validateEncryptKey(key string, algo encryptv2.Algorithm) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("encrypt algorithm %s requires encrypt.key", algo)
	}
	return nil
}
