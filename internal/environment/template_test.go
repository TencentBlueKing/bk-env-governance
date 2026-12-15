package environment

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spaceStore "github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func newTemplateFixture(t *testing.T) (*Service, *gorm.DB, context.Context) {
	t.Helper()
	db := testutil.SetupTestDB(t, &model.Space{}, &model.Environment{}, &model.EnvironmentTemplate{}, &model.ComponentInstance{})
	for _, id := range []string{"space-one", "space-two"} {
		require.NoError(t, db.Create(&model.Space{SpaceID: id, Name: id}).Error)
	}
	templates := newMockComponentTemplateStore()
	templates.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Name: "mysql", SpaceID: "space-one", Provider: "mysql",
		Version: "1", ComponentType: "mysql", Layer: "resource", Status: model.StatusPublished, Enabled: true,
	}
	svc := NewService(
		WithEnvStore(envStore.NewMySQLEnvironmentStore(db)),
		WithSpaceStore(spaceStore.NewMySQLStore(db)),
		WithTemplateStore(envStore.NewMySQLEnvironmentTemplateStore(db)),
		WithComponentInstanceStore(componentStore.NewMySQLComponentInstanceStore(db)),
		WithComponentTemplateStore(templates),
	)
	svc.db = db
	return svc, db, testutil.MockContext("user-a", "operator-a", "测试用户")
}

func registerFixtureTemplate(t *testing.T, ctx context.Context, svc *Service, enabled bool) *pb.EnvironmentTemplate {
	t.Helper()
	rsp, err := svc.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		SpaceId: "space-one", Name: "blueprint", DisplayName: "环境蓝图", Description: "可搜索描述",
		Version: "1.0.0", ManifestYaml: templateTestManifest, Enabled: proto.Bool(enabled),
		Variables: []*pb.TemplateVariable{
			{Name: "size", Type: "number", DefaultValue: "4"},
			{Name: "active", Type: "boolean", DefaultValue: "false"},
			{Name: "value", Type: "string", Sensitive: true, Required: true},
		},
	})
	require.NoError(t, err)
	return rsp.GetTemplate()
}

func TestTemplateScopeAndActivation(t *testing.T) {
	svc, _, ctx := newTemplateFixture(t)
	tmpl := registerFixtureTemplate(t, ctx, svc, false)
	require.False(t, tmpl.GetEnabled())
	require.Equal(t, int32(1), tmpl.GetComponentCount())
	_, err := svc.GetTemplate(ctx, &pb.GetTemplateRequest{SpaceId: "space-two", TemplateId: tmpl.GetTemplateId()})
	require.Equal(t, codes.NotFound, status.Code(err))
	result, err := svc.ListTemplates(ctx, &pb.ListTemplatesRequest{SpaceId: "space-two"})
	require.NoError(t, err)
	require.Equal(t, int32(0), result.GetTotal())
	result, err = svc.ListTemplates(ctx, &pb.ListTemplatesRequest{SpaceId: "space-one", Enabled: proto.Bool(false), Keyword: "可搜索"})
	require.NoError(t, err)
	require.Equal(t, int32(1), result.GetTotal())
	result, err = svc.ListTemplates(ctx, &pb.ListTemplatesRequest{SpaceId: "space-one", Enabled: proto.Bool(true)})
	require.NoError(t, err)
	require.Equal(t, int32(0), result.GetTotal())
	request := &pb.CreateEnvironmentFromTemplateRequest{SpaceId: "space-one", Name: "from-template", TemplateId: tmpl.GetTemplateId()}
	_, err = svc.CreateEnvironmentFromTemplate(ctx, request)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.NoError(t, svc.SetTemplateEnabled(ctx, &pb.SetTemplateEnabledRequest{SpaceId: "space-one", TemplateId: tmpl.GetTemplateId(), Enabled: true}))
	svc.authorizer = &orderedDeployAuthorizer{allowed: false}
	request.AutoDeploy = true
	_, err = svc.CreateEnvironmentFromTemplate(ctx, request)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, auth.PermEnvDeploy, svc.authorizer.(*orderedDeployAuthorizer).check.Permission)
}

func TestTemplateApplyRollsBackAndReportsDeploySubmissionFailure(t *testing.T) {
	svc, db, ctx := newTemplateFixture(t)
	tmpl := registerFixtureTemplate(t, ctx, svc, true)
	// 模板实例只走共享的 Apply 校验和写入。这里模拟偏后的计数写入失败。
	require.NoError(t, db.Exec(`CREATE TRIGGER reject_template_usage BEFORE UPDATE OF usage_count ON environment_templates
		BEGIN SELECT RAISE(ABORT, 'usage write failed'); END`).Error)
	req := &pb.CreateEnvironmentFromTemplateRequest{
		SpaceId: "space-one", Name: "template-created", TemplateId: tmpl.GetTemplateId(), DryRun: true,
		Variables: map[string]string{"value": "unique-sensitive-preview-value"},
	}
	preview, err := svc.CreateEnvironmentFromTemplate(ctx, req)
	require.NoError(t, err)
	require.Equal(t, int32(1), preview.GetSummary().GetCreate())
	require.NotContains(t, preview.GetRenderedYaml(), "unique-sensitive-preview-value")
	require.Contains(t, preview.GetRenderedYaml(), "******")
	require.Nil(t, preview.GetEnvironment())
	req.DryRun = false
	_, err = svc.CreateEnvironmentFromTemplate(ctx, req)
	require.Equal(t, codes.Internal, status.Code(err))
	for _, table := range []any{&model.Environment{}, &model.ComponentInstance{}} {
		var count int64
		require.NoError(t, db.Model(table).Count(&count).Error)
		require.Zero(t, count)
	}
	require.NoError(t, db.Exec("DROP TRIGGER reject_template_usage").Error)

	taskClient := &failFirstCreateTaskClient{mockTaskClient: newMockTaskClient()}
	svc.taskClient = taskClient
	req.AutoDeploy = true
	applied, err := svc.CreateEnvironmentFromTemplate(ctx, req)
	require.NoError(t, err)
	require.NotEmpty(t, applied.GetEnvironment().GetEnvironmentId())
	require.Equal(t, "template", applied.GetEnvironment().GetType())
	require.Equal(t, tmpl.GetTemplateId(), applied.GetEnvironment().GetTemplateId())
	require.Equal(t, tmpl.GetVersion(), applied.GetEnvironment().GetTemplateVersion())
	require.Empty(t, applied.GetTaskId())
	require.NotEmpty(t, applied.GetDeployError())
	require.NotContains(t, applied.GetDeployError(), "sync-secret-canary")
	require.Len(t, taskClient.createCalls, 1)
	_, err = svc.CreateEnvironmentFromTemplate(ctx, req)
	require.Equal(t, codes.AlreadyExists, status.Code(err))
	req.DryRun = true
	_, err = svc.CreateEnvironmentFromTemplate(ctx, req)
	require.Equal(t, codes.AlreadyExists, status.Code(err))

	svc.taskClient = newMockTaskClient()
	deployed, err := svc.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{
		SpaceId: req.GetSpaceId(), EnvironmentId: applied.GetEnvironment().GetEnvironmentId(),
	})
	require.NoError(t, err)
	require.NotEmpty(t, deployed.GetTaskId())
	result, err := svc.GetTemplate(ctx, &pb.GetTemplateRequest{SpaceId: "space-one", TemplateId: tmpl.GetTemplateId()})
	require.NoError(t, err)
	require.Equal(t, int32(1), result.GetTemplate().GetUsageCount())
}
