package template

import (
	"errors"
	"fmt"
	"sync"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

var (
	// ErrTemplateNotFound indicates the requested hook template does not exist.
	ErrTemplateNotFound = errors.New("hook template not found")
	// ErrUnsupportedEvent indicates the hook event is not supported by the template.
	ErrUnsupportedEvent = errors.New("hook event unsupported")
	// ErrComponentTypeMismatch indicates a template/component type mismatch.
	ErrComponentTypeMismatch = errors.New("hook template component type mismatch")
)

// Registry stores global and component-scoped lifecycle hook templates.
type Registry struct {
	mu        sync.RWMutex
	global    map[string]model.HookTemplate
	component map[string]map[string]model.HookTemplate
}

var defaultRegistry = NewRegistry()

// DefaultRegistry returns the process-wide default hook template registry.
func DefaultRegistry() *Registry {
	return defaultRegistry
}

// NewRegistry creates an empty hook template registry.
func NewRegistry() *Registry {
	return &Registry{
		global:    make(map[string]model.HookTemplate),
		component: make(map[string]map[string]model.HookTemplate),
	}
}

// Register adds a global hook template (component_type must be empty).
func (r *Registry) Register(tpl model.HookTemplate) error {
	if err := Validate(tpl); err != nil {
		return err
	}
	if tpl.ComponentType != "" {
		return fmt.Errorf(
			"%w: global template %s has component_type %s",
			ErrComponentTypeMismatch, tpl.Name, tpl.ComponentType,
		)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.global[tpl.Name] = tpl
	return nil
}

// RegisterForComponent adds a component-scoped hook template.
func (r *Registry) RegisterForComponent(componentType string, tpl model.HookTemplate) error {
	if componentType == "" {
		return fmt.Errorf("%w: component_type is required", ErrComponentTypeMismatch)
	}
	if tpl.ComponentType == "" {
		tpl.ComponentType = componentType
	}
	if tpl.ComponentType != componentType {
		return fmt.Errorf(
			"%w: template %s belongs to %s, got %s",
			ErrComponentTypeMismatch, tpl.Name, tpl.ComponentType, componentType,
		)
	}
	if err := Validate(tpl); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.component[componentType] == nil {
		r.component[componentType] = make(map[string]model.HookTemplate)
	}
	r.component[componentType][tpl.Name] = tpl
	return nil
}

// Resolve looks up a hook template by name, preferring component-scoped entries.
func (r *Registry) Resolve(name, componentType, event string) (*model.HookTemplate, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if byName := r.component[componentType]; byName != nil {
		if tpl, ok := byName[name]; ok {
			return validateResolvedTemplate(tpl, componentType, event)
		}
	}
	if tpl, ok := r.global[name]; ok {
		return validateResolvedTemplate(tpl, componentType, event)
	}

	for owner, byName := range r.component {
		if tpl, ok := byName[name]; ok {
			if owner != componentType || tpl.ComponentType != componentType {
				return nil, fmt.Errorf("%w: template %s only supports %s", ErrComponentTypeMismatch, name, tpl.ComponentType)
			}
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrTemplateNotFound, name)
}

func validateResolvedTemplate(tpl model.HookTemplate, componentType, event string) (*model.HookTemplate, error) {
	if tpl.ComponentType != "" && tpl.ComponentType != componentType {
		return nil, fmt.Errorf("%w: template %s only supports %s", ErrComponentTypeMismatch, tpl.Name, tpl.ComponentType)
	}
	if !supportsEvent(tpl, event) {
		return nil, fmt.Errorf("%w: template %s does not support %s", ErrUnsupportedEvent, tpl.Name, event)
	}
	return &tpl, nil
}

func supportsEvent(tpl model.HookTemplate, event string) bool {
	for _, supported := range tpl.SupportedEvents {
		if supported == event {
			return true
		}
	}
	return false
}
