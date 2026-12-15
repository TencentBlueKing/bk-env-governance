// Package cloudresource provides cloud resource select handlers.
package cloudresource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.uber.org/zap"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	spacepb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/server"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// tcaplusSelectPageSize 是 Tcaplus 表结构三级下拉单次拉取的 bkrepo 节点数。
// 下拉不分页，未显式传入时后端默认只取 20 条，分支或版本较多时选项会被截断。
const tcaplusSelectPageSize int64 = 1000

// cleanParam trims trailing "?" from query param values.
// bkui-form's default request() always appends "?<params>" to GET URLs,
// so when the URL already contains query params, the last value gets a trailing "?".
func cleanParam(v string) string {
	return strings.TrimRight(v, "?")
}

// SelectOption is the standard {label, value} format expected by bkui-form datasource.
type SelectOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// SelectHandlers provides HTTP handlers that return []{label, value} arrays
// for bkui-form remote datasource, bypassing the gRPC-Gateway data wrapper.
type SelectHandlers struct {
	client          pb.PluginResourceServiceClient
	spaceClient     spacepb.SpaceServiceClient
	componentClient componentpb.ComponentServiceClient
	logger          *zap.Logger
}

// WithComponentClient 注入组件服务客户端（空间公共组件下拉数据源）。
// 未注入时下拉返回空列表，不影响其他 select 端点。
func (h *SelectHandlers) WithComponentClient(client componentpb.ComponentServiceClient) *SelectHandlers {
	h.componentClient = client
	return h
}

// NewSelectHandlers creates handlers backed by a gRPC PluginResourceService client.
func NewSelectHandlers(
	client pb.PluginResourceServiceClient,
	spaceClient spacepb.SpaceServiceClient,
	logger *zap.Logger,
) *SelectHandlers {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &SelectHandlers{client: client, spaceClient: spaceClient, logger: logger}
}

// RegisterRoutes registers all select endpoints on the given ServeMux.
func (h *SelectHandlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/plugin-resources/select/regions", h.Regions)
	mux.HandleFunc("/api/v1/plugin-resources/select/accounts", h.Accounts)
	mux.HandleFunc("/api/v1/plugin-resources/select/vpcs", h.Vpcs)
	mux.HandleFunc("/api/v1/plugin-resources/select/subnets", h.Subnets)
	mux.HandleFunc("/api/v1/plugin-resources/select/zones", h.Zones)
	mux.HandleFunc("/api/v1/plugin-resources/select/tcaplus-schema/branches", h.TcaplusBranches)
	mux.HandleFunc("/api/v1/plugin-resources/select/tcaplus-schema/versions", h.TcaplusVersions)
	mux.HandleFunc("/api/v1/plugin-resources/select/tcaplus-schema/artifacts", h.TcaplusArtifacts)
	mux.HandleFunc("/api/v1/plugin-resources/select/tcaplus-sets", h.TcaplusSets)
	mux.HandleFunc("/api/v1/plugin-resources/select/space-clbs", h.SpaceScopedCLBs)
}

// Regions returns regions as [{label, value}].
// GET /api/v1/plugin-resources/select/regions
// GET /api/v1/plugin-resources/select/regions?bk_biz_id=213&account_id=0000002a
// 当传入 account_id 时，按该账号的 vendor 拉取地域（账号→vendor→地域联动）。
func (h *SelectHandlers) Regions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	vendor := h.resolveVendorFromAccount(r.Context(), r.URL.Query())

	resp, err := h.client.ListRegions(r.Context(), &pb.ListRegionsRequest{Vendor: vendor})
	if err != nil {
		h.logger.Error("failed to list regions for select", zap.Error(err))
		writeJSONError(w, http.StatusInternalServerError, upstreamErrorMessage("failed to list regions", err))
		return
	}

	options := make([]SelectOption, 0, len(resp.Regions))
	for _, region := range resp.Regions {
		options = append(options, SelectOption{
			Label: region.RegionName + " (" + region.RegionId + ")",
			Value: region.RegionId,
		})
	}
	writeJSON(w, options)
}

// resolveVendorFromAccount 若 query 带 account_id，则查找该账号对应的 vendor；
// 无法解析时返回空字符串（后端回退到配置默认 vendor）。
func (h *SelectHandlers) resolveVendorFromAccount(ctx context.Context, query map[string][]string) string {
	accountID := cleanParam(firstQueryValue(query, "account_id"))
	if accountID == "" {
		return ""
	}
	bkBizID, err := h.resolveBkBizID(ctx, query)
	if err != nil || bkBizID <= 0 {
		return ""
	}
	resp, err := h.client.ListAccounts(ctx, &pb.ListAccountsRequest{BkBizId: bkBizID})
	if err != nil {
		h.logger.Warn("failed to resolve vendor from account", zap.Error(err))
		return ""
	}
	for _, a := range resp.Accounts {
		if a.AccountId == accountID {
			return a.Vendor
		}
	}
	return ""
}

// Accounts returns available cloud accounts as [{label, value}].
// GET /api/v1/plugin-resources/select/accounts?bk_biz_id=213&vendor=tcloud
// vendor 为可选过滤参数，由组件表单按类型指定（如 COS 传 tcloud）。
func (h *SelectHandlers) Accounts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	bkBizID, err := h.resolveBkBizID(withUserIdentity(r), r.URL.Query())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.client.ListAccounts(r.Context(), &pb.ListAccountsRequest{
		BkBizId: bkBizID,
		Vendor:  cleanParam(r.URL.Query().Get("vendor")),
	})
	if err != nil {
		h.logger.Error("failed to list accounts for select", zap.Error(err))
		writeJSONError(w, http.StatusInternalServerError, upstreamErrorMessage("failed to list accounts", err))
		return
	}

	options := make([]SelectOption, 0, len(resp.Accounts))
	for _, a := range resp.Accounts {
		options = append(options, SelectOption{
			Label: accountLabel(a.Name, a.Memo),
			Value: a.AccountId,
		})
	}
	writeJSON(w, options)
}

// accountLabel 组装账号下拉展示文案：有备注时展示 "{name}({memo})"，否则仅展示 name。
func accountLabel(name, memo string) string {
	if memo == "" {
		return name
	}
	return name + "(" + memo + ")"
}

// Vpcs returns VPCs as [{label, value}].
// GET /api/v1/plugin-resources/select/vpcs?bk_biz_id=213&region=ap-shenzhen
// GET /api/v1/plugin-resources/select/vpcs?space_id=space-xxx&region=ap-shenzhen
func (h *SelectHandlers) Vpcs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	bkBizID, err := h.resolveBkBizID(withUserIdentity(r), r.URL.Query())
	region := cleanParam(r.URL.Query().Get("region"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if region == "" {
		writeJSONError(w, http.StatusBadRequest, "region is required")
		return
	}

	resp, err := h.client.ListVpcs(r.Context(), &pb.ListVpcsRequest{
		BkBizId: bkBizID,
		Region:  region,
	})
	if err != nil {
		h.logger.Error("failed to list vpcs for select", zap.Error(err))
		writeJSONError(w, http.StatusInternalServerError, "failed to list vpcs")
		return
	}

	options := make([]SelectOption, 0, len(resp.Vpcs))
	for _, vpc := range resp.Vpcs {
		label := vpc.Name
		if label == "" {
			label = vpc.CloudId
		} else {
			label = vpc.Name + " (" + vpc.CloudId + ")"
		}
		options = append(options, SelectOption{
			Label: label,
			Value: vpc.CloudId,
		})
	}
	writeJSON(w, options)
}

// Subnets returns subnets as [{label, value}].
// GET /api/v1/plugin-resources/select/subnets?bk_biz_id=213&region=ap-shenzhen&cloud_vpc_id=vpc-xxx
// GET /api/v1/plugin-resources/select/subnets?space_id=space-xxx&region=ap-shenzhen&cloud_vpc_id=vpc-xxx
func (h *SelectHandlers) Subnets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	q := r.URL.Query()
	bkBizID, err := h.resolveBkBizID(withUserIdentity(r), q)
	region := cleanParam(q.Get("region"))
	cloudVpcID := cleanParam(q.Get("cloud_vpc_id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if region == "" || cloudVpcID == "" {
		writeJSONError(w, http.StatusBadRequest, "region and cloud_vpc_id are required")
		return
	}

	resp, err := h.client.ListSubnets(r.Context(), &pb.ListSubnetsRequest{
		BkBizId:    bkBizID,
		Region:     region,
		CloudVpcId: cloudVpcID,
		Zone:       cleanParam(q.Get("zone")),
	})
	if err != nil {
		h.logger.Error("failed to list subnets for select", zap.Error(err))
		writeJSONError(w, http.StatusInternalServerError, "failed to list subnets")
		return
	}

	options := make([]SelectOption, 0, len(resp.Subnets))
	for _, subnet := range resp.Subnets {
		label := subnet.Name
		if label == "" {
			label = subnet.CloudId
		} else {
			label = subnet.Name + " (" + subnet.CloudId + ")"
		}
		if subnet.Zone != "" {
			label += " [" + subnet.Zone + "]"
		}
		options = append(options, SelectOption{
			Label: label,
			Value: subnet.CloudId,
		})
	}
	writeJSON(w, options)
}

// Zones returns available zones as [{label, value}].
// GET /api/v1/plugin-resources/select/zones?region=ap-shenzhen
func (h *SelectHandlers) Zones(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	region := cleanParam(r.URL.Query().Get("region"))
	if region == "" {
		writeJSONError(w, http.StatusBadRequest, "region is required")
		return
	}

	resp, err := h.client.ListZones(r.Context(), &pb.ListZonesRequest{
		Region: region,
	})
	if err != nil {
		h.logger.Error("failed to list zones for select", zap.Error(err))
		writeJSONError(w, http.StatusInternalServerError, "failed to list zones")
		return
	}

	options := make([]SelectOption, 0, len(resp.Zones))
	for _, zone := range resp.Zones {
		options = append(options, SelectOption{
			Label: zone.NameCn,
			Value: zone.Name,
		})
	}
	writeJSON(w, options)
}

// TcaplusBranches returns Tcaplus schema branches as [{label, value}].
// GET /api/v1/plugin-resources/select/tcaplus-schema/branches?bk_biz_id=213
func (h *SelectHandlers) TcaplusBranches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ctx := withUserIdentity(r)
	q := r.URL.Query()
	bkBizID, err := h.resolveBkBizID(ctx, q)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	repo, ok := h.tcaplusRepo(ctx, w, q)
	if !ok {
		return
	}
	resp, err := h.client.ListTcaplusSchemaBranches(ctx, &pb.ListTcaplusSchemaBranchesRequest{
		BkBizId:      bkBizID,
		PageSize:     tcaplusSelectPageSize,
		SpaceId:      repo.spaceID,
		CredentialId: repo.credentialID,
		Project:      repo.project,
		Repo:         repo.repo,
	})
	if err != nil {
		h.logger.Error("failed to list tcaplus schema branches for select", zap.Error(err))
		writeTcaplusSelectError(w, err, "failed to list tcaplus schema branches")
		return
	}
	writeJSON(w, tcaplusNodeOptions(resp.Nodes, false))
}

// TcaplusVersions returns Tcaplus schema versions as [{label, value}].
// GET /api/v1/plugin-resources/select/tcaplus-schema/versions?bk_biz_id=213&branch=main
func (h *SelectHandlers) TcaplusVersions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ctx := withUserIdentity(r)
	q := r.URL.Query()
	bkBizID, err := h.resolveBkBizID(ctx, q)
	branch := cleanParam(q.Get("branch"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if branch == "" {
		writeJSONError(w, http.StatusBadRequest, "branch is required")
		return
	}
	repo, ok := h.tcaplusRepo(ctx, w, q)
	if !ok {
		return
	}
	resp, err := h.client.ListTcaplusSchemaVersions(ctx, &pb.ListTcaplusSchemaVersionsRequest{
		BkBizId:      bkBizID,
		Branch:       branch,
		PageSize:     tcaplusSelectPageSize,
		SpaceId:      repo.spaceID,
		CredentialId: repo.credentialID,
		Project:      repo.project,
		Repo:         repo.repo,
	})
	if err != nil {
		h.logger.Error("failed to list tcaplus schema versions for select", zap.Error(err))
		writeTcaplusSelectError(w, err, "failed to list tcaplus schema versions")
		return
	}
	writeJSON(w, tcaplusNodeOptions(resp.Nodes, false))
}

// TcaplusArtifacts returns Tcaplus schema artifacts as [{label, value}].
// GET /api/v1/plugin-resources/select/tcaplus-schema/artifacts?bk_biz_id=213&branch=main&version=1.0.0
func (h *SelectHandlers) TcaplusArtifacts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ctx := withUserIdentity(r)
	q := r.URL.Query()
	bkBizID, err := h.resolveBkBizID(ctx, q)
	branch := cleanParam(q.Get("branch"))
	version := cleanParam(q.Get("version"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if branch == "" || version == "" {
		writeJSONError(w, http.StatusBadRequest, "branch and version are required")
		return
	}
	repo, ok := h.tcaplusRepo(ctx, w, q)
	if !ok {
		return
	}
	resp, err := h.client.ListTcaplusSchemaArtifacts(ctx, &pb.ListTcaplusSchemaArtifactsRequest{
		BkBizId:      bkBizID,
		Branch:       branch,
		Version:      version,
		PageSize:     tcaplusSelectPageSize,
		SpaceId:      repo.spaceID,
		CredentialId: repo.credentialID,
		Project:      repo.project,
		Repo:         repo.repo,
	})
	if err != nil {
		h.logger.Error("failed to list tcaplus schema artifacts for select", zap.Error(err))
		writeTcaplusSelectError(w, err, "failed to list tcaplus schema artifacts")
		return
	}
	writeJSON(w, tcaplusNodeOptions(resp.Nodes, true))
}

// SpaceScopedCLBs 返回同空间的空间级公共 CLB 下拉选项。
// GET /api/v1/plugin-resources/select/space-clbs?space_id=space-xxx
// value 使用实例名称（与 CLB reference 的 source_component 口径一致）。
// 须透传当前用户身份并先校验空间读权限，防止未鉴权失败或跨空间越权列举公共组件。
func (h *SelectHandlers) SpaceScopedCLBs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query := r.URL.Query()
	spaceID := cleanParam(firstQueryValue(query, "space_id"))
	if spaceID == "" {
		spaceID = cleanParam(firstQueryValue(query, "spaceId"))
	}
	if spaceID == "" || h.componentClient == nil {
		writeJSON(w, []SelectOption{})
		return
	}
	ctx := withUserIdentity(r)
	if !h.authorizeSpaceCredential(ctx, w, spaceID) {
		return
	}
	resp, err := h.componentClient.ListSpaceScopedComponents(ctx, &componentpb.ListSpaceScopedComponentsRequest{
		SpaceId:       spaceID,
		ComponentType: "clb",
		Page:          1,
		PageSize:      200,
		Status:        "running",
	})
	if err != nil {
		h.logger.Warn("failed to list space-scoped CLBs for select", zap.Error(err))
		writeJSONError(w, http.StatusInternalServerError, upstreamErrorMessage("failed to list space-scoped CLBs", err))
		return
	}
	options := make([]SelectOption, 0, len(resp.GetInstances()))
	for _, instance := range resp.GetInstances() {
		if instance == nil || instance.GetName() == "" {
			continue
		}
		label := instance.GetName()
		if instance.GetDisplayName() != "" {
			label = instance.GetDisplayName() + " (" + instance.GetName() + ")"
		}
		options = append(options, SelectOption{Label: label, Value: instance.GetName()})
	}
	writeJSON(w, options)
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
	}
}

func tcaplusNodeOptions(nodes []*pb.TcaplusSchemaNode, detailed bool) []SelectOption {
	options := make([]SelectOption, 0, len(nodes))
	for _, node := range nodes {
		label := node.Name
		if detailed {
			label = tcaplusArtifactLabel(node)
		}
		options = append(options, SelectOption{
			Label: label,
			Value: node.Name,
		})
	}
	return options
}

func tcaplusArtifactLabel(node *pb.TcaplusSchemaNode) string {
	parts := []string{node.Name}
	if node.Size > 0 {
		parts = append(parts, fmt.Sprintf("%dB", node.Size))
	}
	if node.LastModifiedDate != "" {
		parts = append(parts, node.LastModifiedDate)
	}
	if node.Sha256 != "" {
		parts = append(parts, node.Sha256)
	}
	return strings.Join(parts, " / ")
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// grpcDescMarker 是 gRPC 错误字符串中 message 部分的起始标记。
// 真实链路会叠多层包装：plugin-server 用 status.Errorf 包一次，go-micro 客户端又把
// "rpc error: code = X desc = <message>" 整串嵌进 message，故需按该标记逐层剥离。
const grpcDescMarker = " desc = "

// upstreamErrorMessage 拼接下游失败原因，便于前端区分权限不足与接口故障。
// 会剥掉 gRPC/micro 的包装层，仅保留下游可读信息；detail 已含 action 前缀时不重复拼接。
func upstreamErrorMessage(action string, err error) string {
	if err == nil {
		return action
	}

	detail := err.Error()
	if st, ok := status.FromError(err); ok {
		detail = st.Message()
	}
	// 取最后一层 desc 之后的内容：嵌套包装时只有最内层才是真实原因
	if idx := strings.LastIndex(detail, grpcDescMarker); idx >= 0 {
		detail = detail[idx+len(grpcDescMarker):]
	}

	detail = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(detail), action+":"))
	switch {
	case detail == "":
		return action
	case strings.HasPrefix(detail, action):
		return detail
	default:
		return action + ": " + detail
	}
}

// TcaplusSets returns Tcaplus OMS sets for a given app_id as [{label, value}].
// GET /api/v1/plugin-resources/select/tcaplus-sets?app_id=200&space_id=space-1&credential_id=cred-oms
//
// OMS 密钥按 App 授权，请求须携带空间级 OMS 凭证；以当前用户身份校验空间读权限后才转发，防止借用其他空间的凭证。
func (h *SelectHandlers) TcaplusSets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx := withUserIdentity(r)
	q := r.URL.Query()
	appIDStr := cleanParam(q.Get("app_id"))
	if appIDStr == "" {
		writeJSONError(w, http.StatusBadRequest, "app_id is required")
		return
	}
	appID, err := strconv.ParseInt(appIDStr, 10, 64)
	if err != nil || appID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "app_id must be a positive integer")
		return
	}
	spaceID, credentialID := cleanParam(q.Get("space_id")), cleanParam(q.Get("credential_id"))
	if spaceID == "" || credentialID == "" {
		writeJSONError(w, http.StatusBadRequest, "space_id and credential_id are required")
		return
	}
	if !h.authorizeSpaceCredential(ctx, w, spaceID) {
		return
	}
	resp, err := h.client.ListTcaplusSets(ctx, &pb.ListTcaplusSetsRequest{
		AppId: appID, SpaceId: spaceID, CredentialId: credentialID,
	})
	if err != nil {
		// 无权限 / App 不存在 / OMS 不可用须让用户看到原因；输入 app_id 时的逐位查询由前端合并提示。
		h.logger.Warn("failed to list tcaplus sets for select",
			zap.Int64("app_id", appID),
			zap.Error(err),
		)
		writeTcaplusSelectError(w, err, "failed to list tcaplus sets")
		return
	}
	// set_id 在 JSON Schema 中定义为 integer，value 必须是数字而非字符串，
	// 否则前端校验会报"data 应当是 integer 类型"。
	type setOption struct {
		Label string `json:"label"`
		Value int64  `json:"value"`
	}
	options := make([]setOption, 0, len(resp.Sets))
	for _, s := range resp.Sets {
		options = append(options, setOption{
			Label: fmt.Sprintf("%s（%d）", s.SetName, s.SetId),
			Value: s.SetId,
		})
	}
	writeJSON(w, options)
}

func writeTcaplusSelectError(w http.ResponseWriter, err error, fallback string) {
	msg := status.Convert(err).Message()
	// plugin-server 经 go-micro 返回时原状态码与原因只保留在最内层 desc 之后
	if idx := strings.LastIndex(msg, grpcDescMarker); idx >= 0 {
		msg = msg[idx+len(grpcDescMarker):]
	}
	if msg = strings.TrimSpace(msg); msg == "" {
		msg = fallback
	}

	switch server.GRPCCode(err) {
	case codes.InvalidArgument, codes.FailedPrecondition:
		writeJSONError(w, http.StatusBadRequest, msg)
	case codes.PermissionDenied:
		writeJSONError(w, http.StatusForbidden, msg)
	case codes.NotFound:
		writeJSONError(w, http.StatusNotFound, msg)
	case codes.Unavailable:
		writeJSONError(w, http.StatusServiceUnavailable, msg)
	default:
		writeJSONError(w, http.StatusInternalServerError, fallback)
	}
}

// tcaplusRepoQuery 是 Tcaplus 表结构下拉携带的业务仓库参数。
type tcaplusRepoQuery struct {
	spaceID, credentialID, project, repo string
}

// tcaplusRepo 读取业务仓库参数；携带凭证时先校验当前用户的空间读权限，防止借用其他空间的凭证列举业务仓库。
func (h *SelectHandlers) tcaplusRepo(
	ctx context.Context, w http.ResponseWriter, q url.Values,
) (tcaplusRepoQuery, bool) {
	repo := tcaplusRepoQuery{
		spaceID:      cleanParam(q.Get("space_id")),
		credentialID: cleanParam(q.Get("credential_id")),
		project:      cleanParam(q.Get("project")),
		repo:         cleanParam(q.Get("repo")),
	}
	if repo.credentialID == "" {
		return tcaplusRepoQuery{}, true
	}
	if repo.spaceID == "" {
		writeJSONError(w, http.StatusBadRequest, "space_id is required with credential_id")
		return repo, false
	}
	return repo, h.authorizeSpaceCredential(ctx, w, repo.spaceID)
}

// authorizeSpaceCredential 以当前用户身份查询空间，由 environment-server 校验 space:read；
// 携带空间级凭证的下拉须先通过该校验，失败时已写入错误响应。
func (h *SelectHandlers) authorizeSpaceCredential(ctx context.Context, w http.ResponseWriter, spaceID string) bool {
	if h.spaceClient == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "space service client is not configured")
		return false
	}
	if _, err := h.spaceClient.GetSpace(ctx, &spacepb.GetSpaceRequest{SpaceId: spaceID}); err != nil {
		switch server.GRPCCode(err) {
		case codes.PermissionDenied:
			writeJSONError(w, http.StatusForbidden, "no permission to use credentials of this space")
		case codes.Unauthenticated:
			writeJSONError(w, http.StatusUnauthorized, "unauthenticated")
		case codes.NotFound:
			writeJSONError(w, http.StatusNotFound, "space not found")
		default:
			h.logger.Error("failed to check space for credential select", zap.Error(err))
			writeJSONError(w, http.StatusServiceUnavailable, "failed to check space permission")
		}
		return false
	}
	return true
}

// withUserIdentity 把认证中间件写入的用户身份头透传为 gRPC metadata（select 端点不经过 grpc-gateway 的头映射）。
func withUserIdentity(r *http.Request) context.Context {
	ctx := r.Context()
	for _, key := range []string{"X-User-Id", "X-User-Name", "X-User-Display-Name"} {
		if value := r.Header.Get(key); value != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, strings.ToLower(key), value)
		}
	}
	return ctx
}

func (h *SelectHandlers) resolveBkBizID(ctx context.Context, query map[string][]string) (int64, error) {
	if bkBizID, _ := strconv.ParseInt(cleanParam(firstQueryValue(query, "bk_biz_id")), 10, 64); bkBizID > 0 {
		return bkBizID, nil
	}

	spaceID := cleanParam(firstQueryValue(query, "space_id"))
	if spaceID == "" {
		return 0, fmt.Errorf("bk_biz_id or space_id is required")
	}
	if h.spaceClient == nil {
		return 0, fmt.Errorf("space service client is not configured")
	}

	resp, err := h.spaceClient.GetSpace(ctx, &spacepb.GetSpaceRequest{SpaceId: spaceID})
	if err != nil {
		return 0, fmt.Errorf("failed to load space %s", spaceID)
	}
	if resp.Space == nil || resp.Space.BkBizId <= 0 {
		return 0, fmt.Errorf("space %s has no valid bk_biz_id", spaceID)
	}
	return int64(resp.Space.BkBizId), nil
}

func firstQueryValue(query map[string][]string, key string) string {
	values := query[key]
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
