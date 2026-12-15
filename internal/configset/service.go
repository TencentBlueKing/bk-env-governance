// Package configset 实现配置集管理：空间级、按版本记录的一组具名文本文件的增删改查、引用保护与审计。
// 组件配置中的引用展开由 pkg/configsetref 在环境服务与任务服务中完成。
package configset

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/idgen"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	configsetstore "github.com/Tencent/bk-env-governance/pkg/store/configset"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
)

const (
	maxDisplayNameLen = 256
	maxMemoLen        = 512
	maxPageSize       = 100
	defaultPageSize   = 20
)

// Service 配置集业务逻辑。权限由 AuthWrapper 按 permission.go 的映射校验（写操作需 space:update）。
type Service struct {
	store       configsetstore.Store
	spaces      spacestore.SpaceStore
	scanner     *referenceScanner
	auditHelper *audithelper.Helper
}

// Option 配置 Service。
type Option func(*Service)

// WithSpaceStore 注入空间存储，用于校验空间存在。
func WithSpaceStore(s spacestore.SpaceStore) Option {
	return func(svc *Service) { svc.spaces = s }
}

// WithComponentInstanceStore 注入组件实例存储，用于引用检查。
func WithComponentInstanceStore(s componentstore.ComponentInstanceStore) Option {
	return func(svc *Service) { svc.scanner.instances = s }
}

// WithEnvironmentStore 注入环境存储，用于引用方展示环境名称。
func WithEnvironmentStore(s environmentstore.EnvironmentStore) Option {
	return func(svc *Service) { svc.scanner.envs = s }
}

// WithAuditHelper 注入审计。
func WithAuditHelper(h *audithelper.Helper) Option {
	return func(svc *Service) { svc.auditHelper = h }
}

// NewService 创建配置集服务。
func NewService(store configsetstore.Store, opts ...Option) *Service {
	svc := &Service{store: store, scanner: &referenceScanner{}}
	for _, opt := range opts {
		opt(svc)
	}
	return svc
}

// CreateConfigSet 创建配置集并写入第 1 版。
func (s *Service) CreateConfigSet(
	ctx context.Context, req *pb.CreateConfigSetRequest,
) (resp *pb.CreateConfigSetResponse, retErr error) {
	opts := s.auditOptions(req.GetSpaceId(), audithelper.ActionCreate, req.GetName())
	var after any
	defer func() { s.recordAudit(ctx, opts, retErr, nil, after) }()

	if err := s.checkSpace(ctx, req.GetSpaceId()); err != nil {
		return nil, err
	}
	if err := validateName(req.GetName()); err != nil {
		return nil, err
	}
	if err := validateMeta(req.GetDisplayName(), req.GetMemo()); err != nil {
		return nil, err
	}
	files, total, err := normalizeFiles(req.GetFiles())
	if err != nil {
		return nil, err
	}
	operator := auth.GetOperator(ctx)
	b := &model.ConfigSet{
		ConfigSetID: idgen.ConfigSetID(), SpaceID: req.GetSpaceId(), Name: req.GetName(),
		DisplayName: strings.TrimSpace(req.GetDisplayName()), Description: req.GetDescription(),
		CreatedBy: operator, UpdatedBy: operator,
	}
	v := &model.ConfigSetVersion{Files: files, TotalBytes: total, Memo: req.GetMemo(), CreatedBy: operator}
	if err := s.store.Create(ctx, b, v); err != nil {
		if errors.Is(err, configsetstore.ErrAlreadyExists) {
			return nil, status.Errorf(codes.AlreadyExists, "配置集 %s 已存在", req.GetName())
		}
		return nil, status.Errorf(codes.Internal, "创建配置集失败: %v", err)
	}
	opts.ResourceID = b.ConfigSetID
	opts.Metadata = map[string]any{
		"version": v.Version, "memo": v.Memo, "changes": configsetref.DiffFiles(nil, files),
	}
	after = auditSnapshot(b, v)
	return &pb.CreateConfigSetResponse{ConfigSet: toProto(b, v, true)}, nil
}

// UpdateConfigSet 更新配置集：校验期望版本号；文件有变化时新增版本，否则只更新展示名与描述。
// 保存配置集不修改任何组件的草稿与生效配置，新版本在组件下次发布时生效。
func (s *Service) UpdateConfigSet(
	ctx context.Context, req *pb.UpdateConfigSetRequest,
) (resp *pb.UpdateConfigSetResponse, retErr error) {
	opts := s.auditOptions(req.GetSpaceId(), audithelper.ActionUpdate, req.GetName())
	var before, after any
	defer func() { s.recordAudit(ctx, opts, retErr, before, after) }()

	if err := s.checkSpace(ctx, req.GetSpaceId()); err != nil {
		return nil, err
	}
	if req.GetExpectedVersion() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "expectedVersion 为必填项")
	}
	if err := validateMeta(req.GetDisplayName(), req.GetMemo()); err != nil {
		return nil, err
	}
	b, current, err := s.store.GetVersion(ctx, req.GetSpaceId(), req.GetName(), 0)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "查询配置集失败: %v", err)
	}
	if b == nil || current == nil {
		return nil, status.Errorf(codes.NotFound, "配置集 %s 不存在", req.GetName())
	}
	opts.ResourceID = b.ConfigSetID
	before = auditSnapshot(b, current)
	expected := int(req.GetExpectedVersion())
	if expected != b.LatestVersion {
		return nil, versionConflict()
	}
	files, total, err := normalizeFiles(req.GetFiles())
	if err != nil {
		return nil, err
	}
	metaChanged := b.DisplayName != strings.TrimSpace(req.GetDisplayName()) || b.Description != req.GetDescription()
	b.DisplayName = strings.TrimSpace(req.GetDisplayName())
	b.Description = req.GetDescription()

	if configsetref.SameFiles(current.Files, files) {
		if metaChanged {
			b.UpdatedBy = auth.GetOperator(ctx)
			if err := s.store.UpdateMeta(ctx, b, expected); err != nil {
				return nil, storeUpdateError(err)
			}
		}
		opts.Metadata = map[string]any{"from_version": expected, "to_version": b.LatestVersion}
		after = auditSnapshot(b, current)
		return &pb.UpdateConfigSetResponse{ConfigSet: toProto(b, current, true)}, nil
	}
	changes := configsetref.DiffFiles(current.Files, files)
	b.UpdatedBy = auth.GetOperator(ctx)
	next := &model.ConfigSetVersion{Files: files, TotalBytes: total, Memo: req.GetMemo(), CreatedBy: b.UpdatedBy}
	if err := s.store.AppendVersion(ctx, b, next, expected); err != nil {
		return nil, storeUpdateError(err)
	}
	opts.Metadata = map[string]any{
		"from_version": expected, "to_version": next.Version, "memo": next.Memo, "changes": changes,
	}
	after = auditSnapshot(b, next)
	return &pb.UpdateConfigSetResponse{
		ConfigSet: toProto(b, next, true), VersionCreated: true, Changes: changesToProto(changes),
	}, nil
}

// GetConfigSet 返回配置集元数据与当前文件快照。
func (s *Service) GetConfigSet(ctx context.Context, req *pb.GetConfigSetRequest) (*pb.GetConfigSetResponse, error) {
	if err := s.checkSpace(ctx, req.GetSpaceId()); err != nil {
		return nil, err
	}
	b, v, err := s.store.GetVersion(ctx, req.GetSpaceId(), req.GetName(), 0)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "查询配置集失败: %v", err)
	}
	if b == nil {
		return nil, status.Errorf(codes.NotFound, "配置集 %s 不存在", req.GetName())
	}
	if v == nil {
		return nil, status.Errorf(codes.Internal, "配置集 %s 缺少文件快照", req.GetName())
	}
	return &pb.GetConfigSetResponse{ConfigSet: toProto(b, v, true)}, nil
}

// ListConfigSets 分页返回配置集，含文件数与引用组件数，不含正文。
func (s *Service) ListConfigSets(
	ctx context.Context, req *pb.ListConfigSetsRequest,
) (*pb.ListConfigSetsResponse, error) {
	if err := s.checkSpace(ctx, req.GetSpaceId()); err != nil {
		return nil, err
	}
	page, size := int(req.GetPage()), int(req.GetPageSize())
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = defaultPageSize
	}
	if size > maxPageSize {
		size = maxPageSize
	}
	items, total, err := s.store.List(ctx, req.GetSpaceId(), &configsetstore.ListOptions{
		Page: page, PageSize: size, Keyword: req.GetKeyword(),
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "查询配置集列表失败: %v", err)
	}
	counts := make(map[string]int, len(items))
	for _, b := range items {
		counts[b.Name] = 0
	}
	if len(items) > 0 {
		err = s.scanner.scan(ctx, req.GetSpaceId(), func(name string, _ *model.ComponentInstance) error {
			if _, ok := counts[name]; ok {
				counts[name]++
			}
			return nil
		})
		if err != nil {
			return nil, status.Errorf(codes.Internal, "查询配置集引用失败: %v", err)
		}
	}
	resp := &pb.ListConfigSetsResponse{Total: total, Page: int32(page), PageSize: int32(size)}
	for _, b := range items {
		item := toProto(b, nil, false)
		item.FileCount = int32(b.FileCount)
		item.ReferenceCount = int32(counts[b.Name])
		resp.ConfigSets = append(resp.ConfigSets, item)
	}
	return resp, nil
}

// DeleteConfigSet 存在引用时拒绝并返回引用方列表，无引用时硬删除配置集及全部版本。
func (s *Service) DeleteConfigSet(ctx context.Context, req *pb.DeleteConfigSetRequest) (retErr error) {
	opts := s.auditOptions(req.GetSpaceId(), audithelper.ActionDelete, req.GetName())
	var before any
	defer func() { s.recordAudit(ctx, opts, retErr, before, nil) }()

	if err := s.checkSpace(ctx, req.GetSpaceId()); err != nil {
		return err
	}
	b, err := s.store.Get(ctx, req.GetSpaceId(), req.GetName())
	if err != nil {
		return status.Errorf(codes.Internal, "查询配置集失败: %v", err)
	}
	if b == nil {
		return status.Errorf(codes.NotFound, "配置集 %s 不存在", req.GetName())
	}
	opts.ResourceID = b.ConfigSetID
	before = auditSnapshot(b, nil)
	refs, err := s.scanner.list(ctx, req.GetSpaceId(), b.Name)
	if err != nil {
		return status.Errorf(codes.Internal, "查询配置集引用失败: %v", err)
	}
	if len(refs) > 0 {
		return status.Errorf(codes.FailedPrecondition,
			"配置集 %s 仍被 %d 个组件引用，无法删除：%s", b.Name, len(refs), describeReferences(refs))
	}
	if err := s.store.Delete(ctx, b.SpaceID, b.Name); err != nil {
		if errors.Is(err, configsetstore.ErrNotFound) {
			return status.Errorf(codes.NotFound, "配置集 %s 不存在", req.GetName())
		}
		return status.Errorf(codes.Internal, "删除配置集失败: %v", err)
	}
	return nil
}

// ListConfigSetReferences 返回引用该配置集的组件实例，每个组件只列一次。
func (s *Service) ListConfigSetReferences(
	ctx context.Context, req *pb.ListConfigSetReferencesRequest,
) (*pb.ListConfigSetReferencesResponse, error) {
	if err := s.checkSpace(ctx, req.GetSpaceId()); err != nil {
		return nil, err
	}
	b, err := s.store.Get(ctx, req.GetSpaceId(), req.GetName())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "查询配置集失败: %v", err)
	}
	if b == nil {
		return nil, status.Errorf(codes.NotFound, "配置集 %s 不存在", req.GetName())
	}
	refs, err := s.scanner.list(ctx, req.GetSpaceId(), b.Name)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "查询配置集引用失败: %v", err)
	}
	return &pb.ListConfigSetReferencesResponse{References: refs}, nil
}

func (s *Service) checkSpace(ctx context.Context, spaceID string) error {
	if strings.TrimSpace(spaceID) == "" {
		return status.Error(codes.InvalidArgument, "spaceId 为必填项")
	}
	if s.spaces == nil {
		return nil
	}
	sp, err := s.spaces.GetBySpaceID(ctx, spaceID)
	if err != nil {
		return status.Errorf(codes.Internal, "查询空间失败: %v", err)
	}
	if sp == nil {
		return status.Error(codes.NotFound, "空间不存在")
	}
	return nil
}

func validateName(name string) error {
	if !configsetref.ConfigSetNamePattern.MatchString(name) {
		return status.Errorf(codes.InvalidArgument,
			"配置集名称 %q 不合法：须为 kebab-case（小写字母、数字与连字符，字母或数字开头结尾，最长 128 个字符）", name)
	}
	return nil
}

func validateMeta(displayName, memo string) error {
	if len([]rune(displayName)) > maxDisplayNameLen {
		return status.Errorf(codes.InvalidArgument, "展示名超过 %d 个字符", maxDisplayNameLen)
	}
	if len([]rune(memo)) > maxMemoLen {
		return status.Errorf(codes.InvalidArgument, "变更说明超过 %d 个字符", maxMemoLen)
	}
	return nil
}

func normalizeFiles(files []*pb.ConfigSetFile) (model.ConfigSetFiles, int, error) {
	in := make([]model.ConfigSetFile, 0, len(files))
	for _, f := range files {
		if f == nil {
			continue
		}
		in = append(in, model.ConfigSetFile{
			Name: f.GetName(), Content: f.GetContent(), Description: f.GetDescription(), Group: f.GetGroup(),
		})
	}
	out, total, err := configsetref.NormalizeFiles(in)
	if err != nil {
		return nil, 0, status.Error(codes.InvalidArgument, err.Error())
	}
	return out, total, nil
}

// versionConflict 返回并发修改冲突。版本号仅作内部标识，错误信息不向用户暴露具体版本号。
func versionConflict() error {
	return status.Error(codes.Aborted, "配置集已被他人修改，请刷新后重试")
}

func storeUpdateError(err error) error {
	if errors.Is(err, configsetstore.ErrVersionConflict) {
		return versionConflict()
	}
	return status.Errorf(codes.Internal, "更新配置集失败: %v", err)
}

// describeReferences 以「环境/组件」列出引用方，空间级公共组件只显示组件名，最多列出 10 个。
func describeReferences(refs []*pb.ConfigSetReference) string {
	const maxShown = 10
	parts := make([]string, 0, min(len(refs), maxShown))
	for _, r := range refs[:min(len(refs), maxShown)] {
		if r.GetEnvironmentName() == "" {
			parts = append(parts, r.GetComponentName())
			continue
		}
		parts = append(parts, r.GetEnvironmentName()+"/"+r.GetComponentName())
	}
	out := strings.Join(parts, "、")
	if len(refs) > maxShown {
		out += " 等"
	}
	return out
}

func toProto(b *model.ConfigSet, v *model.ConfigSetVersion, withContent bool) *pb.ConfigSet {
	out := &pb.ConfigSet{
		ConfigSetId: b.ConfigSetID, SpaceId: b.SpaceID, Name: b.Name, DisplayName: b.DisplayName,
		Description: b.Description, LatestVersion: int32(b.LatestVersion),
		CreatedBy: b.CreatedBy, UpdatedBy: b.UpdatedBy,
		CreatedAt: timestamppb.New(b.CreatedAt), UpdatedAt: timestamppb.New(b.UpdatedAt),
	}
	if v == nil {
		return out
	}
	out.Version, out.TotalBytes, out.Memo = int32(v.Version), int32(v.TotalBytes), v.Memo
	out.FileCount = int32(len(v.Files))
	out.VersionCreatedBy, out.VersionCreatedAt = v.CreatedBy, timestamppb.New(v.CreatedAt)
	for _, f := range v.Files {
		file := &pb.ConfigSetFile{
			Name: f.Name, Sha256: f.SHA256, Description: f.Description, Group: f.Group, Size: int32(len(f.Content)),
		}
		if withContent {
			file.Content = f.Content
		}
		out.Files = append(out.Files, file)
	}
	return out
}

func changesToProto(changes []configsetref.FileChange) []*pb.ConfigSetFileChange {
	out := make([]*pb.ConfigSetFileChange, 0, len(changes))
	for _, c := range changes {
		out = append(out, &pb.ConfigSetFileChange{
			Op: c.Op, Name: c.Name, FromSha256: c.FromSHA256, ToSha256: c.ToSHA256,
		})
	}
	return out
}

// auditSnapshot 审计快照只记录元数据与文件名、摘要，不记录文件正文。
func auditSnapshot(b *model.ConfigSet, v *model.ConfigSetVersion) map[string]any {
	snap := map[string]any{
		"configset_id": b.ConfigSetID, "name": b.Name, "display_name": b.DisplayName,
		"description": b.Description, "latest_version": b.LatestVersion,
	}
	if v != nil {
		files := make([]map[string]any, 0, len(v.Files))
		for _, f := range v.Files {
			files = append(files, map[string]any{"name": f.Name, "sha256": f.SHA256, "size": len(f.Content)})
		}
		snap["version"], snap["files"] = v.Version, files
	}
	return snap
}

func (s *Service) auditOptions(spaceID, action, name string) audithelper.RecordOptions {
	return audithelper.RecordOptions{
		SpaceID: spaceID, Category: audithelper.CategorySpace, Action: action,
		ResourceType: audithelper.ResourceTypeConfigSet, ResourceID: spaceID + "/" + name, ResourceName: name,
	}
}

func (s *Service) recordAudit(ctx context.Context, opts audithelper.RecordOptions, err error, before, after any) {
	if s.auditHelper == nil {
		return
	}
	if err != nil {
		s.auditHelper.RecordFailure(ctx, opts, err, before, after)
		return
	}
	s.auditHelper.RecordSuccess(ctx, opts, before, after)
}
