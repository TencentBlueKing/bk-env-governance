// Package tcaplusschema provides PluginResourceService handlers for Tcaplus schema artifacts.
package tcaplusschema

import (
	"context"
	"errors"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

const (
	defaultPageNumber int64 = 1
	defaultPageSize   int64 = 20
)

// Backend 定义 Tcaplus schema handler 依赖的 BKRepo 只读能力。
type Backend interface {
	ListBranches(context.Context, bkrepo.ListBranchesRequest) (*bkrepo.ListNodesResponse, error)
	ListVersions(context.Context, bkrepo.ListVersionsRequest) (*bkrepo.ListNodesResponse, error)
	ListArtifacts(context.Context, bkrepo.ListArtifactsRequest) (*bkrepo.ListNodesResponse, error)
}

// CredentialResolver 按 ID 解析空间级 generic 凭证。
type CredentialResolver interface {
	ResolveGeneric(
		ctx context.Context, spaceID, credentialID string, opts credgrpc.ResolveOptions,
	) (*credgrpc.GenericCredential, error)
}

// credentialPurposeList 是表单下拉查询目录时写入凭证使用审计的用途。
const credentialPurposeList = "list_tcaplus_schema"

// Handler 实现 Tcaplus 表结构来源查询。
//
// 携带 credentialId 的请求只由 gateway 表单下拉在校验当前用户的空间读权限后转发（RPC 不暴露 HTTP 路由）；
// 凭证必须属于请求的空间，由凭证服务校验。
type Handler struct {
	backend      Backend
	credResolver CredentialResolver
	logger       *zap.Logger
}

// NewHandler 创建 Tcaplus schema handler。
func NewHandler(backend Backend, logger *zap.Logger) *Handler {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Handler{backend: backend, logger: logger}
}

// WithCredentialResolver 注入业务仓库凭证解析器。
func (h *Handler) WithCredentialResolver(resolver CredentialResolver) *Handler {
	h.credResolver = resolver
	return h
}

// repositoryRequest 是三个查询请求共有的业务仓库参数。
type repositoryRequest interface {
	GetSpaceId() string
	GetCredentialId() string
	GetProject() string
	GetRepo() string
}

// repository 按请求中的凭证解析业务仓库；credentialId 为空时返回 nil（使用平台默认仓库）。
func (h *Handler) repository(ctx context.Context, req repositoryRequest) (*bkrepo.Repository, error) {
	if req.GetCredentialId() == "" {
		return nil, nil
	}
	if req.GetSpaceId() == "" || req.GetProject() == "" || req.GetRepo() == "" {
		return nil, status.Error(codes.InvalidArgument, "space_id, project and repo are required with credential_id")
	}
	if h.credResolver == nil {
		return nil, status.Error(codes.Unavailable, "tcaplus schema credential resolver is not configured")
	}
	cred, err := h.credResolver.ResolveGeneric(ctx, req.GetSpaceId(), req.GetCredentialId(), credgrpc.ResolveOptions{
		Purpose:      credentialPurposeList,
		ResourceType: "space",
		ResourceID:   req.GetSpaceId(),
	})
	switch {
	case errors.Is(err, credgrpc.ErrCredentialUnavailable):
		return nil, status.Errorf(codes.FailedPrecondition, "bkrepo 凭证不存在或已禁用: credential_id=%s", req.GetCredentialId())
	case errors.Is(err, credgrpc.ErrCredentialDataInvalid):
		return nil, status.Errorf(codes.FailedPrecondition,
			"credential %s must be a generic credential with key and value", req.GetCredentialId())
	case err != nil:
		h.logger.Error("resolve bkrepo credential", zap.Error(err))
		return nil, status.Errorf(codes.Unavailable, "resolve bkrepo credential: %v", err)
	}
	return &bkrepo.Repository{
		Project:  req.GetProject(),
		Repo:     req.GetRepo(),
		Username: cred.Username,
		Password: cred.Password,
	}, nil
}

// ListTcaplusSchemaBranches 查询 Tcaplus branch 目录。
func (h *Handler) ListTcaplusSchemaBranches(
	ctx context.Context,
	req *pb.ListTcaplusSchemaBranchesRequest,
	rsp *pb.ListTcaplusSchemaNodesResponse,
) error {
	if h.backend == nil {
		return status.Error(codes.Unavailable, "tcaplus schema backend is not configured")
	}
	if req.BkBizId <= 0 {
		return status.Error(codes.InvalidArgument, "bk_biz_id is required")
	}
	repository, err := h.repository(ctx, req)
	if err != nil {
		return err
	}
	resp, err := h.backend.ListBranches(ctx, bkrepo.ListBranchesRequest{
		BkBizID:    int(req.BkBizId),
		PageNumber: normalizePageNumber(req.PageNumber),
		PageSize:   normalizePageSize(req.PageSize),
		Repository: repository,
	})
	if err != nil {
		return h.mapBackendError("list tcaplus schema branches", err)
	}
	fillListResponse(rsp, resp)
	return nil
}

// ListTcaplusSchemaVersions 查询 Tcaplus version 目录。
func (h *Handler) ListTcaplusSchemaVersions(
	ctx context.Context,
	req *pb.ListTcaplusSchemaVersionsRequest,
	rsp *pb.ListTcaplusSchemaNodesResponse,
) error {
	if h.backend == nil {
		return status.Error(codes.Unavailable, "tcaplus schema backend is not configured")
	}
	if req.BkBizId <= 0 {
		return status.Error(codes.InvalidArgument, "bk_biz_id is required")
	}
	if req.Branch == "" {
		return status.Error(codes.InvalidArgument, "branch is required")
	}
	repository, err := h.repository(ctx, req)
	if err != nil {
		return err
	}
	resp, err := h.backend.ListVersions(ctx, bkrepo.ListVersionsRequest{
		BkBizID:    int(req.BkBizId),
		Branch:     req.Branch,
		PageNumber: normalizePageNumber(req.PageNumber),
		PageSize:   normalizePageSize(req.PageSize),
		Repository: repository,
	})
	if err != nil {
		return h.mapBackendError("list tcaplus schema versions", err)
	}
	fillListResponse(rsp, resp)
	return nil
}

// ListTcaplusSchemaArtifacts 查询 Tcaplus artifact 文件。
func (h *Handler) ListTcaplusSchemaArtifacts(
	ctx context.Context,
	req *pb.ListTcaplusSchemaArtifactsRequest,
	rsp *pb.ListTcaplusSchemaNodesResponse,
) error {
	if h.backend == nil {
		return status.Error(codes.Unavailable, "tcaplus schema backend is not configured")
	}
	if req.BkBizId <= 0 {
		return status.Error(codes.InvalidArgument, "bk_biz_id is required")
	}
	if req.Branch == "" || req.Version == "" {
		return status.Error(codes.InvalidArgument, "branch and version are required")
	}
	repository, err := h.repository(ctx, req)
	if err != nil {
		return err
	}
	resp, err := h.backend.ListArtifacts(ctx, bkrepo.ListArtifactsRequest{
		BkBizID:    int(req.BkBizId),
		Branch:     req.Branch,
		Version:    req.Version,
		PageNumber: normalizePageNumber(req.PageNumber),
		PageSize:   normalizePageSize(req.PageSize),
		Repository: repository,
	})
	if err != nil {
		return h.mapBackendError("list tcaplus schema artifacts", err)
	}
	fillListResponse(rsp, resp)
	return nil
}

func (h *Handler) mapBackendError(action string, err error) error {
	if errors.Is(err, bkrepo.ErrInvalidPath) {
		return status.Errorf(codes.InvalidArgument, "%s: %v", action, err)
	}
	h.logger.Error(action, zap.Error(err))
	return status.Errorf(codes.Unavailable, "%s: %v", action, err)
}

func normalizePageNumber(pageNumber int64) int64 {
	if pageNumber <= 0 {
		return defaultPageNumber
	}
	return pageNumber
}

func normalizePageSize(pageSize int64) int64 {
	if pageSize <= 0 {
		return defaultPageSize
	}
	return pageSize
}

func fillListResponse(rsp *pb.ListTcaplusSchemaNodesResponse, src *bkrepo.ListNodesResponse) {
	rsp.Nodes = make([]*pb.TcaplusSchemaNode, 0, len(src.Nodes))
	for _, node := range src.Nodes {
		pbNode := &pb.TcaplusSchemaNode{}
		fillNode(pbNode, node)
		rsp.Nodes = append(rsp.Nodes, pbNode)
	}
	rsp.PageNumber = src.PageNumber
	rsp.PageSize = src.PageSize
	rsp.Total = src.Total
}

func fillNode(dst *pb.TcaplusSchemaNode, src bkrepo.Node) {
	dst.Name = src.Name
	dst.Folder = src.Folder
	dst.LastModifiedDate = src.LastModifiedDate
	dst.LastModifiedBy = src.LastModifiedBy
	dst.Size = src.Size
	dst.Sha256 = src.SHA256
}
