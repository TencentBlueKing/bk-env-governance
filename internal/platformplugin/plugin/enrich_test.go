package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestInjectStringIfEmpty(t *testing.T) {
	config := map[string]interface{}{"owner": "existing"}
	InjectStringIfEmpty(config, "owner", "new")
	assert.Equal(t, "existing", config["owner"])

	InjectStringIfEmpty(config, "creator", "alice")
	assert.Equal(t, "alice", config["creator"])
}

func TestEnrichManagedClusterCreateConfig(t *testing.T) {
	config := map[string]interface{}{}
	actx := ActionContext{
		Operator: "joeecai",
		RequestContext: map[string]string{
			"business_id": "100148",
		},
	}

	EnrichManagedClusterCreateConfig(config, actx)

	assert.Equal(t, "joeecai", config["creator"])
	assert.Equal(t, "100148", config["business_id"])
}

func TestEnrichDBMCreator(t *testing.T) {
	config := map[string]interface{}{}
	EnrichDBMCreator(types.ActionCreate, config, ActionContext{Operator: "dbm-user"})
	require.Equal(t, "dbm-user", config["creator"])
}
