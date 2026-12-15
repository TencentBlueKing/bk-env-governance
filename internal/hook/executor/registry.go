// Package executor provides lifecycle hook execution infrastructure.
package executor

import (
	"context"
	"sync"

	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
)

// HookCtx carries all context needed to execute a single lifecycle hook.
type HookCtx struct {
	Ctx            context.Context
	ComponentID    string
	ComponentName  string
	ComponentType  string
	EnvironmentID  uint64
	HookName       string
	HookEvent      string
	TemplateRef    string
	Required       bool
	Operator       string
	RenderData     map[string]any
	TaskID         string
	StepKey        string
	LogStore       hookexecution.Store
	IdempotentSkip bool

	// PreviousOutput 上一次未完成执行留下的输出（如已创建但未走到终态的外部任务号）。
	// 上次执行成功或没有历史记录时为 nil。实现方可据此续跑，避免重开外部任务。
	PreviousOutput map[string]any
	// RecordOutput 在执行过程中落盘部分输出，供后续重入读取为 PreviousOutput。
	// 未接日志存储时为 nil，实现方需判空。
	RecordOutput func(map[string]any)
}

// HookImplementation is the interface that every hook backend must satisfy.
type HookImplementation interface {
	// Name returns the implementation identifier, e.g. "builtin-http".
	Name() string
	// ComponentType returns the component type this implementation is restricted to.
	// An empty string means the implementation is global (not component-specific).
	ComponentType() string
	// Execute runs the hook and returns output key/value pairs.
	Execute(ctx HookCtx, input map[string]any) (map[string]any, error)
}

// Registry maps implementation names to HookImplementation instances.
// Component-specific registrations take precedence over global ones.
type Registry struct {
	mu        sync.RWMutex
	global    map[string]HookImplementation
	component map[string]map[string]HookImplementation
}

// NewRegistry creates an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		global:    make(map[string]HookImplementation),
		component: make(map[string]map[string]HookImplementation),
	}
}

// Register adds a global (non-component-specific) implementation.
func (r *Registry) Register(impl HookImplementation) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.global[impl.Name()] = impl
}

// RegisterForComponent adds a component-specific implementation.
func (r *Registry) RegisterForComponent(componentType string, impl HookImplementation) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.component[componentType] == nil {
		r.component[componentType] = make(map[string]HookImplementation)
	}
	r.component[componentType][impl.Name()] = impl
}

// Resolve looks up an implementation by name and component type.
// Component-specific registrations take precedence; falls back to global.
// Returns nil if not found.
func (r *Registry) Resolve(name, componentType string) HookImplementation {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if byType, ok := r.component[componentType]; ok {
		if impl, ok := byType[name]; ok {
			return impl
		}
	}
	if impl, ok := r.global[name]; ok {
		return impl
	}
	return nil
}

var defaultRegistry = NewRegistry()

// DefaultRegistry returns the process-wide implementation registry.
func DefaultRegistry() *Registry {
	return defaultRegistry
}
