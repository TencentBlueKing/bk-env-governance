package environment

import (
	"context"
	"os"
	"strings"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

func TestManifestSourceHasNoLegacyImportParser(t *testing.T) {
	source, err := os.ReadFile("manifest.go")
	require.NoError(t, err)
	require.NotContains(t, string(source), "func ParseManifest(")
	require.NotContains(t, string(source), "type EnvironmentManifest struct")
	require.NotContains(t, string(source), "func buildSaveCanvasRequest(")
}

func TestExportEnvironmentNotFound(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{
		BaseModel: model.BaseModel{ID: 1},
		SpaceID:   "space-001",
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(newMockEnvStore()),
		WithComponentInstanceStore(newMockComponentInstanceStore()),
	)

	_, err := service.ExportEnvironment(context.Background(), &pb.ExportEnvironmentRequest{
		SpaceId: "space-001", EnvironmentId: "missing",
	})

	require.Equal(t, codes.NotFound, grpcstatus.Code(err))
}

func TestExportEnvironmentUsesApplyContractAndTemplateReference(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{
		BaseModel: model.BaseModel{ID: 1},
		SpaceID:   "space-001",
	}
	envStore := newMockEnvStore()
	envID := uint64(100)
	envStore.envs["env-001"] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envID},
		EnvironmentID: "env-001",
		SpaceID:       "space-001",
		Name:          "prod",
		DisplayName:   "Prod",
	}
	instanceStore := newMockComponentInstanceStore()
	instanceStore.instances["c1"] = &model.ComponentInstance{
		ComponentID: "c1", Name: "db-main", TemplateID: "tpl-db",
		InstanceType: model.InstanceTypeManaged, InputConfig: model.JSON(`{"password":"export-secret-canary"}`),
		EnvironmentID: &envID,
	}
	templateStore := newMockComponentTemplateStore()
	templateStore.templates["tpl-db"] = &model.ComponentTemplate{
		TemplateID: "tpl-db", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(templateStore),
	)

	response, err := service.ExportEnvironment(context.Background(), &pb.ExportEnvironmentRequest{
		SpaceId: "space-001", EnvironmentId: "env-001", ManifestVersion: manifestVersion1,
	})

	require.NoError(t, err)
	require.Contains(t, response.YamlContent, `version: "1"`)
	require.Contains(t, response.YamlContent, "metadata:")
	require.NotContains(t, response.YamlContent, "environment:")
	require.Contains(t, response.YamlContent, "componentRef: mysql")
	require.Contains(t, response.YamlContent, "export-secret-canary", "显式导出内容不得脱敏")
	require.NotContains(t, strings.ToLower(response.YamlContent), "healthstatus")
}

func TestExportEnvironmentManifestVersion(t *testing.T) {
	newService := func(layer string) *Service {
		spaceStore := newMockSpaceStore()
		spaceStore.spaces["space-001"] = &model.Space{BaseModel: model.BaseModel{ID: 1}, SpaceID: "space-001"}
		envStore := newMockEnvStore()
		envID := uint64(100)
		envStore.envs["env-001"] = &model.Environment{
			BaseModel: model.BaseModel{ID: envID}, EnvironmentID: "env-001", SpaceID: "space-001", Name: "prod",
		}
		instanceStore := newMockComponentInstanceStore()
		instanceStore.instances["c1"] = &model.ComponentInstance{
			ComponentID: "c1", Name: "db_main", TemplateID: "tpl-db",
			InstanceType: model.InstanceTypeManaged, EnvironmentID: &envID,
		}
		templateStore := newMockComponentTemplateStore()
		templateStore.templates["tpl-db"] = &model.ComponentTemplate{
			TemplateID: "tpl-db", Name: "mysql", Provider: "system", Layer: layer,
			Status: model.StatusPublished, Enabled: true,
		}
		return NewService(
			WithSpaceStore(spaceStore),
			WithEnvStore(envStore),
			WithComponentInstanceStore(instanceStore),
			WithComponentTemplateStore(templateStore),
		)
	}
	request := func(version string) *pb.ExportEnvironmentRequest {
		return &pb.ExportEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001", ManifestVersion: version}
	}

	t.Run("默认导出 version 2", func(t *testing.T) {
		response, err := newService("component").ExportEnvironment(context.Background(), request(""))
		require.NoError(t, err)
		require.Contains(t, response.YamlContent, `version: "2"`)
		require.Contains(t, response.YamlContent, "resources: []")
	})

	t.Run("模板未声明 layer 时 version 2 导出被拒并提示改用 version 1", func(t *testing.T) {
		_, err := newService("").ExportEnvironment(context.Background(), request(""))
		require.Equal(t, codes.FailedPrecondition, grpcstatus.Code(err))
		require.Contains(t, err.Error(), "mysql")
		require.Contains(t, err.Error(), "manifestVersion=1")
	})

	t.Run("不支持的版本", func(t *testing.T) {
		_, err := newService("component").ExportEnvironment(context.Background(), request("legacy"))
		require.Equal(t, codes.InvalidArgument, grpcstatus.Code(err))
	})
}
