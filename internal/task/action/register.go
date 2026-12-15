// Package action provides action registration for FastFlow.
package action

import (
	"fmt"
	"sync"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/lock"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
)

var registerOnce sync.Once
var bridgeActionFactory func() *ComponentInstanceAction
var bridgeActionFactoryMu sync.RWMutex

// RegisterActions initializes the project action factory for engine bridges.
// It is safe to call multiple times; the latest dependencies are used for fresh action instances.
// subResourceStore may be nil, in which case sub-resource results gate success without persistence.
// templateStore may be nil, in which case sub-resource planning before plugin execution is skipped.
// hostLocker may be nil, in which case executions on the same sub-resource host are not serialized.
func RegisterActions(
	pluginClient plugin.Client,
	componentStore componentstore.ComponentInstanceStore,
	subResourceStore componentstore.ComponentSubResourceStore,
	templateStore componentstore.ComponentTemplateStore,
	secretCipher subresource.SecretCipher,
	hostLocker lock.Locker,
) error {
	newAction := func() *ComponentInstanceAction {
		return NewComponentInstanceAction(pluginClient, componentStore).
			WithSubResourceStore(subResourceStore).
			WithTemplateStore(templateStore).
			WithSecretCipher(secretCipher).
			WithHostLocker(hostLocker)
	}
	bridgeActionFactoryMu.Lock()
	bridgeActionFactory = newAction
	bridgeActionFactoryMu.Unlock()

	registerOnce.Do(func() {
		_ = newAction()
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
