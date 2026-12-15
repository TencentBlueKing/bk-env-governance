// Package member provides package functionality.
package member

import (
	"context"
	"fmt"

	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// fakeComponentStore implements componentstore.ComponentInstanceStore for member package tests.
// GetByComponentID is configurable; other methods are no-op stubs.
type fakeComponentStore struct {
	byID  map[string]*model.ComponentInstance
	getFn func(ctx context.Context, componentID string) (*model.ComponentInstance, error)
}

func newFakeComponentStore() *fakeComponentStore {
	return &fakeComponentStore{byID: make(map[string]*model.ComponentInstance)}
}

func (m *fakeComponentStore) seed(inst *model.ComponentInstance) {
	m.byID[inst.ComponentID] = inst
}

func (m *fakeComponentStore) GetByComponentID(
	ctx context.Context,
	componentID string,
) (*model.ComponentInstance, error) {
	if m.getFn != nil {
		return m.getFn(ctx, componentID)
	}
	inst, ok := m.byID[componentID]
	if !ok {
		return nil, nil
	}
	return inst, nil
}

func (m *fakeComponentStore) Create(_ context.Context, inst *model.ComponentInstance) error {
	m.byID[inst.ComponentID] = inst
	return nil
}
func (m *fakeComponentStore) Get(_ context.Context, _ uint64) (*model.ComponentInstance, error) {
	return nil, nil
}
func (m *fakeComponentStore) Update(_ context.Context, inst *model.ComponentInstance) error {
	if inst != nil {
		m.byID[inst.ComponentID] = inst
	}
	return nil
}
func (m *fakeComponentStore) Delete(_ context.Context, _ uint64) error { return nil }
func (m *fakeComponentStore) RestoreDeleted(_ context.Context, _ *model.ComponentInstance) error {
	return nil
}
func (m *fakeComponentStore) List(
	_ context.Context,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *fakeComponentStore) ListBySpace(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *fakeComponentStore) ListByEnvironment(
	_ context.Context,
	_ uint64,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *fakeComponentStore) ListSpaceScoped(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *fakeComponentStore) ListByComponentIDs(
	_ context.Context,
	componentIDs []string,
) ([]*model.ComponentInstance, error) {
	idSet := make(map[string]bool, len(componentIDs))
	for _, id := range componentIDs {
		idSet[id] = true
	}
	var result []*model.ComponentInstance
	for _, inst := range m.byID {
		if idSet[inst.ComponentID] {
			result = append(result, inst)
		}
	}
	return result, nil
}
func (m *fakeComponentStore) UpdateStatus(_ context.Context, _ uint64, _ string) error { return nil }
func (m *fakeComponentStore) UpdateHealthStatus(_ context.Context, _ uint64, _, _ string) error {
	return nil
}
func (m *fakeComponentStore) UpdateOutputValues(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *fakeComponentStore) UpdateMetadata(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *fakeComponentStore) UpdateDependencies(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *fakeComponentStore) AddSharedRef(_ context.Context, _ uint64, _ uint64) error    { return nil }
func (m *fakeComponentStore) RemoveSharedRef(_ context.Context, _ uint64, _ uint64) error { return nil }
func (m *fakeComponentStore) Exists(_ context.Context, _ string) (bool, error)            { return false, nil }
func (m *fakeComponentStore) ExistsSpaceScopedName(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
func (m *fakeComponentStore) CountBySpace(_ context.Context, _ string) (int64, error) { return 0, nil }
func (m *fakeComponentStore) CountByEnvironment(_ context.Context, _ uint64) (int64, error) {
	return 0, nil
}
func (m *fakeComponentStore) CountByTemplate(_ context.Context, _ string) (int64, error) {
	return 0, nil
}
func (m *fakeComponentStore) ListByStatus(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *fakeComponentStore) ListByHealthStatus(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *fakeComponentStore) BatchUpdateStatus(_ context.Context, _ []uint64, _ string) error {
	return nil
}
func (m *fakeComponentStore) ListDerivedInstances(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *fakeComponentStore) ListDerivableComponents(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *fakeComponentStore) UpdateDerivation(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *fakeComponentStore) AddDerivedInstance(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *fakeComponentStore) RemoveDerivedInstance(_ context.Context, _ uint64, _ string) error {
	return nil
}
func (m *fakeComponentStore) CountDerivedInstances(_ context.Context, _ string) (int64, error) {
	return 0, nil
}
func (m *fakeComponentStore) GetByComponentRef(
	_ context.Context,
	_ uint64,
	_ string,
) (*model.ComponentInstance, error) {
	return nil, nil
}
func (m *fakeComponentStore) ListComponentRefsByEnvironment(_ context.Context, _ uint64) ([]string, error) {
	return nil, nil
}
func (m *fakeComponentStore) UpdateExternalInfo(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *fakeComponentStore) ListPendingChangesByEnvironment(
	_ context.Context,
	_ uint64,
) ([]*model.ComponentInstance, error) {
	return nil, nil
}
func (m *fakeComponentStore) ListPendingChangesBySpace(
	_ context.Context,
	_ string,
) ([]*model.ComponentInstance, error) {
	return nil, nil
}
func (m *fakeComponentStore) CountPendingChangesByEnvironment(_ context.Context, _ uint64) (int64, error) {
	return 0, nil
}
func (m *fakeComponentStore) ClearPendingChanges(_ context.Context, _ uint64, _ []string) error {
	return nil
}
func (m *fakeComponentStore) MarkForRemoval(_ context.Context, _ uint64, _ string) error { return nil }
func (m *fakeComponentStore) UpdateDesiredConfig(_ context.Context, _ uint64, _ model.JSON, _, _ string) error {
	return nil
}
func (m *fakeComponentStore) DeletePendingAddComponents(_ context.Context, _ uint64, _ []string) error {
	return nil
}

// errOnGetComponentStore returns an error from GetByComponentID (covers checkPermission component branch).
type errOnGetComponentStore struct {
	*fakeComponentStore
}

func (e *errOnGetComponentStore) GetByComponentID(
	ctx context.Context,
	componentID string,
) (*model.ComponentInstance, error) {
	_ = ctx
	_ = componentID
	return nil, fmt.Errorf("store down")
}
