//go:build integration

package component_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	componentservice "github.com/Tencent/bk-env-governance/internal/component"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/tests/integration/internal/testmysql"
)

type transactionalInstanceStore interface {
	componentstore.ComponentInstanceStore
	WithUpdateTransaction(
		ctx context.Context,
		lockIDs []uint64,
		callback func(componentstore.ComponentInstanceStore) error,
	) error
}

type failingSharedRefTransactionStore struct {
	componentstore.ComponentUpdateTransactionStore
	err error
}

func (s *failingSharedRefTransactionStore) WithUpdateTransaction(
	ctx context.Context,
	lockIDs []uint64,
	callback func(componentstore.ComponentInstanceStore) error,
) error {
	return s.ComponentUpdateTransactionStore.WithUpdateTransaction(
		ctx,
		lockIDs,
		func(bound componentstore.ComponentInstanceStore) error {
			return callback(&failingSharedRefStore{
				ComponentInstanceStore: bound,
				err:                    s.err,
			})
		},
	)
}

type failingSharedRefStore struct {
	componentstore.ComponentInstanceStore
	err error
}

func (s *failingSharedRefStore) AddSharedRef(context.Context, uint64, uint64) error {
	return s.err
}

func TestServiceUpdateInstanceSharedRefsTransaction(t *testing.T) {
	database := testmysql.Start(t)
	require.NoError(t, database.DB.AutoMigrate(&model.ComponentInstance{}))
	baseStore := componentstore.NewMySQLComponentInstanceStore(database.DB)
	txStore, ok := baseStore.(componentstore.ComponentUpdateTransactionStore)
	require.True(t, ok)

	target := createInstance(t, baseStore, &model.ComponentInstance{
		ComponentID: "shared-target",
		SpaceID:     "space-1",
		Name:        "shared-target",
	})
	envA := uint64(42)
	envB := uint64(43)
	hostA := createInstance(t, baseStore, &model.ComponentInstance{
		ComponentID:   "host-a",
		SpaceID:       "space-1",
		EnvironmentID: &envA,
		Name:          "host-a",
		DisplayName:   "before-a",
	})
	hostB := createInstance(t, baseStore, &model.ComponentInstance{
		ComponentID:   "host-b",
		SpaceID:       "space-1",
		EnvironmentID: &envB,
		Name:          "host-b",
		DisplayName:   "before-b",
	})

	t.Run("失败时实例依赖与 SharedRefs 全部回滚", func(t *testing.T) {
		injected := errors.New("injected shared ref failure")
		service := componentservice.NewService(componentservice.WithInstanceStore(
			&failingSharedRefTransactionStore{
				ComponentUpdateTransactionStore: txStore,
				err:                             injected,
			},
		))
		_, err := service.UpdateInstance(
			context.Background(),
			updateRequest(hostA.ComponentID, "rollback", target.ComponentID),
		)
		require.ErrorIs(t, err, injected)
		assertInstanceState(t, baseStore, hostA.ID, "before-a", 0)
		rolledBackTarget, getErr := baseStore.Get(context.Background(), target.ID)
		require.NoError(t, getErr)
		require.Empty(t, rolledBackTarget.SharedRefs)
	})

	t.Run("并发 Service 更新锁定共享目标并保留全部引用", func(t *testing.T) {
		require.NoError(t, database.DB.Exec(fmt.Sprintf(`
			CREATE TRIGGER slow_shared_refs BEFORE UPDATE ON component_instances
			FOR EACH ROW
			BEGIN
				IF NEW.id = %d AND NOT (NEW.shared_refs <=> OLD.shared_refs) THEN
					DO SLEEP(0.2);
				END IF;
			END`, target.ID)).Error)
		t.Cleanup(func() {
			_ = database.DB.Exec("DROP TRIGGER IF EXISTS slow_shared_refs").Error
		})

		service := componentservice.NewService(componentservice.WithInstanceStore(baseStore))
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wg sync.WaitGroup
		for _, request := range []*pb.UpdateInstanceRequest{
			updateRequest(hostA.ComponentID, "committed-a", target.ComponentID),
			updateRequest(hostB.ComponentID, "committed-b", target.ComponentID),
		} {
			wg.Add(1)
			go func(request *pb.UpdateInstanceRequest) {
				defer wg.Done()
				<-start
				_, err := service.UpdateInstance(context.Background(), request)
				errs <- err
			}(request)
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}

		assertInstanceState(t, baseStore, hostA.ID, "committed-a", 1)
		assertInstanceState(t, baseStore, hostB.ID, "committed-b", 1)
		updatedTarget, err := baseStore.Get(context.Background(), target.ID)
		require.NoError(t, err)
		require.ElementsMatch(t, model.StringSlice{"42", "43"}, updatedTarget.SharedRefs)
	})
}

func TestUpdateTransactionSharedRefsAtomicity(t *testing.T) {
	database := testmysql.Start(t)
	require.NoError(t, database.DB.AutoMigrate(&model.ComponentInstance{}))

	baseStore := componentstore.NewMySQLComponentInstanceStore(database.DB)
	store, ok := baseStore.(transactionalInstanceStore)
	require.True(t, ok, "component store 必须提供绑定同一事务的更新回调")

	envID := uint64(42)
	host := &model.ComponentInstance{
		ComponentID:   "host-component",
		SpaceID:       "space-1",
		EnvironmentID: &envID,
		Name:          "host",
		DisplayName:   "before",
	}
	targetA := &model.ComponentInstance{
		ComponentID: "shared-a",
		SpaceID:     "space-1",
		Name:        "shared-a",
	}
	targetB := &model.ComponentInstance{
		ComponentID: "shared-b",
		SpaceID:     "space-1",
		Name:        "shared-b",
	}
	for _, instance := range []*model.ComponentInstance{host, targetA, targetB} {
		require.NoError(t, baseStore.Create(context.Background(), instance))
	}
	lockIDs := []uint64{targetB.ID, host.ID, targetA.ID}

	t.Run("实例依赖和多个 SharedRefs 同时提交", func(t *testing.T) {
		err := store.WithUpdateTransaction(
			context.Background(),
			lockIDs,
			func(bound componentstore.ComponentInstanceStore) error {
				lockedHost, getErr := bound.Get(context.Background(), host.ID)
				if getErr != nil {
					return getErr
				}
				lockedHost.DisplayName = "committed"
				lockedHost.Dependencies = mustDependencies(t, targetA.ComponentID, targetB.ComponentID)
				if updateErr := bound.Update(context.Background(), lockedHost); updateErr != nil {
					return updateErr
				}
				if addErr := bound.AddSharedRef(context.Background(), targetA.ID, envID); addErr != nil {
					return addErr
				}
				return bound.AddSharedRef(context.Background(), targetB.ID, envID)
			},
		)
		require.NoError(t, err)
		assertInstanceState(t, baseStore, host.ID, "committed", 2)
		assertSharedRefs(t, baseStore, targetA.ID, model.StringSlice{"42"})
		assertSharedRefs(t, baseStore, targetB.ID, model.StringSlice{"42"})
	})

	t.Run("任一步注错整体回滚", func(t *testing.T) {
		require.NoError(t, database.DB.Model(&model.ComponentInstance{}).
			Where("id = ?", host.ID).
			Updates(map[string]any{
				"display_name": "before-rollback",
				"dependencies": model.JSON([]byte("[]")),
			}).Error)
		require.NoError(t, database.DB.Model(&model.ComponentInstance{}).
			Where("id IN ?", []uint64{targetA.ID, targetB.ID}).
			Update("shared_refs", model.StringSlice{}).Error)

		injected := errors.New("injected shared ref failure")
		err := store.WithUpdateTransaction(
			context.Background(),
			lockIDs,
			func(bound componentstore.ComponentInstanceStore) error {
				lockedHost, getErr := bound.Get(context.Background(), host.ID)
				if getErr != nil {
					return getErr
				}
				lockedHost.DisplayName = "must-rollback"
				lockedHost.Dependencies = mustDependencies(t, targetA.ComponentID, targetB.ComponentID)
				if updateErr := bound.Update(context.Background(), lockedHost); updateErr != nil {
					return updateErr
				}
				if addErr := bound.AddSharedRef(context.Background(), targetA.ID, envID); addErr != nil {
					return addErr
				}
				return injected
			},
		)
		require.ErrorIs(t, err, injected)
		assertInstanceState(t, baseStore, host.ID, "before-rollback", 0)
		assertSharedRefs(t, baseStore, targetA.ID, model.StringSlice{})
		assertSharedRefs(t, baseStore, targetB.ID, model.StringSlice{})
	})

	t.Run("反向输入锁序并发更新无死锁", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wg sync.WaitGroup

		for index, ids := range [][]uint64{
			{host.ID, targetA.ID, targetB.ID},
			{targetB.ID, targetA.ID, host.ID},
		} {
			wg.Add(1)
			go func(index int, ids []uint64) {
				defer wg.Done()
				<-start
				errs <- store.WithUpdateTransaction(
					ctx,
					ids,
					func(bound componentstore.ComponentInstanceStore) error {
						lockedHost, getErr := bound.Get(ctx, host.ID)
						if getErr != nil {
							return getErr
						}
						lockedHost.Description = fmt.Sprintf("concurrent-%d", index)
						time.Sleep(100 * time.Millisecond)
						return bound.Update(ctx, lockedHost)
					},
				)
			}(index, ids)
		}
		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}
	})
}

func createInstance(
	t *testing.T,
	store componentstore.ComponentInstanceStore,
	instance *model.ComponentInstance,
) *model.ComponentInstance {
	t.Helper()
	require.NoError(t, store.Create(context.Background(), instance))
	return instance
}

func updateRequest(componentID, displayName, targetID string) *pb.UpdateInstanceRequest {
	return &pb.UpdateInstanceRequest{
		ComponentId: componentID,
		DisplayName: displayName,
		Dependencies: []*pb.ComponentDependency{{
			ComponentId:  targetID,
			ComponentRef: targetID,
			IsRequired:   true,
		}},
	}
}

func mustDependencies(t *testing.T, componentIDs ...string) model.JSON {
	t.Helper()
	dependencies := make([]model.ComponentDependency, 0, len(componentIDs))
	for _, componentID := range componentIDs {
		dependencies = append(dependencies, model.ComponentDependency{ComponentID: componentID})
	}
	content, err := json.Marshal(dependencies)
	require.NoError(t, err)
	return content
}

func assertInstanceState(
	t *testing.T,
	store componentstore.ComponentInstanceStore,
	id uint64,
	displayName string,
	dependencyCount int,
) {
	t.Helper()
	instance, err := store.Get(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, displayName, instance.DisplayName)
	dependencies, err := instance.GetDependencies()
	require.NoError(t, err)
	require.Len(t, dependencies, dependencyCount)
}

func assertSharedRefs(
	t *testing.T,
	store componentstore.ComponentInstanceStore,
	id uint64,
	expected model.StringSlice,
) {
	t.Helper()
	instance, err := store.Get(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, expected, instance.SharedRefs)
}
