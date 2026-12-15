package types

const (
	// ComponentTypeRainbowApp 七彩石项目组件
	ComponentTypeRainbowApp ComponentType = "rainbow_app"
	// ComponentTypeRainbowEnv 七彩石环境组件
	ComponentTypeRainbowEnv ComponentType = "rainbow_env"
)

// RainbowAppCreateConfig 七彩石项目 Create 配置
type RainbowAppCreateConfig struct {
	// InputSchema Field
	AppName         string `json:"app_name" validate:"notblank"`
	ProjectManagers string `json:"project_managers,omitempty"`
	Description     string `json:"description,omitempty"`
	PullSwitch      string `json:"pull_switch,omitempty" validate:"omitempty,oneof=PULLSWITCH_OPEN PULLSWITCH_CLOSE"`

	// SystemInjection Field
	SpaceID   string `json:"space_id,omitempty" validate:"notblank"`
	CreatedBy string `json:"created_by,omitempty"`
}

// RainbowAppOutput 七彩石项目输出（对应 OutputSchema）
type RainbowAppOutput struct {
	AppID  string        `json:"app_id"`
	Status UnifiedStatus `json:"status"`
	// ConfigWriteback 回带规范化后的配置项（如合并去重后的 project_managers），
	// 由任务层合并进实例配置，不落 output_values。
	// 字段名对应 pkg/plugin.OutputKeyConfigWriteback。
	ConfigWriteback map[string]string `json:"_config_writeback,omitempty"`
}

// RainbowEnvCreateConfig 七彩石环境 Create 配置
type RainbowEnvCreateConfig struct {
	// InputSchema Field
	AppID   string `json:"app_id" validate:"notblank"`
	EnvName string `json:"env_name" validate:"notblank"`
	EnvType string `json:"env_type" validate:"notblank,oneof=DEVELOPMENT TESTING STAGING PRODUCTION"`
	EnvDesc string `json:"env_desc,omitempty"`

	// SystemInjection Field
	SpaceID   string `json:"space_id,omitempty" validate:"notblank"`
	CreatedBy string `json:"created_by,omitempty"`
}

// RainbowEnvOutput 七彩石环境输出（对应 OutputSchema）
type RainbowEnvOutput struct {
	AppID   string        `json:"app_id"`
	EnvName string        `json:"env_name"`
	EnvType string        `json:"env_type"`
	EnvDesc string        `json:"env_desc"`
	Status  UnifiedStatus `json:"status"`
}
