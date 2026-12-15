// Package task provides package functionality.
package task

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/internal/task/action"
	"github.com/Tencent/bk-env-governance/internal/task/callback"
	"github.com/Tencent/bk-env-governance/internal/task/engine"
	"github.com/Tencent/bk-env-governance/internal/task/engine/fastflowdev"
	"github.com/Tencent/bk-env-governance/internal/task/rendermerge"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/lock"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
	"github.com/Tencent/bk-env-governance/pkg/templateutil"

	"github.com/samber/lo"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

const (
	pluginActionCreate = "create"
	pluginActionUpdate = "update"
	pluginActionDelete = "delete"
	pluginActionGet    = "get"
)

var createRetryOutputFields = map[string]struct{}{
	"cluster_id":     {},
	"task_id":        {},
	"project_id":     {},
	"business_id":    {},
	"cluster_name":   {},
	"region":         {},
	"vpc_id":         {},
	"application_id": {},
	"listener_id":    {},
	"cloud_id":       {},
	"ticket_id":      {},
	"ticket_url":     {},
}

const (
	pluginServiceLifecycleHook = "lifecycle-hook"
	resourceTypeHook           = "hook"
	resourceTypeRowCleanup     = "row_cleanup"
	defaultStepTimeoutSeconds  = int32(600)
)

// hookStepKey builds the step key for a lifecycle hook step.
func hookStepKey(action, phase, hookName string) string {
	return action + "#" + phase + "#" + hookName
}

func hookStepDisplayName(hook model.ComponentHook, action string) string {
	name := strings.TrimSpace(hook.DisplayName)
	if name == "" {
		name = hook.Name
	}
	return fmt.Sprintf("%s-%s-hook-%s", name, action, hook.Name)
}

// rowCleanupStepKey builds the step key for the row_cleanup step after afterDelete hooks.
func rowCleanupStepKey(stepRef string) string {
	return "delete#row_cleanup#" + stepRef
}

// filterHooksByEvent returns hooks matching event, sorted by OrderIndex ascending.
func filterHooksByEvent(hooks []model.ComponentHook, event string) []model.ComponentHook {
	var result []model.ComponentHook
	for _, h := range hooks {
		if h.HookEvent == event {
			result = append(result, h)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].OrderIndex < result[j].OrderIndex
	})
	return result
}

// hookEventsForAction returns the before/after event names for a plugin action.
func hookEventsForAction(action string) (beforeEvent, afterEvent string) {
	switch action {
	case pluginActionCreate:
		return model.HookEventBeforeCreate, model.HookEventAfterCreate
	case pluginActionUpdate:
		return model.HookEventBeforeUpdate, model.HookEventAfterUpdate
	case pluginActionDelete:
		return model.HookEventBeforeDelete, model.HookEventAfterDelete
	default:
		return "", ""
	}
}

// configWithoutHooks parses a JSON config and removes the "hooks" key.
func configWithoutHooks(data model.JSON) (map[string]any, error) {
	if len(data) == 0 {
		return make(map[string]any), nil
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	delete(m, "hooks")
	return m, nil
}

// isHooksOnlyDiff reports true when InputConfig and DesiredConfig differ only in the "hooks" field.
func isHooksOnlyDiff(inst *model.ComponentInstance) bool {
	inputMap, err1 := configWithoutHooks(inst.InputConfig)
	desiredMap, err2 := configWithoutHooks(inst.DesiredConfig)
	if err1 != nil || err2 != nil {
		return false
	}
	b1, _ := json.Marshal(inputMap)
	b2, _ := json.Marshal(desiredMap)
	return string(b1) == string(b2)
}

// precomputeDeleteAnchors returns, for each component step ref, the key of the last step
// in its delete chain. Used for building anchored inter-component dependencies so that
// when component A waits for component B to finish deleting, A waits for B's row_cleanup
// (or B's delete step if B has no afterDelete hooks).
func precomputeDeleteAnchors(instances []*model.ComponentInstance) map[string]string {
	anchors := make(map[string]string, len(instances))
	for _, inst := range instances {
		ref := componentNamespace(inst)
		afterHooks := filterHooksByEvent(inst.GetInputHooks(), model.HookEventAfterDelete)
		if len(afterHooks) > 0 {
			anchors[ref] = rowCleanupStepKey(ref)
		} else {
			anchors[ref] = ref
		}
	}
	return anchors
}

func precomputeForwardAnchors(instances []*model.ComponentInstance, actionByRef map[string]string) map[string]string {
	anchors := make(map[string]string, len(instances))
	for _, inst := range instances {
		ref := componentNamespace(inst)
		anchors[ref] = ref

		action := actionByRef[ref]
		if action == pluginActionDelete || action == pluginActionGet {
			continue
		}
		_, afterEvent := hookEventsForAction(action)
		if afterEvent == "" {
			continue
		}
		afterHooks := filterHooksByEvent(inst.GetDesiredHooks(), afterEvent)
		if len(afterHooks) == 0 {
			continue
		}
		anchors[ref] = hookStepKey(action, "after", afterHooks[len(afterHooks)-1].Name)
	}
	return anchors
}

func buildAnchoredForwardDeps(forwardDeps map[string][]string, anchorMap map[string]string) map[string][]string {
	result := make(map[string][]string, len(forwardDeps))
	for ref, deps := range forwardDeps {
		if len(deps) == 0 {
			continue
		}
		anchored := make([]string, len(deps))
		for i, dep := range deps {
			if anchor, ok := anchorMap[dep]; ok {
				anchored[i] = anchor
			} else {
				anchored[i] = dep
			}
		}
		result[ref] = anchored
	}
	return result
}

// buildAnchoredReverseDeps replaces each value in reverseDeps with its delete anchor
// (last step in the delete chain for that component).
func buildAnchoredReverseDeps(reverseDeps map[string][]string, anchorMap map[string]string) map[string][]string {
	result := make(map[string][]string, len(reverseDeps))
	for ref, deps := range reverseDeps {
		if len(deps) == 0 {
			continue
		}
		anchored := make([]string, len(deps))
		for i, dep := range deps {
			if anchor, ok := anchorMap[dep]; ok {
				anchored[i] = anchor
			} else {
				anchored[i] = dep
			}
		}
		result[ref] = anchored
	}
	return result
}

// expandHookSteps expands a single host step into a full lifecycle-hook chain:
//
//	[beforeXxx hooks]  →  host step  →  [afterXxx hooks]  →  [row_cleanup (delete only)]
//
// The hostSpec is modified in place (Dependencies, Params may be adjusted).
func (s *Service) expandHookSteps(
	inst *model.ComponentInstance,
	pluginAction string,
	hostSpec *taskservice.StepSpec,
	onlyPendingAfter ...bool,
) []*taskservice.StepSpec {
	if pluginAction == pluginActionGet {
		return []*taskservice.StepSpec{hostSpec}
	}

	beforeEvent, afterEvent := hookEventsForAction(pluginAction)
	if beforeEvent == "" {
		return []*taskservice.StepSpec{hostSpec}
	}

	var hookList []model.ComponentHook
	switch {
	case pluginAction == pluginActionDelete:
		// Delete always uses InputConfig (the deployed config).
		hookList = inst.GetInputHooks()
	case inst.GetAfterHookPendingEvent() != "" && len(inst.DesiredConfig) == 0:
		// Retrying after a failed required afterCreate/afterUpdate hook: the previous deploy's
		// beforeXxx RunAfter already flushed DesiredConfig → InputConfig and then cleared DesiredConfig
		// via ClearPendingChanges. GetDesiredHooks() would return empty. Fall back to InputConfig so
		// the afterXxx hook chain is still schedulable even if the user hasn't re-saved the form.
		hookList = inst.GetInputHooks()
	default:
		hookList = inst.GetDesiredHooks()
	}

	beforeHooks := filterHooksByEvent(hookList, beforeEvent)
	if len(onlyPendingAfter) > 0 && onlyPendingAfter[0] {
		beforeHooks = nil
	}
	afterHooks := filterHooksByEvent(hookList, afterEvent)

	if len(beforeHooks) == 0 && len(afterHooks) == 0 {
		// No hooks; still apply meta flags.
		s.applyHostStepMetaFlags(inst, pluginAction, hostSpec)
		return []*taskservice.StepSpec{hostSpec}
	}

	var result []*taskservice.StepSpec
	origHostDeps := hostSpec.Dependencies

	// === Before hooks chain ===
	var lastBeforeKey string
	for i, hook := range beforeHooks {
		var hookDeps []string
		if i == 0 {
			hookDeps = origHostDeps
		} else {
			hookDeps = []string{lastBeforeKey}
		}
		hs := s.buildHookStepSpec(inst, hook, pluginAction, "before", hookDeps)
		inheritHostRenderContext(hs, hostSpec, hookDeps)
		result = append(result, hs)
		lastBeforeKey = hs.StepKey
	}

	// === Adjust host step dependencies ===
	if len(beforeHooks) > 0 {
		hostSpec.Dependencies = []string{lastBeforeKey}
	}

	// Apply noop / idempotent_skip flags.
	s.applyHostStepMetaFlags(inst, pluginAction, hostSpec)

	// When afterDelete hooks exist the host step must defer its RunAfter state transition
	// (ClearPendingChanges / Status=undeployed) until row_cleanup completes. Without this,
	// the component would briefly show Status=undeployed while afterDelete hooks are still
	// running, which confuses cleanupRemovedComponentsAfterDelete on task failure.
	if pluginAction == pluginActionDelete && len(afterHooks) > 0 {
		if hostSpec.Params == nil {
			hostSpec.Params = make(map[string]any)
		}
		hostSpec.Params["await_row_cleanup"] = true
	}

	// === Host step ===
	result = append(result, hostSpec)

	// === After hooks chain ===
	hostKey := hostSpec.StepKey
	var lastAfterKey string
	for i, hook := range afterHooks {
		var hookDeps []string
		if i == 0 {
			hookDeps = []string{hostKey}
		} else {
			hookDeps = []string{lastAfterKey}
		}
		// afterDelete hooks must never block row_cleanup. If a required=true hook fails,
		// row_cleanup cannot run and the component row is permanently orphaned. Enforce
		// required=false here as a safety guardrail that mirrors the frontend constraint.
		hookForBuild := hook
		if pluginAction == pluginActionDelete {
			hookForBuild.Required = false
		}
		hs := s.buildHookStepSpec(inst, hookForBuild, pluginAction, "after", hookDeps)
		inheritHostRenderContext(hs, hostSpec, hookDeps)
		if pluginAction == pluginActionDelete {
			// Freeze host's InputConfig + OutputValues so HookExecutor can access
			// them even after row_cleanup removes the DB record.
			frozen := preserveEnvNumberingInFrozenRenderData(buildFrozenRenderData(inst), hostSpec.Params)
			if len(frozen) > 0 {
				hs.Params["render_data"] = frozen
			}
		}
		result = append(result, hs)
		lastAfterKey = hs.StepKey
	}

	// === Row cleanup for delete with afterDelete hooks ===
	if pluginAction == pluginActionDelete && len(afterHooks) > 0 {
		stepRef := componentNamespace(inst)
		cleanupDeps := []string{lastAfterKey}
		result = append(result, buildRowCleanupStepSpec(inst, stepRef, cleanupDeps))
	}

	return result
}

func inheritHostRenderContext(hookSpec, hostSpec *taskservice.StepSpec, hookRenderDeps []string) {
	if hookSpec == nil || hostSpec == nil {
		return
	}
	if hookSpec.Params == nil {
		hookSpec.Params = make(map[string]any)
	}

	renderDeps := mergeRenderDependencies(nil, stringSliceFromParam(hostSpec.Params["render_dependencies"])...)
	renderDeps = mergeRenderDependencies(renderDeps, hookRenderDeps...)
	if len(renderDeps) > 0 {
		hookSpec.Params["render_dependencies"] = renderDeps
	}

	if renderData, ok := hostSpec.Params["render_data"]; ok {
		hookSpec.Params["render_data"] = renderData
	}
}

func mergeRenderDependencies(base []string, items ...string) []string {
	seen := make(map[string]struct{}, len(base)+len(items))
	result := make([]string, 0, len(base)+len(items))
	for _, item := range append(base, items...) {
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	return result
}

func stringSliceFromParam(value any) []string {
	switch v := value.(type) {
	case []string:
		return v
	case []any:
		result := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
		return result
	default:
		return nil
	}
}

// applyHostStepMetaFlags sets noop / idempotent_skip flags on the host step.
func (s *Service) applyHostStepMetaFlags(
	inst *model.ComponentInstance,
	pluginAction string,
	hostSpec *taskservice.StepSpec,
) {
	if hostSpec.Params == nil {
		hostSpec.Params = make(map[string]any)
	}
	// Noop: create 时 DesiredConfig 去掉 hooks 后无宿主字段（CLI/画布仅声明 Hook）。
	// 宿主插件无法也不应被调用，但仍需展开 afterCreate/beforeCreate 链。
	if pluginAction == pluginActionCreate {
		if hostCfg, err := configWithoutHooks(inst.DesiredConfig); err == nil && len(hostCfg) == 0 {
			hostSpec.Params["noop"] = true
		}
	}
	// Noop: config_update where only hooks differ.
	if pluginAction == pluginActionUpdate && isHooksOnlyDiff(inst) {
		hostSpec.Params["noop"] = true
	}
	// Noop: imported instance delete (no plugin call needed, hooks still run).
	if pluginAction == pluginActionDelete && strings.EqualFold(inst.InstanceType, model.InstanceTypeImported) {
		hostSpec.Params["noop"] = true
	}
	// Idempotent skip: previously failed after delete hook, retry scenario.
	if pluginAction == pluginActionDelete && inst.Status == model.StatusDeletedWithHookFailure {
		hostSpec.Params["idempotent_skip"] = true
	}
	// Noop: after_hook_pending_event is set, meaning the host step already succeeded in the
	// previous deploy but a required afterXxx hook failed. The host resource does not need
	// to be created/updated again; only the hook chain needs to be retried.
	if inst.GetAfterHookPendingEvent() != "" &&
		(pluginAction == pluginActionCreate || pluginAction == pluginActionUpdate) {
		hostSpec.Params["noop"] = true
	}
}

// buildHookStepSpec builds a StepSpec for a single lifecycle hook.
func (s *Service) buildHookStepSpec(
	inst *model.ComponentInstance,
	hook model.ComponentHook,
	action, phase string,
	deps []string,
) *taskservice.StepSpec {
	key := hookStepKey(action, phase, hook.Name)
	name := hookStepDisplayName(hook, action)
	targetName := inst.DisplayName
	if strings.TrimSpace(targetName) == "" {
		targetName = inst.Name
	}
	timeout := int32(hook.TimeoutSeconds)
	if timeout == 0 {
		timeout = 300
	}
	return &taskservice.StepSpec{
		StepKey:    key,
		Name:       name,
		ActionType: taskservice.ActionTypeComponentInstance,
		Action:     action,
		Target: &taskservice.StepTarget{
			ResourceType:  resourceTypeHook,
			ResourceID:    inst.ComponentID,
			ResourceName:  targetName,
			ComponentType: inst.ComponentType,
			PluginService: pluginServiceLifecycleHook,
		},
		Params: map[string]any{
			"name":         hook.Name,
			"hook_event":   hook.HookEvent,
			"template_ref": hook.TemplateRef,
			"config":       hook.InputConfig,
			"required":     hook.Required,
		},
		Dependencies: deps,
		Timeout:      timeout,
	}
}

// buildRowCleanupStepSpec builds the row_cleanup step appended after afterDelete hooks.
func buildRowCleanupStepSpec(inst *model.ComponentInstance, stepRef string, deps []string) *taskservice.StepSpec {
	displayName := inst.DisplayName
	if displayName == "" {
		displayName = inst.Name
	}
	return &taskservice.StepSpec{
		StepKey:    rowCleanupStepKey(stepRef),
		Name:       "Row Cleanup",
		ActionType: taskservice.ActionTypeComponentInstance,
		Action:     pluginActionDelete,
		Target: &taskservice.StepTarget{
			ResourceType:  resourceTypeRowCleanup,
			ResourceID:    inst.ComponentID,
			ResourceName:  displayName,
			ComponentType: inst.ComponentType,
			InstanceType:  inst.InstanceType,
		},
		// buildComponentInstanceWorkflowTask only forwards row_cleanup when present here;
		// without it, Run() skips runRowCleanup and fails Validate() (empty component_type).
		Params: map[string]any{
			"row_cleanup": true,
		},
		Dependencies: deps,
		Timeout:      60,
	}
}

// buildFrozenRenderData builds a render_data snapshot for afterDelete hooks, frozen at
// orchestration time so the hook can still resolve template variables (e.g.
// {{ .cluster_a.cluster_id }}) after row_cleanup removes the DB record.
//
// The snapshot is keyed by the component's name (inst.Name) to match the template
// reference format used by hook authors. InputConfig fields (sanitized) are merged
// first, then OutputValues are overlaid so runtime fields take precedence.
func buildFrozenRenderData(inst *model.ComponentInstance) map[string]any {
	if inst.Name == "" {
		return nil
	}
	merged := make(map[string]any)

	if len(inst.InputConfig) > 0 {
		var m map[string]any
		if json.Unmarshal(inst.InputConfig, &m) == nil {
			for k, v := range sanitizeConfigForRenderData(m) {
				merged[k] = v
			}
		}
	}
	if len(inst.OutputValues) > 0 {
		var m map[string]any
		if json.Unmarshal(inst.OutputValues, &m) == nil {
			for k, v := range m {
				merged[k] = v
			}
		}
	}

	if len(merged) == 0 {
		return nil
	}
	return map[string]any{inst.Name: merged}
}

// sanitizeConfigForRenderData 移除 hooks 和顶层未解析模板。
// 嵌套值保持原结构，在提交 FastFlow 时统一转义。
func sanitizeConfigForRenderData(m map[string]any) map[string]any {
	if len(m) == 0 {
		return m
	}
	result := make(map[string]any, len(m))
	for k, v := range m {
		if k == "hooks" {
			continue
		}
		if value, ok := v.(string); ok && strings.Contains(value, "{{") {
			continue
		}
		result[k] = v
	}
	return result
}

// Service implements task business logic.
// All task state is managed by FastFlow (MySQL), no separate TaskStore needed.
type Service struct {
	taskService     *taskservice.TaskService
	fastflowManager *taskservice.FastFlowManager
	pluginClient    plugin.Client
	// appPlanner 规划动态应用的发布步骤；为空时经 pluginClient 调用插件（测试可替换）
	appPlanner     releasePlanner
	componentStore componentstore.ComponentInstanceStore
	templateStore  componentstore.ComponentTemplateStore
	subStore       componentstore.ComponentSubResourceStore // optional: sub-resource writeback
	secretCipher   subresource.SecretCipher                 // optional: decrypts sealed policy secret fields
	hostLocker     lock.Locker                              // optional: serializes executions on one sub-resource host
	envStore       environment.EnvironmentStore             // optional: update env status on workflow end
	numberingStore environment.EnvironmentNumberingStore    // optional: read persistent environment number bindings
	logger         *zap.Logger
	initErr        error

	// dsn is used when building FastFlowManager after all options are applied
	dsn string

	// onWorkflowEnd is invoked when a workflow reaches terminal state.
	// FastFlow v2's model.HookDagInstance hooks are dead code (never called by the parser),
	// so we use a polling fallback in GetTask to detect terminal status and dispatch callbacks.
	onWorkflowEnd func(dagInsID, taskType, status, reason string, vars map[string]interface{})
	// notifiedWorkflowIDs deduplicates onWorkflowEnd for legacy tasks (no task_engine_metadata row).
	notifiedWorkflowIDs sync.Map
	// taskMetadataStore backs persistent callback_notified CAS for develop-engine tasks; optional.
	taskMetadataStore taskengine.MetadataStore

	developAdapter *fastflowdev.Adapter

	// configSetSource 读取配置集，创建任务时展开组件配置中的 configSetFile 引用；未注入时含引用的组件无法创建任务
	configSetSource configsetref.Source

	// authorizer 空间/环境级权限校验器（用于 ListTasks 等接口的租户隔离）；未注入时跳过校验（单测兼容）
	authorizer auth.Authorizer
}

// ServiceOption configures Service.
type ServiceOption func(*Service)

// WithAuthorizer 注入空间/环境级权限校验器。
func WithAuthorizer(a auth.Authorizer) ServiceOption {
	return func(s *Service) {
		s.authorizer = a
	}
}

// WithConfigSetSource 注入配置集读取方。
func WithConfigSetSource(src configsetref.Source) ServiceOption {
	return func(s *Service) {
		s.configSetSource = src
	}
}

// WithLogger sets the logger.
func WithLogger(logger *zap.Logger) ServiceOption {
	return func(s *Service) {
		s.logger = logger
	}
}

// WithFastFlowManager sets the FastFlow manager.
func WithFastFlowManager(manager *taskservice.FastFlowManager) ServiceOption {
	return func(s *Service) {
		s.fastflowManager = manager
	}
}

// WithPluginClient sets the plugin client.
func WithPluginClient(client plugin.Client) ServiceOption {
	return func(s *Service) {
		s.pluginClient = client
	}
}

// WithComponentStore sets the component instance store for resolving component data.
func WithComponentStore(store componentstore.ComponentInstanceStore) ServiceOption {
	return func(s *Service) {
		s.componentStore = store
	}
}

// WithComponentTemplateStore sets the template store used to resolve action timeouts.
func WithComponentTemplateStore(store componentstore.ComponentTemplateStore) ServiceOption {
	return func(s *Service) {
		s.templateStore = store
	}
}

// WithComponentSubResourceStore sets the store used to write back plugin sub-resource results.
func WithComponentSubResourceStore(store componentstore.ComponentSubResourceStore) ServiceOption {
	return func(s *Service) {
		s.subStore = store
	}
}

// WithSecretCipher sets the cipher for decrypting policy x-secret fields.
func WithSecretCipher(cipher subresource.SecretCipher) ServiceOption {
	return func(s *Service) {
		s.secretCipher = cipher
	}
}

// WithHostLocker sets the lock that serializes component executions on the same sub-resource host (e.g. one CLB).
func WithHostLocker(locker lock.Locker) ServiceOption {
	return func(s *Service) {
		s.hostLocker = locker
	}
}

// WithEnvironmentStore sets the environment store for workflow-end callback to update environment status.
// Optional; when nil, component_instance OnWorkflowEnd will not update the environment table.
func WithEnvironmentStore(store environment.EnvironmentStore) ServiceOption {
	return func(s *Service) {
		s.envStore = store
	}
}

// WithEnvironmentNumberingStore 注入环境编号绑定存储，用于在构建任务步骤时读取 .__env.number(s)。
func WithEnvironmentNumberingStore(store environment.EnvironmentNumberingStore) ServiceOption {
	return func(s *Service) {
		s.numberingStore = store
	}
}

// WithDatabaseDSN sets DSN for creating a real FastFlow manager; the manager is created after all options are applied.
func WithDatabaseDSN(dsn string) ServiceOption {
	return func(s *Service) {
		s.dsn = dsn
	}
}

// WithTaskMetadataStore sets the store used for task_engine_metadata.callback_notified CAS dedupe on GetTask fallback.
// When nil, NewService may still open a store from WithDatabaseDSN when the DSN is valid MySQL.
func WithTaskMetadataStore(store taskengine.MetadataStore) ServiceOption {
	return func(s *Service) {
		s.taskMetadataStore = store
	}
}

// NewService creates a new task service.
func NewService(opts ...ServiceOption) *Service {
	svc := &Service{}

	// Apply options
	for _, opt := range opts {
		opt(svc)
	}

	// Set defaults if not provided
	if svc.pluginClient == nil {
		svc.pluginClient = plugin.NewMockClient()
	}

	if svc.taskMetadataStore == nil && svc.dsn != "" {
		if db, err := gorm.Open(mysql.Open(svc.dsn), &gorm.Config{}); err == nil {
			svc.taskMetadataStore = taskengine.NewMySQLMetadataStore(db)
		} else if svc.logger != nil {
			svc.logger.Warn("failed to open DB for task_engine_metadata; GetTask workflow-end uses in-memory dedupe only",
				zap.Error(err))
		}
	}

	resolvePreferStarter := func() callback.TaskWorkflowStarter {
		if svc.taskService != nil {
			return taskServiceWorkflowStarter{svc.taskService}
		}
		return nil
	}

	if svc.fastflowManager == nil {
		if svc.dsn != "" {
			disp := callback.NewWorkflowEndDispatcher(svc.logger, svc.envStore, svc.componentStore,
				func() *taskservice.FastFlowManager { return svc.fastflowManager },
				resolvePreferStarter,
			)
			svc.onWorkflowEnd = disp

			cfg := &taskservice.FastFlowConfig{
				DatabaseDSN:   svc.dsn,
				Logger:        svc.logger,
				OnWorkflowEnd: disp,
				DryRun:        true, // develop adapter handles all new tasks; legacy manager runs in dry-run
			}

			fastflowMgr, err := taskservice.NewFastFlowManager(cfg)
			if err != nil {
				if svc.logger != nil {
					svc.logger.Warn("failed to create legacy query reader; historical task read fallback disabled", zap.Error(err))
				}
			}
			svc.fastflowManager = fastflowMgr
		} else {
			fastflowMgr, _ := taskservice.NewFastFlowManager(&taskservice.FastFlowConfig{
				DatabaseDSN: "mock:mock@tcp(127.0.0.1:3306)/mock",
				DryRun:      true,
			})
			svc.fastflowManager = fastflowMgr
		}
	}

	if svc.logger == nil {
		logger, _ := zap.NewProduction()
		svc.logger = logger
	}

	if svc.onWorkflowEnd == nil {
		svc.onWorkflowEnd = callback.NewWorkflowEndDispatcher(
			svc.logger,
			svc.envStore,
			svc.componentStore,
			nil,
			resolvePreferStarter,
		)
	}

	if svc.dsn != "" {
		dev := fastflowdev.NewAdapter()
		initCtx := context.Background()
		engCfg := engine.EngineConfig{
			DatabaseDSN:   svc.dsn,
			ServerName:    "task-server",
			OnWorkflowEnd: svc.onWorkflowEnd,
			DryRun:        false,
		}
		if err := dev.Init(initCtx, engCfg); err != nil {
			svc.initErr = fmt.Errorf("task service init failed: %w", err)
			if svc.logger != nil {
				svc.logger.Error("failed to init fastflow develop adapter; task service is unavailable",
					zap.Error(err))
			}
			dev = nil
		}
		svc.developAdapter = dev
	}

	var wfEng engine.WorkflowEngine
	if svc.developAdapter != nil {
		wfEng = svc.developAdapter
	} else if svc.initErr != nil {
		wfEng = taskservice.NewUnavailableWorkflowEngine(svc.initErr)
	} else {
		wfEng = taskservice.NewLocalDryRunWorkflowEngine()
	}

	if err := action.RegisterActions(
		svc.pluginClient, svc.componentStore, svc.subStore, svc.templateStore, svc.secretCipher, svc.hostLocker,
	); err != nil {
		svc.logger.Error("register fastflow actions failed", zap.Error(err))
	}

	svc.taskService, _ = taskservice.NewTaskService(&taskservice.TaskServiceConfig{
		WorkflowEngine: wfEng,
		LegacyQueryReader: func() taskservice.LegacyQueryReader {
			if svc.fastflowManager == nil {
				return nil
			}
			return svc.fastflowManager.LegacyReader()
		}(),
		PluginClient: svc.pluginClient,
		Logger:       svc.logger,
	})

	return svc
}

// Close releases develop engine resources (legacy FastFlowManager is unchanged here).
func (s *Service) Close(ctx context.Context) error {
	if s == nil || s.developAdapter == nil {
		return nil
	}
	return s.developAdapter.Close(ctx)
}

func (s *Service) ensureReady() error {
	if s == nil {
		return fmt.Errorf("task service is nil")
	}
	return s.initErr
}

// CreateTask creates a new task. Steps are resolved from DB based on action_type + resource_id.
func (s *Service) CreateTask(ctx context.Context, req *pb.CreateTaskRequest) (*pb.CreateTaskResponse, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if req == nil {
		return nil, fmt.Errorf("CreateTaskRequest is required")
	}

	if len(req.Steps) == 0 {
		return nil, fmt.Errorf("at least one step is required")
	}

	rawVars := protoStructToMap(req.Variables)
	for k := range rawVars {
		if err := depgraph.RejectReservedEnvKey(k); err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
	}

	if s.logger != nil {
		s.logger.Info("Service.CreateTask called",
			zap.String("name", req.Name),
			zap.String("type", req.Type),
			zap.Int("step_count", len(req.Steps)),
		)
	}

	steps, instances, err := s.resolveTaskPlan(ctx, req.GetOrdering(), req.Steps, rawVars)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("Failed to resolve steps", zap.Error(err))
		}
		if _, ok := status.FromError(err); ok {
			return nil, err
		}
		return nil, fmt.Errorf("failed to resolve steps: %w", err)
	}

	// Build variables: task_type for callback dispatch and environment_id
	// for component_instance callback to update environment status.
	spaceID, envID, err := s.resolveTaskScope(ctx, instances, rawVars)
	if err != nil {
		return nil, err
	}
	variables := rawVars
	if variables == nil {
		variables = make(map[string]any)
	}
	variables["space_id"] = spaceID
	if req.Type != "" {
		variables["task_type"] = req.Type
	}

	operator := auth.GetOperator(ctx)
	// Build TaskService request
	taskReq := &taskservice.CreateTaskRequest{
		Name:          req.Name,
		Description:   req.Description,
		Type:          req.Type,
		Priority:      req.Priority,
		SpaceID:       spaceID,
		EnvironmentID: envID,
		TriggerType:   "manual",
		Steps:         steps,
		Variables:     variables,
		Operator:      operator,
	}

	// Create task via TaskService
	taskResp, err := s.taskService.CreateTask(ctx, taskReq)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("Failed to create task", zap.Error(err))
		}
		return nil, fmt.Errorf("failed to create task: %w", err)
	}

	if s.logger != nil {
		s.logger.Info("Task created successfully",
			zap.String("task_id", taskResp.TaskID),
			zap.String("status", taskResp.Status),
		)
	}

	return &pb.CreateTaskResponse{
		Task: &pb.Task{
			TaskId:      taskResp.TaskID,
			SpaceId:     spaceID,
			Name:        req.Name,
			Description: req.Description,
			Type:        req.Type,
			Status:      taskResp.Status,
			Priority:    req.Priority,
			CreatedAt:   timestamppb.New(taskResp.CreatedAt),
			CreatedBy:   operator,
		},
	}, nil
}

// resolveTaskPlan 让步骤展开和任务归属校验使用同一批组件实例。
func (s *Service) resolveTaskPlan(ctx context.Context, ordering pb.TaskOrdering, steps []*pb.TaskStepSpec,
	vars map[string]any) ([]*taskservice.StepSpec, []*model.ComponentInstance, error) {
	sequential := ordering == pb.TaskOrdering_TASK_ORDERING_SEQUENTIAL
	if !sequential && ordering != pb.TaskOrdering_TASK_ORDERING_DEPENDENCY {
		return nil, nil, status.Errorf(codes.InvalidArgument, "不支持的任务执行顺序: %d", ordering)
	}
	for _, step := range steps {
		if step.GetActionType() != taskservice.ActionTypeComponentInstance {
			return nil, nil, status.Errorf(codes.InvalidArgument, "unsupported action_type: %s", step.GetActionType())
		}
	}
	resolution, err := s.prepareComponentSteps(ctx, steps, vars, sequential)
	if err != nil {
		return nil, nil, err
	}
	var plan []*taskservice.StepSpec
	if sequential {
		plan, err = s.buildSequentialPlan(ctx, steps, resolution)
	} else {
		plan, err = s.buildComponentInstanceSteps(ctx, steps, resolution)
	}
	return plan, resolution.instances, err
}

// resolveTaskScope 从目标组件取得归属，调用方提供的范围仅用于校验。
func (s *Service) resolveTaskScope(ctx context.Context, instances []*model.ComponentInstance,
	vars map[string]any) (string, string, error) {
	if len(instances) == 0 || instances[0].SpaceID == "" {
		return "", "", status.Error(codes.FailedPrecondition, "无法确定组件所属空间")
	}
	first := instances[0]
	for _, inst := range instances[1:] {
		if inst.SpaceID != first.SpaceID || !sameEnvironment(inst.EnvironmentID, first.EnvironmentID) {
			return "", "", status.Error(codes.InvalidArgument, "同一任务的组件必须属于同一空间及环境")
		}
	}
	envID := ""
	if first.EnvironmentID != nil {
		if s.envStore == nil {
			return "", "", status.Error(codes.Internal, "环境存储未初始化")
		}
		env, err := s.envStore.Get(ctx, *first.EnvironmentID)
		if err != nil {
			return "", "", fmt.Errorf("查询组件所属环境失败: %w", err)
		}
		if env == nil || env.EnvironmentID == "" || env.SpaceID != first.SpaceID {
			return "", "", status.Error(codes.FailedPrecondition, "组件所属环境不存在或空间不一致")
		}
		envID = env.EnvironmentID
	}
	for key, expected := range map[string]string{"space_id": first.SpaceID, "environment_id": envID} {
		if value, ok := vars[key]; ok && value != "" && value != expected {
			return "", "", status.Errorf(codes.InvalidArgument, "%s 与组件归属不一致", key)
		}
	}
	return first.SpaceID, envID, nil
}

func sameEnvironment(a, b *uint64) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

type componentStepResolution struct {
	instances         []*model.ComponentInstance
	instanceMap       map[string]*model.ComponentInstance
	idToRef           map[string]string
	configSetRefs     map[string]model.ConfigSetRefs
	declaredDrafts    map[string]model.JSON
	templates         map[string]*model.ComponentTemplate
	operatorContext   map[string]string
	envNumberingCache map[uint64]*resolvedEnvNumbering
}

func (s *Service) prepareComponentSteps(
	ctx context.Context,
	steps []*pb.TaskStepSpec,
	vars map[string]any,
	sequential bool,
) (*componentStepResolution, error) {
	if s.componentStore == nil {
		return nil, fmt.Errorf("componentStore is required for action_type=component_instance")
	}
	resourceIDs := make([]string, 0, len(steps))
	for _, step := range steps {
		if step.GetResourceId() == "" {
			return nil, status.Error(codes.InvalidArgument, "resource_id is required for component_instance step")
		}
		resourceIDs = append(resourceIDs, step.GetResourceId())
	}
	if sequential {
		resourceIDs = lo.Uniq(resourceIDs)
	}
	instances, err := s.batchGetComponentInstances(ctx, resourceIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query component instances: %w", err)
	}
	if sequential {
		instances = sequentialConfigSources(instances, steps)
	}
	var declaredDrafts map[string]model.JSON
	if sequential {
		declaredDrafts = make(map[string]model.JSON, len(instances))
		for _, inst := range instances {
			if inst != nil && inst.GetAfterHookPendingEvent() != model.HookEventAfterUpdate {
				declaredDrafts[inst.ComponentID] = inst.DesiredConfig
			}
		}
	}
	// 生效配置按已记录版本展开，草稿取最新版本；展开结果随任务步骤持久化。
	instances, refs, err := configsetref.ExpandInstances(ctx, s.configSetSource, instances)
	if err != nil {
		return nil, err
	}
	var renderInstances []*model.ComponentInstance
	if sequential {
		renderInstances, err = s.sequentialRenderInstances(ctx, instances, vars)
	} else {
		instances, err = augmentDerivedDependencies(instances)
		renderInstances = instances
	}
	if err != nil {
		return nil, err
	}
	resolution := &componentStepResolution{
		instances:         instances,
		instanceMap:       make(map[string]*model.ComponentInstance, len(instances)),
		idToRef:           make(map[string]string, len(instances)),
		configSetRefs:     refs,
		declaredDrafts:    declaredDrafts,
		templates:         s.batchGetComponentTemplates(ctx, instances),
		operatorContext:   auth.ExecutionContextFromUserInfo(auth.GetUserInfo(ctx)),
		envNumberingCache: make(map[uint64]*resolvedEnvNumbering),
	}
	for _, inst := range renderInstances {
		if inst != nil {
			resolution.instanceMap[inst.ComponentID] = inst
			resolution.idToRef[inst.ComponentID] = componentNamespace(inst)
		}
	}
	for key, variable := range map[string]string{
		"business_id":      "bk_biz_id",
		"bcs_project_code": "bcs_project_code",
		"environment_id":   "environment_id",
		"environment_name": "environment_name",
	} {
		if value := stringFromAny(vars[variable]); value != "" {
			if resolution.operatorContext == nil {
				resolution.operatorContext = make(map[string]string)
			}
			resolution.operatorContext[key] = value
		}
	}
	return resolution, nil
}

func validateExpectedAction(step *pb.TaskStepSpec, action string) error {
	if expected := strings.TrimSpace(step.GetExpectedAction()); expected != "" && expected != action {
		return status.Errorf(codes.FailedPrecondition, "组件 %s 预期动作断言不匹配：expected=%q，actual=%q",
			step.ResourceId, expected, action)
	}
	return nil
}

// buildComponentInstanceSteps 按组件依赖及待发布变更展开执行步骤。
func (s *Service) buildComponentInstanceSteps(ctx context.Context, protoSteps []*pb.TaskStepSpec,
	resolution *componentStepResolution) ([]*taskservice.StepSpec, error) {
	instances, idToRef := resolution.instances, resolution.idToRef

	taskRefSet := make(map[string]bool, len(instances))
	for _, ref := range idToRef {
		taskRefSet[ref] = true
	}

	// For create/update/get, steps use forward dependencies (A depends on B → A waits for B).
	// For delete, steps use reverse dependencies (A depends on B → B waits for A, so A is deleted first).
	forwardDeps := make(map[string][]string, len(instances))
	for _, inst := range instances {
		ref := componentNamespace(inst)
		forwardDeps[ref] = s.resolveDependencies(inst.Dependencies, idToRef, taskRefSet)
	}
	reverseDeps := buildReverseDependencies(forwardDeps)

	operationByID := make(map[string]string, len(protoSteps))
	for _, step := range protoSteps {
		if step.Operation != "" {
			operationByID[step.ResourceId] = step.Operation
		}
	}
	actionByRef := make(map[string]string, len(instances))
	for _, inst := range instances {
		ref := componentNamespace(inst)
		if operationByID[inst.ComponentID] != "" {
			actionByRef[ref] = plugin.ActionCustomAction
			continue
		}
		pluginAction, _, err := resolvePluginAction(inst)
		if err != nil {
			return nil, fmt.Errorf("component %s: %w", inst.ComponentID, err)
		}
		actionByRef[ref] = pluginAction
	}
	anchoredForwardDeps := buildAnchoredForwardDeps(forwardDeps, precomputeForwardAnchors(instances, actionByRef))
	anchoredReverseDeps := buildAnchoredReverseDeps(reverseDeps, precomputeDeleteAnchors(instances))

	result := make([]*taskservice.StepSpec, 0, len(protoSteps))
	for _, protoStep := range protoSteps {
		inst := resolution.instanceMap[protoStep.ResourceId]
		if inst == nil {
			return nil, status.Errorf(codes.NotFound, "component instance not found: %s", protoStep.ResourceId)
		}

		if protoStep.Operation != "" {
			spec, err := s.resolveOperationStep(ctx, resolution, inst, protoStep)
			if err != nil {
				return nil, err
			}
			result = append(result, spec)
			continue
		}

		// Derive action from pending-change state (with compatibility fallback for dirty data).
		pluginAction, fallbackUsed, err := resolvePluginAction(inst)
		if err != nil {
			return nil, fmt.Errorf("component %s: %w", inst.ComponentID, err)
		}
		if fallbackUsed && s.logger != nil {
			s.logger.Warn("Fallback plugin action derived from component state",
				zap.String("component_id", inst.ComponentID),
				zap.String("component_ref", componentNamespace(inst)),
				zap.String("component_type", inst.ComponentType),
				zap.Bool("has_pending_changes", inst.HasPendingChanges),
				zap.String("pending_change_type", inst.PendingChangeType),
				zap.String("resolved_action", pluginAction),
			)
		}
		if err := validateExpectedAction(protoStep, pluginAction); err != nil {
			return nil, err
		}
		ref := componentNamespace(inst)
		dependsOn := anchoredForwardDeps[ref]
		if pluginAction == pluginActionDelete {
			dependsOn = anchoredReverseDeps[ref]
		}
		expanded, err := s.buildDeploymentSteps(ctx, resolution, inst, protoStep, pluginAction, dependsOn, forwardDeps[ref])
		if err != nil {
			return nil, err
		}
		result = append(result, expanded...)
	}
	return result, nil
}

func (s *Service) buildDeploymentSteps(
	ctx context.Context,
	resolution *componentStepResolution,
	inst *model.ComponentInstance,
	protoStep *pb.TaskStepSpec,
	pluginAction string,
	dependsOn, displayDeps []string,
) ([]*taskservice.StepSpec, error) {
	tmpl := resolution.templates[inst.TemplateID]
	// Parse config as params.config.
	// delete 操作始终读取 input_config（已部署配置），避免使用草稿配置。
	configBytes := configForAction(inst, pluginAction)
	// 无草稿但声明了策略的组件：以生效配置随本次上游输出重新展开，子资源无差异时由执行层跳过
	if pluginAction == pluginActionGet && subresource.Applicable(tmpl) {
		configBytes = inst.InputConfig
	}
	config, err := jsonToMap(configBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse config for %s: %w", inst.ComponentID, err)
	}

	// Merge OutputValues into config so plugins can access fields produced by
	// previous executions (e.g., application_id, ticket_id for DBM retry recovery).
	// For create: only merge when the component previously failed, providing the
	// plugin with ticket_id to resume polling instead of creating a new ticket.
	shouldMergeOutput := pluginAction == pluginActionDelete ||
		pluginAction == pluginActionGet ||
		pluginAction == pluginActionUpdate ||
		(pluginAction == pluginActionCreate && inst.Status == model.StatusFailed)
	if shouldMergeOutput && len(inst.OutputValues) > 0 {
		if outputMap, outErr := jsonToMap(inst.OutputValues); outErr == nil {
			mergeOutputIntoConfig(config, outputMap, pluginAction)
		}
	}

	// Merge override_params if provided
	if protoStep.OverrideParams != nil {
		overrides := protoStep.OverrideParams.AsMap()
		for k, v := range overrides {
			config[k] = v
		}
	}

	// Inject provider into config for Handler routing via (provider, component_type)
	if inst.Provider != "" {
		config["provider"] = inst.Provider
	}

	// Build params map
	stepParams := map[string]any{
		"config": config,
	}
	if stepContext := componentStepContext(resolution.operatorContext, inst); len(stepContext) > 0 {
		stepParams["context"] = stepContext
	}

	renderDeps := s.resolveRenderDependencies(ctx, inst.ComponentID, resolution.instanceMap, resolution.idToRef)
	renderData := s.buildRenderData(ctx, inst.ComponentID, resolution.instanceMap, resolution.idToRef)
	renderData, err = s.attachAndValidateEnvNumbering(ctx, inst, config, renderData, resolution.envNumberingCache)
	if err != nil {
		return nil, err
	}

	timeout := resolveComponentStepTimeouts(
		inst, tmpl, pluginAction, protoStep.TimeoutSeconds, stepParams,
	)

	spec := &taskservice.StepSpec{
		StepKey:    componentNamespace(inst),
		Name:       inst.DisplayName,
		ActionType: taskservice.ActionTypeComponentInstance,
		Action:     pluginAction,
		Target: &taskservice.StepTarget{
			ResourceType:  "component",
			ResourceID:    inst.ComponentID,
			ResourceName:  inst.Name,
			ComponentType: inst.ComponentType,
			PluginService: inst.PluginService(),
			ProviderType:  inst.Provider,
			InstanceType:  inst.InstanceType,
		},
		Params:       stepParams, // 含 timeout / poll_*
		Dependencies: dependsOn,
		Timeout:      timeout, // 步骤超时
	}
	if len(displayDeps) > 0 {
		spec.Params["display_dependencies"] = displayDeps
	}
	if len(renderDeps) > 0 {
		spec.Params["render_dependencies"] = renderDeps
	}
	if len(renderData) > 0 {
		spec.Params["render_data"] = renderData
	}
	if refs := resolution.configSetRefs[inst.ComponentID]; len(refs) > 0 && pluginAction != pluginActionDelete {
		spec.Params["configset_refs"] = refs
	}

	// Expand lifecycle hook steps around the host step.
	retryOrderedAfterHook := resolution.declaredDrafts != nil &&
		inst.GetAfterHookPendingEvent() == model.HookEventAfterUpdate
	expanded := s.expandHookSteps(inst, pluginAction, spec, retryOrderedAfterHook)
	return expandReleaseSteps(ctx, s.releasePlanner(), inst, tmpl, pluginAction, spec, expanded)
}

// batchGetComponentTemplates 按 TemplateID 批量获取实例引用的组件模板。
func (s *Service) batchGetComponentTemplates(
	ctx context.Context,
	instances []*model.ComponentInstance,
) map[string]*model.ComponentTemplate {
	if s.templateStore == nil {
		return nil
	}
	templateIDs := lo.Uniq(lo.FilterMap(
		instances,
		func(inst *model.ComponentInstance, _ int) (string, bool) {
			return inst.TemplateID, inst.TemplateID != ""
		},
	))

	templates, err := s.templateStore.ListByTemplateIDs(ctx, templateIDs)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to load component templates",
				zap.Strings("template_ids", templateIDs),
				zap.Error(err),
			)
		}
		return nil
	}

	return lo.KeyBy(templates, func(tmpl *model.ComponentTemplate) string {
		return tmpl.TemplateID
	})
}

// resolveComponentStepTimeouts 解析组件步骤超时，写入 stepParams，并返回整步骤超时。
// tmpl 为实例绑定的组件模板，脏数据导致模板缺失时传 nil，各动作超时按 0 处理。
//
// 超时分层（字段 → 含义 → 来源）：
//  1. 返回值 Timeout                      整步上限（含插件调用与异步轮询）。未指定时取 max(模板中该动作设置的超时, 600s)
//  2. stepParams["timeout"]               传给插件的动作超时；模板未配置时由执行侧回退到整步超时
//  3. stepParams["poll_request_timeout"]  异步轮询中单次 Get；模板 get 动作设置的超时
func resolveComponentStepTimeouts(
	inst *model.ComponentInstance,
	tmpl *model.ComponentTemplate,
	pluginAction string,
	requestedTimeout int32,
	stepParams map[string]any,
) int32 {
	pluginTimeout := actionTimeoutFromTemplate(tmpl, inst.InstanceType, pluginAction)
	stepTimeout := requestedTimeout
	if stepTimeout == 0 {
		stepTimeout = max(defaultStepTimeoutSeconds, pluginTimeout)
	}
	if pluginTimeout > 0 {
		stepParams["timeout"] = pluginTimeout
	}

	if getTimeout := actionTimeoutFromTemplate(
		tmpl, inst.InstanceType, pluginActionGet,
	); getTimeout > 0 {
		stepParams["poll_request_timeout"] = getTimeout
	}

	return stepTimeout
}

// actionTimeoutFromTemplate 从组件模板中读取指定生命周期动作的 TimeoutSeconds。
// actionName 为 create/update/delete/get 之一，对应模板 InstanceTypes 下 Lifecycle 的动作定义。
func actionTimeoutFromTemplate(tmpl *model.ComponentTemplate, instanceType, actionName string) int32 {
	// 实例引用的模板记录已不存在（脏数据）时 tmpl 为 nil，回退到默认超时。
	if tmpl == nil {
		return 0
	}

	var types map[string]*componentpb.InstanceTypeDefinition
	if err := json.Unmarshal(tmpl.InstanceTypes, &types); err != nil {
		return 0
	}
	if instanceType == "" {
		instanceType = model.InstanceTypeManaged
	}
	def, ok := types[instanceType]
	if !ok || def == nil || def.Lifecycle == nil {
		return 0
	}

	var spec *componentpb.ActionDefinitionV2
	switch actionName {
	case pluginActionCreate:
		spec = def.Lifecycle.Create
	case pluginActionUpdate:
		spec = def.Lifecycle.Update
	case pluginActionDelete:
		spec = def.Lifecycle.Delete
	case pluginActionGet:
		spec = def.Lifecycle.Get
	}

	if spec == nil {
		return 0
	}
	return spec.TimeoutSeconds
}

func mergeOutputIntoConfig(config map[string]any, outputMap map[string]any, action string) {
	if action == pluginActionCreate {
		for k, v := range outputMap {
			if _, ok := createRetryOutputFields[k]; ok {
				config[k] = v
			}
		}
		return
	}

	if action == pluginActionUpdate {
		currentOutput, exists := config["output_values"]
		emptyOutput, isMap := currentOutput.(map[string]any)
		if !exists || currentOutput == nil || (isMap && len(emptyOutput) == 0) {
			config["output_values"] = outputMap
		}
		return
	}

	for k, v := range outputMap {
		// 输出中的 policies 是策略生效状态（按策略键索引），不是声明，不得覆盖配置中声明的 policies；
		// 否则无变更重新部署时子资源规划读不到声明，会删除全部子资源。
		if k == subresource.ConfigKeyPolicies {
			continue
		}
		config[k] = v
	}
}

func mapsClone(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// buildReverseDependencies reverses the forward dependency map.
// If forwardDeps[A] = [B] (A depends on B), then reverseDeps[B] = [A] (B is depended on by A).
// Used for delete ordering: dependents should be deleted before their dependencies.
func buildReverseDependencies(forwardDeps map[string][]string) map[string][]string {
	reverse := make(map[string][]string, len(forwardDeps))
	for node, deps := range forwardDeps {
		for _, dep := range deps {
			reverse[dep] = append(reverse[dep], node)
		}
	}
	return reverse
}

// batchGetComponentInstances queries ComponentInstance by component_id list.
func (s *Service) batchGetComponentInstances(
	ctx context.Context,
	componentIDs []string,
) ([]*model.ComponentInstance, error) {
	instances := make([]*model.ComponentInstance, 0, len(componentIDs))
	for _, id := range componentIDs {
		inst, err := s.componentStore.GetByComponentID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("failed to get component instance %s: %w", id, err)
		}
		if inst == nil {
			return nil, status.Errorf(codes.NotFound, "component instance not found: %s", id)
		}
		instances = append(instances, inst)
	}
	return instances, nil
}

// pendingChangeTypeToAction maps ComponentInstance.PendingChangeType to plugin action.
func pendingChangeTypeToAction(changeType string) (string, error) {
	switch changeType {
	case model.PendingChangeTypeAdd:
		return pluginActionCreate, nil
	case model.PendingChangeTypeConfigUpdate:
		return pluginActionUpdate, nil
	case model.PendingChangeTypeRemove:
		return pluginActionDelete, nil
	default:
		return "", fmt.Errorf("unsupported or empty pending_change_type: %q", changeType)
	}
}

// resolvePluginAction resolves plugin action from instance state.
// 规则：
//  1. 无待部署变更时返回 get（占位节点，Run 阶段会直接跳过插件调用并发布已有输出）。
//  2. after_hook_pending_event 非空时：上次部署宿主 step 已成功但后置 Hook 失败，按原始
//     Hook 事件还原动作（afterCreate → create / afterUpdate → update），同时在
//     applyHostStepMetaFlags 中把宿主 step 标记为 noop，仅重跑 Hook 链。
//  3. 有待部署变更时优先按 pending_change_type 映射。
//  4. 对脏数据（例如 pending_change_type 被误写为 "\"）按 input/desired 配置推断动作。
func resolvePluginAction(inst *model.ComponentInstance) (action string, fallbackUsed bool, err error) {
	if inst == nil {
		return "", false, fmt.Errorf("component instance is nil")
	}

	if !inst.HasPendingChanges {
		return pluginActionGet, true, nil
	}

	// after_hook_pending_event takes priority: the host step already succeeded in the
	// previous deploy; only the afterXxx hook chain needs to be retried. Restore the
	// original action so expandHookSteps uses the correct afterXxx event hooks.
	if pendingEvt := inst.GetAfterHookPendingEvent(); pendingEvt != "" {
		switch pendingEvt {
		case model.HookEventAfterCreate:
			return pluginActionCreate, false, nil
		case model.HookEventAfterUpdate:
			return pluginActionUpdate, false, nil
		}
		// afterDelete is handled via StatusDeletedWithHookFailure + idempotent_skip; fall through.
	}

	normalizedType := normalizePendingChangeType(inst.PendingChangeType)
	action, err = pendingChangeTypeToAction(normalizedType)
	if err == nil {
		return action, false, nil
	}

	inferredAction, ok := inferActionFromConfigState(inst.InputConfig, inst.DesiredConfig)
	if ok {
		return inferredAction, true, nil
	}

	return "", false, fmt.Errorf(
		"unsupported pending_change_type: raw=%q normalized=%q",
		inst.PendingChangeType,
		normalizedType,
	)
}

// normalizePendingChangeType normalizes dirty pending_change_type values.
// Examples:
//   - "\"            -> ""
//   - "\"config_update\"" -> config_update
func normalizePendingChangeType(changeType string) string {
	normalized := changeType
	for {
		prev := normalized
		normalized = strings.TrimSpace(normalized)
		normalized = strings.Trim(normalized, `"'`)
		normalized = strings.Trim(normalized, `\`)
		if normalized == prev {
			break
		}
	}
	return normalized
}

// inferActionFromConfigState infers action from config state for dirty pending_change_type.
func inferActionFromConfigState(inputConfig, desiredConfig model.JSON) (string, bool) {
	hasInput := len(inputConfig) > 0
	hasDesired := len(desiredConfig) > 0

	switch {
	case !hasInput && hasDesired:
		return pluginActionCreate, true
	case hasInput && !hasDesired:
		return pluginActionDelete, true
	case hasDesired:
		return pluginActionUpdate, true
	default:
		// both empty: not enough information to infer safely
		return "", false
	}
}

// configForAction returns the config payload used by task execution.
// For delete actions, prefer input_config (deployed config); fallback to
// desired_config when input_config is empty (e.g. component never succeeded).
func configForAction(inst *model.ComponentInstance, action string) model.JSON {
	if action == pluginActionDelete {
		if len(inst.InputConfig) > 0 {
			return inst.InputConfig
		}
		return inst.DesiredConfig
	}
	return inst.DesiredConfig
}

// resolveDependencies parses ComponentInstance.Dependencies JSON and returns
// a list of component_refs that exist in the current task.
func (s *Service) resolveDependencies(
	depsJSON model.JSON,
	idToRef map[string]string,
	taskRefSet map[string]bool,
) []string {
	if len(depsJSON) == 0 {
		return nil
	}

	var deps []model.ComponentDependency
	if err := json.Unmarshal(depsJSON, &deps); err != nil {
		if s.logger != nil {
			s.logger.Warn("Failed to parse component dependencies", zap.Error(err))
		}
		return nil
	}

	var result []string
	for _, dep := range deps {
		// 实例级 component_ref 已废弃：优先使用 component_id 映射到实例名称，
		// 仅在缺少 component_id 的兼容场景回退到依赖中的 component_ref。
		ref := idToRef[dep.ComponentID]
		if ref == "" {
			ref = dep.ComponentRef
		}
		if ref != "" && taskRefSet[ref] {
			result = append(result, ref)
		}
	}
	return result
}

// resolveRenderDependencies returns all reachable upstream component refs.
// It includes both direct and transitive dependencies and keeps traversal order stable.
func (s *Service) resolveRenderDependencies(
	ctx context.Context,
	componentID string,
	instanceMap map[string]*model.ComponentInstance,
	idToRef map[string]string,
) []string {
	visited := make(map[string]bool)
	result := make([]string, 0)

	var walk func(string)
	walk = func(currentID string) {
		inst := s.loadInstanceForRender(ctx, currentID, instanceMap, idToRef)
		if inst == nil || len(inst.Dependencies) == 0 {
			return
		}

		var deps []model.ComponentDependency
		if err := json.Unmarshal(inst.Dependencies, &deps); err != nil {
			if s.logger != nil {
				s.logger.Warn("Failed to parse component dependencies for render resolution",
					zap.String("component_id", currentID),
					zap.Error(err),
				)
			}
			return
		}

		for _, dep := range deps {
			ref, depInst := s.resolveDependencyRefAndInstance(ctx, dep, instanceMap, idToRef)
			if ref == "" || visited[ref] {
				continue
			}
			visited[ref] = true
			result = append(result, ref)
			if depInst != nil && depInst.ComponentID != "" {
				walk(depInst.ComponentID)
			}
		}
	}

	walk(componentID)
	return result
}

func (s *Service) buildRenderData(
	ctx context.Context,
	componentID string,
	instanceMap map[string]*model.ComponentInstance,
	idToRef map[string]string,
) map[string]any {
	renderData := make(map[string]any)
	visited := make(map[string]bool)

	var walk func(string)
	walk = func(currentID string) {
		inst := s.loadInstanceForRender(ctx, currentID, instanceMap, idToRef)
		if inst == nil || len(inst.Dependencies) == 0 {
			return
		}

		var deps []model.ComponentDependency
		if err := json.Unmarshal(inst.Dependencies, &deps); err != nil {
			if s.logger != nil {
				s.logger.Warn("Failed to parse component dependencies for render data",
					zap.String("component_id", currentID),
					zap.Error(err),
				)
			}
			return
		}

		for _, dep := range deps {
			ref, depInst := s.resolveDependencyRefAndInstance(ctx, dep, instanceMap, idToRef)
			if ref == "" || depInst == nil || visited[ref] {
				continue
			}
			visited[ref] = true
			if depData, ok := componentRenderData(depInst); ok {
				renderData[ref] = depData
			}
			if depInst.ComponentID != "" {
				walk(depInst.ComponentID)
			}
		}
	}

	walk(componentID)

	// Include this component's own config/output under its instance ref (e.g. "cluster")
	// so hooks on a root dependency (no other deps) can still use templates like
	// {{ .cluster.cluster_id }}; buildRenderData walk only traverses *dependencies*.
	inst := s.loadInstanceForRender(ctx, componentID, instanceMap, idToRef)
	if inst != nil {
		selfRef := strings.TrimSpace(componentNamespace(inst))
		if selfRef != "" {
			if selfData, ok := componentRenderData(inst); ok {
				renderData[selfRef] = rendermerge.MergeDependencyValue(renderData[selfRef], selfData)
			}
		}
	}

	return renderData
}

func (s *Service) loadInstanceForRender(
	ctx context.Context,
	componentID string,
	instanceMap map[string]*model.ComponentInstance,
	idToRef map[string]string,
) *model.ComponentInstance {
	if componentID == "" {
		return nil
	}
	if inst, ok := instanceMap[componentID]; ok && inst != nil {
		return inst
	}
	if s.componentStore == nil {
		return nil
	}
	inst, err := s.componentStore.GetByComponentID(ctx, componentID)
	if err != nil || inst == nil {
		if err != nil && s.logger != nil {
			s.logger.Warn("Failed to load dependency component for render context",
				zap.String("component_id", componentID),
				zap.Error(err),
			)
		}
		return nil
	}
	instanceMap[componentID] = inst
	idToRef[componentID] = componentNamespace(inst)
	return inst
}

func (s *Service) resolveDependencyRefAndInstance(
	ctx context.Context,
	dep model.ComponentDependency,
	instanceMap map[string]*model.ComponentInstance,
	idToRef map[string]string,
) (string, *model.ComponentInstance) {
	depInst := s.loadInstanceForRender(ctx, dep.ComponentID, instanceMap, idToRef)
	if depInst != nil {
		ref := componentNamespace(depInst)
		if ref == "" {
			ref = idToRef[dep.ComponentID]
		}
		if ref != "" {
			return ref, depInst
		}
	}

	legacyRef := strings.TrimSpace(dep.ComponentRef)
	if legacyRef == "" {
		return "", depInst
	}
	for _, inst := range instanceMap {
		if componentNamespace(inst) == legacyRef {
			return legacyRef, inst
		}
	}
	return legacyRef, depInst
}

func componentRenderData(inst *model.ComponentInstance) (map[string]any, bool) {
	if inst == nil {
		return nil, false
	}

	data := make(map[string]any)
	baseConfig := inst.InputConfig
	if len(baseConfig) == 0 {
		baseConfig = inst.DesiredConfig
	}
	if len(baseConfig) > 0 {
		baseMap, err := jsonToMap(baseConfig)
		if err == nil {
			// hooks 字段包含生命周期 hook 定义（可能含 {{ }} 模板表达式），
			// 不应作为渲染上下文数据，否则 FastFlow renderParams 会错误地尝试渲染它们。
			// 顶层未解析模板维持既有过滤语义；嵌套结构原样保留，并在
			// buildComponentInstanceWorkflowTask 提交 FastFlow 前统一转义。
			for k, v := range sanitizeConfigForRenderData(baseMap) {
				data[k] = v
			}
		}
	}
	if len(inst.OutputValues) > 0 {
		outputMap, err := jsonToMap(inst.OutputValues)
		if err == nil {
			for k, v := range outputMap {
				data[k] = v
			}
			subresource.InjectPolicyOutputsForRender(data)
		}
	}
	if len(data) == 0 {
		return nil, false
	}
	return data, true
}

func componentNamespace(inst *model.ComponentInstance) string {
	if inst == nil {
		return ""
	}
	return strings.TrimSpace(inst.Name)
}

// jsonToMap parses model.JSON into map[string]any.
func jsonToMap(data model.JSON) (map[string]any, error) {
	if len(data) == 0 {
		return make(map[string]any), nil
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// GetTask retrieves task details.
func (s *Service) GetTask(ctx context.Context, req *pb.GetTaskRequest) (*pb.GetTaskResponse, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if req == nil || req.TaskId == "" {
		return nil, fmt.Errorf("task_id is required")
	}

	if s.logger != nil {
		s.logger.Debug("Service.GetTask called", zap.String("task_id", req.TaskId))
	}

	taskResp, err := s.taskService.GetTask(ctx, &taskservice.GetTaskRequest{TaskID: req.TaskId})
	if err != nil {
		if s.logger != nil {
			s.logger.Error("Failed to get task", zap.String("task_id", req.TaskId), zap.Error(err))
		}
		return nil, fmt.Errorf("failed to get task: %w", err)
	}

	effectiveStatus := s.deriveTaskStatus(ctx, taskResp)
	if effectiveStatus == model.StatusFailed && s.developAdapter != nil {
		if err := s.developAdapter.ReconcileFailedTasks(ctx, "", "", req.TaskId); err != nil {
			return nil, fmt.Errorf("同步任务失败状态: %w", err)
		}
	}

	pbTask := &pb.Task{
		TaskId:    taskResp.TaskID,
		Status:    effectiveStatus,
		CreatedAt: timestamppb.New(taskResp.CreatedAt),
		UpdatedAt: timestamppb.New(taskResp.UpdatedAt),
	}
	applyTaskFieldsFromVariables(pbTask, taskResp.Variables)

	if taskResp.CompletedAt != nil {
		pbTask.FinishedAt = timestamppb.New(*taskResp.CompletedAt)
	}

	if taskErr := s.buildTaskError(ctx, taskResp.TaskID, effectiveStatus); taskErr != nil {
		pbTask.Error = taskErr
	}

	if len(taskResp.Variables) > 0 {
		vars, err := redactedTaskStruct(taskResp.Variables)
		if err == nil {
			pbTask.InputParams = vars
		}
	}

	if len(taskResp.Output) > 0 {
		output, err := redactedTaskStruct(taskResp.Output)
		if err == nil {
			pbTask.OutputResult = output
		}
	}

	var pbSteps []*pb.TaskStep
	if req.IncludeSteps && !strings.EqualFold(taskResp.Status, "init") {
		stepsResp, err := s.taskService.GetTaskSteps(ctx, &taskservice.GetTaskStepsRequest{TaskID: taskResp.TaskID})
		if err != nil {
			if s.logger != nil {
				s.logger.Error("Failed to get task steps",
					zap.String("task_id", taskResp.TaskID),
					zap.Error(err),
				)
			}
			return nil, fmt.Errorf("failed to get task steps: %w", err)
		}
		pbSteps = taskStepsToProto(taskResp.TaskID, stepsResp.Steps, s.logger)
	}

	adjustedTaskResp := *taskResp
	adjustedTaskResp.Status = effectiveStatus
	s.dispatchWorkflowEndIfNeeded(ctx, &adjustedTaskResp)

	return &pb.GetTaskResponse{Task: pbTask, Steps: pbSteps}, nil
}

// deriveTaskStatus aligns stale workflow-level "running" status with task step facts.
// FastFlow may keep workflow status as "running" when steps have all completed and one failed.
func (s *Service) deriveTaskStatus(ctx context.Context, taskResp *taskservice.GetTaskResponse) string {
	if taskResp == nil {
		return ""
	}
	status := taskResp.Status
	if taskResp.RetryPending || !strings.EqualFold(status, "running") ||
		s == nil || s.taskService == nil || taskResp.TaskID == "" {
		return status
	}

	stepsResp, err := s.taskService.GetTaskSteps(ctx, &taskservice.GetTaskStepsRequest{TaskID: taskResp.TaskID})
	if err != nil {
		return status
	}
	return deriveTaskStatusFromSteps(status, stepsResp.Steps)
}

func deriveTaskStatusFromSteps(currentStatus string, steps []*taskservice.TaskStepInfo) string {
	if !strings.EqualFold(currentStatus, "running") || len(steps) == 0 {
		return currentStatus
	}

	allTerminal := true
	hasFailed := false
	for _, step := range steps {
		if step == nil {
			continue
		}
		if strings.EqualFold(step.Status, model.StatusFailed) {
			hasFailed = true
		}
		if !isStepTerminalForDerive(step.Status) {
			allTerminal = false
		}
	}

	if allTerminal && hasFailed {
		return model.StatusFailed
	}
	return currentStatus
}

// isStepTerminalForDerive determines whether a step status is terminal
// for the purpose of deriving the overall task status.
// "init" is treated as terminal because in a running workflow it represents
// a virtual root node whose status may not be updated by FastFlow after
// other branches fail.
func isStepTerminalForDerive(status string) bool {
	switch status {
	case "success", model.StatusFailed, "finished", "rolledBack", "canceled", "init":
		return true
	default:
		return false
	}
}

// ListTasks lists tasks.
// Request: page, page_size default to 1 and 20 (capped at 200).
// Response: tasks, total, page, page_size must all be set per proto.
func (s *Service) ListTasks(ctx context.Context, req *pb.ListTasksRequest) (*pb.ListTasksResponse, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if req == nil {
		return nil, fmt.Errorf("ListTasksRequest is required")
	}

	page := req.Page
	if page <= 0 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}

	spaceID := strings.TrimSpace(req.GetSpaceId())
	envID := strings.TrimSpace(req.GetEnvironmentId())

	if s.logger != nil {
		s.logger.Debug("ListTasks",
			zap.String("space_id", spaceID),
			zap.String("environment_id", envID),
			zap.String("type", req.GetType()),
			zap.String("status", req.GetStatus()),
			zap.Int32("page", page),
			zap.Int32("page_size", pageSize),
		)
	}

	// 空间/环境级权限隔离校验
	if s.authorizer != nil {
		resolvedSpaceID, err := s.resolveAndAuthorizeListTasks(ctx, spaceID, envID)
		if err != nil {
			return nil, err
		}
		spaceID = resolvedSpaceID
	}

	if s.taskMetadataStore == nil {
		return &pb.ListTasksResponse{
			Tasks:    []*pb.Task{},
			Total:    0,
			Page:     page,
			PageSize: pageSize,
		}, nil
	}

	filter := &taskengine.ListFilter{
		SpaceID:       spaceID,
		EnvironmentID: envID,
		TaskType:      strings.TrimSpace(req.GetType()),
		Status:        strings.TrimSpace(req.GetStatus()),
		Priority:      strings.TrimSpace(req.GetPriority()),
		TriggeredBy:   strings.TrimSpace(req.GetTriggeredBy()),
		Keyword:       strings.TrimSpace(req.GetKeyword()),
		Page:          int(page),
		PageSize:      int(pageSize),
		SortBy:        strings.TrimSpace(req.GetSortBy()),
		SortOrder:     strings.TrimSpace(req.GetSortOrder()),
	}
	if req.GetStartTime() != nil {
		t := req.GetStartTime().AsTime()
		filter.StartTime = &t
	}
	if req.GetEndTime() != nil {
		t := req.GetEndTime().AsTime()
		filter.EndTime = &t
	}

	if s.developAdapter != nil {
		if err := s.developAdapter.ReconcileFailedTasks(ctx, spaceID, envID, ""); err != nil {
			return nil, fmt.Errorf("同步任务列表状态: %w", err)
		}
	}
	rows, total, err := s.taskMetadataStore.List(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("failed to list tasks: %w", err)
	}

	tasks := make([]*pb.Task, 0, len(rows))
	for i := range rows {
		tasks = append(tasks, taskListItemToProto(&rows[i]))
	}

	return &pb.ListTasksResponse{
		Tasks:    tasks,
		Total:    int32(total),
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// resolveAndAuthorizeListTasks 解析查询目标所属空间并执行空间/环境级 task:read 鉴权。
func (s *Service) resolveAndAuthorizeListTasks(ctx context.Context, spaceID, envID string) (string, error) {
	if spaceID == "" && envID == "" {
		return "", status.Error(codes.InvalidArgument, "space_id or environment_id is required")
	}

	if envID != "" && s.envStore != nil {
		env, err := s.envStore.GetByEnvironmentID(ctx, envID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return "", status.Errorf(codes.NotFound, "environment %q not found", envID)
			}
			return "", fmt.Errorf("failed to lookup environment %q: %w", envID, err)
		}
		if env == nil {
			return "", status.Errorf(codes.NotFound, "environment %q not found", envID)
		}
		if spaceID == "" {
			spaceID = env.SpaceID
		} else if env.SpaceID != spaceID {
			return "", status.Error(codes.PermissionDenied, "environment does not belong to the specified space")
		}
	}

	if spaceID == "" {
		return "", status.Error(codes.InvalidArgument, "space_id is required")
	}

	resourceType := "space"
	resourceID := ""
	if envID != "" {
		resourceType = "environment"
		resourceID = envID
	}
	if err := auth.Authorize(ctx, s.authorizer, spaceID, auth.PermTaskRead, resourceType, resourceID); err != nil {
		return "", err
	}
	return spaceID, nil
}

// taskListItemToProto 将列表展示字段映射到对外任务视图。
func taskListItemToProto(row *taskengine.TaskListItem) *pb.Task {
	if row == nil {
		return nil
	}
	pbTask := &pb.Task{
		Id:          strconv.FormatUint(row.ID, 10),
		TaskId:      row.TaskID,
		SpaceId:     row.SpaceID,
		Name:        row.Name,
		Description: row.Description,
		Type:        row.TaskType,
		Status:      row.Status,
		Priority:    row.Priority,
		CreatedBy:   row.CreatedBy,
		CreatedAt:   timestamppb.New(row.CreatedAt),
		UpdatedAt:   timestamppb.New(row.UpdatedAt),
	}
	if row.StartedAt != nil && !row.StartedAt.IsZero() {
		pbTask.StartedAt = timestamppb.New(*row.StartedAt)
	}
	if row.FinishedAt != nil && !row.FinishedAt.IsZero() {
		pbTask.FinishedAt = timestamppb.New(*row.FinishedAt)
	}

	triggerType := row.TriggerType
	if triggerType == "" {
		triggerType = "manual"
	}
	pbTask.Trigger = &pb.TaskTrigger{
		Type:        triggerType,
		Source:      row.TriggerSource,
		TriggeredBy: row.CreatedBy,
		TriggeredAt: timestamppb.New(row.CreatedAt),
	}

	if row.EnvironmentID != "" {
		pbTask.Labels = map[string]string{
			"environment_id": row.EnvironmentID,
		}
	}
	if strings.EqualFold(row.Status, model.StatusFailed) && strings.TrimSpace(row.Reason) != "" {
		pbTask.Error = &pb.TaskError{
			Code:    "TASK_FAILED",
			Message: redact.RedactText(strings.TrimSpace(row.Reason)),
		}
	}
	return pbTask
}

// StartTask starts a task that was created with CreateTask (workflow in "init" state).
func (s *Service) StartTask(ctx context.Context, req *pb.StartTaskRequest) error {
	if err := s.ensureReady(); err != nil {
		return err
	}
	if req == nil || req.TaskId == "" {
		return fmt.Errorf("task_id is required")
	}
	return s.taskService.StartTask(ctx, &taskservice.StartTaskRequest{TaskID: req.TaskId})
}

type taskServiceWorkflowStarter struct {
	service *taskservice.TaskService
}

func (s taskServiceWorkflowStarter) StartTaskInstance(ctx context.Context, taskID string) error {
	return s.service.StartTask(ctx, &taskservice.StartTaskRequest{TaskID: taskID})
}

func (s taskServiceWorkflowStarter) GetTaskStatus(ctx context.Context, taskID string) (string, error) {
	task, err := s.service.GetTask(ctx, &taskservice.GetTaskRequest{TaskID: taskID})
	if err != nil {
		return "", err
	}
	return task.Status, nil
}

func (s taskServiceWorkflowStarter) CancelInitTask(ctx context.Context, taskID string) error {
	return s.service.CancelTask(ctx, &taskservice.CancelTaskRequest{TaskID: taskID, InitOnly: true})
}

// CancelTask cancels a running or pending task.
func (s *Service) CancelTask(ctx context.Context, req *pb.CancelTaskRequest) error {
	if err := s.ensureReady(); err != nil {
		return err
	}
	if req == nil || req.TaskId == "" {
		return fmt.Errorf("task_id is required")
	}
	taskID, initOnly := strings.CutPrefix(req.TaskId, model.InitCancellationTaskIDPrefix)
	return s.taskService.CancelTask(ctx, &taskservice.CancelTaskRequest{TaskID: taskID, InitOnly: initOnly})
}

// PauseTask blocks (pauses) a running task.
func (s *Service) PauseTask(ctx context.Context, req *pb.PauseTaskRequest) error {
	if err := s.ensureReady(); err != nil {
		return err
	}
	if req == nil || req.TaskId == "" {
		return fmt.Errorf("task_id is required")
	}
	return s.taskService.PauseTask(ctx, &taskservice.PauseTaskRequest{TaskID: req.TaskId})
}

// ResumeTask resumes a blocked (paused) task.
func (s *Service) ResumeTask(ctx context.Context, req *pb.ResumeTaskRequest) error {
	if err := s.ensureReady(); err != nil {
		return err
	}
	if req == nil || req.TaskId == "" {
		return fmt.Errorf("task_id is required")
	}
	return s.taskService.ResumeTask(ctx, &taskservice.ResumeTaskRequest{TaskID: req.TaskId})
}

// RetryTask retries a failed task (same task_id, FastFlow RetryWorkflow).
// 对关联环境的任务，会先校验环境状态并重新登记 ActiveTasks 与过渡态，再触发引擎重试；
// 若引擎重试失败则补偿回滚环境记录。
func (s *Service) RetryTask(ctx context.Context, req *pb.RetryTaskRequest) (*pb.RetryTaskResponse, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if req == nil || req.TaskId == "" {
		return nil, fmt.Errorf("task_id is required")
	}

	envRollback, err := s.prepareEnvironmentForRetry(ctx, req.TaskId)
	if err != nil {
		return nil, err
	}

	// 清理内存去重表，确保旧路径在重试完成后可再次触发回调。
	s.notifiedWorkflowIDs.Delete(req.TaskId)

	if err := s.taskService.RetryTask(ctx, &taskservice.RetryTaskRequest{TaskID: req.TaskId}); err != nil {
		if reconciledErr := s.reconcileEnvironmentRetryError(ctx, envRollback, err); reconciledErr != nil {
			return nil, reconciledErr
		}
	}
	return &pb.RetryTaskResponse{
		NewTaskId: req.TaskId,
	}, nil
}

// RollbackTask rolls back a task.
func (s *Service) RollbackTask(ctx context.Context, req *pb.RollbackTaskRequest) (*pb.RollbackTaskResponse, error) {
	if err := s.ensureReady(); err != nil {
		return nil, err
	}
	if req == nil || req.TaskId == "" {
		return nil, fmt.Errorf("task_id is required")
	}
	if err := s.taskService.RollbackTask(ctx, &taskservice.RollbackTaskRequest{TaskID: req.TaskId}); err != nil {
		return nil, err
	}
	getResp, err := s.taskService.GetTask(ctx, &taskservice.GetTaskRequest{TaskID: req.TaskId})
	if err != nil {
		return &pb.RollbackTaskResponse{
			RollbackTask: &pb.Task{TaskId: req.TaskId, Status: "rollback"},
		}, nil
	}
	pbTask := &pb.Task{
		TaskId: getResp.TaskID,
		Status: getResp.Status,
	}
	if getResp.Output != nil {
		if out, err := redactedTaskStruct(getResp.Output); err == nil {
			pbTask.OutputResult = out
		}
	}
	if getResp.CompletedAt != nil {
		pbTask.FinishedAt = timestamppb.New(*getResp.CompletedAt)
	}
	return &pb.RollbackTaskResponse{
		RollbackTask: pbTask,
	}, nil
}

// ==================== Helper Functions ====================

// protoStructToMap converts proto Struct to map[string]any.
func protoStructToMap(s *structpb.Struct) map[string]any {
	if s == nil {
		return nil
	}
	return s.AsMap()
}

// redactedTaskStruct 仅对外部响应副本脱敏，保留引擎供下游步骤使用的原始数据。
func redactedTaskStruct(data map[string]any) (*structpb.Struct, error) {
	clean, err := redact.CopyAndRedact(data, redact.Options{})
	if err != nil {
		return nil, err
	}
	fields := clean.(map[string]any)
	for _, key := range []string{"_step_result", "last_custom_action"} {
		script, _ := fields[key].(map[string]any)
		hosts, _ := script["hosts"].([]any)
		for _, item := range hosts {
			host, _ := item.(map[string]any)
			if log, ok := host["log_tail"].(string); ok {
				host["log_tail"] = redact.RedactText(log)
			}
		}
	}
	return structpb.NewStruct(fields)
}

func taskStepsToProto(taskID string, steps []*taskservice.TaskStepInfo, logger *zap.Logger) []*pb.TaskStep {
	if len(steps) == 0 {
		return nil
	}

	levels := deriveStepLevels(steps)
	sequences := deriveStepSequences(steps, levels)
	result := make([]*pb.TaskStep, 0, len(steps))
	for _, step := range steps {
		if step == nil {
			continue
		}

		// 对外展示时还原模板载荷字段，避免任务详情出现 \{\{ 残留。
		step = stepWithUnescapedInput(step)

		pbStep := &pb.TaskStep{
			Id:       step.InstanceID,
			StepId:   step.StepID,
			TaskId:   taskID,
			Name:     deriveStepDisplayName(step),
			Action:   stringFromMap(step.Input, "action"),
			Status:   step.Status,
			Level:    int32(levels[step.StepID]),
			Sequence: int32(sequences[step.StepID]),
		}
		pbStep.Target = deriveStepTarget(step)

		if len(step.Input) > 0 {
			input, err := redactedTaskStruct(step.Input)
			if err != nil {
				if logger != nil {
					logger.Warn("Failed to convert task step input to protobuf struct",
						zap.String("task_id", taskID),
						zap.String("step_id", step.StepID),
						zap.String("step_instance_id", step.InstanceID),
						zap.Error(err),
					)
				}
			} else {
				pbStep.InputParams = input
			}
		}

		if step.StartedAt != nil {
			pbStep.StartedAt = timestamppb.New(*step.StartedAt)
		}
		if step.CompletedAt != nil {
			pbStep.FinishedAt = timestamppb.New(*step.CompletedAt)
		}

		if strings.EqualFold(step.Status, model.StatusFailed) {
			msg := strings.TrimSpace(step.Error)
			if msg != "" {
				pbStep.Error = &pb.StepError{Message: redact.RedactText(msg)}
			}
		}

		if len(step.Output) > 0 {
			output, err := redactedTaskStruct(step.Output)
			if err != nil {
				if logger != nil {
					logger.Warn("Failed to convert task step output to protobuf struct",
						zap.String("task_id", taskID),
						zap.String("step_id", step.StepID),
						zap.String("step_instance_id", step.InstanceID),
						zap.Error(err),
					)
				}
			} else {
				pbStep.OutputResult = output
			}
		}

		result = append(result, pbStep)
	}

	if len(result) == 0 {
		return nil
	}
	return result
}

// stepWithUnescapedInput 只反转义模板载荷字段，不修改步骤元数据和原对象。
func stepWithUnescapedInput(step *taskservice.TaskStepInfo) *taskservice.TaskStepInfo {
	if step == nil || len(step.Input) == 0 {
		return step
	}
	clone := *step
	clone.Input = make(map[string]any, len(step.Input))
	for key, value := range step.Input {
		if key != action.OrderedDeploySnapshotParam {
			clone.Input[key] = value
		}
	}
	for _, key := range []string{"config", "render_data", "context"} {
		if value, ok := clone.Input[key]; ok {
			clone.Input[key] = templateutil.UnescapeValue(value)
		}
	}
	return &clone
}

func deriveStepDisplayName(step *taskservice.TaskStepInfo) string {
	if step == nil {
		return ""
	}
	if name := stringFromMap(step.Input, "display_name"); name != "" {
		return name
	}
	if name := stringFromMap(step.Input, "component_ref"); name != "" {
		return name
	}
	if name := stringFromMap(step.Input, "instance_id"); name != "" {
		return name
	}
	return step.StepID
}

func deriveStepTarget(step *taskservice.TaskStepInfo) *pb.StepTarget {
	if step == nil {
		return nil
	}

	componentID := stringFromMap(step.Input, "component_id")
	componentType := stringFromMap(step.Input, "component_type")
	componentRef := stringFromMap(step.Input, "component_ref")
	targetName := stringFromMap(step.Input, "target_name")
	provider := stringFromMap(step.Input, "provider_type")
	if provider == "" {
		provider = stringFromMap(step.Input, "plugin_service")
	}

	if componentID == "" && componentType == "" && componentRef == "" && provider == "" {
		return nil
	}

	return &pb.StepTarget{
		Type:     "component",
		Id:       componentID,
		Name:     firstNonEmpty(targetName, componentRef),
		Provider: provider,
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func deriveStepLevels(steps []*taskservice.TaskStepInfo) map[string]int {
	levels := make(map[string]int, len(steps))
	stepMap := make(map[string]*taskservice.TaskStepInfo, len(steps))
	for _, step := range steps {
		if step == nil || step.StepID == "" {
			continue
		}
		stepMap[step.StepID] = step
	}

	visiting := make(map[string]bool, len(stepMap))
	var dfs func(stepID string) int
	dfs = func(stepID string) int {
		if level, ok := levels[stepID]; ok {
			return level
		}
		if visiting[stepID] {
			return 0
		}
		visiting[stepID] = true
		defer delete(visiting, stepID)

		step := stepMap[stepID]
		if step == nil {
			return 0
		}

		maxLevel := 0
		for _, dep := range dependencyStepIDs(step.Input) {
			if _, ok := stepMap[dep]; !ok {
				continue
			}
			depLevel := dfs(dep) + 1
			if depLevel > maxLevel {
				maxLevel = depLevel
			}
		}
		levels[stepID] = maxLevel
		return maxLevel
	}

	for stepID := range stepMap {
		dfs(stepID)
	}
	return levels
}

func deriveStepSequences(steps []*taskservice.TaskStepInfo, levels map[string]int) map[string]int {
	sequences := make(map[string]int, len(steps))
	type indexedStep struct {
		step  *taskservice.TaskStepInfo
		index int
		level int
	}

	ordered := make([]indexedStep, 0, len(steps))
	for idx, step := range steps {
		if step == nil || step.StepID == "" {
			continue
		}
		ordered = append(ordered, indexedStep{
			step:  step,
			index: idx,
			level: levels[step.StepID],
		})
	}

	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].level != ordered[j].level {
			return ordered[i].level < ordered[j].level
		}
		return ordered[i].index < ordered[j].index
	})

	for seq, item := range ordered {
		sequences[item.step.StepID] = seq
	}
	return sequences
}

func dependencyStepIDs(input map[string]any) []string {
	if len(input) == 0 {
		return nil
	}
	raw, ok := input["dependencies"]
	if !ok || raw == nil {
		return nil
	}
	switch deps := raw.(type) {
	case []string:
		out := make([]string, 0, len(deps))
		for _, dep := range deps {
			dep = strings.TrimSpace(dep)
			if dep != "" {
				out = append(out, dep)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(deps))
		for _, dep := range deps {
			if s := stringFromAny(dep); strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func stringFromMap(m map[string]any, key string) string {
	if len(m) == 0 {
		return ""
	}
	return stringFromAny(m[key])
}

func applyTaskFieldsFromVariables(task *pb.Task, vars map[string]any) {
	if task == nil || len(vars) == 0 {
		return
	}
	task.SpaceId = stringFromAny(vars["space_id"])
	task.Type = stringFromAny(vars["task_type"])
}

func stringFromAny(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case fmt.Stringer:
		return x.String()
	default:
		return ""
	}
}

// buildTaskError extracts task-level error details from failed task steps.
func (s *Service) buildTaskError(ctx context.Context, taskID, status string) *pb.TaskError {
	if !strings.EqualFold(status, model.StatusFailed) || taskID == "" || s == nil || s.taskService == nil {
		return nil
	}

	stepsResp, err := s.taskService.GetTaskSteps(ctx, &taskservice.GetTaskStepsRequest{TaskID: taskID})
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("Failed to query task steps for task error",
				zap.String("task_id", taskID),
				zap.Error(err),
			)
		}
		return nil
	}

	return taskErrorFromSteps(status, stepsResp.Steps)
}

// taskErrorFromSteps converts failed step detail to task-level error.
func taskErrorFromSteps(status string, steps []*taskservice.TaskStepInfo) *pb.TaskError {
	if !strings.EqualFold(status, model.StatusFailed) {
		return nil
	}

	for _, step := range steps {
		if step == nil || !strings.EqualFold(step.Status, model.StatusFailed) {
			continue
		}
		msg := strings.TrimSpace(step.Error)
		if msg == "" {
			continue
		}
		return &pb.TaskError{
			Code:         "TASK_FAILED",
			Message:      redact.RedactText(msg),
			FailedStepId: step.StepID,
		}
	}

	return nil
}

// dispatchWorkflowEndIfNeeded triggers workflow-end callback once when task reaches terminal status.
func (s *Service) dispatchWorkflowEndIfNeeded(ctx context.Context, taskResp *taskservice.GetTaskResponse) {
	if s == nil || taskResp == nil || s.onWorkflowEnd == nil {
		return
	}
	if !isTerminalTaskStatus(taskResp.Status) {
		return
	}

	taskType := ""
	if taskResp.Variables != nil {
		if v, ok := taskResp.Variables["task_type"]; ok && v != nil {
			taskType = fmt.Sprint(v)
		}
	}

	if s.taskMetadataStore != nil {
		row, err := s.taskMetadataStore.GetByTaskID(ctx, taskResp.TaskID)
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("GetTask workflow-end: task_engine_metadata query failed; using in-memory dedupe only",
					zap.String("task_id", taskResp.TaskID),
					zap.Error(err),
				)
			}
		} else if row != nil {
			if (row.Status == engine.TaskMetaStatusCanceled && row.EngineDagInsID == nil) ||
				row.Status == engine.TaskMetaStatusStarting {
				// 建单补偿没有运行过 DAG；starting 也不接受上一轮重试前的终态快照。
				return
			}
			_, err := fastflowdev.NotifyWorkflowEndIfUnclaimed(
				ctx,
				s.taskMetadataStore,
				row.ProjectID,
				row.TaskID,
				func(taskID, tt, st, reason string, vars map[string]any) {
					s.onWorkflowEnd(taskID, tt, st, reason, fastflowdev.VarsAnyToInterface(vars))
				},
				taskType,
				taskResp.Status,
				"",
				taskResp.Variables,
			)
			if err != nil {
				if s.logger != nil {
					s.logger.Warn("GetTask workflow-end: TryClaimCallbackNotified failed",
						zap.String("task_id", taskResp.TaskID),
						zap.Error(err),
					)
				}
				return
			}
			return
		}
	}

	if _, loaded := s.notifiedWorkflowIDs.LoadOrStore(taskResp.TaskID, true); loaded {
		return
	}

	s.onWorkflowEnd(taskResp.TaskID, taskType, taskResp.Status, "", fastflowdev.VarsAnyToInterface(taskResp.Variables))
}

func isTerminalTaskStatus(status string) bool {
	terminal, _ := environment.TaskOutcome(status)
	return terminal
}
