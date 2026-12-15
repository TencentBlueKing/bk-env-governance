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
	assert.Equal(t, "CRD-VAL-001", ErrorCode(ErrValidationFailed))
	assert.Equal(t, "CRD-NF-001", ErrorCode(ErrCredentialNotFound))
	assert.Equal(t, "CRD-CONF-003", ErrorCode(ErrCredentialActiveExists))
}

func TestErrorCode_FallbackForNonStandardMessage(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "CRD-INT-001", ErrorCode(errors.New("plain error")))
}
