package component

import (
	"context"
	"encoding/json"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ResolveInstanceFileTarget 校验文件操作权限，并从组件输出中定位当前沙箱实例。
func (h *Handler) ResolveInstanceFileTarget(
	ctx context.Context, req *pb.ResolveInstanceFileTargetRequest, rsp *pb.ResolveInstanceFileTargetResponse,
) error {
	if req.GetSpaceId() == "" || req.GetEnvironmentId() == "" || req.GetComponentId() == "" || req.GetInstanceId() == "" {
		return status.Error(codes.InvalidArgument, "缺少空间、环境、组件或实例标识")
	}
	var permission string
	switch req.Operation {
	case "list", "preview", "download", "checksum":
		permission = auth.PermComponentRead
	case "upload":
		permission = auth.PermComponentOperate
	default:
		return status.Error(codes.InvalidArgument, "不支持该文件操作")
	}
	s := h.svc
	if s.authorizer == nil {
		return status.Error(codes.Unavailable, "权限服务不可用")
	}
	if err := auth.Authorize(ctx, s.authorizer, req.SpaceId, permission, "environment", req.EnvironmentId); err != nil {
		return err
	}
	env, err := s.envStore.GetByEnvironmentID(ctx, req.EnvironmentId)
	if err != nil {
		return status.Error(codes.Internal, "读取环境失败")
	}
	missing := status.Error(codes.NotFound, "该环境中找不到目标实例")
	if env == nil || env.SpaceID != req.SpaceId {
		return missing
	}
	instance, err := s.instanceStore.GetByComponentID(ctx, req.ComponentId)
	if err != nil {
		return status.Error(codes.Internal, "读取组件失败")
	}
	if instance == nil || instance.SpaceID != env.SpaceID ||
		instance.EnvironmentID == nil || *instance.EnvironmentID != env.ID {
		return missing
	}
	if instance.Provider != "system" || instance.ComponentType != "sandbox" {
		return status.Error(codes.Unimplemented, "仅支持沙箱实例")
	}
	var output struct {
		Hosts []struct {
			Name string `json:"name"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal(instance.OutputValues, &output); err != nil {
		return status.Error(codes.FailedPrecondition, "沙箱尚无可用的实例信息")
	}
	for _, host := range output.Hosts {
		if host.Name == req.InstanceId {
			rsp.SpaceId = env.SpaceID
			rsp.EnvironmentId = env.EnvironmentID
			rsp.ComponentId = instance.ComponentID
			rsp.InstanceName = host.Name
			return nil
		}
	}
	return missing
}
