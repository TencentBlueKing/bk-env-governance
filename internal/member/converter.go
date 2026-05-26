// Package member provides member management service.
package member

import (
	"fmt"

	pb "github.com/Tencent/bk-env-governance/api/proto/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// convertMemberModelToProto 将成员模型转换为 Proto
func convertMemberModelToProto(m *model.Member) *pb.Member {
	if m == nil {
		return nil
	}

	member := &pb.Member{
		Id:        fmt.Sprintf("%d", m.ID),
		SpaceId:   m.SpaceID,
		UserId:    m.UserID,
		UserName:  m.UserName,
		UserEmail: m.UserEmail,
		Role:      m.RoleCode,
		Scope:     convertMemberScopeToProto(m.Scope),
		Status:    m.Status,
		InvitedBy: m.InvitedBy,
		JoinedAt:  timestamppb.New(m.JoinedAt),
		CreatedAt: timestamppb.New(m.CreatedAt),
		UpdatedAt: timestamppb.New(m.UpdatedAt),
	}
	if m.ExpiresAt != nil {
		member.ExpiresAt = timestamppb.New(*m.ExpiresAt)
	}
	return member
}

// convertMemberScopeToProto 将成员范围模型转换为 Proto
func convertMemberScopeToProto(scope model.MemberScope) *pb.MemberScope {
	return &pb.MemberScope{
		Type:           scope.Type,
		EnvironmentIds: append([]string(nil), scope.EnvironmentIDs...),
	}
}

// convertRoleModelToProto 将角色模型转换为 Proto
func convertRoleModelToProto(r *model.Role) *pb.Role {
	if r == nil {
		return nil
	}
	return &pb.Role{
		Id:          fmt.Sprintf("%d", r.ID),
		Code:        r.Code,
		Name:        r.Name,
		Description: r.Description,
		ScopeType:   r.ScopeType,
		Permissions: append([]string(nil), r.Permissions...),
		IsSystem:    r.IsSystem,
	}
}

// convertProtoScopeToModel 将 Proto 范围转换为模型
func convertProtoScopeToModel(scope *pb.MemberScope) model.MemberScope {
	if scope == nil {
		return model.MemberScope{Type: model.ScopeTypeSpace}
	}
	scopeType := scope.Type
	if scopeType == "" {
		scopeType = model.ScopeTypeSpace
	}
	return model.MemberScope{
		Type:           scopeType,
		EnvironmentIDs: append([]string(nil), scope.EnvironmentIds...),
	}
}
