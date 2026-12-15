package task

import (
	"context"
	"testing"

	"github.com/shiningrush/fastflow/pkg/entity"
	"github.com/shiningrush/fastflow/pkg/mod"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// AC-003：mysql_main 失败时，仅通过引用依赖它的 app_svr 不再调度，无关的 redis_cache 照常执行，任务最终失败。
func TestDerivedDependencies_UpstreamFailureBlocksOnlyDownstream(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance("comp-mysql", "mysql_main", "MySQL", "mysql", "platform-plugin",
		map[string]any{"port": 3306}, nil))
	store.addInstance(newTestComponentInstance("comp-app", "app_svr", "App", "app", "platform-plugin",
		map[string]any{"db": "{{ .mysql_main.host }}"}, nil))
	store.addInstance(newTestComponentInstance("comp-redis", "redis_cache", "Redis", "redis", "platform-plugin",
		map[string]any{"size": 1}, nil))
	svc := NewService(WithComponentStore(store))

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-mysql"},
		{ActionType: "component_instance", ResourceId: "comp-app"},
		{ActionType: "component_instance", ResourceId: "comp-redis"},
	})
	require.NoError(t, err)

	tasks := make([]*mod.MockTaskInfoGetter, 0, len(steps))
	byID := map[string]*mod.MockTaskInfoGetter{}
	for _, step := range steps {
		task := &mod.MockTaskInfoGetter{ID: step.StepKey, Depend: step.Dependencies, Status: entity.TaskInstanceStatusInit}
		tasks = append(tasks, task)
		byID[step.StepKey] = task
	}
	byID["mysql_main"].Status = entity.TaskInstanceStatusFailed
	root, err := mod.BuildRootNode(mod.MapMockTasksToGetter(tasks))
	require.NoError(t, err)

	executable := root.GetExecutableTaskIds()
	assert.Contains(t, executable, "redis_cache")
	assert.NotContains(t, executable, "app_svr")

	byID["redis_cache"].Status = entity.TaskInstanceStatusSuccess
	root, err = mod.BuildRootNode(mod.MapMockTasksToGetter(tasks))
	require.NoError(t, err)
	assert.Empty(t, root.GetExecutableTaskIds())
	status, src := root.ComputeStatus()
	assert.Equal(t, mod.TreeStatusFailed, status)
	assert.Equal(t, "mysql_main", src)
}

// 显式依赖与配置引用合并后成环时拒绝生成步骤，避免任务相互等待。
func TestDerivedDependencies_ExplicitAndReferenceCycleRejected(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance("comp-clb", "clb_main", "CLB", "clb", "platform-plugin",
		map[string]any{"policies": map[string]any{"rules": []any{map[string]any{"backends": "{{ .app_web.instance_ids }}"}}}}, nil))
	store.addInstance(newTestComponentInstance("comp-app", "app_web", "App", "app", "platform-plugin", map[string]any{},
		[]model.ComponentDependency{{ComponentID: "comp-clb", ComponentRef: "clb_main", IsRequired: true}}))
	svc := NewService(WithComponentStore(store))

	_, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-clb"},
		{ActionType: "component_instance", ResourceId: "comp-app"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "循环依赖")
}
