package template

import (
	"fmt"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// Validate checks required fields and supported events on a hook template.
func Validate(tpl model.HookTemplate) error {
	if tpl.Name == "" {
		return fmt.Errorf("hook template name is required")
	}
	if tpl.Implementation == "" {
		return fmt.Errorf("hook template %s implementation is required", tpl.Name)
	}
	if len(tpl.SupportedEvents) == 0 {
		return fmt.Errorf("hook template %s supported_events is required", tpl.Name)
	}
	for _, event := range tpl.SupportedEvents {
		if !isKnownEvent(event) {
			return fmt.Errorf("%w: %s", ErrUnsupportedEvent, event)
		}
	}
	return nil
}

func isKnownEvent(event string) bool {
	switch event {
	case model.HookEventBeforeCreate,
		model.HookEventAfterCreate,
		model.HookEventBeforeUpdate,
		model.HookEventAfterUpdate,
		model.HookEventBeforeDelete,
		model.HookEventAfterDelete:
		return true
	default:
		return false
	}
}
