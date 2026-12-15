// Package tcapluszone provides PluginResourceService handlers for Tcaplus OMS zone/set queries.
package tcapluszone

import (
	"context"
	"errors"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	tcaplusplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/tcaplus"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

// OMSBackend 定义 tcapluszone handler 依赖的 OMS 只读能力。
type OMSBackend interface {
	ListSets(ctx context.Context, appID int64) ([]SetInfo, error)
}

// SetInfo 是 OMS Set 摘要，对应 all-set-info-in-app 接口返回的 set_list 条目。
type SetInfo struct {
	SetID   int64
	SetName string
}

// omsAdapter 将 tcaplus.OMSClient 适配为 OMSBackend，隔离两个包的依赖。
type omsAdapter struct {
	client tcaplusplugin.OMSClient
}

// NewOMSAdapter 将 tcaplus.OMSClient 包装为 OMSBackend。
func NewOMSAdapter(client tcaplusplugin.OMSClient) OMSBackend {
	return &omsAdapter{client: client}
}

func (a *omsAdapter) ListSets(ctx context.Context, appID int64) ([]SetInfo, error) {
	sets, err := a.client.ListSets(ctx, appID)
	if err != nil {
		return nil, err
	}
	result := make([]SetInfo, 0, len(sets))
	for _, s := range sets {
		result = append(result, SetInfo{SetID: s.SetID, SetName: s.SetName})
	}
	return result, nil
}

// CredentialResolver 按 ID 解析空间级 generic 凭证。
type CredentialResolver interface {
	ResolveGeneric(
		ctx context.Context, spaceID, credentialID string, opts credgrpc.ResolveOptions,
	) (*credgrpc.GenericCredential, error)
}

// credentialPurposeListSets 是表单下拉查询 Set 时写入凭证使用审计的用途。
const credentialPurposeListSets = "list_tcaplus_sets"

// Handler 实现 Tcaplus OMS Set（集群）查询。
//
// OMS 密钥按 App 授权，请求须携带空间级 generic 凭证（key 为 SecretId，value 为 SecretKey）；
// 请求只由 gateway 表单下拉在校验当前用户的空间读权限后转发（RPC 不暴露 HTTP 路由），凭证归属由凭证服务校验。
type Handler struct {
	backend      OMSBackend
	credResolver CredentialResolver
	logger       *zap.Logger
}

// NewHandler 创建 tcapluszone handler。
func NewHandler(backend OMSBackend, logger *zap.Logger) *Handler {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Handler{backend: backend, logger: logger}
}

// WithCredentialResolver 注入 OMS 凭证解析器。
func (h *Handler) WithCredentialResolver(resolver CredentialResolver) *Handler {
	h.credResolver = resolver
	return h
}

// omsContext 按请求中的空间级凭证解析 OMS 签名密钥并写入 ctx。
func (h *Handler) omsContext(ctx context.Context, req *pb.ListTcaplusSetsRequest) (context.Context, error) {
	if req.GetSpaceId() == "" || req.GetCredentialId() == "" {
		return nil, status.Error(codes.InvalidArgument, "space_id and credential_id are required")
	}
	if h.credResolver == nil {
		return nil, status.Error(codes.Unavailable, "tcaplus OMS credential resolver is not configured")
	}
	cred, err := h.credResolver.ResolveGeneric(ctx, req.GetSpaceId(), req.GetCredentialId(), credgrpc.ResolveOptions{
		Purpose:      credentialPurposeListSets,
		ResourceType: "space",
		ResourceID:   req.GetSpaceId(),
	})
	switch {
	case errors.Is(err, credgrpc.ErrCredentialUnavailable):
		return nil, status.Errorf(codes.FailedPrecondition,
			"Tcaplus OMS 凭证不存在或已禁用: credential_id=%s", req.GetCredentialId())
	case errors.Is(err, credgrpc.ErrCredentialDataInvalid):
		return nil, status.Errorf(codes.FailedPrecondition,
			"credential %s must be a generic credential with key (SecretId) and value (SecretKey)", req.GetCredentialId())
	case err != nil:
		h.logger.Error("resolve tcaplus OMS credential", zap.Error(err))
		return nil, status.Errorf(codes.Unavailable, "resolve tcaplus OMS credential: %v", err)
	}
	return tcaplusplugin.WithOMSCredential(ctx, tcaplusplugin.OMSCredential{
		SecretID: cred.Username, SecretKey: cred.Password,
	}), nil
}

// ListTcaplusSets 用请求携带的 OMS 凭证查询指定 App 下的 Set（集群）列表，供 set_id 下拉使用。
func (h *Handler) ListTcaplusSets(
	ctx context.Context,
	req *pb.ListTcaplusSetsRequest,
	rsp *pb.ListTcaplusSetsResponse,
) error {
	if h.backend == nil {
		return status.Error(codes.Unavailable, "tcaplus oms backend is not configured")
	}
	if req.AppId <= 0 {
		return status.Error(codes.InvalidArgument, "app_id is required")
	}
	ctx, err := h.omsContext(ctx, req)
	if err != nil {
		return err
	}
	sets, err := h.backend.ListSets(ctx, req.AppId)
	if err != nil {
		h.logger.Error("failed to list tcaplus sets", zap.Int64("app_id", req.AppId), zap.Error(err))
		// OMS 凭证按 App 授权：code=108 无权限、104 App 不存在均说明所选凭证用不了该 App。
		var omsErr *tcaplusplugin.OMSBusinessError
		if errors.As(err, &omsErr) {
			return status.Errorf(codes.PermissionDenied, "所选 Tcaplus OMS 凭证无法访问 App %d：%s", req.AppId, omsErr.Message)
		}
		return status.Errorf(codes.Unavailable, "Tcaplus OMS 暂不可用：%v", err)
	}
	rsp.Sets = make([]*pb.TcaplusSet, 0, len(sets))
	for _, s := range sets {
		rsp.Sets = append(rsp.Sets, &pb.TcaplusSet{
			SetId:   s.SetID,
			SetName: s.SetName,
		})
	}
	return nil
}
