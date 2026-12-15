package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateStruct_Success(t *testing.T) {
	cfg := RainbowAppCreateConfig{
		AppName: "demo-app",
		SpaceID: "space-1",
	}
	require.NoError(t, ValidateStruct(&cfg))
}

func TestValidateStruct_Notblank(t *testing.T) {
	err := ValidateStruct(&RainbowAppCreateConfig{AppName: "  ", SpaceID: "space-1"})
	require.Error(t, err)
	pluginErr, ok := err.(*PluginError)
	require.True(t, ok)
	assert.Equal(t, ErrCodeValidationError, pluginErr.Code)
	assert.Contains(t, pluginErr.Message, "app_name")
	assert.Contains(t, pluginErr.Message, "cannot be empty")
}

func TestValidateStruct_OneOf(t *testing.T) {
	err := ValidateStruct(&RainbowAppCreateConfig{
		AppName:    "demo",
		SpaceID:    "space-1",
		PullSwitch: "INVALID",
	})
	require.Error(t, err)
	pluginErr, ok := err.(*PluginError)
	require.True(t, ok)
	assert.Equal(t, ErrCodeValidationError, pluginErr.Code)
	assert.Contains(t, pluginErr.Message, "pull_switch")
	assert.Contains(t, pluginErr.Message, "PULLSWITCH_OPEN")
}

func TestValidateStruct_OmitsEmptyPullSwitch(t *testing.T) {
	require.NoError(t, ValidateStruct(&RainbowAppCreateConfig{
		AppName: "demo",
		SpaceID: "space-1",
	}))
}

func TestValidateStruct_TrimsByDefault(t *testing.T) {
	cfg := RainbowAppCreateConfig{
		AppName:         "  demo-app  ",
		SpaceID:         " space-1 ",
		PullSwitch:      " PULLSWITCH_OPEN ",
		ProjectManagers: " bob ",
	}
	require.NoError(t, ValidateStruct(&cfg))
	assert.Equal(t, "demo-app", cfg.AppName)
	assert.Equal(t, "space-1", cfg.SpaceID)
	assert.Equal(t, "PULLSWITCH_OPEN", cfg.PullSwitch)
	assert.Equal(t, "bob", cfg.ProjectManagers)
}

func TestValidateStruct_SkipsTrimWhenFalse(t *testing.T) {
	type payload struct {
		Trimmed   string
		Preserved string `trim:"false"`
		Items     []string
	}
	cfg := payload{
		Trimmed:   "  hello  ",
		Preserved: "  keep  ",
		Items:     []string{" a ", "b "},
	}
	require.NoError(t, ValidateStruct(&cfg))
	assert.Equal(t, "hello", cfg.Trimmed)
	assert.Equal(t, "  keep  ", cfg.Preserved)
	assert.Equal(t, []string{"a", "b"}, cfg.Items)
}

func TestValidateStruct_UnmappedTagReason(t *testing.T) {
	type payload struct {
		Code string `json:"code" validate:"min=3"`
	}
	err := ValidateStruct(&payload{Code: "ab"})
	require.Error(t, err)
	pluginErr, ok := err.(*PluginError)
	require.True(t, ok)
	assert.Equal(t, ErrCodeValidationError, pluginErr.Code)
	assert.Contains(t, pluginErr.Message, "code")
	assert.Contains(t, pluginErr.Message, "min=3")
}
