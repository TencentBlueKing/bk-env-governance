package component

import (
	"context"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestResolveInstanceFileTarget(t *testing.T) {
	for _, tc := range []struct {
		name, op, space, host, kind string
		env                         uint64
		code                        codes.Code
	}{
		{"读取所属实例", "list", "space", "host-1", "sandbox", 8, codes.OK},
		{"拒绝覆盖上传", "upload", "space", "host-1", "sandbox", 8, codes.PermissionDenied},
		{"同空间其他环境", "download", "space", "host-1", "sandbox", 9, codes.NotFound},
		{"其他空间组件", "preview", "another-space", "host-1", "sandbox", 8, codes.NotFound},
		{"其他实例", "checksum", "space", "another-host", "sandbox", 8, codes.NotFound},
		{"其他组件类型", "list", "space", "host-1", "cvm", 8, codes.Unimplemented},
		{"未知操作", "remove", "space", "host-1", "sandbox", 8, codes.InvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {
			az := &recordingAuthorizer{allowed: map[string]bool{"u|space|component:read": true}}
			envs := new(mockEnvStore)
			envs.On("GetByEnvironmentID", mock.Anything, "env").Return(&model.Environment{BaseModel: model.BaseModel{ID: 8}, SpaceID: "space", EnvironmentID: "env"}, nil).Maybe()
			instances := new(mockInstanceStore)
			instances.On("GetByComponentID", mock.Anything, "comp").Return(&model.ComponentInstance{ComponentID: "comp", SpaceID: tc.space, EnvironmentID: &tc.env, ComponentType: tc.kind, Provider: "system", OutputValues: model.JSON(`{"hosts":[{"name":"host-1"}]}`)}, nil).Maybe()
			h := NewHandler(nil, instances, nil, envs, WithAuthorizer(az))
			req := &pb.ResolveInstanceFileTargetRequest{SpaceId: "space", EnvironmentId: "env", ComponentId: "comp", InstanceId: tc.host, Operation: tc.op}
			rsp := &pb.ResolveInstanceFileTargetResponse{}
			err := h.ResolveInstanceFileTarget(withUser(context.Background(), "u"), req, rsp)
			require.Equal(t, tc.code, status.Code(err))
			if tc.code == codes.OK {
				require.Equal(t, "host-1", rsp.InstanceName)
				require.Equal(t, "env", az.calls[0].ResourceID)
				require.Equal(t, "environment", az.calls[0].ResourceType)
			}
			if tc.op == "upload" {
				require.Equal(t, auth.PermComponentOperate, az.calls[0].Permission)
				instances.AssertNotCalled(t, "GetByComponentID", mock.Anything, mock.Anything)
			}
		})
	}
}
