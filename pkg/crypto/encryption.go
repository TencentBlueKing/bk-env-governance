// Package crypto provides encryption and decryption utilities.
package crypto

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"sync"
)

// Common errors.
var (
	ErrInvalidData      = errors.New("invalid data for decryption")
	ErrEncryptionFailed = errors.New("encryption failed")
	ErrDecryptionFailed = errors.New("decryption failed")
)

// EncryptionService provides encryption and decryption operations.
type EncryptionService interface {
	// Encrypt encrypts plaintext and returns ciphertext with key ID.
	Encrypt(plaintext string) (ciphertext string, keyID string, err error)

	// Decrypt decrypts ciphertext using the specified key ID.
	Decrypt(ciphertext string, keyID string) (plaintext string, err error)

	// GetCurrentKeyID returns the current encryption key ID.
	GetCurrentKeyID() string

	// RotateKey creates a new encryption key and returns its ID.
	RotateKey() (newKeyID string, err error)

	// Algorithm returns the algorithm identifier persisted with ciphertext
	// (e.g. "simple", "SM4", "AES-GCM", "normal").
	Algorithm() string
}

// SimpleEncryption implements XOR + Base64 obfuscation for local development and tests.
// Production credential encryption uses BKEncryption (SM4 / AES-GCM / Normal) via config.
type SimpleEncryption struct {
	mu           sync.RWMutex
	currentKeyID string
	keys         map[string][]byte
}

// NewSimpleEncryption creates a new SimpleEncryption instance.
func NewSimpleEncryption() *SimpleEncryption {
	enc := &SimpleEncryption{
		keys: make(map[string][]byte),
	}
	// Initialize with a default key
	keyID, err := enc.RotateKey()
	if err != nil {
		return enc
	}
	enc.currentKeyID = keyID
	return enc
}

// Encrypt encrypts the plaintext using Base64 encoding with a simple XOR.
func (e *SimpleEncryption) Encrypt(plaintext string) (string, string, error) {
	e.mu.RLock()
	keyID := e.currentKeyID
	key := e.keys[keyID]
	e.mu.RUnlock()

	if len(key) == 0 {
		return "", "", ErrEncryptionFailed
	}

	// Simple XOR with key (for development only)
	data := []byte(plaintext)
	encrypted := make([]byte, len(data))
	for i := range data {
		encrypted[i] = data[i] ^ key[i%len(key)]
	}

	// Encode as base64
	ciphertext := base64.StdEncoding.EncodeToString(encrypted)
	return ciphertext, keyID, nil
}

// Decrypt decrypts the ciphertext.
func (e *SimpleEncryption) Decrypt(ciphertext string, keyID string) (string, error) {
	e.mu.RLock()
	key, exists := e.keys[keyID]
	e.mu.RUnlock()

	if !exists || len(key) == 0 {
		return "", ErrDecryptionFailed
	}

	// Decode from base64
	encrypted, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", ErrInvalidData
	}

	// Simple XOR with key (reverse of encryption)
	decrypted := make([]byte, len(encrypted))
	for i := range encrypted {
		decrypted[i] = encrypted[i] ^ key[i%len(key)]
	}

	return string(decrypted), nil
}

// GetCurrentKeyID returns the current encryption key ID.
func (e *SimpleEncryption) GetCurrentKeyID() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.currentKeyID
}

// Algorithm returns the development/testing algorithm identifier.
func (e *SimpleEncryption) Algorithm() string {
	return "simple"
}

// RotateKey generates a new encryption key.
func (e *SimpleEncryption) RotateKey() (string, error) {
	// Generate random key
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}

	// Generate key ID
	idBytes := make([]byte, 8)
	if _, err := rand.Read(idBytes); err != nil {
		return "", err
	}
	keyID := hex.EncodeToString(idBytes)

	e.mu.Lock()
	e.keys[keyID] = key
	e.currentKeyID = keyID
	e.mu.Unlock()

	return keyID, nil
}

// MaskSecret returns a masked version of a secret string.
func MaskSecret(secret string) string {
	if len(secret) == 0 {
		return ""
	}
	return "******"
}

// GenerateKeyID generates a random key ID.
func GenerateKeyID() string {
	idBytes := make([]byte, 8)
	if _, err := rand.Read(idBytes); err != nil {
		return ""
	}
	return hex.EncodeToString(idBytes)
}

// DefaultEncryption is the default encryption service instance.
var DefaultEncryption = NewSimpleEncryption()
