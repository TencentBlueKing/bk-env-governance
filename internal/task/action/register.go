// Package action provides action registration for FastFlow.
package action

import (
	"fmt"
	"sync"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
)

var registerOnce sync.Once
var bridgeActionFactory func() *ComponentInstanceAction
var bridgeActionFactoryMu sync.RWMutex

// RegisterActions initializes the project action factory for engine bridges.
// It is safe to call multiple times; the latest dependencies are used for fresh action instances.
func RegisterActions(pluginClient plugin.Client, componentStore componentstore.ComponentInstanceStore) error {
	bridgeActionFactoryMu.Lock()
	bridgeActionFactory = func() *ComponentInstanceAction {
		return NewComponentInstanceAction(pluginClient, componentStore)
	}
	bridgeActionFactoryMu.Unlock()

	registerOnce.Do(func() {
		_ = NewComponentInstanceAction(pluginClient, componentStore)
	})
	return nil
}

// NewRegisteredComponentInstanceAction returns a fresh action instance configured
// with dependencies captured by RegisterActions, for cross-engine bridge reuse.
func NewRegisteredComponentInstanceAction() (*ComponentInstanceAction, error) {
	bridgeActionFactoryMu.RLock()
	factory := bridgeActionFactory
	bridgeActionFactoryMu.RUnlock()
	if factory == nil {
		return nil, fmt.Errorf("component instance action factory is not initialized")
	}
	return factory(), nil
}
