// Package environment provides package functionality.
package environment

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// 所有就绪校验用例共用同一套 space/env 标识（各用例的 store 相互独立，无共享状态）。
const (
	readinessSpaceID = "sp"
	readinessEnvKey  = "env"
	readinessEnvID   = uint64(1)
)

// newReadinessService 用固定的 space/env 装配 Service，用例只需提供 component store
// 与 task client，消除重复的 store wiring 样板。
func newReadinessService(comp componentStore.ComponentInstanceStore, taskClient *mockTaskClient) *Service {
	ss := newMockSpaceStore()
	ss.spaces[readinessSpaceID] = &model.Space{SpaceID: readinessSpaceID, Name: "s"}
	es := newMockEnvStore()
	es.envs[readinessEnvKey] = &model.Environment{
		BaseModel:     model.BaseModel{ID: readinessEnvID},
		EnvironmentID: readinessEnvKey,
		SpaceID:       readinessSpaceID,
		Name:          "n",
		Status:        model.StatusUndeployed,
	}
	return NewService(
		WithSpaceStore(ss),
		WithEnvStore(es),
		WithComponentInstanceStore(comp),
		WithTaskClient(taskClient),
	)
}

// deployReadiness 触发对固定 env 的发布，返回错误供断言。
func deployReadiness(svc *Service) error {
	_, err := svc.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{
		SpaceId: readinessSpaceID, EnvironmentId: readinessEnvKey,
	})
	return err
}

// countingComponentInstanceStore wraps mockComponentInstanceStore to count
// ListByComponentIDs invocations, used to assert the readiness check performs
// a single batch query rather than one query per dependency (no N+1).
type countingComponentInstanceStore struct {
	*mockComponentInstanceStore
	listByComponentIDsCalls int
}

func (m *countingComponentInstanceStore) ListByComponentIDs(
	ctx context.Context,
	componentIDs []string,
) ([]*model.ComponentInstance, error) {
	m.listByComponentIDsCalls++
	return m.mockComponentInstanceStore.ListByComponentIDs(ctx, componentIDs)
}

// erroringComponentInstanceStore wraps mockComponentInstanceStore and makes
// ListByComponentIDs always fail, used to verify the readiness check surfaces
// query errors instead of silently skipping the validation.
type erroringComponentInstanceStore struct {
	*mockComponentInstanceStore
}

func (m *erroringComponentInstanceStore) ListByComponentIDs(
	ctx context.Context,
	componentIDs []string,
) ([]*model.ComponentInstance, error) {
	return nil, fmt.Errorf("db unavailable")
}

// ==================== 3.1 DeployEnvironment 新增空间级依赖就绪校验 ====================

func TestDeployEnvironment_SpaceDependencyReady_Proceeds(t *testing.T) {
	// 测试场景：环境级组件依赖的空间级组件已 running，发布应正常进行
	// 前置条件：env-cmp 依赖 app-ready，app-ready.Status = running
	// 预期结果：DeployEnvironment 无错误
	envID := readinessEnvID
	comp := newMockComponentInstanceStore()
	comp.instances["app-ready"] = &model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 200},
		ComponentID: "app-ready",
		SpaceID:     readinessSpaceID,
		Name:        "rainbow_app",
		Status:      model.StatusRunning,
	}
	comp.instances["env-cmp"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 201},
		ComponentID:       "env-cmp",
		EnvironmentID:     &envID,
		Name:              "rainbow_env",
		Status:            model.StatusUndeployed,
		PendingChangeType: model.PendingChangeTypeAdd,
		Dependencies: model.JSON(
			`[{"component_id":"app-ready","component_ref":"app-ready","is_required":true}]`,
		),
	}

	require.NoError(t, deployReadiness(newReadinessService(comp, newMockTaskClient())))
}

func TestDeployEnvironment_SpaceDependencyNotReady_Blocked(t *testing.T) {
	// 测试场景：环境级组件依赖的空间级组件非 running，发布应被阻断
	// 前置条件：env-cmp 依赖 app-not-ready，app-not-ready.Status = undeployed
	// 预期结果：DeployEnvironment 返回 FailedPrecondition，错误信息包含 ENV-DEP-003、组件名与状态
	envID := readinessEnvID
	comp := newMockComponentInstanceStore()
	comp.instances["app-not-ready"] = &model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 210},
		ComponentID: "app-not-ready",
		SpaceID:     readinessSpaceID,
		Name:        "rainbow_app",
		Status:      model.StatusUndeployed,
	}
	comp.instances["env-cmp2"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 211},
		ComponentID:       "env-cmp2",
		EnvironmentID:     &envID,
		Name:              "rainbow_env",
		Status:            model.StatusUndeployed,
		PendingChangeType: model.PendingChangeTypeAdd,
		Dependencies: model.JSON(
			`[{"component_id":"app-not-ready","component_ref":"app-not-ready","is_required":true}]`,
		),
	}

	err := deployReadiness(newReadinessService(comp, newMockTaskClient()))
	require.Error(t, err)
	st, _ := status.FromError(err)
	assert.Equal(t, codes.FailedPrecondition, st.Code())
	assert.Contains(t, err.Error(), "ENV-DEP-003")
	assert.Contains(t, err.Error(), "rainbow_app")
	assert.Contains(t, err.Error(), model.StatusUndeployed)
}

func TestDeployEnvironment_SpaceDependencyQueryError_NotSilentlySkipped(t *testing.T) {
	// 测试场景：批量查询空间级依赖状态失败时，不应静默跳过校验
	// 前置条件：env-cmp 依赖 app-x，底层 ListByComponentIDs 返回错误
	// 预期结果：DeployEnvironment 返回 Internal（而非放行部署）
	envID := readinessEnvID
	base := newMockComponentInstanceStore()
	base.instances["env-cmp3"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 221},
		ComponentID:       "env-cmp3",
		EnvironmentID:     &envID,
		Name:              "rainbow_env",
		Status:            model.StatusUndeployed,
		PendingChangeType: model.PendingChangeTypeAdd,
		Dependencies: model.JSON(
			`[{"component_id":"app-x","component_ref":"app-x","is_required":true}]`,
		),
	}
	comp := &erroringComponentInstanceStore{mockComponentInstanceStore: base}

	err := deployReadiness(newReadinessService(comp, newMockTaskClient()))
	require.Error(t, err)
	st, _ := status.FromError(err)
	assert.Equal(t, codes.Internal, st.Code())
}

// ==================== 3.2 就绪校验性能验证 ====================

func TestDeployEnvironment_SpaceDependencyReadyPerformance(t *testing.T) {
	// 测试场景：20 个空间级依赖的就绪校验应为一次批量查询，且耗时 ≤ 2 秒（AC-P01）
	envID := readinessEnvID
	base := newMockComponentInstanceStore()
	deps := make([]model.ComponentDependency, 0, 20)
	for i := 0; i < 20; i++ {
		appID := fmt.Sprintf("app-perf-%d", i)
		base.instances[appID] = &model.ComponentInstance{
			BaseModel:   model.BaseModel{ID: uint64(300 + i)},
			ComponentID: appID,
			SpaceID:     readinessSpaceID,
			Name:        appID,
			Status:      model.StatusRunning,
		}
		deps = append(deps, model.ComponentDependency{
			ComponentID: appID, ComponentRef: appID, IsRequired: true,
		})
	}
	depsJSON, err := jsonMarshalDeps(deps)
	require.NoError(t, err)
	base.instances["env-cmp-perf"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 320},
		ComponentID:       "env-cmp-perf",
		EnvironmentID:     &envID,
		Name:              "rainbow_env",
		Status:            model.StatusUndeployed,
		PendingChangeType: model.PendingChangeTypeAdd,
		Dependencies:      depsJSON,
	}
	comp := &countingComponentInstanceStore{mockComponentInstanceStore: base}

	start := time.Now()
	err = deployReadiness(newReadinessService(comp, newMockTaskClient()))
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.LessOrEqual(t, elapsed, 2*time.Second)
	assert.Equal(t, 1, comp.listByComponentIDsCalls, "readiness check must issue a single batch query, not N+1")
}

// ==================== 4.1 发布拓扑解耦回归断言 ====================

func TestDeployEnvironment_DoesNotOrchestrateSpaceScopedComponent(t *testing.T) {
	// 测试场景：环境依赖一个空间级组件时，发布任务的 DAG/delete 步骤中不应包含该空间级组件
	// 前置条件：env-cmp4 依赖 app-shared（running），env 内另有一个待删除实例
	// 预期结果：DAG 任务步骤与 delete 任务步骤均不包含 app-shared 的 ComponentID
	envID := readinessEnvID
	comp := newMockComponentInstanceStore()
	comp.instances["app-shared"] = &model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 400},
		ComponentID: "app-shared",
		SpaceID:     readinessSpaceID,
		Name:        "rainbow_app",
		Status:      model.StatusRunning,
	}
	comp.instances["env-cmp4"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 401},
		ComponentID:       "env-cmp4",
		EnvironmentID:     &envID,
		Name:              "rainbow_env",
		Status:            model.StatusUndeployed,
		PendingChangeType: model.PendingChangeTypeAdd,
		Dependencies: model.JSON(
			`[{"component_id":"app-shared","component_ref":"app-shared","is_required":true}]`,
		),
	}
	comp.instances["env-cmp5-del"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 402},
		ComponentID:       "env-cmp5-del",
		EnvironmentID:     &envID,
		Name:              "old-component",
		Status:            model.StatusRunning,
		OutputValues:      model.JSON(`{"x":1}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
	}

	taskClient := newMockTaskClient()
	require.NoError(t, deployReadiness(newReadinessService(comp, taskClient)))

	for _, createReq := range taskClient.createCalls {
		for _, step := range createReq.Steps {
			assert.NotEqual(t, "app-shared", step.ResourceId,
				"space-scoped component must never be orchestrated by environment deploy")
		}
	}
}

func jsonMarshalDeps(deps []model.ComponentDependency) (model.JSON, error) {
	b, err := json.Marshal(deps)
	if err != nil {
		return nil, err
	}
	return model.JSON(b), nil
}
