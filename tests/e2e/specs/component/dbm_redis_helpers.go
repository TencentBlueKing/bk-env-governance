package component

import (
	"context"
	"fmt"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// dbmRedisFindTemplateID discovers the DBM Redis template ID by listing templates
// from the system space ("-") and matching provider=dbm, componentType=redis.
func dbmRedisFindTemplateID(t testctx.T) string {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Component.ListTemplates(ctx, "-", 1, 100)
	if err != nil {
		t.Skipf("cannot list templates from system space: %v", err)
	}
	require.NotNil(t, resp.JSON)

	var templates []interface{}
	for _, key := range []string{"templates", "items", "component_templates"} {
		templates = dbmGetSliceOptional(resp.JSON, key)
		if templates != nil {
			break
		}
	}
	if templates == nil {
		t.Skipf("no templates found in system space")
	}

	for _, raw := range templates {
		tpl, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		provider := dbmGetStringOptional(tpl, "provider")
		compType := dbmGetStringOptional(tpl, "componentType")
		if compType == "" {
			compType = dbmGetStringOptional(tpl, "component_type")
		}
		if provider == "dbm" && compType == "redis" {
			templateID := dbmGetStringOptional(tpl, "templateId")
			if templateID == "" {
				templateID = dbmGetStringOptional(tpl, "template_id")
			}
			if templateID == "" {
				templateID = dbmGetStringOptional(tpl, "id")
			}
			if templateID != "" {
				t.Logf("Found DBM Redis template: %s", templateID)
				return templateID
			}
		}
	}

	t.Skipf("DBM Redis template not found in system space")
	return ""
}

// dbmRedisCreateManagedComponent creates a managed DBM Redis component.
// Returns (componentID, clusterName).
func dbmRedisCreateManagedComponent(t testctx.T, c *client.Client, spaceID, envID, templateID string) (string, string) {
	t.Helper()
	ctx := context.Background()

	clusterName := fmt.Sprintf("e2e-redis-%s", fixtures.RandomSuffix()[:12])
	payload := fixtures.NewDBMRedisManagedPayload(templateID, clusterName)

	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON, "create managed Redis component should return a body")
	require.True(t, resp.StatusCode == 200 || resp.StatusCode == 201,
		"expected 200 or 201, got %d", resp.StatusCode)

	var componentID string
	componentID = dbmGetStringOptional(resp.JSON, "componentId")
	if componentID == "" {
		componentID = dbmGetStringOptional(resp.JSON, "component_id")
	}
	if componentID == "" {
		if comp, ok := dbmGetMapOptional(resp.JSON, "component"); ok {
			componentID = dbmGetStringOptional(comp, "componentId")
			if componentID == "" {
				componentID = dbmGetStringOptional(comp, "component_id")
			}
			if componentID == "" {
				componentID = dbmGetStringOptional(comp, "id")
			}
		}
	}
	if componentID == "" {
		if inst, ok := dbmGetMapOptional(resp.JSON, "instance"); ok {
			componentID = dbmGetStringOptional(inst, "componentId")
			if componentID == "" {
				componentID = dbmGetStringOptional(inst, "component_id")
			}
			if componentID == "" {
				componentID = dbmGetStringOptional(inst, "id")
			}
		}
	}
	require.NotEmpty(t, componentID, "component creation should return a componentId")

	return componentID, clusterName
}
