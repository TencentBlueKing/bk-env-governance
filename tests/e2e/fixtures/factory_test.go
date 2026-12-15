// Package fixtures provides package functionality.
package fixtures

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp/spec"
)

func TestNewSpacePayload_GeneratesUniqueNameWhenClockDoesNotAdvance(t *testing.T) {
	originalNow := randomSuffixNow
	originalCounter := randomSuffixCounter.Load()
	t.Cleanup(func() {
		randomSuffixNow = originalNow
		randomSuffixCounter.Store(originalCounter)
	})

	fixedTime := time.Unix(1773799778, 0)
	randomSuffixNow = func() time.Time {
		return fixedTime
	}
	randomSuffixCounter.Store(0)

	firstPayload := NewSpacePayload()
	secondPayload := NewSpacePayload()

	firstName, ok := firstPayload["name"].(string)
	require.True(t, ok)
	secondName, ok := secondPayload["name"].(string)
	require.True(t, ok)

	require.NotEqual(t, firstName, secondName)
}

func TestNewBinaryAppInputConfig_PassesSemanticValidation(t *testing.T) {
	// 测试场景：夹具配合分发更新与 CFS 两种来源
	// 预期结果：经 JSON 往返后通过真实语义校验，且 create 展开为平台步骤 + 创建序列
	pkgs := map[string]map[string]interface{}{
		"bkrepo": {
			"source": "bkrepo", "version": "2.3.1", "target": "/data/game-svr/pkgs/game-app-{version}.tar.gz",
			"bkrepo": map[string]interface{}{"file_source_code": "bkrepo-e2e", "path": "generic/game-app-{version}.tar.gz"},
		},
		"cfs": {
			"source": "cfs", "version": "2.3.1", "target": "/data/game-svr",
			"cfs": map[string]interface{}{"ip": "10.0.8.8", "sub_folder": "/game-svr"},
		},
	}
	for name, pkg := range pkgs {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(NewBinaryAppInputConfig("cvm", "cvmGroup", "mk", pkg))
			require.NoError(t, err)
			var config map[string]any
			require.NoError(t, json.Unmarshal(raw, &config))
			cfg, err := spec.Parse(config)
			require.NoError(t, err)
			require.NoError(t, spec.Validate(cfg, nil, spec.CarrierInfo{Type: "cvm"}))
			steps, err := spec.Steps(cfg, "create")
			require.NoError(t, err)
			names := make([]string, 0, len(steps))
			for _, s := range steps {
				names = append(names, s.Name)
			}
			require.Equal(t, []string{"prepare_package", "push_config", "deploy", "release", "start"}, names)
		})
	}
}
