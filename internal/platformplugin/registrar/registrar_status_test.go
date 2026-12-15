// Package registrar 实现组件模版的自动注册功能。
package registrar

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestBuildRegisterRequest_透传模板状态(t *testing.T) {
	t.Parallel()

	r := New(Config{}, zap.NewNop())
	definition := *sampleRegistrarTemplate()
	definition.Status = "deprecated"

	request, err := r.buildRegisterRequest(definition)
	require.NoError(t, err)
	require.Equal(t, "deprecated", request.Status)

	definition.Status = ""
	request, err = r.buildRegisterRequest(definition)
	require.NoError(t, err)
	require.Empty(t, request.Status)
}
