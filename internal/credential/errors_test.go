// Package credential provides package functionality.
package credential

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestErrorCode_Nil(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "", ErrorCode(nil))
}

func TestErrorCode_StandardPrefix(t *testing.T) {
	t.Parallel()
	// 仅当 error 文本在索引 3、7 均为 '-' 时截取前 11 位（如 CRD-VAL-001）
	assert.Equal(t, "CRD-VAL-001", ErrorCode(ErrValidationFailed))
	// CRD-NF-001 第 8 个字符为数字，不满足 msg[7]=='-'，走默认分支
	assert.Equal(t, "CRD-INT-001", ErrorCode(ErrCredentialNotFound))
}

func TestErrorCode_FallbackForNonStandardMessage(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "CRD-INT-001", ErrorCode(errors.New("plain error")))
}
