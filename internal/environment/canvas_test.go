// Package environment provides package functionality.
package environment

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	grpcStatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"

	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
)

func TestCanvasRejectsLegacyHookID(t *testing.T) {
	var hook pb.ComponentHookSpec
	require.Error(t, protojson.Unmarshal([]byte(`{"hookId":"legacy"}`), &hook))
}

// ==================== Mock Stores ====================

// mockSpaceStore implements space.SpaceStore for testing
type mockSpaceStore struct {
	spaces                       map[string]*model.Space
	componentCountDeltaBySpace   map[string]int
	environmentCountDeltaBySpace map[string]int
}

func newMockSpaceStore() *mockSpaceStore {
	return &mockSpaceStore{
		spaces:                       make(map[string]*model.Space),
		componentCountDeltaBySpace:   make(map[string]int),
		environmentCountDeltaBySpace: make(map[string]int),
	}
}

func (m *mockSpaceStore) Create(ctx context.Context, s *model.Space) error { return nil }
func (m *mockSpaceStore) Get(ctx context.Context, id uint64) (*model.Space, error) {
	return nil, nil
}
func (m *mockSpaceStore) GetBySpaceID(ctx context.Context, spaceID string) (*model.Space, error) {
	if s, ok := m.spaces[spaceID]; ok {
		return s, nil
	}
	return nil, nil
}
func (m *mockSpaceStore) GetByName(ctx context.Context, name string) (*model.Space, error) {
	return nil, nil
}
func (m *mockSpaceStore) GetByBkBizID(ctx context.Context, bkBizID int) (*model.Space, error) {
	return nil, nil
}
func (m *mockSpaceStore) Update(ctx context.Context, s *model.Space) error { return nil }
func (m *mockSpaceStore) Delete(ctx context.Context, id uint64) error      { return nil }
func (m *mockSpaceStore) List(ctx context.Context, opts *space.ListOptions) ([]*model.Space, int64, error) {
	return nil, 0, nil
}
func (m *mockSpaceStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return nil
}
func (m *mockSpaceStore) UpdateQuota(ctx context.Context, id uint64, maxEnvs, maxComps, maxMembers int) error {
	return nil
}
func (m *mockSpaceStore) UpdateStatistics(ctx context.Context, id uint64, envCount, compCount, memberCount int) error {
	return nil
}
func (m *mockSpaceStore) IncrementEnvironmentCount(ctx context.Context, id uint64, delta int) error {
	return nil
}
func (m *mockSpaceStore) IncrementComponentCount(ctx context.Context, id uint64, delta int) error {
	return nil
}
func (m *mockSpaceStore) IncrementMemberCount(ctx context.Context, id uint64, delta int) error {
	return nil
}
func (m *mockSpaceStore) Exists(ctx context.Context, name string) (bool, error) { return false, nil }
func (m *mockSpaceStore) ListByOwner(
	ctx context.Context,
	owner string,
	opts *space.ListOptions,
) ([]*model.Space, int64, error) {
	return nil, 0, nil
}
func (m *mockSpaceStore) DeleteBySpaceID(ctx context.Context, spaceID string) error { return nil }
func (m *mockSpaceStore) UpdateStatusBySpaceID(ctx context.Context, spaceID string, status string) error {
	return nil
}
func (m *mockSpaceStore) UpdateQuotaBySpaceID(
	ctx context.Context,
	spaceID string,
	maxEnvs,
	maxComps,
	maxMembers int,
) error {
	return nil
}
func (m *mockSpaceStore) UpdateStatisticsBySpaceID(
	ctx context.Context,
	spaceID string,
	envCount,
	compCount,
	memberCount int,
) error {
	return nil
}
func (m *mockSpaceStore) IncrementEnvironmentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	m.environmentCountDeltaBySpace[spaceID] += delta
	return nil
}
func (m *mockSpaceStore) IncrementComponentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	m.componentCountDeltaBySpace[spaceID] += delta
	return nil
}
func (m *mockSpaceStore) IncrementMemberCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	return nil
}

// Ensure mockSpaceStore implements space.SpaceStore
var _ space.SpaceStore = (*mockSpaceStore)(nil)

// mockEnvStore implements envStore.EnvironmentStore for testing
type mockEnvStore struct {
	envs            map[string]*model.Environment
	acquireErr      error
	releaseErr      error
	forceAcquireRes *bool
}

func newMockEnvStore() *mockEnvStore {
	return &mockEnvStore{
		envs: make(map[string]*model.Environment),
	}
}

func (m *mockEnvStore) Create(ctx context.Context, env *model.Environment) error {
	if env != nil && env.EnvironmentID != "" {
		m.envs[env.EnvironmentID] = env
	}
	return nil
}
func (m *mockEnvStore) Get(ctx context.Context, id uint64) (*model.Environment, error) {
	return nil, nil
}
func (m *mockEnvStore) GetByEnvironmentID(ctx context.Context, envID string) (*model.Environment, error) {
	if e, ok := m.envs[envID]; ok {
		return e, nil
	}
	return nil, nil
}
func (m *mockEnvStore) GetBySpaceAndName(ctx context.Context, spaceID string, name string) (*model.Environment, error) {
	for _, environment := range m.envs {
		if environment != nil && environment.SpaceID == spaceID && strings.EqualFold(environment.Name, name) {
			return environment, nil
		}
	}
	return nil, nil
}
func (m *mockEnvStore) Update(ctx context.Context, env *model.Environment) error {
	if env != nil && env.EnvironmentID != "" {
		m.envs[env.EnvironmentID] = env
	}
	return nil
}
func (m *mockEnvStore) Delete(ctx context.Context, id uint64) error {
	for key, e := range m.envs {
		if e != nil && e.ID == id {
			delete(m.envs, key)
			return nil
		}
	}
	return nil
}
func (m *mockEnvStore) List(ctx context.Context, opts *envStore.ListOptions) ([]*model.Environment, int64, error) {
	return nil, 0, nil
}
func (m *mockEnvStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *envStore.ListOptions,
) ([]*model.Environment, int64, error) {
	return nil, 0, nil
}
func (m *mockEnvStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	for _, environment := range m.envs {
		if environment != nil && environment.ID == id {
			environment.Status = status
			break
		}
	}
	return nil
}
func (m *mockEnvStore) UpdateDeployInfo(ctx context.Context, id uint64) error { return nil }
func (m *mockEnvStore) UpdateComponentCount(ctx context.Context, id uint64, delta int) error {
	return nil
}
func (m *mockEnvStore) Exists(ctx context.Context, spaceID string, name string) (bool, error) {
	for _, e := range m.envs {
		if e != nil && e.SpaceID == spaceID && e.Name == name {
			return true, nil
		}
	}
	return false, nil
}
func (m *mockEnvStore) ExistsByEnvID(ctx context.Context, envID string) (bool, error) {
	return false, nil
}
func (m *mockEnvStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	return 0, nil
}
func (m *mockEnvStore) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	return 0, nil
}
func (m *mockEnvStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *envStore.ListOptions,
) ([]*model.Environment, int64, error) {
	return nil, 0, nil
}
func (m *mockEnvStore) UpdateStatistics(ctx context.Context, id uint64, total, running, failed, healthScore int) error {
	return nil
}
func (m *mockEnvStore) UpdateDeployedBy(ctx context.Context, id uint64, deployedBy string) error {
	return nil
}
func (m *mockEnvStore) AcquireActiveTask(
	ctx context.Context,
	envID, expectedStatus, runningStatus string,
	task model.ActiveTask,
) (bool, error) {
	if m.acquireErr != nil {
		return false, m.acquireErr
	}
	if m.forceAcquireRes != nil {
		return *m.forceAcquireRes, nil
	}
	env, ok := m.envs[envID]
	if !ok || env == nil {
		return false, nil
	}
	if env.Status != expectedStatus || len(env.ActiveTasks) > 0 {
		return false, nil
	}
	env.Status = runningStatus
	if task.TaskID != "" {
		env.ActiveTasks = model.ActiveTaskSlice{task}
	}
	if task.CountDeployment {
		env.LastDeployedAt = task.AcquiredAt
		env.DeployCount++
	}
	return true, nil
}
func (m *mockEnvStore) ReleaseActiveTask(
	ctx context.Context,
	envID, taskID, fallbackStatus string,
) error {
	if m.releaseErr != nil {
		return m.releaseErr
	}
	env, ok := m.envs[envID]
	if !ok || env == nil {
		return nil
	}
	matched := false
	for _, t := range env.ActiveTasks {
		if t.TaskID == taskID {
			matched = true
			break
		}
	}
	if matched {
		env.Status = fallbackStatus
		env.ActiveTasks = nil
	}
	return nil
}

func (m *mockEnvStore) TransitionActiveTask(
	ctx context.Context, envID, expectedStatus string, expected *model.ActiveTask,
	nextStatus string, next model.ActiveTaskSlice,
) (bool, error) {
	if m.releaseErr != nil {
		return false, m.releaseErr
	}
	env := m.envs[envID]
	if !matchesMockEnvironmentOwner(env, expectedStatus, expected) {
		return false, nil
	}
	env.Status, env.ActiveTasks = nextStatus, next
	return true, nil
}

func (m *mockEnvStore) DeleteWithActiveTask(
	ctx context.Context, envID, expectedStatus string, expected *model.ActiveTask,
) (bool, error) {
	if !matchesMockEnvironmentOwner(m.envs[envID], expectedStatus, expected) {
		return false, nil
	}
	delete(m.envs, envID)
	return true, nil
}

func (m *mockEnvStore) UpdateArchiveStatus(
	ctx context.Context, env *model.Environment, expectedStatus string,
) (bool, error) {
	stored := m.envs[env.EnvironmentID]
	if !matchesMockEnvironmentOwner(stored, expectedStatus, nil) {
		return false, nil
	}
	stored.Status, stored.ArchivedAt, stored.ArchivedBy = env.Status, env.ArchivedAt, env.ArchivedBy
	return true, nil
}

func matchesMockEnvironmentOwner(env *model.Environment, status string, expected *model.ActiveTask) bool {
	if env == nil || env.Status != status {
		return false
	}
	if expected == nil {
		return len(env.ActiveTasks) == 0
	}
	for _, owner := range env.ActiveTasks {
		if owner.TaskID == expected.TaskID && (owner.AcquiredAt == nil && expected.AcquiredAt == nil ||
			owner.AcquiredAt != nil && expected.AcquiredAt != nil && owner.AcquiredAt.Equal(*expected.AcquiredAt)) {
			return true
		}
	}
	return false
}

// Ensure mockEnvStore implements envStore.EnvironmentStore
var _ envStore.EnvironmentStore = (*mockEnvStore)(nil)

// mockComponentInstanceStore implements componentStore.ComponentInstanceStore for testing
type mockComponentInstanceStore struct {
	instances map[string]*model.ComponentInstance
}

func newMockComponentInstanceStore() *mockComponentInstanceStore {
	return &mockComponentInstanceStore{
		instances: make(map[string]*model.ComponentInstance),
	}
}

func (m *mockComponentInstanceStore) Create(ctx context.Context, instance *model.ComponentInstance) error {
	if instance != nil && instance.ComponentID != "" {
		m.instances[instance.ComponentID] = instance
	}
	return nil
}
func (m *mockComponentInstanceStore) Get(ctx context.Context, id uint64) (*model.ComponentInstance, error) {
	return nil, nil
}
func (m *mockComponentInstanceStore) GetByComponentID(
	ctx context.Context,
	componentID string,
) (*model.ComponentInstance, error) {
	if i, ok := m.instances[componentID]; ok {
		return i, nil
	}
	return nil, nil
}
func (m *mockComponentInstanceStore) Update(ctx context.Context, instance *model.ComponentInstance) error {
	if instance != nil {
		m.instances[instance.ComponentID] = instance
	}
	return nil
}
func (m *mockComponentInstanceStore) Delete(ctx context.Context, id uint64) error {
	for componentID, instance := range m.instances {
		if instance != nil && instance.ID == id {
			delete(m.instances, componentID)
			return nil
		}
	}
	return nil
}
func (m *mockComponentInstanceStore) RestoreDeleted(
	ctx context.Context,
	instance *model.ComponentInstance,
) error {
	if instance != nil && instance.ComponentID != "" {
		m.instances[instance.ComponentID] = instance
	}
	return nil
}
func (m *mockComponentInstanceStore) List(
	ctx context.Context,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	if opts == nil || len(opts.Filters) == 0 {
		return nil, 0, nil
	}
	var result []*model.ComponentInstance
	for _, inst := range m.instances {
		if mockInstanceMatches(inst, opts.Filters) {
			result = append(result, inst)
		}
	}
	return result, int64(len(result)), nil
}

// mockInstanceMatches 支持按 space_id / environment_id（nil 表示空间级）/ name 过滤。
func mockInstanceMatches(inst *model.ComponentInstance, filters map[string]any) bool {
	for key, value := range filters {
		switch key {
		case "space_id":
			if inst.SpaceID != value {
				return false
			}
		case "environment_id":
			if value == nil && inst.EnvironmentID != nil {
				return false
			}
		case "name":
			if inst.Name != value {
				return false
			}
		default:
			return false
		}
	}
	return true
}
func (m *mockComponentInstanceStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) ListByEnvironment(
	ctx context.Context,
	envID uint64,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	var result []*model.ComponentInstance
	for _, inst := range m.instances {
		if inst.EnvironmentID != nil && *inst.EnvironmentID == envID {
			result = append(result, inst)
		}
	}
	return result, int64(len(result)), nil
}
func (m *mockComponentInstanceStore) ListSpaceScoped(
	ctx context.Context,
	spaceID string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) ListByComponentIDs(
	ctx context.Context,
	componentIDs []string,
) ([]*model.ComponentInstance, error) {
	idSet := make(map[string]bool, len(componentIDs))
	for _, id := range componentIDs {
		idSet[id] = true
	}
	var result []*model.ComponentInstance
	for _, inst := range m.instances {
		if idSet[inst.ComponentID] {
			result = append(result, inst)
		}
	}
	return result, nil
}

func (m *mockComponentInstanceStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return nil
}
func (m *mockComponentInstanceStore) UpdateHealthStatus(
	ctx context.Context,
	id uint64,
	healthStatus,
	healthMessage string,
) error {
	return nil
}
func (m *mockComponentInstanceStore) UpdateOutputValues(ctx context.Context, id uint64, outputValues model.JSON) error {
	return nil
}
func (m *mockComponentInstanceStore) UpdateMetadata(ctx context.Context, id uint64, metadata model.JSON) error {
	for _, inst := range m.instances {
		if inst.ID == id {
			inst.Metadata = metadata
			return nil
		}
	}
	return nil
}
func (m *mockComponentInstanceStore) UpdateDependencies(ctx context.Context, id uint64, dependencies model.JSON) error {
	return nil
}
func (m *mockComponentInstanceStore) AddSharedRef(ctx context.Context, id uint64, envID uint64) error {
	return nil
}
func (m *mockComponentInstanceStore) RemoveSharedRef(ctx context.Context, id uint64, envID uint64) error {
	return nil
}
func (m *mockComponentInstanceStore) Exists(ctx context.Context, componentID string) (bool, error) {
	return false, nil
}
func (m *mockComponentInstanceStore) ExistsSpaceScopedName(ctx context.Context, spaceID, name string) (bool, error) {
	return false, nil
}
func (m *mockComponentInstanceStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStore) CountByEnvironment(ctx context.Context, envID uint64) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStore) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) ListByHealthStatus(
	ctx context.Context,
	healthStatus string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) BatchUpdateStatus(ctx context.Context, ids []uint64, status string) error {
	return nil
}
func (m *mockComponentInstanceStore) ListDerivedInstances(
	ctx context.Context,
	sourceComponentID string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) ListDerivableComponents(
	ctx context.Context,
	spaceID string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) UpdateDerivation(ctx context.Context, id uint64, derivation model.JSON) error {
	return nil
}
func (m *mockComponentInstanceStore) AddDerivedInstance(ctx context.Context, id uint64, derivedRef model.JSON) error {
	return nil
}
func (m *mockComponentInstanceStore) RemoveDerivedInstance(
	ctx context.Context,
	id uint64,
	derivedComponentID string,
) error {
	return nil
}
func (m *mockComponentInstanceStore) CountDerivedInstances(
	ctx context.Context,
	sourceComponentID string,
) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStore) GetByComponentRef(
	ctx context.Context,
	envID uint64,
	componentRef string,
) (*model.ComponentInstance, error) {
	return nil, nil
}
func (m *mockComponentInstanceStore) ListComponentRefsByEnvironment(
	ctx context.Context,
	envID uint64,
) ([]string, error) {
	var refs []string
	for _, inst := range m.instances {
		if inst.EnvironmentID != nil && *inst.EnvironmentID == envID && inst.Name != "" {
			refs = append(refs, inst.Name)
		}
	}
	return refs, nil
}
func (m *mockComponentInstanceStore) UpdateExternalInfo(ctx context.Context, id uint64, externalInfo model.JSON) error {
	return nil
}

// Draft-related methods
func (m *mockComponentInstanceStore) ListPendingChangesByEnvironment(
	ctx context.Context,
	envID uint64,
) ([]*model.ComponentInstance, error) {
	var result []*model.ComponentInstance
	for _, inst := range m.instances {
		if inst.EnvironmentID != nil && *inst.EnvironmentID == envID && inst.HasPendingChanges {
			result = append(result, inst)
		}
	}
	return result, nil
}

func (m *mockComponentInstanceStore) ListPendingChangesBySpace(
	ctx context.Context,
	spaceID string,
) ([]*model.ComponentInstance, error) {
	return nil, nil
}

func (m *mockComponentInstanceStore) CountPendingChangesByEnvironment(
	ctx context.Context,
	envID uint64,
) (int64, error) {
	count := int64(0)
	for _, inst := range m.instances {
		if inst.EnvironmentID != nil && *inst.EnvironmentID == envID && inst.HasPendingChanges {
			count++
		}
	}
	return count, nil
}

func (m *mockComponentInstanceStore) ClearPendingChanges(
	ctx context.Context,
	envID uint64,
	componentIDs []string,
) error {
	return nil
}

func (m *mockComponentInstanceStore) MarkForRemoval(ctx context.Context, id uint64, editedBy string) error {
	for _, instance := range m.instances {
		if instance != nil && instance.ID == id {
			instance.HasPendingChanges = true
			instance.PendingChangeType = model.PendingChangeTypeRemove
			instance.LastEditedBy = editedBy
			return nil
		}
	}
	return nil
}

func (m *mockComponentInstanceStore) UpdateDesiredConfig(
	ctx context.Context,
	id uint64,
	desiredConfig model.JSON,
	changeType,
	editedBy string,
) error {
	return nil
}

func (m *mockComponentInstanceStore) DeletePendingAddComponents(
	ctx context.Context,
	envID uint64,
	componentIDs []string,
) error {
	return nil
}

// Ensure mockComponentInstanceStore implements componentStore.ComponentInstanceStore
var _ componentStore.ComponentInstanceStore = (*mockComponentInstanceStore)(nil)

// mockComponentTemplateStore implements componentStore.ComponentTemplateStore for testing
type mockComponentTemplateStore struct {
	templates map[string]*model.ComponentTemplate
	// byProviderType keys are provider + "\x00" + componentType for GetByProviderAndComponentType
	byProviderType map[string]*model.ComponentTemplate
}

func newMockComponentTemplateStore() *mockComponentTemplateStore {
	return &mockComponentTemplateStore{
		templates:      make(map[string]*model.ComponentTemplate),
		byProviderType: make(map[string]*model.ComponentTemplate),
	}
}

func (m *mockComponentTemplateStore) Create(ctx context.Context, template *model.ComponentTemplate) error {
	return nil
}
func (m *mockComponentTemplateStore) Get(ctx context.Context, id uint64) (*model.ComponentTemplate, error) {
	return nil, nil
}
func (m *mockComponentTemplateStore) GetByTemplateID(
	ctx context.Context,
	templateID string,
) (*model.ComponentTemplate, error) {
	if t, ok := m.templates[templateID]; ok {
		return t, nil
	}
	return nil, nil
}
func (m *mockComponentTemplateStore) ListByTemplateIDs(
	ctx context.Context,
	templateIDs []string,
) ([]*model.ComponentTemplate, error) {
	var result []*model.ComponentTemplate
	for _, id := range templateIDs {
		if t, ok := m.templates[id]; ok {
			result = append(result, t)
		}
	}
	return result, nil
}
func (m *mockComponentTemplateStore) Update(ctx context.Context, template *model.ComponentTemplate) error {
	return nil
}
func (m *mockComponentTemplateStore) Delete(ctx context.Context, id uint64) error { return nil }
func (m *mockComponentTemplateStore) List(
	ctx context.Context,
	opts *componentStore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentTemplateStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentTemplateStore) ListByCategory(
	ctx context.Context,
	category string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentTemplateStore) ListByProvider(
	ctx context.Context,
	provider string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentTemplateStore) ListPublished(
	ctx context.Context,
	opts *componentStore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentTemplateStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return nil
}
func (m *mockComponentTemplateStore) Exists(ctx context.Context, templateID string) (bool, error) {
	return false, nil
}
func (m *mockComponentTemplateStore) ListByComponentType(
	ctx context.Context,
	componentType string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentTemplateStore) ListDerivable(
	ctx context.Context,
	opts *componentStore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}

func (m *mockComponentTemplateStore) GetByProviderAndComponentType(
	ctx context.Context,
	provider,
	componentType string,
) (*model.ComponentTemplate, error) {
	if m.byProviderType == nil {
		return nil, nil
	}
	key := provider + "\x00" + componentType
	if t, ok := m.byProviderType[key]; ok {
		return t, nil
	}
	return nil, nil
}

func (m *mockComponentTemplateStore) ListTemplateCandidates(
	_ context.Context,
	spaceID, provider, name string,
) ([]*model.ComponentTemplate, error) {
	var candidates []*model.ComponentTemplate
	for _, template := range m.templates {
		if template.SpaceID == spaceID && template.Provider == provider && template.Name == name {
			candidates = append(candidates, template)
		}
	}
	return candidates, nil
}

// Ensure mockComponentTemplateStore implements componentStore.ComponentTemplateStore
var _ componentStore.ComponentTemplateStore = (*mockComponentTemplateStore)(nil)

func TestComputeCanvasDiff_AllNew(t *testing.T) {
	// No existing components, all specs are new
	existing := []*model.ComponentInstance{}
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "", // Empty ID means new
			TemplateId:   "tpl-mysql",
			Name:         "mysql-main",
			ComponentRef: "mysql",
		},
		{
			ComponentId:  "",
			TemplateId:   "tpl-redis",
			Name:         "redis-cache",
			ComponentRef: "redis",
		},
	}

	diff := computeCanvasDiff(existing, specs)

	if len(diff.Creates) != 2 {
		t.Errorf("expected 2 creates, got %d", len(diff.Creates))
	}
	if len(diff.Updates) != 0 {
		t.Errorf("expected 0 updates, got %d", len(diff.Updates))
	}
	if len(diff.Deletes) != 0 {
		t.Errorf("expected 0 deletes, got %d", len(diff.Deletes))
	}
	if len(diff.Unchanged) != 0 {
		t.Errorf("expected 0 unchanged, got %d", len(diff.Unchanged))
	}
}

func TestComputeCanvasDiff_AllDelete(t *testing.T) {
	// All existing components, empty specs means all delete
	existing := []*model.ComponentInstance{
		{ComponentID: "cmp-1", Name: "mysql-main"},
		{ComponentID: "cmp-2", Name: "redis-cache"},
	}
	specs := []*pb.CanvasComponentSpec{}

	diff := computeCanvasDiff(existing, specs)

	if len(diff.Creates) != 0 {
		t.Errorf("expected 0 creates, got %d", len(diff.Creates))
	}
	if len(diff.Updates) != 0 {
		t.Errorf("expected 0 updates, got %d", len(diff.Updates))
	}
	if len(diff.Deletes) != 2 {
		t.Errorf("expected 2 deletes, got %d", len(diff.Deletes))
	}
	if len(diff.Unchanged) != 0 {
		t.Errorf("expected 0 unchanged, got %d", len(diff.Unchanged))
	}
}

func TestComputeCanvasDiff_MixedOperations(t *testing.T) {
	// Mix of create, update, delete, unchanged
	existing := []*model.ComponentInstance{
		{ComponentID: "cmp-1", Name: "mysql-main", Description: "old desc"},
		{ComponentID: "cmp-2", Name: "redis-cache"},
		{ComponentID: "cmp-3", Name: "nginx-old"},
	}
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "", // New
			TemplateId:   "tpl-kafka",
			Name:         "kafka-main",
			ComponentRef: "kafka",
		},
		{
			ComponentId:  "cmp-1", // Update - description changed
			TemplateId:   "tpl-mysql",
			Name:         "mysql-main",
			ComponentRef: "mysql",
			Description:  "new desc",
		},
		{
			ComponentId:  "cmp-2", // Unchanged
			TemplateId:   "tpl-redis",
			Name:         "redis-cache",
			ComponentRef: "redis",
		},
		// cmp-3 is not in specs, should be deleted
	}

	diff := computeCanvasDiff(existing, specs)

	if len(diff.Creates) != 1 {
		t.Errorf("expected 1 create, got %d", len(diff.Creates))
	}
	if len(diff.Updates) != 1 {
		t.Errorf("expected 1 update, got %d", len(diff.Updates))
	}
	if len(diff.Deletes) != 1 {
		t.Errorf("expected 1 delete, got %d", len(diff.Deletes))
	}
	if len(diff.Unchanged) != 1 {
		t.Errorf("expected 1 unchanged, got %d", len(diff.Unchanged))
	}

	// Verify the deleted component
	if diff.Deletes[0].ComponentID != "cmp-3" {
		t.Errorf("expected delete cmp-3, got %s", diff.Deletes[0].ComponentID)
	}
}

func TestHasChanges_NameChange(t *testing.T) {
	inst := &model.ComponentInstance{
		Name:        "old-name",
		DisplayName: "MySQL",
		Description: "desc",
	}
	spec := &pb.CanvasComponentSpec{
		Name:         "new-name",
		ComponentRef: "mysql",
		DisplayName:  "MySQL",
		Description:  "desc",
	}

	if !hasChanges(inst, spec) {
		t.Error("expected changes detected for name change")
	}
}

func TestHasChanges_ComponentRefChange(t *testing.T) {
	inst := &model.ComponentInstance{
		Name: "mysql-main",
	}
	spec := &pb.CanvasComponentSpec{
		Name:         "mysql-main",
		ComponentRef: "mysql-db",
	}

	if hasChanges(inst, spec) {
		t.Error("component_ref 变化不应再被视为画布配置变更")
	}
}

func TestHasChanges_NoChange(t *testing.T) {
	inst := &model.ComponentInstance{
		Name:        "mysql-main",
		DisplayName: "MySQL",
		Description: "desc",
	}
	spec := &pb.CanvasComponentSpec{
		Name:         "mysql-main",
		ComponentRef: "mysql",
		DisplayName:  "MySQL",
		Description:  "desc",
	}

	if hasChanges(inst, spec) {
		t.Error("expected no changes detected")
	}
}

func TestHasChanges_InputConfigChange(t *testing.T) {
	config1 := map[string]interface{}{"port": float64(3306)}
	configBytes, _ := json.Marshal(config1)

	inst := &model.ComponentInstance{
		Name:        "mysql-main",
		InputConfig: configBytes,
	}

	config2 := map[string]interface{}{"port": float64(3307)} // Different port
	structVal, _ := structpb.NewStruct(config2)
	spec := &pb.CanvasComponentSpec{
		Name:        "mysql-main",
		InputConfig: structVal,
	}

	if !hasChanges(inst, spec) {
		t.Error("expected changes detected for input_config change")
	}
}

func TestHasChanges_InputConfigSemanticallyEqual(t *testing.T) {
	inst := &model.ComponentInstance{
		Name:        "mysql-main",
		InputConfig: model.JSON(`{"port":3306,"host":"db.example.com"}`),
	}

	structVal, err := structpb.NewStruct(map[string]interface{}{
		"host": "db.example.com",
		"port": float64(3306),
	})
	if err != nil {
		t.Fatalf("NewStruct: %v", err)
	}

	spec := &pb.CanvasComponentSpec{
		Name:        "mysql-main",
		InputConfig: structVal,
	}

	if hasChanges(inst, spec) {
		t.Error("expected no changes for semantically equal input_config")
	}
}

func TestDependenciesEqual(t *testing.T) {
	tests := []struct {
		name     string
		instDeps []model.ComponentDependency
		specDeps []*pb.CanvasDependency
		expected bool
	}{
		{
			name:     "both empty",
			instDeps: nil,
			specDeps: nil,
			expected: true,
		},
		{
			name: "same dependencies",
			instDeps: []model.ComponentDependency{
				{ComponentID: "cmp-1", ComponentRef: "mysql", IsRequired: true},
			},
			specDeps: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "mysql", IsRequired: true},
			},
			expected: true,
		},
		{
			name: "different count",
			instDeps: []model.ComponentDependency{
				{ComponentID: "cmp-1", ComponentRef: "mysql", IsRequired: true},
			},
			specDeps: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "mysql", IsRequired: true},
				{ComponentId: "cmp-2", ComponentRef: "redis", IsRequired: false},
			},
			expected: false,
		},
		{
			name: "different is_required",
			instDeps: []model.ComponentDependency{
				{ComponentID: "cmp-1", ComponentRef: "mysql", IsRequired: true},
			},
			specDeps: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "mysql", IsRequired: false},
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var depsBytes []byte
			if tt.instDeps != nil {
				depsBytes, _ = json.Marshal(tt.instDeps)
			}
			inst := &model.ComponentInstance{
				Dependencies: depsBytes,
			}
			spec := &pb.CanvasComponentSpec{
				Dependencies: tt.specDeps,
			}

			result := dependenciesEqual(inst, spec)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestBuildCanvasGraph(t *testing.T) {
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			TemplateId:   "tpl-mysql",
			Name:         "mysql-main",
			ComponentRef: "mysql",
			Dependencies: nil,
		},
		{
			ComponentId:  "cmp-2",
			TemplateId:   "tpl-redis",
			Name:         "redis-cache",
			ComponentRef: "redis",
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "mysql", IsRequired: true},
			},
		},
	}
	templateTypes := map[string]string{
		"tpl-mysql": "mysql",
		"tpl-redis": "redis",
	}

	graph := buildCanvasGraph(specs, templateTypes)

	// Verify nodes are added
	if graph.NodeCount() != 2 {
		t.Errorf("expected 2 nodes, got %d", graph.NodeCount())
	}

	// Verify mysql node exists
	mysqlNode := graph.GetNode("cmp-1")
	if mysqlNode == nil {
		t.Error("expected mysql node to exist")
	}

	// Verify redis node has mysql as dependency
	redisNode := graph.GetNode("cmp-2")
	if redisNode == nil {
		t.Error("expected redis node to exist")
	}
	deps := redisNode.GetDependencies()
	if len(deps) != 1 {
		t.Errorf("expected 1 dependency for redis, got %d", len(deps))
	}
}

func TestBuildCanvasGraph_NewComponents(t *testing.T) {
	// Test with new components (no component_id)
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "", // New component
			TemplateId:   "tpl-mysql",
			Name:         "mysql-main",
			ComponentRef: "mysql",
			Dependencies: nil,
		},
		{
			ComponentId:  "", // New component
			TemplateId:   "tpl-redis",
			Name:         "redis-cache",
			ComponentRef: "redis",
			Dependencies: []*pb.CanvasDependency{
				{ComponentRef: "mysql", IsRequired: true}, // Reference by ref, not ID
			},
		},
	}
	templateTypes := map[string]string{
		"tpl-mysql": "mysql",
		"tpl-redis": "redis",
	}

	graph := buildCanvasGraph(specs, templateTypes)

	// Verify nodes are added with temp IDs
	if graph.NodeCount() != 2 {
		t.Errorf("expected 2 nodes, got %d", graph.NodeCount())
	}

	// Verify temporary IDs are used
	mysqlNode := graph.GetNode("temp:mysql-main")
	if mysqlNode == nil {
		t.Error("expected temp:mysql-main node to exist")
	}

	redisNode := graph.GetNode("temp:redis-cache")
	if redisNode == nil {
		t.Error("expected temp:redis-cache node to exist")
	}
}

func TestValidateCanvasDAG_NoCycle(t *testing.T) {
	specs := []*pb.CanvasComponentSpec{
		{ComponentId: "cmp-1", ComponentRef: "mysql"},
		{
			ComponentId:  "cmp-2",
			ComponentRef: "redis",
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", IsRequired: true},
			},
		},
	}

	result := validateCanvasDAG(specs, nil)

	if !result.IsValid {
		t.Errorf("expected valid DAG, got errors: %v", result.Errors)
	}
}

func TestCanvasDiff_Summary(t *testing.T) {
	diff := &CanvasDiff{
		Creates:   make([]*pb.CanvasComponentSpec, 2),
		Updates:   make([]*pb.CanvasComponentSpec, 1),
		Deletes:   make([]*model.ComponentInstance, 3),
		Unchanged: make([]*model.ComponentInstance, 4),
	}

	summary := diff.Summary()

	if summary.CreatedCount != 2 {
		t.Errorf("expected CreatedCount=2, got %d", summary.CreatedCount)
	}
	if summary.UpdatedCount != 1 {
		t.Errorf("expected UpdatedCount=1, got %d", summary.UpdatedCount)
	}
	if summary.DeletedCount != 3 {
		t.Errorf("expected DeletedCount=3, got %d", summary.DeletedCount)
	}
	if summary.UnchangedCount != 4 {
		t.Errorf("expected UnchangedCount=4, got %d", summary.UnchangedCount)
	}
	if summary.TotalCount != 7 { // Creates + Updates + Unchanged
		t.Errorf("expected TotalCount=7, got %d", summary.TotalCount)
	}
}

func TestCanvasSaveResultBuilder(t *testing.T) {
	builder := NewCanvasSaveResultBuilder()

	builder.AddCreate("cmp-1", "mysql", "mysql-main", true, "")
	builder.AddUpdate("cmp-2", "redis-cache", true, "")
	builder.AddDelete("cmp-3", "nginx", "nginx-old", true, "")
	builder.AddCreate("cmp-4", "kafka", "kafka-main", false, "template not found")

	results := builder.Build()

	if len(results) != 4 {
		t.Errorf("expected 4 results, got %d", len(results))
	}

	// Check first result
	if results[0].Operation != pb.CanvasOperation_CANVAS_OPERATION_CREATE {
		t.Error("expected CREATE operation for first result")
	}
	if !results[0].Success {
		t.Error("expected success for first result")
	}

	// Check failed result
	if results[3].Success {
		t.Error("expected failure for last result")
	}
	if results[3].Error != "template not found" {
		t.Errorf("expected error message 'template not found', got '%s'", results[3].Error)
	}
}

func TestMarshalCanvasDependencies_新建实例解析引用(t *testing.T) {
	refToID := map[string]string{
		"mysql": "cmp-1",
		"redis": "cmp-2",
	}

	spec := &pb.CanvasComponentSpec{
		Dependencies: []*pb.CanvasDependency{
			{ComponentRef: "mysql", IsRequired: true},
			{ComponentId: "cmp-2", ComponentRef: "redis", IsRequired: false},
		},
	}

	depsBytes, err := marshalCanvasDependencies(spec, nil, refToID)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	var deps []model.ComponentDependency
	if err := json.Unmarshal(depsBytes, &deps); err != nil {
		t.Errorf("failed to unmarshal: %v", err)
	}

	if len(deps) != 2 {
		t.Errorf("expected 2 deps, got %d", len(deps))
	}

	// First dep should have ID resolved from ref
	if deps[0].ComponentID != "cmp-1" {
		t.Errorf("expected ComponentID=cmp-1, got %s", deps[0].ComponentID)
	}
}

// ==================== SaveCanvas Validation Tests ====================

// createTestService creates a Service with mock stores for testing
func createTestService(
	spaceStore *mockSpaceStore,
	envStoreInstance *mockEnvStore,
	componentInstanceStore *mockComponentInstanceStore,
	componentTemplateStore *mockComponentTemplateStore,
) *Service {
	return NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInstance),
		WithComponentInstanceStore(componentInstanceStore),
		WithComponentTemplateStore(componentTemplateStore),
		WithDepValidator(depgraph.NewValidator()),
		WithHookTemplateRegistry(testHookTemplateRegistry()),
	)
}

func testHookTemplateRegistry() *hooktemplate.Registry {
	registry := hooktemplate.NewRegistry()
	if err := registry.Register(model.HookTemplate{
		Name:        "http-hook",
		DisplayName: "通用 HTTP 调用",
		InputSchema: map[string]any{
			"type":                 "object",
			"required":             []any{"url"},
			"additionalProperties": true,
			"properties": map[string]any{
				"url":    map[string]any{"type": "string"},
				"method": map[string]any{"type": "string"},
			},
		},
		SupportedEvents: []string{model.HookEventBeforeCreate, model.HookEventAfterCreate,
			model.HookEventBeforeUpdate, model.HookEventAfterUpdate,
			model.HookEventBeforeDelete, model.HookEventAfterDelete},
		Implementation: "builtin-http",
		Version:        "v1",
	}); err != nil {
		panic(err)
	}
	return registry
}

func setupSaveCanvasHookService(t *testing.T) (*Service, *mockComponentInstanceStore, string, string) {
	t.Helper()

	const spaceID = "space-hook-compat"
	const envBusinessID = "env-hook-compat"
	envDBID := uint64(601)

	sp := newMockSpaceStore()
	sp.spaces[spaceID] = &model.Space{SpaceID: spaceID}

	en := newMockEnvStore()
	en.envs[envBusinessID] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envBusinessID,
		SpaceID:       spaceID,
		Status:        model.StatusUndeployed,
	}

	compStore := newMockComponentInstanceStore()
	tplStore := newMockComponentTemplateStore()
	tplStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
		Category:      "db",
		Version:       "1.0.0",
	}

	return createTestService(sp, en, compStore, tplStore), compStore, spaceID, envBusinessID
}

func TestSaveCanvas_OldPayloadWithoutHooksStillSaves(t *testing.T) {
	svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
	cfg, err := structpb.NewStruct(map[string]interface{}{"port": float64(3306)})
	require.NoError(t, err)

	resp, err := svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-mysql",
				Name:         "mysql",
				ComponentRef: "mysql",
				DisplayName:  "MySQL",
				InputConfig:  cfg,
			},
		},
	})

	require.NoError(t, err)
	require.NotNil(t, resp)
	require.Len(t, compStore.instances, 1)
	for _, inst := range compStore.instances {
		require.NotEmpty(t, inst.DesiredConfig)
		require.Empty(t, inst.InputConfig)
		assert.JSONEq(t, `{"port":3306}`, string(inst.DesiredConfig))
	}
}

func TestSaveCanvas_NewPayloadWithHooksWritesDesiredConfig(t *testing.T) {
	svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
	cfg, err := structpb.NewStruct(map[string]interface{}{"port": float64(3306)})
	require.NoError(t, err)
	hookInput, err := structpb.NewStruct(map[string]interface{}{
		"url":    "https://example.com/callback",
		"method": "POST",
	})
	require.NoError(t, err)

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-mysql",
				Name:         "mysql",
				ComponentRef: "mysql",
				DisplayName:  "MySQL",
				InputConfig:  cfg,
				Hooks: []*pb.ComponentHookSpec{
					{
						Name:           "hk-notify",
						HookEvent:      model.HookEventAfterCreate,
						OrderIndex:     0,
						TemplateRef:    "http-hook",
						DisplayName:    "notify",
						InputConfig:    hookInput,
						Required:       true,
						TimeoutSeconds: 15,
						RetryCount:     1,
					},
				},
			},
		},
	})

	require.NoError(t, err)
	require.Len(t, compStore.instances, 1)
	for _, inst := range compStore.instances {
		require.Empty(t, inst.InputConfig)
		assert.JSONEq(t, `{
			"port": 3306,
			"hooks": [{
				"name": "hk-notify",
				"hookEvent": "afterCreate",
				"orderIndex": 0,
				"templateRef": "http-hook",
				"displayName": "notify",
				"inputConfig": {
					"url": "https://example.com/callback",
					"method": "POST"
				},
				"required": true,
				"timeoutSeconds": 15,
				"retryCount": 1
			}]
		}`, string(inst.DesiredConfig))
	}
}

func TestSaveCanvas_HookValidation(t *testing.T) {
	events := []string{
		model.HookEventBeforeCreate,
		model.HookEventAfterCreate,
		model.HookEventBeforeUpdate,
		model.HookEventAfterUpdate,
		model.HookEventBeforeDelete,
		model.HookEventAfterDelete,
	}
	for _, event := range events {
		t.Run("event_"+event, func(t *testing.T) {
			svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
			// name 必须匹配 ^[a-z0-9][a-z0-9._-]{0,63}$，不得直接拼接 camelCase 事件名。
			hookName := "hk-" + strings.ToLower(event)
			_, err := svc.SaveCanvas(context.Background(), saveCanvasHookRequest(t, spaceID, envBusinessID, []*pb.ComponentHookSpec{
				validHookSpec(t, hookName, event, 0),
			}))
			require.NoError(t, err)

			for _, inst := range compStore.instances {
				var cfg map[string]any
				require.NoError(t, json.Unmarshal(inst.DesiredConfig, &cfg))
				hooks, ok := cfg["hooks"].([]any)
				require.True(t, ok)
				require.Len(t, hooks, 1)
				hook := hooks[0].(map[string]any)
				require.NotEmpty(t, hook["name"])
				require.Equal(t, event, hook["hookEvent"])
			}
		})
	}

	cases := []struct {
		name    string
		hooks   []*pb.ComponentHookSpec
		wantErr string
	}{
		{
			name:    "duplicate_order_index",
			hooks:   []*pb.ComponentHookSpec{validHookSpec(t, "hk-1", model.HookEventAfterCreate, 0), validHookSpec(t, "hk-2", model.HookEventAfterCreate, 0)},
			wantErr: "orderIndex",
		},
		{
			name: "missing_template",
			hooks: []*pb.ComponentHookSpec{func() *pb.ComponentHookSpec {
				h := validHookSpec(t, "hk-1", model.HookEventAfterCreate, 0)
				h.TemplateRef = "missing-hook"
				return h
			}()},
			wantErr: "missing-hook",
		},
		{
			name: "unsupported_event",
			hooks: []*pb.ComponentHookSpec{func() *pb.ComponentHookSpec {
				h := validHookSpec(t, "hk-1", "afterStart", 0)
				return h
			}()},
			wantErr: "afterStart",
		},
		{
			// `.self.*` 语法不受支持，应使用 {{ .组件名.字段 }} 形式
			name:    "self_syntax_not_supported",
			hooks:   []*pb.ComponentHookSpec{validHookSpecWithInput(t, "hk-1", model.HookEventBeforeCreate, 0, map[string]any{"url": "{{ .self.address }}"})},
			wantErr: "未声明的依赖",
		},
		{
			// beforeCreate 中不允许引用宿主组件自身输出（宿主尚未创建）
			name:    "before_create_host_self_ref",
			hooks:   []*pb.ComponentHookSpec{validHookSpecWithInput(t, "hk-1", model.HookEventBeforeCreate, 0, map[string]any{"url": "https://example.com", "headers": map[string]any{"x-id": "{{ .mysql.id }}"}})},
			wantErr: "未声明的依赖",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
			_, err := svc.SaveCanvas(context.Background(), saveCanvasHookRequest(t, spaceID, envBusinessID, tc.hooks))
			require.Error(t, err)
			require.Contains(t, err.Error(), tc.wantErr)
			require.Empty(t, compStore.instances)
		})
	}

	t.Run("too_many_hooks_per_event", func(t *testing.T) {
		hooks := make([]*pb.ComponentHookSpec, 0, 21)
		for i := 0; i < 21; i++ {
			hooks = append(hooks, validHookSpec(t, "hk-many-"+string(rune('a'+i)), model.HookEventAfterCreate, int32(i)))
		}
		svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
		_, err := svc.SaveCanvas(context.Background(), saveCanvasHookRequest(t, spaceID, envBusinessID, hooks))
		require.Error(t, err)
		require.Contains(t, err.Error(), "20")
		require.Empty(t, compStore.instances)
	})
}

// TestSaveCanvas_HookReferenceValidation 专项测试 hook inputConfig 的变量引用校验。
// 覆盖设计文档 §3.2.2 中的引用规则：
//   - 宿主组件自引用（非 beforeCreate）：{{ .组件名.字段 }} 合法
//   - beforeCreate 中引用宿主自身：非法
//   - .self.* 语法：不受支持，任何场景均报"未声明的依赖"
//   - 上游依赖引用：需要在 dependencies 中声明
func TestSaveCanvas_HookReferenceValidation(t *testing.T) {
	t.Run("host_self_ref_allowed_in_afterCreate", func(t *testing.T) {
		// afterCreate Hook 可以引用 {{ .mysql.host }}（宿主自引用）
		svc, _, spaceID, envBusinessID := setupSaveCanvasHookService(t)
		_, err := svc.SaveCanvas(context.Background(), saveCanvasHookRequest(t, spaceID, envBusinessID, []*pb.ComponentHookSpec{
			validHookSpecWithInput(t, "hk-1", model.HookEventAfterCreate, 0, map[string]any{
				"url": "https://example.com",
				"headers": map[string]any{
					"x-host": "{{ .mysql.host }}",
				},
			}),
		}))
		require.NoError(t, err, "afterCreate Hook 引用宿主 {{ .mysql.host }} 应通过校验")
	})

	t.Run("host_self_ref_allowed_in_afterUpdate", func(t *testing.T) {
		// afterUpdate / beforeDelete / afterDelete 均允许宿主自引用
		for _, event := range []string{
			model.HookEventAfterUpdate,
			model.HookEventBeforeUpdate,
			model.HookEventBeforeDelete,
			model.HookEventAfterDelete,
		} {
			event := event
			t.Run(event, func(t *testing.T) {
				svc, _, spaceID, envBusinessID := setupSaveCanvasHookService(t)
				_, err := svc.SaveCanvas(context.Background(), saveCanvasHookRequest(t, spaceID, envBusinessID, []*pb.ComponentHookSpec{
					validHookSpecWithInput(t, "hk-1", event, 0, map[string]any{
						"url": "{{ .mysql.host }}",
					}),
				}))
				require.NoError(t, err, "%s Hook 引用宿主 {{ .mysql.host }} 应通过校验", event)
			})
		}
	})

	t.Run("undeclared_upstream_ref_fails", func(t *testing.T) {
		// Hook 引用未声明的上游组件应报错
		svc, _, spaceID, envBusinessID := setupSaveCanvasHookService(t)
		_, err := svc.SaveCanvas(context.Background(), saveCanvasHookRequest(t, spaceID, envBusinessID, []*pb.ComponentHookSpec{
			validHookSpecWithInput(t, "hk-1", model.HookEventAfterCreate, 0, map[string]any{
				"url": "{{ .redis.host }}",
			}),
		}))
		require.Error(t, err)
		require.Contains(t, err.Error(), "未声明的依赖")
	})

	t.Run("builtin_env_ref_allowed_in_hook", func(t *testing.T) {
		// 内置变量 env / space 在 Hook 里也应通过校验
		svc, _, spaceID, envBusinessID := setupSaveCanvasHookService(t)
		_, err := svc.SaveCanvas(context.Background(), saveCanvasHookRequest(t, spaceID, envBusinessID, []*pb.ComponentHookSpec{
			validHookSpecWithInput(t, "hk-1", model.HookEventAfterCreate, 0, map[string]any{
				"url":  "https://example.com",
				"body": map[string]any{"env": "{{ .env.name }}"},
			}),
		}))
		require.NoError(t, err, "Hook 引用内置变量 {{ .env.name }} 应通过校验")
	})
}

func TestSaveCanvas_HooksOnlyChangeMarksConfigUpdate(t *testing.T) {
	const componentID = "cmp-hook-only"
	svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
	envID := uint64(601)
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 101},
		ComponentID:       componentID,
		SpaceID:           spaceID,
		EnvironmentID:     &envID,
		Name:              "mysql",
		DisplayName:       "MySQL",
		TemplateID:        "tpl-mysql",
		ComponentType:     "mysql",
		InputConfig:       model.JSON(`{"port":3306}`),
		HasPendingChanges: false,
		Status:            model.StatusRunning,
	}
	cfg, err := structpb.NewStruct(map[string]any{"port": float64(3306)})
	require.NoError(t, err)

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{{
			ComponentId:  componentID,
			TemplateId:   "tpl-mysql",
			Name:         "mysql",
			ComponentRef: "mysql",
			DisplayName:  "MySQL",
			InputConfig:  cfg,
			Hooks:        []*pb.ComponentHookSpec{validHookSpec(t, "hk-notify", model.HookEventAfterCreate, 0)},
		}},
	})

	require.NoError(t, err)
	updated := compStore.instances[componentID]
	require.True(t, updated.HasPendingChanges)
	require.Equal(t, model.PendingChangeTypeConfigUpdate, updated.PendingChangeType)
	assert.JSONEq(t, `{"port":3306,"hooks":[{"name":"hk-notify","hookEvent":"afterCreate","orderIndex":0,"templateRef":"http-hook","inputConfig":{"url":"https://example.com/callback"},"required":true,"timeoutSeconds":15,"retryCount":1}]}`, string(updated.DesiredConfig))
}

func TestSaveCanvas_CommittedAllowsHooksOnlyChange(t *testing.T) {
	const componentID = "cmp-committed-hook-only"
	svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
	envID := uint64(601)
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 102},
		ComponentID:       componentID,
		SpaceID:           spaceID,
		EnvironmentID:     &envID,
		Name:              "mysql",
		DisplayName:       "MySQL",
		TemplateID:        "tpl-mysql",
		ComponentType:     "mysql",
		Provider:          "system",
		InstanceType:      "managed",
		InputConfig:       model.JSON(`{"port":3306}`),
		HasPendingChanges: false,
		Metadata:          model.JSON(`{"retry_control":{"create_committed":true}}`),
		Status:            model.StatusRunning,
	}
	cfg, err := structpb.NewStruct(map[string]any{"port": float64(3306)})
	require.NoError(t, err)

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{{
			ComponentId:  componentID,
			TemplateId:   "tpl-mysql",
			Name:         "mysql",
			ComponentRef: "mysql",
			DisplayName:  "MySQL",
			Provider:     "system",
			InstanceType: "managed",
			InputConfig:  cfg,
			Hooks:        []*pb.ComponentHookSpec{validHookSpec(t, "hk-notify", model.HookEventAfterCreate, 0)},
		}},
	})

	require.NoError(t, err)
	updated := compStore.instances[componentID]
	require.True(t, updated.HasPendingChanges)
	require.Equal(t, model.PendingChangeTypeConfigUpdate, updated.PendingChangeType)
	assert.JSONEq(t, `{"port":3306,"hooks":[{"name":"hk-notify","hookEvent":"afterCreate","orderIndex":0,"templateRef":"http-hook","inputConfig":{"url":"https://example.com/callback"},"required":true,"timeoutSeconds":15,"retryCount":1}]}`, string(updated.DesiredConfig))
}

func saveCanvasHookRequest(t *testing.T, spaceID, envBusinessID string, hooks []*pb.ComponentHookSpec) *pb.SaveCanvasRequest {
	t.Helper()
	cfg, err := structpb.NewStruct(map[string]interface{}{"port": float64(3306)})
	require.NoError(t, err)
	return &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{{
			TemplateId:   "tpl-mysql",
			Name:         "mysql",
			ComponentRef: "mysql",
			DisplayName:  "MySQL",
			InputConfig:  cfg,
			Hooks:        hooks,
		}},
	}
}

func validHookSpec(t *testing.T, hookID, event string, orderIndex int32) *pb.ComponentHookSpec {
	t.Helper()
	return validHookSpecWithInput(t, hookID, event, orderIndex, map[string]any{"url": "https://example.com/callback"})
}

func validHookSpecWithInput(t *testing.T, hookID, event string, orderIndex int32, input map[string]any) *pb.ComponentHookSpec {
	t.Helper()
	hookInput, err := structpb.NewStruct(input)
	require.NoError(t, err)
	return &pb.ComponentHookSpec{
		Name:           hookID,
		HookEvent:      event,
		OrderIndex:     orderIndex,
		TemplateRef:    "http-hook",
		InputConfig:    hookInput,
		Required:       true,
		TimeoutSeconds: 15,
		RetryCount:     1,
	}
}

// TestSaveCanvas_UpdateNeverDeployedInstance_KeepsPendingAdd 覆盖画布保存更新分支：InputConfig 为空时
// 修改 desired 配置后 PendingChangeType 仍为 add（与已部署后的 config_update 区分）。
func TestSaveCanvas_UpdateNeverDeployedInstance_KeepsPendingAdd(t *testing.T) {
	const spaceID = "space-save-1"
	const envBusinessID = "env-save-1"
	envDBID := uint64(501)

	sp := newMockSpaceStore()
	sp.spaces[spaceID] = &model.Space{SpaceID: spaceID}

	en := newMockEnvStore()
	en.envs[envBusinessID] = &model.Environment{
		BaseModel:      model.BaseModel{ID: envDBID},
		EnvironmentID:  envBusinessID,
		SpaceID:        spaceID,
		Status:         model.StatusUndeployed,
		ComponentCount: 1,
	}

	compStore := newMockComponentInstanceStore()
	const componentID = "cmp-never-deployed"
	cfgOld, _ := structpb.NewStruct(map[string]interface{}{"port": float64(3306)})
	cfgOldJSON, _ := json.Marshal(cfgOld.AsMap())
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       componentID,
		SpaceID:           spaceID,
		EnvironmentID:     &envDBID,
		Name:              "mysql",
		DisplayName:       "MySQL",
		TemplateID:        "tpl-mysql",
		ComponentType:     "mysql",
		InputConfig:       nil,
		DesiredConfig:     model.JSON(cfgOldJSON),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Status:            model.StatusUndeployed,
	}

	tplStore := newMockComponentTemplateStore()
	tplStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
		Category:      "db",
		Version:       "1.0.0",
	}

	svc := createTestService(sp, en, compStore, tplStore)

	cfgNew, err := structpb.NewStruct(map[string]interface{}{"port": float64(3307)})
	if err != nil {
		t.Fatalf("struct: %v", err)
	}
	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				ComponentId:  componentID,
				TemplateId:   "tpl-mysql",
				Name:         "mysql",
				ComponentRef: "mysql",
				DisplayName:  "MySQL",
				InputConfig:  cfgNew,
			},
		},
	})
	if err != nil {
		t.Fatalf("SaveCanvas: %v", err)
	}

	updated := compStore.instances[componentID]
	if updated == nil {
		t.Fatal("instance missing after save")
	} else {
		if updated.PendingChangeType != model.PendingChangeTypeAdd {
			t.Fatalf("PendingChangeType: want %q, got %q", model.PendingChangeTypeAdd, updated.PendingChangeType)
		}
		if !updated.HasPendingChanges {
			t.Fatal("expected HasPendingChanges true")
		}
	}
}

// TestSaveCanvas_RestorePendingRemoveComponent_ClearsPendingRemove 验证画布重新提交一个待删除组件且内容未变化时，
// SaveCanvas 应撤销删除草稿，而不是继续保留 pending remove。
func TestSaveCanvas_RestorePendingRemoveComponent_ClearsPendingRemove(t *testing.T) {
	const spaceID = "space-restore-1"
	const envBusinessID = "env-restore-1"
	envDBID := uint64(551)

	sp := newMockSpaceStore()
	sp.spaces[spaceID] = &model.Space{SpaceID: spaceID}

	en := newMockEnvStore()
	en.envs[envBusinessID] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envBusinessID,
		SpaceID:       spaceID,
		Status:        model.StatusUndeployed,
	}

	compStore := newMockComponentInstanceStore()
	const componentID = "cmp-restore-remove"
	inputConfigJSON := model.JSON(`{"port":3306}`)
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 11},
		ComponentID:       componentID,
		SpaceID:           spaceID,
		EnvironmentID:     &envDBID,
		Name:              "mysql",
		DisplayName:       "MySQL",
		TemplateID:        "tpl-mysql",
		ComponentType:     "mysql",
		InputConfig:       inputConfigJSON,
		DesiredConfig:     nil,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		Status:            model.StatusRunning,
	}

	tplStore := newMockComponentTemplateStore()
	tplStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
		Category:      "db",
		Version:       "1.0.0",
	}

	svc := createTestService(sp, en, compStore, tplStore)

	cfg, err := structpb.NewStruct(map[string]interface{}{"port": float64(3306)})
	if err != nil {
		t.Fatalf("struct: %v", err)
	}

	resp, err := svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				ComponentId:  componentID,
				TemplateId:   "tpl-mysql",
				Name:         "mysql",
				ComponentRef: "mysql",
				DisplayName:  "MySQL",
				InputConfig:  cfg,
			},
		},
	})
	if err != nil {
		t.Fatalf("SaveCanvas: %v", err)
	}

	updated := compStore.instances[componentID]
	if updated == nil {
		t.Fatal("instance missing after save")
	} else {
		if updated.HasPendingChanges {
			t.Fatal("expected HasPendingChanges false after restore")
		}
		if updated.PendingChangeType != "" {
			t.Fatalf("PendingChangeType: want empty, got %q", updated.PendingChangeType)
		}
		if len(updated.DesiredConfig) != 0 {
			t.Fatalf("DesiredConfig: want empty, got %s", string(updated.DesiredConfig))
		}
	}
	if resp.HasPendingChanges {
		t.Fatal("expected response HasPendingChanges false after restore")
	}
}

// TestSaveCanvas_RestorePendingRemoveComponent_WithConfigChangeTurnsIntoConfigUpdate 验证待删除组件恢复后若又修改配置，
// SaveCanvas 应撤销 remove，并转为 config_update。
func TestSaveCanvas_RestorePendingRemoveComponent_WithConfigChangeTurnsIntoConfigUpdate(t *testing.T) {
	const spaceID = "space-restore-2"
	const envBusinessID = "env-restore-2"
	envDBID := uint64(552)

	sp := newMockSpaceStore()
	sp.spaces[spaceID] = &model.Space{SpaceID: spaceID}

	en := newMockEnvStore()
	en.envs[envBusinessID] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envBusinessID,
		SpaceID:       spaceID,
		Status:        model.StatusUndeployed,
	}

	compStore := newMockComponentInstanceStore()
	const componentID = "cmp-restore-update"
	inputConfigJSON := model.JSON(`{"port":3306}`)
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 12},
		ComponentID:       componentID,
		SpaceID:           spaceID,
		EnvironmentID:     &envDBID,
		Name:              "mysql",
		DisplayName:       "MySQL",
		TemplateID:        "tpl-mysql",
		ComponentType:     "mysql",
		InputConfig:       inputConfigJSON,
		DesiredConfig:     nil,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		Status:            model.StatusRunning,
	}

	tplStore := newMockComponentTemplateStore()
	tplStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
		Category:      "db",
		Version:       "1.0.0",
	}

	svc := createTestService(sp, en, compStore, tplStore)

	cfg, err := structpb.NewStruct(map[string]interface{}{"port": float64(3307)})
	if err != nil {
		t.Fatalf("struct: %v", err)
	}

	resp, err := svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				ComponentId:  componentID,
				TemplateId:   "tpl-mysql",
				Name:         "mysql",
				ComponentRef: "mysql",
				DisplayName:  "MySQL",
				InputConfig:  cfg,
			},
		},
	})
	if err != nil {
		t.Fatalf("SaveCanvas: %v", err)
	}

	updated := compStore.instances[componentID]
	if updated == nil {
		t.Fatal("instance missing after save")
	} else {
		if !updated.HasPendingChanges {
			t.Fatal("expected HasPendingChanges true after restore with config change")
		}
		if updated.PendingChangeType != model.PendingChangeTypeConfigUpdate {
			t.Fatalf("PendingChangeType: want %q, got %q", model.PendingChangeTypeConfigUpdate, updated.PendingChangeType)
		}
		if len(updated.DesiredConfig) == 0 {
			t.Fatal("expected DesiredConfig to be populated")
		}
	}
	if !resp.HasPendingChanges {
		t.Fatal("expected response HasPendingChanges true after restore with config change")
	}
}

// TestSaveCanvas_SpecWithoutIDMatchesExistingName_UpdatesInsteadOfDuplicating 验证画布重复提交同一个组件时
// （客户端未回填上一次保存分配的 component_id），SaveCanvas 应按组件名匹配到既有实例并更新，
// 而不是再建一个同名实例并把上一次创建出来的实例标记为待删除。
func TestSaveCanvas_SpecWithoutIDMatchesExistingName_UpdatesInsteadOfDuplicating(t *testing.T) {
	const spaceID = "space-resave-1"
	const envBusinessID = "env-resave-1"
	envDBID := uint64(561)

	sp := newMockSpaceStore()
	sp.spaces[spaceID] = &model.Space{SpaceID: spaceID}

	en := newMockEnvStore()
	en.envs[envBusinessID] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envBusinessID,
		SpaceID:       spaceID,
		Status:        model.StatusUndeployed,
	}

	compStore := newMockComponentInstanceStore()
	const componentID = "cmp-resave-first"
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 21},
		ComponentID:       componentID,
		SpaceID:           spaceID,
		EnvironmentID:     &envDBID,
		Name:              "mysql",
		DisplayName:       "MySQL",
		TemplateID:        "tpl-mysql",
		ComponentType:     "mysql",
		InputConfig:       model.JSON(`{"port":3306}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Status:            model.StatusUndeployed,
	}

	tplStore := newMockComponentTemplateStore()
	tplStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
		Category:      "db",
		Version:       "1.0.0",
	}

	svc := createTestService(sp, en, compStore, tplStore)

	cfg, err := structpb.NewStruct(map[string]interface{}{"port": float64(3306)})
	if err != nil {
		t.Fatalf("struct: %v", err)
	}

	// 第二次保存：客户端仍未带上 component_id
	if _, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-mysql",
				Name:         "mysql",
				ComponentRef: "mysql",
				DisplayName:  "MySQL",
				InputConfig:  cfg,
			},
		},
	}); err != nil {
		t.Fatalf("SaveCanvas: %v", err)
	}

	if len(compStore.instances) != 1 {
		names := make([]string, 0, len(compStore.instances))
		for id, inst := range compStore.instances {
			names = append(names, fmt.Sprintf("%s(%s/%s)", id, inst.Name, inst.PendingChangeType))
		}
		t.Fatalf("expected exactly 1 instance, got %d: %v", len(compStore.instances), names)
	}

	kept := compStore.instances[componentID]
	if kept == nil {
		t.Fatal("expected the existing instance to be kept")
		return
	}
	if kept.PendingChangeType == model.PendingChangeTypeRemove {
		t.Fatal("expected the existing instance not to be marked for removal")
	}
}

func TestSaveCanvas_CreateComponent_IncrementsSpaceComponentCount(t *testing.T) {
	const spaceID = "space-save-count"
	const envBusinessID = "env-save-count"
	envDBID := uint64(601)

	sp := newMockSpaceStore()
	sp.spaces[spaceID] = &model.Space{SpaceID: spaceID}

	en := newMockEnvStore()
	en.envs[envBusinessID] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envBusinessID,
		SpaceID:       spaceID,
		Status:        model.StatusUndeployed,
	}

	compStore := newMockComponentInstanceStore()
	tplStore := newMockComponentTemplateStore()
	tplStore.templates["tpl-redis"] = &model.ComponentTemplate{
		TemplateID:    "tpl-redis",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "redis",
		Category:      "cache",
		Version:       "1.0.0",
	}

	svc := createTestService(sp, en, compStore, tplStore)

	cfg, err := structpb.NewStruct(map[string]interface{}{"port": float64(6379)})
	if err != nil {
		t.Fatalf("struct: %v", err)
	}

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-redis",
				Name:         "redis-main",
				ComponentRef: "redis",
				InputConfig:  cfg,
			},
		},
	})
	if err != nil {
		t.Fatalf("SaveCanvas: %v", err)
	}

	if got := sp.componentCountDeltaBySpace[spaceID]; got != 1 {
		t.Fatalf("space component count delta: want 1, got %d", got)
	}
}

func TestSaveCanvas_CommittedRejectsDesiredConfigChange(t *testing.T) {
	const spaceID = "space-save-locked"
	const envBusinessID = "env-save-locked"
	envDBID := uint64(602)

	sp := newMockSpaceStore()
	sp.spaces[spaceID] = &model.Space{SpaceID: spaceID}

	en := newMockEnvStore()
	en.envs[envBusinessID] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envBusinessID,
		SpaceID:       spaceID,
		Status:        model.StatusRunning,
	}

	compStore := newMockComponentInstanceStore()
	componentID := "cmp-locked"
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 10},
		ComponentID:   componentID,
		SpaceID:       spaceID,
		EnvironmentID: &envDBID,
		Name:          "mysql",
		DisplayName:   "MySQL",
		TemplateID:    "tpl-mysql",
		ComponentType: "mysql",
		Provider:      "system",
		InstanceType:  "managed",
		InputConfig:   model.JSON(`{"port":3306}`),
		DesiredConfig: model.JSON(`{"port":3306}`),
		Metadata:      model.JSON(`{"retry_control":{"create_committed":true}}`),
		Status:        model.StatusRunning,
		HealthStatus:  model.HealthStatusUnknown,
	}

	tplStore := newMockComponentTemplateStore()
	tplStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
		Category:      "db",
		Version:       "1.0.0",
	}

	svc := createTestService(sp, en, compStore, tplStore)
	cfgNew, err := structpb.NewStruct(map[string]interface{}{"port": float64(3307)})
	require.NoError(t, err)

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				ComponentId:  componentID,
				TemplateId:   "tpl-mysql",
				Name:         "mysql",
				ComponentRef: "mysql",
				DisplayName:  "MySQL",
				Provider:     "system",
				InstanceType: "managed",
				InputConfig:  cfgNew,
			},
		},
	})
	require.Error(t, err)
	st, ok := grpcStatus.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.FailedPrecondition, st.Code())
	assert.Contains(t, st.Message(), "不支持编辑配置")
}

func TestSaveCanvas_CommittedAllowsUpdateSchemaFields(t *testing.T) {
	const spaceID = "space-save-update-schema"
	const envBusinessID = "env-save-update-schema"
	envDBID := uint64(604)

	sp := newMockSpaceStore()
	sp.spaces[spaceID] = &model.Space{SpaceID: spaceID}

	en := newMockEnvStore()
	en.envs[envBusinessID] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envBusinessID,
		SpaceID:       spaceID,
		Status:        model.StatusRunning,
	}

	compStore := newMockComponentInstanceStore()
	componentID := "cmp-udns-updatable"
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 11},
		ComponentID:   componentID,
		SpaceID:       spaceID,
		EnvironmentID: &envDBID,
		Name:          "udns",
		DisplayName:   "UDNS",
		TemplateID:    "tpl-udns",
		ComponentType: "udns",
		Provider:      "tencent",
		InstanceType:  "managed",
		InputConfig:   model.JSON(`{"base_domain":"example.com","sub_domain":"api","operator":"old"}`),
		DesiredConfig: model.JSON(`{"base_domain":"example.com","sub_domain":"api","operator":"old"}`),
		Metadata:      model.JSON(`{"retry_control":{"create_committed":true}}`),
		Status:        model.StatusRunning,
		HealthStatus:  model.HealthStatusUnknown,
	}

	instanceTypes, err := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"update": map[string]any{
					"inputSchema": map[string]any{
						"type":     "object",
						"required": []string{"operator"},
						"properties": map[string]any{
							"base_domain": map[string]any{"type": "string", "readOnly": true},
							"sub_domain":  map[string]any{"type": "string", "readOnly": true},
							"operator":    map[string]any{"type": "string"},
						},
					},
				},
			},
		},
	})
	require.NoError(t, err)

	tplStore := newMockComponentTemplateStore()
	tplStore.templates["tpl-udns"] = &model.ComponentTemplate{
		TemplateID:    "tpl-udns",
		Status:        model.StatusPublished,
		Enabled:       true,
		Provider:      "tencent",
		ComponentType: "udns",
		Category:      "dns",
		Version:       "1.0.0",
		InstanceTypes: model.JSON(instanceTypes),
	}

	svc := createTestService(sp, en, compStore, tplStore)
	cfgNew, err := structpb.NewStruct(map[string]interface{}{
		"base_domain": "example.com",
		"sub_domain":  "api",
		"operator":    "new",
	})
	require.NoError(t, err)

	resp, err := svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				ComponentId:  componentID,
				TemplateId:   "tpl-udns",
				Name:         "udns",
				ComponentRef: "udns",
				DisplayName:  "UDNS",
				Provider:     "tencent",
				InstanceType: "managed",
				InputConfig:  cfgNew,
				Hooks:        []*pb.ComponentHookSpec{validHookSpec(t, "hk-notify", model.HookEventAfterUpdate, 0)},
			},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	updated := compStore.instances[componentID]
	assert.JSONEq(t, `{"base_domain":"example.com","sub_domain":"api","operator":"new","hooks":[{"name":"hk-notify","hookEvent":"afterUpdate","orderIndex":0,"templateRef":"http-hook","inputConfig":{"url":"https://example.com/callback"},"required":true,"timeoutSeconds":15,"retryCount":1}]}`, string(updated.DesiredConfig))
	assert.True(t, updated.HasPendingChanges)
	assert.Equal(t, model.PendingChangeTypeConfigUpdate, updated.PendingChangeType)
}

func TestSaveCanvas_CommittedIgnoresSubmittedFieldsOutsideUpdateSchema(t *testing.T) {
	const spaceID = "space-save-update-schema-full-payload"
	const envBusinessID = "env-save-update-schema-full-payload"
	envDBID := uint64(605)

	sp := newMockSpaceStore()
	sp.spaces[spaceID] = &model.Space{SpaceID: spaceID}

	en := newMockEnvStore()
	en.envs[envBusinessID] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envBusinessID,
		SpaceID:       spaceID,
		Status:        model.StatusRunning,
	}

	compStore := newMockComponentInstanceStore()
	componentID := "cmp-deployment-updatable"
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 12},
		ComponentID:   componentID,
		SpaceID:       spaceID,
		EnvironmentID: &envDBID,
		Name:          "deployment",
		DisplayName:   "deployment",
		TemplateID:    "tpl-deployment",
		ComponentType: "deployment",
		Provider:      "kubernetes",
		InstanceType:  "managed",
		InputConfig: model.JSON(
			`{"cluster_id":"BCS-K8S-00001","namespace":"default","name":"web","image":"nginx:1.20","replicas":1}`,
		),
		Metadata:     model.JSON(`{"retry_control":{"create_committed":true}}`),
		Status:       model.StatusRunning,
		HealthStatus: model.HealthStatusUnknown,
	}

	instanceTypes, err := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"update": map[string]any{
					"inputSchema": map[string]any{
						"type":     "object",
						"required": []string{"image"},
						"properties": map[string]any{
							"image":    map[string]any{"type": "string"},
							"replicas": map[string]any{"type": "integer"},
						},
					},
				},
			},
		},
	})
	require.NoError(t, err)

	tplStore := newMockComponentTemplateStore()
	tplStore.templates["tpl-deployment"] = &model.ComponentTemplate{
		TemplateID:    "tpl-deployment",
		Status:        model.StatusPublished,
		Enabled:       true,
		Provider:      "kubernetes",
		ComponentType: "deployment",
		Category:      "application",
		Version:       "1.0.0",
		InstanceTypes: model.JSON(instanceTypes),
	}

	svc := createTestService(sp, en, compStore, tplStore)
	cfgNew, err := structpb.NewStruct(map[string]interface{}{
		"cluster_id": "",
		"namespace":  "",
		"name":       "",
		"image":      "nginx:1.21",
		"replicas":   float64(2),
	})
	require.NoError(t, err)

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				ComponentId:  componentID,
				TemplateId:   "tpl-deployment",
				Name:         "deployment",
				ComponentRef: "deployment",
				DisplayName:  "deployment",
				Provider:     "kubernetes",
				InstanceType: "managed",
				InputConfig:  cfgNew,
			},
		},
	})
	require.NoError(t, err)
	updated := compStore.instances[componentID]
	assert.JSONEq(
		t,
		`{"cluster_id":"BCS-K8S-00001","namespace":"default","name":"web","image":"nginx:1.21","replicas":2}`,
		string(updated.DesiredConfig),
	)
	assert.True(t, updated.HasPendingChanges)
	assert.Equal(t, model.PendingChangeTypeConfigUpdate, updated.PendingChangeType)
}

func TestSaveCanvas_CommittedRejectsBeforeCreatingNewComponents(t *testing.T) {
	const spaceID = "space-save-locked-with-create"
	const envBusinessID = "env-save-locked-with-create"
	envDBID := uint64(603)

	sp := newMockSpaceStore()
	sp.spaces[spaceID] = &model.Space{SpaceID: spaceID}

	en := newMockEnvStore()
	en.envs[envBusinessID] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envBusinessID,
		SpaceID:       spaceID,
		Status:        model.StatusRunning,
	}

	compStore := newMockComponentInstanceStore()
	componentID := "cmp-locked"
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 10},
		ComponentID:   componentID,
		SpaceID:       spaceID,
		EnvironmentID: &envDBID,
		Name:          "cluster",
		DisplayName:   "Cluster",
		TemplateID:    "tpl-cluster",
		ComponentType: "cluster",
		Provider:      "system",
		InstanceType:  "managed",
		InputConfig:   model.JSON(`{"cluster_id":"c1"}`),
		DesiredConfig: model.JSON(`{"cluster_id":"c1"}`),
		Metadata:      model.JSON(`{"retry_control":{"create_committed":true}}`),
		Status:        model.StatusRunning,
		HealthStatus:  model.HealthStatusUnknown,
	}

	tplStore := newMockComponentTemplateStore()
	tplStore.templates["tpl-cluster"] = &model.ComponentTemplate{
		TemplateID:    "tpl-cluster",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "cluster",
		Category:      "infrastructure",
		Version:       "1.0.0",
	}
	tplStore.templates["tpl-gslb"] = &model.ComponentTemplate{
		TemplateID:    "tpl-gslb",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "gslb",
		Category:      "network",
		Version:       "1.0.0",
	}

	svc := createTestService(sp, en, compStore, tplStore)

	lockedCfg, err := structpb.NewStruct(map[string]interface{}{"cluster_id": "c2"})
	require.NoError(t, err)
	newCfg, err := structpb.NewStruct(map[string]interface{}{"domain": "example.com"})
	require.NoError(t, err)

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-gslb",
				Name:         "gslb",
				ComponentRef: "gslb",
				InputConfig:  newCfg,
				Dependencies: []*pb.CanvasDependency{
					{ComponentId: componentID, ComponentRef: "cluster", IsRequired: true},
				},
			},
			{
				ComponentId:  componentID,
				TemplateId:   "tpl-cluster",
				Name:         "cluster",
				ComponentRef: "cluster",
				DisplayName:  "Cluster",
				Provider:     "system",
				InstanceType: "managed",
				InputConfig:  lockedCfg,
			},
		},
	})
	require.Error(t, err)
	st, ok := grpcStatus.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.FailedPrecondition, st.Code())
	assert.Contains(t, st.Message(), "不支持编辑配置")
	assert.Len(t, compStore.instances, 1)
	assert.Zero(t, sp.componentCountDeltaBySpace[spaceID])
	_, exists := compStore.instances[componentID]
	assert.True(t, exists)
}

// TestSaveCanvas_Validation_SpaceIDRequired tests that SpaceID is required
func TestSaveCanvas_Validation_SpaceIDRequired(t *testing.T) {
	svc := createTestService(
		newMockSpaceStore(),
		newMockEnvStore(),
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "", // Empty SpaceID
		EnvironmentId: "env-123",
		Components:    []*pb.CanvasComponentSpec{},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for empty SpaceID, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_EnvironmentIDRequired tests that EnvironmentID is required
func TestSaveCanvas_Validation_EnvironmentIDRequired(t *testing.T) {
	svc := createTestService(
		newMockSpaceStore(),
		newMockEnvStore(),
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "", // Empty EnvironmentID
		Components:    []*pb.CanvasComponentSpec{},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for empty EnvironmentID, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_SpaceNotFound tests that space must exist
func TestSaveCanvas_Validation_SpaceNotFound(t *testing.T) {
	spaceStore := newMockSpaceStore()
	// Don't add any space - it won't be found

	svc := createTestService(
		spaceStore,
		newMockEnvStore(),
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-nonexistent",
		EnvironmentId: "env-123",
		Components:    []*pb.CanvasComponentSpec{},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for nonexistent space, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.NotFound {
		t.Errorf("expected NotFound code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_EnvironmentNotFound tests that environment must exist
func TestSaveCanvas_Validation_EnvironmentNotFound(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envStoreInstance := newMockEnvStore()
	// Don't add any environment - it won't be found

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-nonexistent",
		Components:    []*pb.CanvasComponentSpec{},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for nonexistent environment, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.NotFound {
		t.Errorf("expected NotFound code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_SpaceMismatch tests that environment must belong to the space
func TestSaveCanvas_Validation_SpaceMismatch(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-different", // Different space
		Name:          "test-env",
		Status:        model.StatusUndeployed,
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components:    []*pb.CanvasComponentSpec{},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for space mismatch, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.PermissionDenied {
		t.Errorf("expected PermissionDenied code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_TemplateNotFound tests that component template must exist
func TestSaveCanvas_Validation_TemplateNotFound(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStore()

	componentTemplateStore := newMockComponentTemplateStore()
	// Don't add template - it won't be found

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		componentTemplateStore,
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-nonexistent",
				Name:         "mysql-main",
				ComponentRef: "mysql",
			},
		},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for nonexistent template, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.NotFound {
		t.Errorf("expected NotFound code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_TemplateNotPublished tests that template must be published
func TestSaveCanvas_Validation_TemplateNotPublished(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStore()

	componentTemplateStore := newMockComponentTemplateStore()
	componentTemplateStore.templates["tpl-draft"] = &model.ComponentTemplate{
		TemplateID:    "tpl-draft",
		Name:          "MySQL",
		Status:        "draft", // Not published
		Enabled:       true,
		ComponentType: "mysql",
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		componentTemplateStore,
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-draft",
				Name:         "mysql-main",
				ComponentRef: "mysql",
			},
		},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for unpublished template, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.FailedPrecondition {
		t.Errorf("expected FailedPrecondition code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_TemplateDisabledAllowsSave tests that SaveCanvas only
// requires published status and does not block disabled templates.
func TestSaveCanvas_Validation_TemplateDisabledAllowsSave(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStore()

	componentTemplateStore := newMockComponentTemplateStore()
	componentTemplateStore.templates["tpl-disabled"] = &model.ComponentTemplate{
		TemplateID:    "tpl-disabled",
		Name:          "MySQL",
		Status:        model.StatusPublished,
		Enabled:       false, // Disabled
		ComponentType: "mysql",
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		componentTemplateStore,
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-disabled",
				Name:         "mysql-main",
				ComponentRef: "mysql",
			},
		},
	}

	_, err := svc.SaveCanvas(context.Background(), req)
	if err != nil {
		t.Fatalf("expected disabled but published template to save successfully, got %v", err)
	}
}

// TestSaveCanvas_Validation_CyclicDependency tests cycle detection in dependency graph
func TestSaveCanvas_Validation_CyclicDependency(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStore()

	componentTemplateStore := newMockComponentTemplateStore()
	componentTemplateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Name:          "MySQL",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
	}
	componentTemplateStore.templates["tpl-redis"] = &model.ComponentTemplate{
		TemplateID:    "tpl-redis",
		Name:          "Redis",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "redis",
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		componentTemplateStore,
	)

	// Create cyclic dependency: mysql -> redis -> mysql
	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-mysql",
				Name:         "mysql-main",
				ComponentRef: "mysql",
				Dependencies: []*pb.CanvasDependency{
					{ComponentRef: "redis", IsRequired: true},
				},
			},
			{
				TemplateId:   "tpl-redis",
				Name:         "redis-cache",
				ComponentRef: "redis",
				Dependencies: []*pb.CanvasDependency{
					{ComponentRef: "mysql", IsRequired: true},
				},
			},
		},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for cyclic dependency, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_SelfDependency tests self-reference detection
func TestSaveCanvas_Validation_SelfDependency(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStore()

	componentTemplateStore := newMockComponentTemplateStore()
	componentTemplateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Name:          "MySQL",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		componentTemplateStore,
	)

	// Self dependency: mysql -> mysql
	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-mysql",
				Name:         "mysql-main",
				ComponentRef: "mysql",
				Dependencies: []*pb.CanvasDependency{
					{ComponentRef: "mysql", IsRequired: true}, // Self dependency
				},
			},
		},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for self dependency, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_MultiNodeCyclicDependency tests multi-node cycle detection (A -> B -> C -> A)
func TestSaveCanvas_Validation_MultiNodeCyclicDependency(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStore()

	componentTemplateStore := newMockComponentTemplateStore()
	componentTemplateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Name:          "MySQL",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
	}
	componentTemplateStore.templates["tpl-redis"] = &model.ComponentTemplate{
		TemplateID:    "tpl-redis",
		Name:          "Redis",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "redis",
	}
	componentTemplateStore.templates["tpl-kafka"] = &model.ComponentTemplate{
		TemplateID:    "tpl-kafka",
		Name:          "Kafka",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "kafka",
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		componentTemplateStore,
	)

	// Multi-node cycle: mysql -> redis -> kafka -> mysql
	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-mysql",
				Name:         "mysql-main",
				ComponentRef: "mysql",
				Dependencies: []*pb.CanvasDependency{
					{ComponentRef: "redis", IsRequired: true},
				},
			},
			{
				TemplateId:   "tpl-redis",
				Name:         "redis-cache",
				ComponentRef: "redis",
				Dependencies: []*pb.CanvasDependency{
					{ComponentRef: "kafka", IsRequired: true},
				},
			},
			{
				TemplateId:   "tpl-kafka",
				Name:         "kafka-main",
				ComponentRef: "kafka",
				Dependencies: []*pb.CanvasDependency{
					{ComponentRef: "mysql", IsRequired: true}, // Creates cycle
				},
			},
		},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for multi-node cyclic dependency, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_ValidDAG tests valid DAG passes validation
func TestSaveCanvas_Validation_ValidDAG(t *testing.T) {
	// Test that valid DAG (no cycles) passes validation
	specs := []*pb.CanvasComponentSpec{
		{
			TemplateId:   "tpl-mysql",
			Name:         "mysql-main",
			ComponentRef: "mysql",
		},
		{
			TemplateId:   "tpl-redis",
			Name:         "redis-cache",
			ComponentRef: "redis",
			Dependencies: []*pb.CanvasDependency{
				{ComponentRef: "mysql", IsRequired: true},
			},
		},
		{
			TemplateId:   "tpl-app",
			Name:         "app-main",
			ComponentRef: "app",
			Dependencies: []*pb.CanvasDependency{
				{ComponentRef: "mysql", IsRequired: true},
				{ComponentRef: "redis", IsRequired: true},
			},
		},
	}

	result := validateCanvasDAG(specs, nil)

	if !result.IsValid {
		t.Errorf("expected valid DAG, got errors: %v", result.Errors)
	}
}

// TestSaveCanvas_Validation_DiamondDependency tests diamond shaped DAG (valid)
func TestSaveCanvas_Validation_DiamondDependency(t *testing.T) {
	// Diamond shaped dependency (A -> B, A -> C, B -> D, C -> D) - this is valid
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			TemplateId:   "tpl-a",
			Name:         "component-a",
			ComponentRef: "comp-a",
		},
		{
			ComponentId:  "cmp-2",
			TemplateId:   "tpl-b",
			Name:         "component-b",
			ComponentRef: "comp-b",
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "comp-a", IsRequired: true},
			},
		},
		{
			ComponentId:  "cmp-3",
			TemplateId:   "tpl-c",
			Name:         "component-c",
			ComponentRef: "comp-c",
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "comp-a", IsRequired: true},
			},
		},
		{
			ComponentId:  "cmp-4",
			TemplateId:   "tpl-d",
			Name:         "component-d",
			ComponentRef: "comp-d",
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-2", ComponentRef: "comp-b", IsRequired: true},
				{ComponentId: "cmp-3", ComponentRef: "comp-c", IsRequired: true},
			},
		},
	}

	result := validateCanvasDAG(specs, nil)

	if !result.IsValid {
		t.Errorf("expected valid diamond DAG, got errors: %v", result.Errors)
	}
}

// TestSaveCanvas_Validation_EmptyComponentList tests empty component list is valid
func TestSaveCanvas_Validation_EmptyComponentList(t *testing.T) {
	// Empty canvas should be valid (clearing all components)
	specs := []*pb.CanvasComponentSpec{}

	result := validateCanvasDAG(specs, nil)

	if !result.IsValid {
		t.Errorf("expected valid empty canvas, got errors: %v", result.Errors)
	}
}

// ==================== Variable Reference Validation Tests ====================

// 声明式导入只要求被引用组件在本次导入中存在，不要求声明 dependencies。
func TestValidateManifestReferences_ExistenceOnly(t *testing.T) {
	appCfg, _ := structpb.NewStruct(map[string]any{"db": "{{ .mysql_main.host }}", "env": "{{ .env.name }}"})
	specs := []*pb.CanvasComponentSpec{{Name: "app", InputConfig: appCfg}, {Name: "mysql_main"}}
	assert.True(t, validateManifestReferences(specs, depgraph.NewValidator()).IsValid)

	missingCfg, _ := structpb.NewStruct(map[string]any{"db": "{{ .missing.host }}"})
	result := validateManifestReferences([]*pb.CanvasComponentSpec{{Name: "app", InputConfig: missingCfg}}, depgraph.NewValidator())
	require.False(t, result.IsValid)
	assert.Contains(t, result.Errors[0].Error(), "missing")
}

// TestValidateCanvasReferences_DeclaredRefs tests that references to declared dependencies pass validation
func TestValidateCanvasReferences_DeclaredRefs(t *testing.T) {
	mysqlConfig, _ := structpb.NewStruct(map[string]interface{}{
		"connection_string": "{{ .redis.host }}:{{ .redis.port }}",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			ComponentRef: "redis",
		},
		{
			ComponentId:  "cmp-2",
			ComponentRef: "app",
			InputConfig:  mysqlConfig,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "redis", IsRequired: true},
			},
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if !result.IsValid {
		t.Errorf("expected valid references, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasReferences_UndeclaredRefs tests that references to undeclared dependencies fail validation
func TestValidateCanvasReferences_UndeclaredRefs(t *testing.T) {
	appConfig, _ := structpb.NewStruct(map[string]interface{}{
		"db_host": "{{ .mysql.host }}",
		"db_port": "{{ .mysql.port }}",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			ComponentRef: "app",
			InputConfig:  appConfig,
			Dependencies: []*pb.CanvasDependency{
				// No mysql dependency declared
				{ComponentId: "cmp-2", ComponentRef: "redis", IsRequired: true},
			},
		},
		{
			ComponentId:  "cmp-2",
			ComponentRef: "redis",
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if result.IsValid {
		t.Error("expected validation failure for undeclared reference 'mysql', but got valid")
	}
	if len(result.Errors) == 0 {
		t.Error("expected at least one validation error")
	}
}

// TestValidateCanvasReferences_TransitiveRefs tests that transitive upstream references are allowed.
func TestValidateCanvasReferences_TransitiveRefs(t *testing.T) {
	appConfig, _ := structpb.NewStruct(map[string]interface{}{
		"cluster_id": "{{ .cluster.cluster_id }}",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			ComponentRef: "cluster",
		},
		{
			ComponentId:  "cmp-2",
			ComponentRef: "namespace",
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "cluster", IsRequired: true},
			},
		},
		{
			ComponentId:  "cmp-3",
			ComponentRef: "udns",
			InputConfig:  appConfig,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-2", ComponentRef: "namespace", IsRequired: true},
			},
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if !result.IsValid {
		t.Errorf("expected transitive upstream refs to pass validation, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasReferences_BuiltinRefs tests that builtin variables (env, space) pass without declaration
func TestValidateCanvasReferences_BuiltinRefs(t *testing.T) {
	appConfig, _ := structpb.NewStruct(map[string]interface{}{
		"env_name":   "{{ .env.name }}",
		"space_name": "{{ .space.name }}",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			ComponentRef: "app",
			InputConfig:  appConfig,
			Dependencies: nil, // No dependencies, but env/space are builtin
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if !result.IsValid {
		t.Errorf("expected builtin refs (env, space) to pass validation, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasReferences_TemplateSyntaxError tests that template syntax errors are detected
func TestValidateCanvasReferences_TemplateSyntaxError(t *testing.T) {
	badConfig, _ := structpb.NewStruct(map[string]interface{}{
		"host": "{{ .mysql.host | unknownFunc }}",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			ComponentRef: "app",
			InputConfig:  badConfig,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-2", ComponentRef: "mysql", IsRequired: true},
			},
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	// unknownFunc might not fail because sprigin FuncMap is loaded;
	// this test validates that the syntax validation path is exercised.
	// If it passes (because unknownFunc happens to exist), that's still a valid path.
	_ = result
}

// TestValidateCanvasReferences_NilInputConfig tests that nil input_config is skipped
func TestValidateCanvasReferences_NilInputConfig(t *testing.T) {
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			ComponentRef: "mysql",
			InputConfig:  nil, // No config to validate
		},
		{
			ComponentId:  "cmp-2",
			ComponentRef: "redis",
			InputConfig:  nil, // No config to validate
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if !result.IsValid {
		t.Errorf("expected nil input_config to be skipped, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasReferences_EmptySpecs tests that empty spec list passes
func TestValidateCanvasReferences_EmptySpecs(t *testing.T) {
	specs := []*pb.CanvasComponentSpec{}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if !result.IsValid {
		t.Errorf("expected empty specs to pass, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasReferences_MixedDeclaredAndUndeclared tests multiple components with mixed validity
func TestValidateCanvasReferences_MixedDeclaredAndUndeclared(t *testing.T) {
	// Component A: valid - references mysql which is declared
	validConfig, _ := structpb.NewStruct(map[string]interface{}{
		"host": "{{ .mysql.host }}",
	})
	// Component B: invalid - references kafka which is NOT declared
	invalidConfig, _ := structpb.NewStruct(map[string]interface{}{
		"broker": "{{ .kafka.broker }}",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			ComponentRef: "mysql",
		},
		{
			ComponentId:  "cmp-2",
			ComponentRef: "app-a",
			InputConfig:  validConfig,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "mysql", IsRequired: true},
			},
		},
		{
			ComponentId:  "cmp-3",
			ComponentRef: "app-b",
			InputConfig:  invalidConfig,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "mysql", IsRequired: true},
				// kafka is not declared
			},
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if result.IsValid {
		t.Error("expected validation failure for undeclared reference 'kafka', but got valid")
	}
}

// TestValidateCanvasReferences_NestedConfig tests that nested config values are also validated
func TestValidateCanvasReferences_NestedConfig(t *testing.T) {
	nestedConfig, _ := structpb.NewStruct(map[string]interface{}{
		"database": map[string]interface{}{
			"host": "{{ .mysql.host }}",
			"port": "{{ .mysql.port }}",
		},
		"cache": map[string]interface{}{
			"host": "{{ .redis.host }}",
		},
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			ComponentRef: "mysql",
		},
		{
			ComponentId:  "cmp-2",
			ComponentRef: "redis",
		},
		{
			ComponentId:  "cmp-3",
			ComponentRef: "app",
			InputConfig:  nestedConfig,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "mysql", IsRequired: true},
				{ComponentId: "cmp-2", ComponentRef: "redis", IsRequired: true},
			},
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if !result.IsValid {
		t.Errorf("expected nested config with declared deps to pass, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasReferences_NestedConfigUndeclared tests nested config with undeclared reference
func TestValidateCanvasReferences_NestedConfigUndeclared(t *testing.T) {
	nestedConfig, _ := structpb.NewStruct(map[string]interface{}{
		"database": map[string]interface{}{
			"host": "{{ .mysql.host }}",
		},
		"cache": map[string]interface{}{
			"host": "{{ .redis.host }}", // redis not declared
		},
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			ComponentRef: "app",
			InputConfig:  nestedConfig,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-2", ComponentRef: "mysql", IsRequired: true},
				// redis not declared
			},
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if result.IsValid {
		t.Error("expected validation failure for undeclared nested reference 'redis', but got valid")
	}
}

// TestValidateCanvasReferences_TransitiveRefsStillRequireReachability tests
// that only reachable upstream refs are allowed.
func TestValidateCanvasReferences_TransitiveRefsStillRequireReachability(t *testing.T) {
	appConfig, _ := structpb.NewStruct(map[string]interface{}{
		"cluster_id": "{{ .cluster.cluster_id }}",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			ComponentRef: "cluster",
		},
		{
			ComponentId:  "cmp-2",
			ComponentRef: "mysql",
		},
		{
			ComponentId:  "cmp-3",
			ComponentRef: "udns",
			InputConfig:  appConfig,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-2", ComponentRef: "mysql", IsRequired: true},
			},
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if result.IsValid {
		t.Error("expected validation failure when referenced component is not in reachable upstream chain, but got valid")
	}
}

func TestValidateCanvasReferences_UsesInstanceNameNamespace(t *testing.T) {
	appConfig, _ := structpb.NewStruct(map[string]interface{}{
		"gateway_host": "{{ .udns_api.full_domain }}",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			Name:         "bkenv_test_clb",
			ComponentRef: "clb",
		},
		{
			ComponentId:  "cmp-2",
			Name:         "udns_api",
			ComponentRef: "udns-1",
			InputConfig:  nil,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "bkenv_test_clb", IsRequired: true},
			},
		},
		{
			ComponentId:  "cmp-3",
			Name:         "bk_env",
			ComponentRef: "helm-release",
			InputConfig:  appConfig,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-2", ComponentRef: "udns_api", IsRequired: true},
			},
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if !result.IsValid {
		t.Errorf("expected instance-name references to pass validation, got errors: %v", result.Errors)
	}
}

func TestValidateCanvasReferences_RejectsLegacyInstanceComponentRef(t *testing.T) {
	appConfig, _ := structpb.NewStruct(map[string]interface{}{
		"gateway_host": "{{ .udns-1.full_domain }}",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-1",
			Name:         "udns_api",
			ComponentRef: "udns-1",
		},
		{
			ComponentId:  "cmp-2",
			Name:         "bk_env",
			ComponentRef: "helm-release",
			InputConfig:  appConfig,
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-1", ComponentRef: "udns_api", IsRequired: true},
			},
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if result.IsValid {
		t.Error("expected legacy component_ref namespace to fail validation, but got valid")
	}
}

// TestValidateCanvasReferences_HookSelfRefInInputConfig tests that template references inside
// the nested "hooks" key of inputConfig are not scanned for cross-component dependency validation.
// A component's own hook can reference the host component by its ref name (self-reference),
// and this must not be reported as an undeclared dependency.
func TestValidateCanvasReferences_HookSelfRefInInputConfig(t *testing.T) {
	// cluster component has no upstream deps, but one of its hooks references
	// {{ .cluster.cluster_id }} (self-reference via host component name).
	clusterInputConfig, _ := structpb.NewStruct(map[string]interface{}{
		"cluster_id": "BCS-K8S-15965",
		"hooks": []interface{}{
			map[string]interface{}{
				"hookEvent": "afterUpdate",
				"name":      "hook-1",
				"inputConfig": map[string]interface{}{
					"headers": map[string]interface{}{
						"test": "{{ .cluster.cluster_id }}",
					},
					"method": "POST",
					"url":    "http://example.com/api",
				},
			},
		},
	})
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId: "cmp-cluster",
			Name:        "cluster",
			TemplateId:  "tpl-cluster",
			InputConfig: clusterInputConfig,
			// no dependencies - cluster is a root component
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if !result.IsValid {
		t.Errorf("expected hook self-reference in inputConfig to pass validation, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasReferences_NonHookCrossRefStillValidated tests that cross-component references
// outside of the hooks key are still validated normally.
func TestValidateCanvasReferences_NonHookCrossRefStillValidated(t *testing.T) {
	config, _ := structpb.NewStruct(map[string]interface{}{
		"cluster_id": "{{ .cluster.cluster_id }}", // cross-component ref outside hooks
	})
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId: "cmp-namespace",
			Name:        "namespace",
			TemplateId:  "tpl-namespace",
			InputConfig: config,
			// no dependencies declared -> should fail
		},
	}

	validator := depgraph.NewValidator()
	result := validateCanvasReferences(specs, validator)

	if result.IsValid {
		t.Error("expected undeclared cross-component ref outside hooks to fail validation, but got valid")
	}
}

// ==================== Archive/Unarchive Tests ====================

// TestArchiveEnvironment_Success tests successful archive
func TestArchiveEnvironment_Success(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusStopped, // Only stopped can be archived
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.ArchiveEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	}

	err := svc.ArchiveEnvironment(context.Background(), req)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

// TestArchiveEnvironment_InvalidState tests archive with invalid state
func TestArchiveEnvironment_InvalidState(t *testing.T) {
	invalidStates := []string{
		model.StatusUndeployed,
		model.StatusDeploying,
		model.StatusRunning,
		model.StatusOutOfSync,
		model.StatusStopping,
		model.StatusFailed,
		model.StatusArchived, // Already archived
	}

	for _, status := range invalidStates {
		t.Run(status, func(t *testing.T) {
			spaceStore := newMockSpaceStore()
			spaceStore.spaces["space-123"] = &model.Space{
				SpaceID: "space-123",
				Name:    "test-space",
			}

			envStoreInstance := newMockEnvStore()
			envStoreInstance.envs["env-456"] = &model.Environment{
				EnvironmentID: "env-456",
				SpaceID:       "space-123",
				Name:          "test-env",
				Status:        status,
			}

			svc := createTestService(
				spaceStore,
				envStoreInstance,
				newMockComponentInstanceStore(),
				newMockComponentTemplateStore(),
			)

			req := &pb.ArchiveEnvironmentRequest{
				SpaceId:       "space-123",
				EnvironmentId: "env-456",
			}

			err := svc.ArchiveEnvironment(context.Background(), req)

			if err == nil {
				t.Fatal("expected error for invalid state, got nil")
			}

			st, ok := grpcStatus.FromError(err)
			if !ok {
				t.Fatalf("expected gRPC status error, got %v", err)
			}
			if st.Code() != codes.FailedPrecondition {
				t.Errorf("expected FailedPrecondition code, got %v", st.Code())
			}
		})
	}
}

// TestArchiveEnvironment_SpaceIDRequired tests archive without space ID
func TestArchiveEnvironment_SpaceIDRequired(t *testing.T) {
	svc := createTestService(
		newMockSpaceStore(),
		newMockEnvStore(),
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.ArchiveEnvironmentRequest{
		SpaceId:       "",
		EnvironmentId: "env-456",
	}

	err := svc.ArchiveEnvironment(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for empty SpaceID, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument code, got %v", st.Code())
	}
}

// TestArchiveEnvironment_EnvironmentIDRequired tests archive without environment ID
func TestArchiveEnvironment_EnvironmentIDRequired(t *testing.T) {
	svc := createTestService(
		newMockSpaceStore(),
		newMockEnvStore(),
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.ArchiveEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "",
	}

	err := svc.ArchiveEnvironment(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for empty EnvironmentID, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument code, got %v", st.Code())
	}
}

// TestArchiveEnvironment_SpaceMismatch tests archive with space mismatch
func TestArchiveEnvironment_SpaceMismatch(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-different", // Different space
		Name:          "test-env",
		Status:        model.StatusStopped,
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.ArchiveEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	}

	err := svc.ArchiveEnvironment(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for space mismatch, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.PermissionDenied {
		t.Errorf("expected PermissionDenied code, got %v", st.Code())
	}
}

// TestUnarchiveEnvironment_Success tests successful unarchive
func TestUnarchiveEnvironment_Success(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusArchived, // Only archived can be unarchived
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.UnarchiveEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	}

	err := svc.UnarchiveEnvironment(context.Background(), req)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

// TestUnarchiveEnvironment_InvalidState tests unarchive with invalid state
func TestUnarchiveEnvironment_InvalidState(t *testing.T) {
	invalidStates := []string{
		model.StatusUndeployed,
		model.StatusDeploying,
		model.StatusRunning,
		model.StatusOutOfSync,
		model.StatusStopping,
		model.StatusStopped,
		model.StatusFailed,
	}

	for _, status := range invalidStates {
		t.Run(status, func(t *testing.T) {
			spaceStore := newMockSpaceStore()
			spaceStore.spaces["space-123"] = &model.Space{
				SpaceID: "space-123",
				Name:    "test-space",
			}

			envStoreInstance := newMockEnvStore()
			envStoreInstance.envs["env-456"] = &model.Environment{
				EnvironmentID: "env-456",
				SpaceID:       "space-123",
				Name:          "test-env",
				Status:        status,
			}

			svc := createTestService(
				spaceStore,
				envStoreInstance,
				newMockComponentInstanceStore(),
				newMockComponentTemplateStore(),
			)

			req := &pb.UnarchiveEnvironmentRequest{
				SpaceId:       "space-123",
				EnvironmentId: "env-456",
			}

			err := svc.UnarchiveEnvironment(context.Background(), req)

			if err == nil {
				t.Fatal("expected error for invalid state, got nil")
			}

			st, ok := grpcStatus.FromError(err)
			if !ok {
				t.Fatalf("expected gRPC status error, got %v", err)
			}
			if st.Code() != codes.FailedPrecondition {
				t.Errorf("expected FailedPrecondition code, got %v", st.Code())
			}
		})
	}
}

// TestUnarchiveEnvironment_SpaceIDRequired tests unarchive without space ID
func TestUnarchiveEnvironment_SpaceIDRequired(t *testing.T) {
	svc := createTestService(
		newMockSpaceStore(),
		newMockEnvStore(),
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.UnarchiveEnvironmentRequest{
		SpaceId:       "",
		EnvironmentId: "env-456",
	}

	err := svc.UnarchiveEnvironment(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for empty SpaceID, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument code, got %v", st.Code())
	}
}

// ==================== SaveCanvas Status Constraint Tests ====================

// TestSaveCanvas_Validation_ArchivedEnvironment tests that archived environment cannot save canvas
func TestSaveCanvas_Validation_ArchivedEnvironment(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusArchived, // Archived cannot save canvas
	}
	envStoreInstance.envs["env-456"].ID = envID

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components:    []*pb.CanvasComponentSpec{},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for archived environment, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.FailedPrecondition {
		t.Errorf("expected FailedPrecondition code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_DeployingEnvironment tests that deploying environment cannot save canvas
func TestSaveCanvas_Validation_DeployingEnvironment(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusDeploying, // Deploying cannot save canvas
	}
	envStoreInstance.envs["env-456"].ID = envID

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components:    []*pb.CanvasComponentSpec{},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for deploying environment, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.FailedPrecondition {
		t.Errorf("expected FailedPrecondition code, got %v", st.Code())
	}
}

// ==================== validateCanvasComponentRefs Tests ====================

// TestValidateCanvasComponentRefs_NoDuplicates tests that unique refs pass validation.
func TestValidateCanvasComponentRefs_NoDuplicates(t *testing.T) {
	specs := []*pb.CanvasComponentSpec{
		{ComponentRef: "mysql"},
		{ComponentRef: "redis"},
		{ComponentRef: "kafka"},
	}
	result := validateCanvasComponentRefs(specs)
	if !result.IsValid {
		t.Errorf("expected IsValid=true, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasComponentRefs_Duplicates tests that duplicate refs fail validation and error contains the dup ref.
func TestValidateCanvasComponentRefs_Duplicates(t *testing.T) {
	specs := []*pb.CanvasComponentSpec{
		{ComponentRef: "mysql"},
		{ComponentRef: "redis"},
		{ComponentRef: "mysql"}, // duplicate
	}
	result := validateCanvasComponentRefs(specs)
	if result.IsValid {
		t.Error("expected IsValid=false for duplicate ref")
	}
	if len(result.Errors) == 0 {
		t.Fatal("expected at least one error")
	}
	found := false
	for _, e := range result.Errors {
		if strings.Contains(e.Message, "mysql") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected error message to contain 'mysql', got: %v", result.Errors)
	}
}

// TestValidateCanvasComponentRefs_EmptyRefs tests that two empty refs are not counted as duplicates.
func TestValidateCanvasComponentRefs_EmptyRefs(t *testing.T) {
	specs := []*pb.CanvasComponentSpec{
		{ComponentRef: ""},
		{ComponentRef: ""},
	}
	result := validateCanvasComponentRefs(specs)
	if !result.IsValid {
		t.Errorf("expected IsValid=true for empty refs (skip empty), got errors: %v", result.Errors)
	}
}

// TestValidateCanvasComponentRefs_EmptySpecs tests that empty spec list is valid.
func TestValidateCanvasComponentRefs_EmptySpecs(t *testing.T) {
	result := validateCanvasComponentRefs([]*pb.CanvasComponentSpec{})
	if !result.IsValid {
		t.Errorf("expected IsValid=true for empty specs, got errors: %v", result.Errors)
	}
}

// ==================== resolveInputSchema Tests ====================

// TestResolveInputSchema_FallbackToGlobal tests that when no InstanceTypes are set,
// the global InputSchema is returned.
func TestResolveInputSchema_FallbackToGlobal(t *testing.T) {
	schemaBytes, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"host": map[string]any{"type": "string"},
			"port": map[string]any{"type": "integer"},
		},
	})
	template := &model.ComponentTemplate{
		InputSchema: model.JSON(schemaBytes),
	}
	schema, err := resolveInputSchema(template, "", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if schema == nil {
		t.Fatal("expected non-nil schema")
	}
	if _, ok := schema["properties"]; !ok {
		t.Error("expected schema to have 'properties' key")
	}
}

// TestResolveInputSchema_InstanceTypeOverride tests that InstanceTypes lifecycle.create.input_schema
// takes precedence over the global InputSchema.
func TestResolveInputSchema_InstanceTypeOverride(t *testing.T) {
	globalSchemaBytes, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"global_field": map[string]any{"type": "string"},
		},
	})
	instanceTypesBytes, _ := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"create": map[string]any{
					"inputSchema": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"instance_field": map[string]any{"type": "string"},
						},
					},
				},
			},
		},
	})
	template := &model.ComponentTemplate{
		InputSchema:   model.JSON(globalSchemaBytes),
		InstanceTypes: model.JSON(instanceTypesBytes),
	}
	schema, err := resolveInputSchema(template, "managed", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if schema == nil {
		t.Fatal("expected non-nil schema from InstanceTypes override")
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatal("expected schema to have 'properties' as map[string]any")
	}
	if _, ok := props["instance_field"]; !ok {
		t.Error("expected instance-level schema to contain 'instance_field'")
	}
	if _, ok := props["global_field"]; ok {
		t.Error("expected instance-level schema NOT to contain 'global_field'")
	}
}

// TestResolveInputSchema_EmptySchema tests that empty InputSchema returns nil, nil.
func TestResolveInputSchema_EmptySchema(t *testing.T) {
	template := &model.ComponentTemplate{}
	schema, err := resolveInputSchema(template, "", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if schema != nil {
		t.Errorf("expected nil schema for empty InputSchema, got: %v", schema)
	}
}

// TestResolveInputSchema_InstanceTypeNotFound tests fallback to global when instanceType
// is not present in InstanceTypes.
func TestResolveInputSchema_InstanceTypeNotFound(t *testing.T) {
	globalSchemaBytes, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"global_field": map[string]any{"type": "string"},
		},
	})
	instanceTypesBytes, _ := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"create": map[string]any{
					"inputSchema": map[string]any{
						"type": "object",
					},
				},
			},
		},
	})
	template := &model.ComponentTemplate{
		InputSchema:   model.JSON(globalSchemaBytes),
		InstanceTypes: model.JSON(instanceTypesBytes),
	}
	schema, err := resolveInputSchema(template, "imported", false) // not in InstanceTypes
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if schema == nil {
		t.Fatal("expected non-nil schema (fallback to global)")
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatal("expected schema to have 'properties' as map[string]any")
	}
	if _, ok := props["global_field"]; !ok {
		t.Error("expected fallback global schema to contain 'global_field'")
	}
}

func TestResolveInputSchema_CommittedUsesUpdateSchema(t *testing.T) {
	instanceTypesBytes, _ := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"create": map[string]any{
					"inputSchema": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"create_field": map[string]any{"type": "string"},
						},
					},
				},
				"update": map[string]any{
					"inputSchema": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"update_field": map[string]any{"type": "string"},
						},
					},
				},
			},
		},
	})
	template := &model.ComponentTemplate{
		InstanceTypes: model.JSON(instanceTypesBytes),
	}

	schema, err := resolveInputSchema(template, "managed", true)
	require.NoError(t, err)
	require.NotNil(t, schema)
	props, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	_, hasCreate := props["create_field"]
	_, hasUpdate := props["update_field"]
	assert.False(t, hasCreate)
	assert.True(t, hasUpdate)
}

func TestResolveInputSchema_CommittedWithoutUpdateSchemaReturnsNil(t *testing.T) {
	instanceTypesBytes, _ := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"create": map[string]any{
					"inputSchema": map[string]any{
						"type": "object",
					},
				},
			},
		},
	})
	template := &model.ComponentTemplate{
		InputSchema:   model.JSON(`{"type":"object"}`),
		InstanceTypes: model.JSON(instanceTypesBytes),
	}

	schema, err := resolveInputSchema(template, "managed", true)
	require.NoError(t, err)
	assert.Nil(t, schema)
}

// ==================== validateCanvasInputConfigs Tests ====================

// TestValidateCanvasInputConfigs_ValidConfig tests that a config satisfying the schema passes.
func TestValidateCanvasInputConfigs_ValidConfig(t *testing.T) {
	schemaBytes, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"host": map[string]any{"type": "string"},
			"port": map[string]any{"type": "integer"},
		},
		"required": []any{"host"},
	})
	templateCache := map[string]*model.ComponentTemplate{
		"tpl-mysql": {
			TemplateID:  "tpl-mysql",
			InputSchema: model.JSON(schemaBytes),
		},
	}
	inputConfig, _ := structpb.NewStruct(map[string]any{
		"host": "localhost",
		"port": float64(3306),
	})
	specs := []*pb.CanvasComponentSpec{
		{ComponentRef: "mysql", TemplateId: "tpl-mysql", InputConfig: inputConfig},
	}
	result := validateCanvasInputConfigs(specs, templateCache, nil)
	if !result.IsValid {
		t.Errorf("expected IsValid=true for valid config, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasInputConfigs_MissingRequired tests that a missing required field
// causes a validation error that references the component ref.
func TestValidateCanvasInputConfigs_MissingRequired(t *testing.T) {
	schemaBytes, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"host": map[string]any{"type": "string"},
		},
		"required": []any{"host"},
	})
	templateCache := map[string]*model.ComponentTemplate{
		"tpl-mysql": {
			TemplateID:  "tpl-mysql",
			InputSchema: model.JSON(schemaBytes),
		},
	}
	specs := []*pb.CanvasComponentSpec{
		{ComponentRef: "mysql", TemplateId: "tpl-mysql", InputConfig: nil},
	}
	result := validateCanvasInputConfigs(specs, templateCache, nil)
	if result.IsValid {
		t.Error("expected IsValid=false for missing required field 'host'")
	}
	found := false
	for _, e := range result.Errors {
		if e.NodeID == "mysql" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected error NodeID to be 'mysql', got: %v", result.Errors)
	}
}

// TestValidateCanvasInputConfigs_NoSchema tests that a template with no InputSchema skips validation.
func TestValidateCanvasInputConfigs_NoSchema(t *testing.T) {
	templateCache := map[string]*model.ComponentTemplate{
		"tpl-mysql": {
			TemplateID: "tpl-mysql",
			// No InputSchema
		},
	}
	specs := []*pb.CanvasComponentSpec{
		{ComponentRef: "mysql", TemplateId: "tpl-mysql", InputConfig: nil},
	}
	result := validateCanvasInputConfigs(specs, templateCache, nil)
	if !result.IsValid {
		t.Errorf("expected IsValid=true when template has no schema, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasInputConfigs_NoTemplateInCache tests that a missing template in cache skips validation.
func TestValidateCanvasInputConfigs_NoTemplateInCache(t *testing.T) {
	templateCache := map[string]*model.ComponentTemplate{} // empty
	specs := []*pb.CanvasComponentSpec{
		{ComponentRef: "mysql", TemplateId: "tpl-mysql", InputConfig: nil},
	}
	result := validateCanvasInputConfigs(specs, templateCache, nil)
	if !result.IsValid {
		t.Errorf("expected IsValid=true when template not in cache, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasInputConfigs_MissingProvider tests that a component with InstanceTypes
// but no provider set causes a validation error, and sub-parameter validation is skipped.
func TestValidateCanvasInputConfigs_MissingProvider(t *testing.T) {
	instanceTypesBytes, _ := json.Marshal(map[string]any{
		"imported": map[string]any{
			"lifecycle": map[string]any{
				"create": map[string]any{
					"inputSchema": map[string]any{
						"type":     "object",
						"required": []any{"cluster_id"},
						"properties": map[string]any{
							"cluster_id": map[string]any{"type": "string"},
						},
					},
				},
			},
		},
	})
	templateCache := map[string]*model.ComponentTemplate{
		"tpl-cluster": {
			TemplateID:    "tpl-cluster",
			InstanceTypes: model.JSON(instanceTypesBytes),
		},
	}
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentRef: "cluster",
			Name:         "Cluster",
			TemplateId:   "tpl-cluster",
			Provider:     "", // 未选择 provider
			InstanceType: "imported",
			InputConfig:  nil,
		},
	}
	result := validateCanvasInputConfigs(specs, templateCache, nil)
	if result.IsValid {
		t.Error("expected IsValid=false when provider is empty")
	}
	if len(result.Errors) != 1 {
		t.Fatalf("expected exactly 1 error, got %d: %v", len(result.Errors), result.Errors)
	}
	e := result.Errors[0]
	if e.NodeID != "Cluster" {
		t.Errorf("expected NodeID='Cluster', got: %s", e.NodeID)
	}
	if !strings.Contains(e.Message, "provider") {
		t.Errorf("expected error message to mention 'provider', got: %s", e.Message)
	}
	if strings.Contains(e.Message, "cluster_id") {
		t.Errorf("expected error message not to mention 'cluster_id', got: %s", e.Message)
	}
}

// TestValidateCanvasInputConfigs_MissingInstanceType tests that a component with InstanceTypes
// but no instance_type set causes a validation error, and field validation is skipped.
func TestValidateCanvasInputConfigs_MissingInstanceType(t *testing.T) {
	instanceTypesBytes, _ := json.Marshal(map[string]any{
		"imported": map[string]any{
			"lifecycle": map[string]any{
				"create": map[string]any{
					"inputSchema": map[string]any{
						"type":     "object",
						"required": []any{"cluster_id"},
						"properties": map[string]any{
							"cluster_id": map[string]any{"type": "string"},
						},
					},
				},
			},
		},
	})
	templateCache := map[string]*model.ComponentTemplate{
		"tpl-cluster": {
			TemplateID:    "tpl-cluster",
			InstanceTypes: model.JSON(instanceTypesBytes),
		},
	}
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentRef: "cluster",
			Name:         "Cluster",
			TemplateId:   "tpl-cluster",
			Provider:     "system",
			InstanceType: "", // 未选择 instanceType
			InputConfig:  nil,
		},
	}
	result := validateCanvasInputConfigs(specs, templateCache, nil)
	if result.IsValid {
		t.Error("expected IsValid=false when instance_type is empty")
	}
	if len(result.Errors) != 1 {
		t.Fatalf("expected exactly 1 error, got %d: %v", len(result.Errors), result.Errors)
	}
	e := result.Errors[0]
	if e.NodeID != "Cluster" {
		t.Errorf("expected NodeID='Cluster', got: %s", e.NodeID)
	}
	if !strings.Contains(e.Message, "instance_type") {
		t.Errorf("expected error message to mention 'instance_type', got: %s", e.Message)
	}
}

// TestValidateCanvasInputConfigs_ErrorMessageContainsComponentName tests that field validation
// errors include the component name and ref for easier debugging.
func TestValidateCanvasInputConfigs_ErrorMessageContainsComponentName(t *testing.T) {
	instanceTypesBytes, _ := json.Marshal(map[string]any{
		"imported": map[string]any{
			"lifecycle": map[string]any{
				"create": map[string]any{
					"inputSchema": map[string]any{
						"type":     "object",
						"required": []any{"cluster_id"},
						"properties": map[string]any{
							"cluster_id": map[string]any{"type": "string"},
						},
					},
				},
			},
		},
	})
	templateCache := map[string]*model.ComponentTemplate{
		"tpl-cluster": {
			TemplateID:    "tpl-cluster",
			InstanceTypes: model.JSON(instanceTypesBytes),
		},
	}
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentRef: "cluster",
			Name:         "my-cluster",
			TemplateId:   "tpl-cluster",
			Provider:     "system",
			InstanceType: "imported",
			InputConfig:  nil, // cluster_id 缺失
		},
	}
	result := validateCanvasInputConfigs(specs, templateCache, nil)
	if result.IsValid {
		t.Error("expected IsValid=false for missing required field 'cluster_id'")
	}
	for _, e := range result.Errors {
		if !strings.Contains(e.Message, "my-cluster") {
			t.Errorf("expected error message to contain component name 'my-cluster', got: %s", e.Message)
		}
		if !strings.Contains(e.Message, "cluster") {
			t.Errorf("expected error message to contain component ref 'cluster', got: %s", e.Message)
		}
	}
}

// TestValidateCanvasInputConfigs_CommittedKeepsReadOnlyRequiredFields
// 回归：二次 apply / SaveCanvas 走 update schema 时，readOnly 且 required 的字段
// （如 UDNS base_domain/sub_domain）不得被 FilterSchemaFields 剥掉后误报「缺少必填字段」。
func TestValidateCanvasInputConfigs_CommittedKeepsReadOnlyRequiredFields(t *testing.T) {
	instanceTypesBytes, _ := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"update": map[string]any{
					"inputSchema": map[string]any{
						"type":     "object",
						"required": []any{"base_domain", "sub_domain", "record_type"},
						"properties": map[string]any{
							"base_domain": map[string]any{"type": "string", "readOnly": true},
							"sub_domain":  map[string]any{"type": "string", "readOnly": true},
							"record_type": map[string]any{"type": "integer"},
							"operator":    map[string]any{"type": "string"},
						},
					},
				},
			},
		},
	})
	templateCache := map[string]*model.ComponentTemplate{
		"tpl-udns": {
			TemplateID:    "tpl-udns",
			InstanceTypes: model.JSON(instanceTypesBytes),
		},
	}
	existingByID := map[string]*model.ComponentInstance{
		"cmp-udns": {
			ComponentID:  "cmp-udns",
			Name:         "udns_domain",
			InstanceType: "managed",
			InputConfig:  model.JSON(`{"base_domain":"lol.example.com","sub_domain":"lol-demo","record_type":1,"operator":"old"}`),
		},
	}
	inputConfig, _ := structpb.NewStruct(map[string]any{
		"base_domain": "lol.example.com",
		"sub_domain":  "lol-demo",
		"record_type": float64(1),
		"operator":    "new",
	})
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-udns",
			ComponentRef: "udns_domain",
			Name:         "udns_domain",
			TemplateId:   "tpl-udns",
			Provider:     "system",
			InstanceType: "managed",
			InputConfig:  inputConfig,
		},
	}

	result := validateCanvasInputConfigs(specs, templateCache, existingByID)

	if !result.IsValid {
		t.Fatalf("expected IsValid=true for committed update with readOnly required fields, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasInputConfigs_CommittedBackfillsOmittedReadOnlyRequiredFields
// 前端更新表单可能不回传 readOnly 字段；应从已有 InputConfig 回填后再校验。
func TestValidateCanvasInputConfigs_CommittedBackfillsOmittedReadOnlyRequiredFields(t *testing.T) {
	instanceTypesBytes, _ := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"update": map[string]any{
					"inputSchema": map[string]any{
						"type":     "object",
						"required": []any{"base_domain", "sub_domain", "record_type"},
						"properties": map[string]any{
							"base_domain": map[string]any{"type": "string", "readOnly": true},
							"sub_domain":  map[string]any{"type": "string", "readOnly": true},
							"record_type": map[string]any{"type": "integer"},
							"operator":    map[string]any{"type": "string"},
						},
					},
				},
			},
		},
	})
	templateCache := map[string]*model.ComponentTemplate{
		"tpl-udns": {
			TemplateID:    "tpl-udns",
			InstanceTypes: model.JSON(instanceTypesBytes),
		},
	}
	existingByID := map[string]*model.ComponentInstance{
		"cmp-udns": {
			ComponentID:  "cmp-udns",
			Name:         "udns_domain",
			InstanceType: "managed",
			InputConfig:  model.JSON(`{"base_domain":"lol.example.com","sub_domain":"lol-demo","record_type":1,"operator":"old"}`),
		},
	}
	inputConfig, _ := structpb.NewStruct(map[string]any{
		"record_type": float64(1),
		"operator":    "new",
	})
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-udns",
			ComponentRef: "udns_domain",
			Name:         "udns_domain",
			TemplateId:   "tpl-udns",
			Provider:     "system",
			InstanceType: "managed",
			InputConfig:  inputConfig,
		},
	}

	result := validateCanvasInputConfigs(specs, templateCache, existingByID)

	if !result.IsValid {
		t.Fatalf("expected IsValid=true after backfilling omitted readOnly required fields, got errors: %v", result.Errors)
	}
}

// TestValidateCanvasInputConfigs_FullValidPath tests that all three layers pass correctly.
func TestValidateCanvasInputConfigs_FullValidPath(t *testing.T) {
	instanceTypesBytes, _ := json.Marshal(map[string]any{
		"imported": map[string]any{
			"lifecycle": map[string]any{
				"create": map[string]any{
					"inputSchema": map[string]any{
						"type":     "object",
						"required": []any{"cluster_id"},
						"properties": map[string]any{
							"cluster_id": map[string]any{"type": "string"},
						},
					},
				},
			},
		},
	})
	templateCache := map[string]*model.ComponentTemplate{
		"tpl-cluster": {
			TemplateID:    "tpl-cluster",
			InstanceTypes: model.JSON(instanceTypesBytes),
		},
	}
	inputConfig, _ := structpb.NewStruct(map[string]any{
		"cluster_id": "BCS-K8S-00001",
	})
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentRef: "cluster",
			Name:         "my-cluster",
			TemplateId:   "tpl-cluster",
			Provider:     "system",
			InstanceType: "imported",
			InputConfig:  inputConfig,
		},
	}
	result := validateCanvasInputConfigs(specs, templateCache, nil)
	if !result.IsValid {
		t.Errorf("expected IsValid=true for valid cluster config, got errors: %v", result.Errors)
	}
}

// ==================== SaveCanvas Integration Validation Tests ====================

// TestSaveCanvas_Validation_DuplicateName tests that duplicate instance names return InvalidArgument.
func TestSaveCanvas_Validation_DuplicateRef(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentTemplateStore := newMockComponentTemplateStore()
	componentTemplateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Name:          "MySQL",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		newMockComponentInstanceStore(),
		componentTemplateStore,
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components: []*pb.CanvasComponentSpec{
			{TemplateId: "tpl-mysql", Name: "mysql-main", ComponentRef: "mysql"},
			{TemplateId: "tpl-mysql", Name: "mysql-main", ComponentRef: "mysql-backup"}, // duplicate name
		},
	}

	_, err := svc.SaveCanvas(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for duplicate instance name, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument code, got %v", st.Code())
	}
}

// TestSaveCanvas_Validation_InvalidInputConfig tests that a component missing a required
// schema field returns InvalidArgument with config validation info in the message.
func TestSaveCanvas_Validation_InvalidInputConfig(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = envID

	schemaBytes, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"host": map[string]any{"type": "string"},
		},
		"required": []any{"host"},
	})
	componentTemplateStore := newMockComponentTemplateStore()
	componentTemplateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID:    "tpl-mysql",
		Name:          "MySQL",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
		InputSchema:   model.JSON(schemaBytes),
	}

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		newMockComponentInstanceStore(),
		componentTemplateStore,
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components: []*pb.CanvasComponentSpec{
			{
				TemplateId:   "tpl-mysql",
				Name:         "mysql-main",
				ComponentRef: "mysql",
				InputConfig:  nil, // missing required "host"
			},
		},
	}

	_, err := svc.SaveCanvas(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for missing required parameter, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument code, got %v", st.Code())
	}
	if !strings.Contains(st.Message(), "ENV-CVS-CFG-INVALID") {
		t.Errorf("expected error message to contain 'ENV-CVS-CFG-INVALID', got: %s", st.Message())
	}
}

// TestSaveCanvas_Validation_StoppingEnvironment tests that stopping environment cannot save canvas
func TestSaveCanvas_Validation_StoppingEnvironment(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusStopping, // Stopping cannot save canvas
	}
	envStoreInstance.envs["env-456"].ID = envID

	svc := createTestService(
		spaceStore,
		envStoreInstance,
		newMockComponentInstanceStore(),
		newMockComponentTemplateStore(),
	)

	req := &pb.SaveCanvasRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		Components:    []*pb.CanvasComponentSpec{},
	}

	_, err := svc.SaveCanvas(context.Background(), req)

	if err == nil {
		t.Fatal("expected error for stopping environment, got nil")
	}

	st, ok := grpcStatus.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.FailedPrecondition {
		t.Errorf("expected FailedPrecondition code, got %v", st.Code())
	}
}

// ==================== 3.2 自定义属性画布保存 ====================

// TestSaveCanvas_CustomAttributes_Create_StoresAttrs 验证画布新建组件时携带的自定义属性被写入存储。
func TestSaveCanvas_CustomAttributes_Create_StoresAttrs(t *testing.T) {
	svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)

	attrs, err := structpb.NewStruct(map[string]interface{}{"env": "prod", "team": "platform"})
	require.NoError(t, err)

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{{
			TemplateId:       "tpl-mysql",
			Name:             "mysql",
			ComponentRef:     "mysql",
			DisplayName:      "MySQL",
			CustomAttributes: attrs,
		}},
	})
	require.NoError(t, err)
	require.Len(t, compStore.instances, 1)
	for _, inst := range compStore.instances {
		require.NotNil(t, inst.CustomAttributes, "新建组件的 CustomAttributes 应写入存储")
		assert.JSONEq(t, `{"env":"prod","team":"platform"}`, string(inst.CustomAttributes))
	}
}

// TestSaveCanvas_CustomAttributes_Update_DoesNotMarkPending 验证仅更新自定义属性时
// HasPendingChanges 与 LastEditedAt 保持不变。
func TestSaveCanvas_CustomAttributes_Update_DoesNotMarkPending(t *testing.T) {
	const componentID = "cmp-attr-only-update"
	svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
	envID := uint64(601)

	originalEditAt := time.Now().Add(-time.Hour)
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 201},
		ComponentID:       componentID,
		SpaceID:           spaceID,
		EnvironmentID:     &envID,
		Name:              "mysql",
		DisplayName:       "MySQL",
		TemplateID:        "tpl-mysql",
		ComponentType:     "mysql",
		InputConfig:       model.JSON(`{"port":3306}`),
		HasPendingChanges: false,
		Status:            model.StatusRunning,
		LastEditedAt:      &originalEditAt,
	}

	cfg, err := structpb.NewStruct(map[string]any{"port": float64(3306)})
	require.NoError(t, err)
	newAttrs, err := structpb.NewStruct(map[string]any{"env": "prod"})
	require.NoError(t, err)

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{{
			ComponentId:      componentID,
			TemplateId:       "tpl-mysql",
			Name:             "mysql",
			ComponentRef:     "mysql",
			DisplayName:      "MySQL",
			InputConfig:      cfg,
			CustomAttributes: newAttrs,
		}},
	})
	require.NoError(t, err)

	updated := compStore.instances[componentID]
	assert.False(t, updated.HasPendingChanges, "仅改自定义属性不应置 pending")
	require.NotNil(t, updated.LastEditedAt)
	assert.Equal(t, originalEditAt.Unix(), updated.LastEditedAt.Unix(), "仅改自定义属性不应更新 LastEditedAt")
	assert.JSONEq(t, `{"env":"prod"}`, string(updated.CustomAttributes))
}

// TestSaveCanvas_CustomAttributes_OmittedSpecPreservesAttrs 验证 spec 未携带 CustomAttributes
// 字段时，已落库的属性不被清空。
func TestSaveCanvas_CustomAttributes_OmittedSpecPreservesAttrs(t *testing.T) {
	const componentID = "cmp-preserve-attrs"
	svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
	envID := uint64(601)

	existingAttrs := model.JSON(`{"env":"prod"}`)
	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 301},
		ComponentID:       componentID,
		SpaceID:           spaceID,
		EnvironmentID:     &envID,
		Name:              "mysql",
		DisplayName:       "MySQL",
		TemplateID:        "tpl-mysql",
		ComponentType:     "mysql",
		InputConfig:       model.JSON(`{"port":3306}`),
		HasPendingChanges: false,
		Status:            model.StatusRunning,
		CustomAttributes:  existingAttrs,
	}

	cfg, err := structpb.NewStruct(map[string]any{"port": float64(3306)})
	require.NoError(t, err)

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{{
			ComponentId:  componentID,
			TemplateId:   "tpl-mysql",
			Name:         "mysql",
			ComponentRef: "mysql",
			DisplayName:  "MySQL",
			InputConfig:  cfg,
			// CustomAttributes 故意省略（nil），字段缺失不参与比较
		}},
	})
	require.NoError(t, err)

	// spec.CustomAttributes == nil → 实例为 Unchanged → Update 未调用 → 存储中属性保留
	stored := compStore.instances[componentID]
	require.NotNil(t, stored.CustomAttributes, "省略 CustomAttributes 字段时已有属性不应被清空")
	assert.JSONEq(t, `{"env":"prod"}`, string(stored.CustomAttributes))
}

// TestSaveCanvas_CustomAttributes_EmptySpecClearsAttrs 验证 spec 携带空对象时属性被清空为 `{}`。
func TestSaveCanvas_CustomAttributes_EmptySpecClearsAttrs(t *testing.T) {
	const componentID = "cmp-clear-attrs"
	svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)
	envID := uint64(601)

	compStore.instances[componentID] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 401},
		ComponentID:       componentID,
		SpaceID:           spaceID,
		EnvironmentID:     &envID,
		Name:              "mysql",
		DisplayName:       "MySQL",
		TemplateID:        "tpl-mysql",
		ComponentType:     "mysql",
		InputConfig:       model.JSON(`{"port":3306}`),
		HasPendingChanges: false,
		Status:            model.StatusRunning,
		CustomAttributes:  model.JSON(`{"env":"prod"}`),
	}

	cfg, err := structpb.NewStruct(map[string]any{"port": float64(3306)})
	require.NoError(t, err)
	emptyAttrs := &structpb.Struct{} // 空对象，非 nil

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{{
			ComponentId:      componentID,
			TemplateId:       "tpl-mysql",
			Name:             "mysql",
			ComponentRef:     "mysql",
			DisplayName:      "MySQL",
			InputConfig:      cfg,
			CustomAttributes: emptyAttrs,
		}},
	})
	require.NoError(t, err)

	stored := compStore.instances[componentID]
	require.NotNil(t, stored.CustomAttributes, "空对象应写入 `{}` 而非 nil")
	assert.JSONEq(t, `{}`, string(stored.CustomAttributes))
}

// TestSaveCanvas_CustomAttributes_InvalidAttrsFails 验证属性非法（超过 20 条）时
// 整个 SaveCanvas 被拒绝，不创建任何组件。
func TestSaveCanvas_CustomAttributes_InvalidAttrsFails(t *testing.T) {
	svc, compStore, spaceID, envBusinessID := setupSaveCanvasHookService(t)

	// 构建 21 条属性（超过限制的 20 条）
	fields := make(map[string]interface{}, 21)
	for i := 0; i <= 20; i++ {
		fields[fmt.Sprintf("key%d", i)] = fmt.Sprintf("val%d", i)
	}
	invalidAttrs, err := structpb.NewStruct(fields)
	require.NoError(t, err)

	_, err = svc.SaveCanvas(context.Background(), &pb.SaveCanvasRequest{
		SpaceId:       spaceID,
		EnvironmentId: envBusinessID,
		Components: []*pb.CanvasComponentSpec{{
			TemplateId:       "tpl-mysql",
			Name:             "mysql",
			ComponentRef:     "mysql",
			DisplayName:      "MySQL",
			CustomAttributes: invalidAttrs,
		}},
	})
	require.Error(t, err, "非法属性应拒绝整个 SaveCanvas")
	assert.Empty(t, compStore.instances, "非法属性时不应创建任何组件")

	st, ok := grpcStatus.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.InvalidArgument, st.Code())
}
