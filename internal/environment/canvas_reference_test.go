package environment

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func setupReferenceCanvas(t *testing.T) (*Service, *mockComponentInstanceStore, string, string) {
	t.Helper()
	svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
	tplStore := svc.componentTemplateStore.(*mockComponentTemplateStore)
	tplStore.templates["tpl-clb"] = &model.ComponentTemplate{
		TemplateID: "tpl-clb", Status: model.StatusPublished, Enabled: true,
		ComponentType: "clb", Category: "network", Version: "v2.3.0",
	}
	compStore.instances["cmp-shared"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 900}, ComponentID: "cmp-shared", SpaceID: spaceID,
		Name: "shared_clb", ComponentType: "clb", InstanceType: model.InstanceTypeManaged, Status: model.StatusRunning,
	}
	return svc, compStore, spaceID, envBusinessID
}

func referenceSpec(t *testing.T, source string) *pb.CanvasComponentSpec {
	t.Helper()
	cfg, err := structpb.NewStruct(map[string]any{"source_component": source})
	require.NoError(t, err)
	return &pb.CanvasComponentSpec{
		TemplateId: "tpl-clb", Name: "clb_pub", ComponentRef: "clb_pub", DisplayName: "公网 CLB",
		InstanceType: model.InstanceTypeReference, InputConfig: cfg,
	}
}

func TestSaveCanvas_ReferenceInstanceBindsSpaceScopedSource(t *testing.T) {
	svc, compStore, spaceID, envBusinessID := setupReferenceCanvas(t)

	_, err := svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId: spaceID, EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{referenceSpec(t, "shared_clb")},
	})
	require.NoError(t, err)

	var created *model.ComponentInstance
	for _, inst := range compStore.instances {
		if inst.Name == "clb_pub" {
			created = inst
		}
	}
	require.NotNil(t, created)
	assert.Equal(t, model.InstanceTypeReference, created.InstanceType)
	assert.Equal(t, "cmp-shared", created.SourceComponentID, "按 source_component 写入绑定的空间级组件 ID")
	assert.Empty(t, compStore.instances["cmp-shared"].SharedRefs, "环境引用实例不写 SharedRefs")
}

func TestSaveCanvas_ReferenceInstanceRejectsInvalidSource(t *testing.T) {
	svc, _, spaceID, envBusinessID := setupReferenceCanvas(t)

	_, err := svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId: spaceID, EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{referenceSpec(t, "missing_clb")},
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "ENV-VAL-005")
}

func TestSaveCanvas_DeployedReferenceCannotRebind(t *testing.T) {
	svc, compStore, spaceID, envBusinessID := setupReferenceCanvas(t)
	envID := uint64(601)
	compStore.instances["cmp-other-shared"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 901}, ComponentID: "cmp-other-shared", SpaceID: spaceID,
		Name: "other_clb", ComponentType: "clb", Status: model.StatusRunning,
	}
	compStore.instances["cmp-ref"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 902}, ComponentID: "cmp-ref", SpaceID: spaceID, EnvironmentID: &envID,
		Name: "clb_pub", TemplateID: "tpl-clb", ComponentType: "clb", InstanceType: model.InstanceTypeReference,
		SourceComponentID: "cmp-shared", InputConfig: model.JSON(`{"source_component":"shared_clb"}`),
		Status: model.StatusRunning,
	}
	spec := referenceSpec(t, "other_clb")
	spec.ComponentId = "cmp-ref"

	_, err := svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId: spaceID, EnvironmentId: envBusinessID, Components: []*pb.CanvasComponentSpec{spec},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "不允许修改 source_component")
	assert.Equal(t, "cmp-shared", compStore.instances["cmp-ref"].SourceComponentID)
}
