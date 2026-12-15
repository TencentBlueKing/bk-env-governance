// Package idgen provides short ID generation utilities for cloud resources.
// Inspired by Tencent Cloud's resource ID format (e.g., ins-0hm4gvho).
package idgen

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"sync"
	"time"
)

const (
	// charset contains lowercase letters and digits (base36)
	charset = "0123456789abcdefghijklmnopqrstuvwxyz"

	// DefaultLength is the default length of the random part
	DefaultLength = 8

	// PrefixSpace is the prefix for space IDs
	PrefixSpace = "space"

	// PrefixEnvironment is the prefix for environment IDs
	PrefixEnvironment = "env"

	// PrefixComponent is the prefix for component IDs
	PrefixComponent = "cmp"

	// PrefixTemplate is the prefix for template IDs
	PrefixTemplate = "tpl"

	// PrefixSubResource is the prefix for component sub-resource IDs
	PrefixSubResource = "sub"

	// PrefixConfigSet 配置集业务 ID 前缀
	PrefixConfigSet = "configset"

	// PrefixNumberRange 环境号段业务 ID 前缀
	PrefixNumberRange = "nrange"
)

var (
	charsetLen = big.NewInt(int64(len(charset)))

	// fallbackRand is used when crypto/rand fails
	fallbackMu   sync.Mutex
	fallbackRand = time.Now().UnixNano()
)

// Generate creates a short ID with the given prefix.
// Format: {prefix}-{8 random base36 chars}
// Example: space-k7x9m2ab
func Generate(prefix string) string {
	return GenerateWithLength(prefix, DefaultLength)
}

// GenerateWithLength creates a short ID with custom random part length.
func GenerateWithLength(prefix string, length int) string {
	if length <= 0 {
		length = DefaultLength
	}

	randomPart := generateRandomString(length)
	return fmt.Sprintf("%s-%s", prefix, randomPart)
}

// generateRandomString generates a cryptographically secure random string.
func generateRandomString(length int) string {
	result := make([]byte, length)

	for i := 0; i < length; i++ {
		num, err := rand.Int(rand.Reader, charsetLen)
		if err != nil {
			// Fallback to less secure but still functional random
			result[i] = charset[fallbackRandom()%len(charset)]
			continue
		}
		result[i] = charset[num.Int64()]
	}

	return string(result)
}

// fallbackRandom provides a fallback random number when crypto/rand fails.
func fallbackRandom() int {
	fallbackMu.Lock()
	defer fallbackMu.Unlock()
	// Simple LCG (Linear Congruential Generator)
	fallbackRand = fallbackRand*1103515245 + 12345
	return int(fallbackRand & 0x7fffffff)
}

// SpaceID generates a new space ID.
// Example: space-k7x9m2ab
func SpaceID() string {
	return Generate(PrefixSpace)
}

// EnvironmentID generates a new environment ID.
// Example: env-p3q8n5yz
func EnvironmentID() string {
	return Generate(PrefixEnvironment)
}

// ComponentID generates a new component ID.
// Example: cmp-j4w6r1cd
func ComponentID() string {
	return Generate(PrefixComponent)
}

// TemplateID generates a new template ID.
// Example: tpl-m2n5v8wx
func TemplateID() string {
	return Generate(PrefixTemplate)
}

// SubResourceID generates a new component sub-resource ID.
// Example: sub-q1w2e3r4
func SubResourceID() string {
	return Generate(PrefixSubResource)
}

// ConfigSetID 生成配置集业务 ID（如 configset-k7x9m2ab）。
func ConfigSetID() string {
	return Generate(PrefixConfigSet)
}

// NumberRangeID 生成环境号段业务 ID（如 nrange-k7x9m2ab）。
func NumberRangeID() string {
	return Generate(PrefixNumberRange)
}
