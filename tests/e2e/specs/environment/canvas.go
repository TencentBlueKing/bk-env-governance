// Package environment provides package functionality.
package environment

import (
	"context"
	"fmt"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// ==================== SaveCanvas E2E Tests ====================

// TestSaveCanvas_EmptyCanvas tests saving an empty canvas (no components).
func TestSaveCanvas_EmptyCanvas(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create space and environment
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	createResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, createResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	// Act: Save empty canvas
	payload := fixtures.NewEmptyCanvasPayload()
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should succeed with empty components
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	summary := getMap(t, resp.JSON, "summary")
	require.Equal(t, float64(0), toFloat64(summary["createdCount"]))
	require.Equal(t, float64(0), toFloat64(summary["updatedCount"]))
	require.Equal(t, float64(0), toFloat64(summary["deletedCount"]))
}

// TestSaveCanvas_CreateComponents tests creating new components via canvas.
func TestSaveCanvas_CreateComponents(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create space, environment, and published template
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Save canvas with new components
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpec(templateID, "mysql"),
		fixtures.NewCanvasComponentSpec(templateID, "redis"),
	}
	payload := fixtures.NewSaveCanvasPayload(components)
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should create 2 components
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	summary := getMap(t, resp.JSON, "summary")
	require.Equal(t, float64(2), toFloat64(summary["createdCount"]))
	require.Equal(t, float64(0), toFloat64(summary["updatedCount"]))
	require.Equal(t, float64(0), toFloat64(summary["deletedCount"]))

	// Verify results
	results := getSlice(t, resp.JSON, "results")
	require.Len(t, results, 2)
	for _, r := range results {
		result := r.(map[string]interface{})
		require.True(t, result["success"].(bool))
		require.Equal(t, "CANVAS_OPERATION_CREATE", result["operation"])
	}
}

// TestSaveCanvas_WithDependencies tests creating components with dependencies.
func TestSaveCanvas_WithDependencies(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create space, environment, and published template
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Save canvas with dependencies (mysql <- app)
	mysqlSpec := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	appSpec := fixtures.NewCanvasComponentSpecWithDeps(templateID, "app", []map[string]interface{}{
		fixtures.NewCanvasDependency("mysql", true),
	})

	components := []map[string]interface{}{mysqlSpec, appSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should create 2 components with valid DAG
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	summary := getMap(t, resp.JSON, "summary")
	require.Equal(t, float64(2), summary["createdCount"])
}

// TestSaveCanvas_InvalidSpaceID tests save canvas with invalid space ID.
func TestSaveCanvas_InvalidSpaceID(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	payload := fixtures.NewEmptyCanvasPayload()
	_, err := client.Environment.SaveCanvas(ctx, "invalid-space-id", "env-123", payload)

	require.Error(t, err)
}

// TestSaveCanvas_InvalidEnvironmentID tests save canvas with invalid environment ID.
func TestSaveCanvas_InvalidEnvironmentID(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	payload := fixtures.NewEmptyCanvasPayload()
	_, err := client.Environment.SaveCanvas(ctx, spaceID, "env-00000000-0000-0000-0000-000000000000", payload)

	require.Error(t, err)
}

// TestSaveCanvas_TemplateNotFound tests save canvas with non-existent template.
func TestSaveCanvas_TemplateNotFound(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	// Act: Try to save canvas with non-existent template
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpec("tpl-nonexistent", "mysql"),
	}
	payload := fixtures.NewSaveCanvasPayload(components)
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should fail with template not found
	require.Error(t, err)
}

// TestSaveCanvas_CyclicDependency tests save canvas with cyclic dependency.
func TestSaveCanvas_CyclicDependency(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Try to save canvas with cyclic dependency (mysql -> redis -> mysql)
	mysqlSpec := fixtures.NewCanvasComponentSpecWithDeps(templateID, "mysql", []map[string]interface{}{
		fixtures.NewCanvasDependency("redis", true),
	})
	redisSpec := fixtures.NewCanvasComponentSpecWithDeps(templateID, "redis", []map[string]interface{}{
		fixtures.NewCanvasDependency("mysql", true),
	})

	components := []map[string]interface{}{mysqlSpec, redisSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should fail with cyclic dependency error
	require.Error(t, err)
}

// TestSaveCanvas_SelfDependency tests save canvas with self-referencing dependency.
func TestSaveCanvas_SelfDependency(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Try to save canvas with self dependency (mysql -> mysql)
	mysqlSpec := fixtures.NewCanvasComponentSpecWithDeps(templateID, "mysql", []map[string]interface{}{
		fixtures.NewCanvasDependency("mysql", true),
	})

	components := []map[string]interface{}{mysqlSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should fail with cyclic dependency error
	require.Error(t, err)
}

// TestSaveCanvas_DiamondDependency tests save canvas with diamond shaped dependency (valid).
func TestSaveCanvas_DiamondDependency(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Save canvas with diamond dependency (A -> B, A -> C, B -> D, C -> D)
	compA := fixtures.NewCanvasComponentSpec(templateID, "comp-a")
	compB := fixtures.NewCanvasComponentSpecWithDeps(templateID, "comp-b", []map[string]interface{}{
		fixtures.NewCanvasDependency("comp-a", true),
	})
	compC := fixtures.NewCanvasComponentSpecWithDeps(templateID, "comp-c", []map[string]interface{}{
		fixtures.NewCanvasDependency("comp-a", true),
	})
	compD := fixtures.NewCanvasComponentSpecWithDeps(templateID, "comp-d", []map[string]interface{}{
		fixtures.NewCanvasDependency("comp-b", true),
		fixtures.NewCanvasDependency("comp-c", true),
	})

	components := []map[string]interface{}{compA, compB, compC, compD}
	payload := fixtures.NewSaveCanvasPayload(components)
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should succeed (diamond is a valid DAG)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	summary := getMap(t, resp.JSON, "summary")
	require.Equal(t, float64(4), summary["createdCount"])
}

// TestSaveCanvas_MultiNodeCycle tests save canvas with multi-node cycle (A -> B -> C -> A).
func TestSaveCanvas_MultiNodeCycle(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Try to save canvas with multi-node cycle (A -> B -> C -> A)
	compA := fixtures.NewCanvasComponentSpecWithDeps(templateID, "comp-a", []map[string]interface{}{
		fixtures.NewCanvasDependency("comp-b", true),
	})
	compB := fixtures.NewCanvasComponentSpecWithDeps(templateID, "comp-b", []map[string]interface{}{
		fixtures.NewCanvasDependency("comp-c", true),
	})
	compC := fixtures.NewCanvasComponentSpecWithDeps(templateID, "comp-c", []map[string]interface{}{
		fixtures.NewCanvasDependency("comp-a", true),
	})

	components := []map[string]interface{}{compA, compB, compC}
	payload := fixtures.NewSaveCanvasPayload(components)
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should fail with cyclic dependency error
	require.Error(t, err)
}

// ==================== Variable Reference Validation E2E Tests ====================

// TestSaveCanvas_ValidVariableReferences tests that valid variable references in desired_config pass validation.
// Scenario: app component references {{ .mysql.host }} and mysql is declared in dependencies.
func TestSaveCanvas_ValidVariableReferences(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create space, environment, and published template
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Save canvas with valid variable references in input_config
	mysqlSpec := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	appSpec := fixtures.NewCanvasComponentSpecFull(templateID, "app",
		[]map[string]interface{}{
			fixtures.NewCanvasDependency("mysql", true),
		},
		map[string]interface{}{
			"db_host": "{{ .mysql.host }}",
			"db_port": "{{ .mysql.port }}",
		},
	)

	components := []map[string]interface{}{mysqlSpec, appSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should succeed - all variable references are declared in dependencies
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	summary := getMap(t, resp.JSON, "summary")
	require.Equal(t, float64(2), toFloat64(summary["createdCount"]))
}

// TestSaveCanvas_UndeclaredVariableReference tests that undeclared variable references fail validation.
// Scenario: app component references {{ .mysql.host }} but mysql is NOT in dependencies.
func TestSaveCanvas_UndeclaredVariableReference(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create space, environment, and published template
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Save canvas with undeclared variable reference
	// app references {{ .mysql.host }} but only depends on redis, not mysql
	redisSpec := fixtures.NewCanvasComponentSpec(templateID, "redis")
	appSpec := fixtures.NewCanvasComponentSpecFull(templateID, "app",
		[]map[string]interface{}{
			fixtures.NewCanvasDependency("redis", true), // Only redis, no mysql
		},
		map[string]interface{}{
			"db_host": "{{ .mysql.host }}", // References mysql which is NOT declared
		},
	)

	components := []map[string]interface{}{redisSpec, appSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should fail - mysql is referenced but not declared in dependencies
	require.Error(t, err)
}

// TestSaveCanvas_BuiltinVariableReferences tests that builtin variables (env, space) pass without dependencies.
// Scenario: app component references {{ .env.name }} and {{ .space.name }} without declaring them.
func TestSaveCanvas_BuiltinVariableReferences(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create space, environment, and published template
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Save canvas with builtin variable references (env, space)
	appSpec := fixtures.NewCanvasComponentSpecWithConfig(templateID, "app",
		map[string]interface{}{
			"env_name":   "{{ .env.name }}",
			"space_name": "{{ .space.name }}",
		},
	)

	components := []map[string]interface{}{appSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should succeed - env and space are builtin variables, no dependency needed
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	summary := getMap(t, resp.JSON, "summary")
	require.Equal(t, float64(1), toFloat64(summary["createdCount"]))
}

// TestSaveCanvas_MixedBuiltinAndDeclaredReferences tests config with both builtin and declared variable references.
// Scenario: app references {{ .env.name }}, {{ .space.name }}, and {{ .mysql.host }} where mysql is declared.
func TestSaveCanvas_MixedBuiltinAndDeclaredReferences(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Mix of builtin (env, space) and declared (mysql) references
	mysqlSpec := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	appSpec := fixtures.NewCanvasComponentSpecFull(templateID, "app",
		[]map[string]interface{}{
			fixtures.NewCanvasDependency("mysql", true),
		},
		map[string]interface{}{
			"env_name": "{{ .env.name }}",
			"db_host":  "{{ .mysql.host }}",
			"db_url":   "mysql://{{ .mysql.host }}:{{ .mysql.port }}/{{ .env.name }}",
		},
	)

	components := []map[string]interface{}{mysqlSpec, appSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should succeed
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	summary := getMap(t, resp.JSON, "summary")
	require.Equal(t, float64(2), toFloat64(summary["createdCount"]))
}

// TestSaveCanvas_NestedConfigVariableReferences tests variable references in nested config structures.
// Scenario: app has nested config { database: { host: "{{ .mysql.host }}" } } with mysql declared.
func TestSaveCanvas_NestedConfigVariableReferences(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Save canvas with nested config containing variable references
	mysqlSpec := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	redisSpec := fixtures.NewCanvasComponentSpec(templateID, "redis")
	appSpec := fixtures.NewCanvasComponentSpecFull(templateID, "app",
		[]map[string]interface{}{
			fixtures.NewCanvasDependency("mysql", true),
			fixtures.NewCanvasDependency("redis", true),
		},
		map[string]interface{}{
			"database": map[string]interface{}{
				"host":     "{{ .mysql.host }}",
				"port":     "{{ .mysql.port }}",
				"password": "{{ .mysql.password }}",
			},
			"cache": map[string]interface{}{
				"host": "{{ .redis.host }}",
				"port": "{{ .redis.port }}",
			},
		},
	)

	components := []map[string]interface{}{mysqlSpec, redisSpec, appSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should succeed - all references are in declared dependencies
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	summary := getMap(t, resp.JSON, "summary")
	require.Equal(t, float64(3), toFloat64(summary["createdCount"]))
}

// TestSaveCanvas_NestedConfigUndeclaredReference tests nested config with undeclared variable reference.
// Scenario: nested config references {{ .kafka.broker }} but kafka is not in dependencies.
func TestSaveCanvas_NestedConfigUndeclaredReference(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: nested config references kafka.broker but kafka is not declared
	mysqlSpec := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	appSpec := fixtures.NewCanvasComponentSpecFull(templateID, "app",
		[]map[string]interface{}{
			fixtures.NewCanvasDependency("mysql", true),
			// kafka is NOT declared as a dependency
		},
		map[string]interface{}{
			"database": map[string]interface{}{
				"host": "{{ .mysql.host }}", // valid
			},
			"messaging": map[string]interface{}{
				"broker": "{{ .kafka.broker }}", // INVALID: kafka not declared
			},
		},
	)

	components := []map[string]interface{}{mysqlSpec, appSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should fail - kafka is referenced but not declared
	require.Error(t, err)
}

// TestSaveCanvas_NoConfigNoDependencies tests components with no config and no dependencies (valid).
func TestSaveCanvas_NoConfigNoDependencies(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Save canvas with components that have no config and no dependencies
	mysqlSpec := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	redisSpec := fixtures.NewCanvasComponentSpec(templateID, "redis")

	components := []map[string]interface{}{mysqlSpec, redisSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should succeed - no config means no references to validate
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	summary := getMap(t, resp.JSON, "summary")
	require.Equal(t, float64(2), toFloat64(summary["createdCount"]))
}

// TestSaveCanvas_ConfigWithoutTemplateVariables tests config with plain values (no template variables).
func TestSaveCanvas_ConfigWithoutTemplateVariables(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Save canvas with plain config values (no template variables)
	mysqlSpec := fixtures.NewCanvasComponentSpecWithConfig(templateID, "mysql",
		map[string]interface{}{
			"port":     3306,
			"database": "mydb",
			"charset":  "utf8mb4",
		},
	)

	components := []map[string]interface{}{mysqlSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	resp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should succeed - no template variables means no reference validation needed
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	summary := getMap(t, resp.JSON, "summary")
	require.Equal(t, float64(1), toFloat64(summary["createdCount"]))
}

// TestSaveCanvas_MultipleComponentsPartiallyInvalidRefs tests that one invalid reference fails the entire canvas save.
// Scenario: app-a has valid references, app-b has invalid references. Entire save should fail.
func TestSaveCanvas_MultipleComponentsPartiallyInvalidRefs(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// Act: Multiple components, one with valid refs, one with invalid refs
	mysqlSpec := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	// app-a: valid - references mysql which is declared
	appASpec := fixtures.NewCanvasComponentSpecFull(templateID, "app-a",
		[]map[string]interface{}{
			fixtures.NewCanvasDependency("mysql", true),
		},
		map[string]interface{}{
			"db_host": "{{ .mysql.host }}",
		},
	)
	// app-b: INVALID - references kafka which is NOT declared
	appBSpec := fixtures.NewCanvasComponentSpecFull(templateID, "app-b",
		[]map[string]interface{}{
			fixtures.NewCanvasDependency("mysql", true),
		},
		map[string]interface{}{
			"broker": "{{ .kafka.broker }}", // kafka not declared
		},
	)

	components := []map[string]interface{}{mysqlSpec, appASpec, appBSpec}
	payload := fixtures.NewSaveCanvasPayload(components)
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	// Assert: Should fail - one invalid reference fails the entire canvas save
	require.Error(t, err)
}

// TestSaveCanvas_DuplicateComponentRef tests save canvas with two components sharing the same componentRef.
func TestSaveCanvas_DuplicateComponentRef(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	spec1 := fixtures.NewCanvasComponentSpec(templateID, "same-ref")
	spec2 := fixtures.NewCanvasComponentSpec(templateID, "same-ref")

	components := []map[string]interface{}{spec1, spec2}
	payload := fixtures.NewSaveCanvasPayload(components)
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	require.Error(t, err)
}

// TestSaveCanvas_MissingRequiredInputConfig verifies missing required inputConfig is rejected.
func TestSaveCanvas_MissingRequiredInputConfig(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	inputSchema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"host": map[string]interface{}{"type": "string"},
			"port": map[string]interface{}{"type": "integer"},
		},
		"required": []interface{}{"host", "port"},
	}
	templateID := createPublishedTemplateWithInputSchema(t, client, spaceID, inputSchema)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	// NewCanvasComponentSpec does not set inputConfig — required host/port are missing.
	spec := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	components := []map[string]interface{}{spec}
	payload := fixtures.NewSaveCanvasPayload(components)
	_, err = client.Environment.SaveCanvas(ctx, spaceID, envID, payload)

	require.Error(t, err)
}

// TestSaveCanvas_ResubmitWithoutComponentID_UpdatesInsteadOfDuplicating 验证客户端未回填 component_id 时
// 重复提交同一个组件，应按组件名匹配到既有实例并更新，而不是重复创建并把先前的实例标记为待删除。
func TestSaveCanvas_ResubmitWithoutComponentID_UpdatesInsteadOfDuplicating(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})

	payload := fixtures.NewSaveCanvasPayload([]map[string]interface{}{
		fixtures.NewCanvasComponentSpec(templateID, "mysql"),
	})

	firstResp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	firstSummary := getMap(t, firstResp.JSON, "summary")
	require.Equal(t, float64(1), toFloat64(firstSummary["createdCount"]))

	// 第二次提交仍不携带 component_id（客户端未回填服务端分配的 ID）
	secondResp, err := client.Environment.SaveCanvas(ctx, spaceID, envID, payload)
	require.NoError(t, err)

	secondSummary := getMap(t, secondResp.JSON, "summary")
	require.Equal(t, float64(0), toFloat64(secondSummary["createdCount"]))
	require.Equal(t, float64(0), toFloat64(secondSummary["deletedCount"]))
	require.Equal(t, float64(1), toFloat64(secondSummary["totalCount"]))

	components := getSlice(t, secondResp.JSON, "components")
	require.Len(t, components, 1)
	for _, item := range components {
		component := item.(map[string]interface{})
		require.NotEqual(t, "remove", component["pendingChangeType"])
	}
}

// ==================== Helper Functions ====================

// createPublishedTemplate creates a component template and publishes it.
func createPublishedTemplate(t testctx.T, client *client.Client, spaceID string) string {
	t.Helper()
	ctx := context.Background()

	// Create template
	templatePayload := fixtures.NewComponentTemplatePayload()
	createResp, err := client.Component.RegisterTemplate(ctx, spaceID, templatePayload)
	require.NoError(t, err)

	template := getMap(t, createResp.JSON, "template")
	templateID := getString(t, template, "templateId")

	// Publish template
	_, err = client.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)

	return templateID
}

// createPublishedTemplateWithInputSchema registers a published template with inputSchema metadata.
func createPublishedTemplateWithInputSchema(
	t testctx.T,
	cli *client.Client,
	spaceID string,
	inputSchema map[string]interface{},
) string {
	t.Helper()
	ctx := context.Background()

	templatePayload := map[string]interface{}{
		"name":          fmt.Sprintf("e2e-tpl-%s", fixtures.RandomSuffix()),
		"displayName":   "E2E Template With Schema",
		"category":      "middleware",
		"version":       "1.0.0",
		"description":   "E2E template with input_schema for canvas validation",
		"provider":      "system",
		"componentType": "mysql",
		"inputSchema":   inputSchema,
	}
	createResp, err := cli.Component.RegisterTemplate(ctx, spaceID, templatePayload)
	require.NoError(t, err)

	template := getMap(t, createResp.JSON, "template")
	templateID := getString(t, template, "templateId")

	_, err = cli.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)

	return templateID
}
