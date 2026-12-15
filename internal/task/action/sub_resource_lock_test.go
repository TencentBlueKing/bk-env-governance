package action

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

type recordingLocker struct {
	keys     []string
	released int
	err      error
}

func (l *recordingLocker) Lock(_ context.Context, key string) (func(), error) {
	if l.err != nil {
		return nil, l.err
	}
	l.keys = append(l.keys, key)
	return func() { l.released++ }, nil
}

func TestComponentInstanceAction_LocksSubResourceHostDuringExecution(t *testing.T) {
	cfg := demoConfig("ins-a")
	f := newPlanFixture(t, cfg, nil)
	locker := &recordingLocker{}
	f.action.WithHostLocker(locker)
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	require.NoError(t, f.action.Run(ctx, demoParams(ActionCreate, cfg)))

	assert.Equal(t, []string{"sub-resource-host/cmp-demo"}, locker.keys)
	assert.Equal(t, 1, locker.released)
}

func TestComponentInstanceAction_LockFailureStopsExecution(t *testing.T) {
	cfg := demoConfig("ins-a")
	f := newPlanFixture(t, cfg, nil)
	f.action.WithHostLocker(&recordingLocker{err: errors.New("etcd unavailable")})
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	err := f.action.Run(ctx, demoParams(ActionCreate, cfg))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "etcd unavailable")
	assert.Empty(t, f.client.requests, "未获得宿主锁时不调用插件")

	inst, err := f.instStore.GetByComponentID(context.Background(), "cmp-demo")
	require.NoError(t, err)
	assert.Equal(t, storemodel.StatusFailed, inst.Status)
}

func TestComponentInstanceAction_LegacyComponentNotLocked(t *testing.T) {
	f := newSubResourceFixture(t)
	locker := &recordingLocker{}
	f.action.WithHostLocker(locker)
	f.respondWith(t, map[string]any{"load_balancer_id": "lb-1"})
	ctx := createMockExecuteContext(t, "wf-1", "task-1")

	require.NoError(t, f.action.Run(ctx, subTestParams(nil)))
	assert.Empty(t, locker.keys, "未声明策略契约的组件不加宿主锁")
}
