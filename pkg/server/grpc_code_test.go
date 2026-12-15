package server

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGRPCCode(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want codes.Code
	}{
		"nil":       {nil, codes.OK},
		"原生 status": {status.Error(codes.NotFound, "x"), codes.NotFound},
		"go-micro 包成 Unknown": {status.Error(codes.Unknown,
			"rpc error: code = PermissionDenied desc = usertoken: permission denied"), codes.PermissionDenied},
		"多层包装取外层": {status.Error(codes.Unknown,
			"rpc error: code = NotFound desc = rpc error: code = Internal desc = x"), codes.NotFound},
		"Unknown 无可解析码": {status.Error(codes.Unknown, "boom"), codes.Unknown},
		"非 gRPC 错误":     {errors.New("plain"), codes.Unknown},
		"fmt 包装 status": {fmt.Errorf("call: %w", status.Error(codes.Unavailable, "down")), codes.Unavailable},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, GRPCCode(tc.err))
		})
	}
}
