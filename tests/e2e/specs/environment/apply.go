package environment

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	componentspec "github.com/Tencent/bk-env-governance/tests/e2e/specs/component"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
	"gopkg.in/yaml.v3"
)

// TestEnvironment_Apply_DryRunAndSave covers Gateway/CLI dry-run, save, idempotency,
// permission rejection and export→rename→Apply round-trip.
func TestEnvironment_Apply_DryRunAndSave(t testctx.T) {
	t.Helper()
	client := e2e.NewClient()
	ctx := context.Background()
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})
	yamlContent := `version: "1"
kind: Environment
metadata:
  name: apply-e2e
  displayName: Apply E2E
  labels:
    secret_id: apply-success-sensitive-canary
components: []
`
	dryRun, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": yamlContent,
		"dryRun":      true,
		"deploy":      true,
	})
	require.NoError(t, err)
	require.Equal(t, "apply-e2e", getString(t, dryRun.JSON, "environmentName"))
	require.Empty(t, getString(t, dryRun.JSON, "environmentId"))
	require.False(t, strings.Contains(string(dryRun.Body), "apply-success-sensitive-canary"))

	cliResult, err := componentspec.RunCLI(ctx, componentspec.CLIRequest{
		Server: e2e.BaseURL(),
		Token:  e2e.AdminToken(),
		Space:  spaceID,
		Args:   []string{"apply", "--dry-run", "-o", "json"},
		YAML:   []byte(yamlContent),
	})
	require.NoError(t, err)
	require.Equal(t, 0, cliResult.ExitCode)
	require.Contains(t, cliResult.Stdout, "Environment: apply-e2e (will create)")
	require.Contains(t, cliResult.Stdout, "Summary:")
	require.False(t, strings.Contains(cliResult.Stdout, "apply-success-sensitive-canary"))
	require.False(t, strings.Contains(cliResult.Stderr, "apply-success-sensitive-canary"))

	viewer := e2e.NewViewerClient()
	denied, err := viewer.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": yamlContent,
		"dryRun":      true,
	})
	require.Error(t, err)
	require.NotNil(t, denied)
	require.Equal(t, 403, denied.StatusCode)

	saved, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": yamlContent,
	})
	require.NoError(t, err)
	environmentID := getString(t, saved.JSON, "environmentId")
	require.NotEmpty(t, environmentID)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, environmentID, true)
	})

	exported, err := client.Environment.ExportYAMLWithVersion(ctx, spaceID, environmentID, "1")
	require.NoError(t, err)
	exportedYAML := getString(t, exported.JSON, "yamlContent")
	require.Contains(t, exportedYAML, "metadata:")

	repeated, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": yamlContent,
	})
	require.NoError(t, err)
	require.Equal(t, environmentID, getString(t, repeated.JSON, "environmentId"))

	var roundTrip map[string]interface{}
	require.NoError(t, yaml.Unmarshal([]byte(exportedYAML), &roundTrip))
	metadata, ok := roundTrip["metadata"].(map[string]interface{})
	require.True(t, ok)
	roundTripName := "apply-roundtrip-" + fixtures.RandomSuffix()
	metadata["name"] = roundTripName
	renamedYAML, err := yaml.Marshal(roundTrip)
	require.NoError(t, err)
	renamed, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": string(renamedYAML),
	})
	require.NoError(t, err)
	renamedID := getString(t, renamed.JSON, "environmentId")
	require.NotEmpty(t, renamedID)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, renamedID, true)
	})
}

// TestEnvironment_Apply_RejectsLegacyOversizeAndRemovedImport covers the hard compatibility boundary.
func TestEnvironment_Apply_RejectsLegacyOversizeAndRemovedImport(t testctx.T) {
	t.Helper()
	client := e2e.NewClient()
	ctx := context.Background()
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	_, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": `version: "1"
kind: Environment
environment:
  name: legacy-import
components: []
`,
		"dryRun": true,
	})
	require.Error(t, err)

	_, err = client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": strings.Repeat("x", 4*1024*1024+1),
		"dryRun":      true,
	})
	require.Error(t, err)

	failureCanary := "apply-failure-sensitive-canary"
	failed, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": `version: "1"
kind: Environment
metadata: {name: sensitive-failure}
components:
  - name: missing
    componentRef: missing
    provider: system
    instanceType: managed
    inputConfig:
      secret_id: ` + failureCanary + `
`,
		"dryRun": true,
	})
	require.Error(t, err)
	require.NotNil(t, failed)
	require.False(t, strings.Contains(string(failed.Body), failureCanary))

	cliFailure, cliErr := componentspec.RunCLI(ctx, componentspec.CLIRequest{
		Server: e2e.BaseURL(),
		Token:  e2e.AdminToken(),
		Space:  spaceID,
		Args:   []string{"apply", "--dry-run"},
		YAML: []byte(`version: "1"
kind: Environment
metadata: {name: sensitive-failure}
components:
  - name: missing
    componentRef: missing
    provider: system
    instanceType: managed
    inputConfig:
      token: ` + failureCanary + `
`),
	})
	require.NoError(t, cliErr)
	require.NotEqual(t, 0, cliFailure.ExitCode)
	require.False(t, strings.Contains(cliFailure.Stdout, failureCanary))
	require.False(t, strings.Contains(cliFailure.Stderr, failureCanary))

	removedImport, err := componentspec.RunCLI(ctx, componentspec.CLIRequest{
		Server: e2e.BaseURL(),
		Token:  e2e.AdminToken(),
		Space:  spaceID,
		Args:   []string{"env", "--help"},
	})
	require.NoError(t, err)
	require.Equal(t, 0, removedImport.ExitCode)
	require.False(t, strings.Contains(removedImport.Stdout, "import"))
}

// TestEnvironment_Apply_DeployDeleteAndSync covers the cross-process delete→sync task chain.
func TestEnvironment_Apply_DeployDeleteAndSync(t testctx.T) {
	t.Helper()
	client := e2e.NewClient()
	ctx := context.Background()
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	templatePayload := fixtures.NewComponentTemplatePayload()
	templateName, _ := templatePayload["name"].(string)
	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, templatePayload)
	require.NoError(t, err)
	template := getMap(t, templateResp.JSON, "template")
	templateID := getString(t, template, "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)

	environmentName := "apply-deploy-" + fixtures.RandomSuffix()
	firstManifest := applyImportedManifest(environmentName, templateName, "first-imported", true)
	first, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": firstManifest,
		"deploy":      true,
	})
	require.NoError(t, err)
	environmentID := getString(t, first.JSON, "environmentId")
	require.NotEmpty(t, environmentID)
	require.NotEmpty(t, getString(t, first.JSON, "taskId"))
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, environmentID, true)
	})
	waitForEnvironmentStatus(t, client, spaceID, environmentID, "running", 120*time.Second)

	secondManifest := applyImportedManifest(environmentName, templateName, "second-imported", false)
	second, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": secondManifest,
		"deploy":      true,
	})
	require.NoError(t, err)
	t.Logf("delete+sync apply response: %#v", second.JSON)
	require.NotEmpty(t, getString(t, second.JSON, "deleteTaskId"))
	require.NotEmpty(t, getString(t, second.JSON, "taskId"))
	deleteTaskID := getString(t, second.JSON, "deleteTaskId")
	syncTaskID := getString(t, second.JSON, "taskId")
	waitForEnvironmentStatus(t, client, spaceID, environmentID, "running", 120*time.Second)

	deleteTaskResp, err := client.Task.GetWithSteps(ctx, deleteTaskID)
	require.NoError(t, err)
	syncTaskResp, err := client.Task.GetWithSteps(ctx, syncTaskID)
	require.NoError(t, err)
	deleteTask := getMap(t, deleteTaskResp.JSON, "task")
	syncTask := getMap(t, syncTaskResp.JSON, "task")
	require.Equal(t, "success", getString(t, deleteTask, "status"))
	require.Equal(t, "success", getString(t, syncTask, "status"))
	deleteSteps := getSlice(t, deleteTaskResp.JSON, "steps")
	syncSteps := getSlice(t, syncTaskResp.JSON, "steps")
	require.NotEmpty(t, deleteSteps)
	require.NotEmpty(t, syncSteps)
	deleteStep, ok := deleteSteps[len(deleteSteps)-1].(map[string]interface{})
	require.True(t, ok)
	syncStep, ok := syncSteps[0].(map[string]interface{})
	require.True(t, ok)
	deleteFinished := getString(t, deleteStep, "finishedAt")
	syncStarted := getString(t, syncStep, "startedAt")
	require.NotEmpty(t, deleteFinished)
	require.NotEmpty(t, syncStarted)
	require.True(t, deleteFinished <= syncStarted, "sync must start after delete finishes")

	instancesResp, err := client.Component.ListInstances(ctx, spaceID, environmentID, 1, 100)
	require.NoError(t, err)
	instances := getSlice(t, instancesResp.JSON, "instances")
	require.Len(t, instances, 1)
	finalInstance, ok := instances[0].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, "second-imported", getString(t, finalInstance, "name"))
	require.Equal(t, false, finalInstance["hasPendingChanges"])
}

// TestEnvironment_Apply_BcsProject 覆盖空间已挂项目时 apply 创建写出、导出 round-trip、
// 存量一致成功、改 code / 省略拒绝，以及无关联空间带 bcsProject 创建被拒绝。
func TestEnvironment_Apply_BcsProject(t testctx.T) {
	t.Helper()
	mock := setup.CurrentMockExtAPIServer()
	require.NotNil(t, mock)
	code := "e2e-apply-bcs-" + fixtures.RandomSuffix()
	mock.AddAuthorizedProject(setup.MockExtAPIProject{
		ProjectID: "pid-" + code, ProjectCode: code, ProjectName: "Apply BCS", BusinessID: "1",
	})

	client := e2e.NewClient()
	ctx := context.Background()
	payload := fixtures.NewSpacePayload()
	payload["bcsProject"] = map[string]interface{}{"sourceType": "bind", "projectCode": code}
	spaceResp, err := client.Space.Create(ctx, payload)
	require.NoError(t, err)
	spaceID := getString(t, getMap(t, spaceResp.JSON, "space"), "spaceId")
	require.NotEmpty(t, spaceID)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envName := "apply-bcs-" + fixtures.RandomSuffix()
	yamlWithBcs := applyBcsProjectManifest(envName, code)
	created, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": yamlWithBcs,
	})
	require.NoError(t, err)
	environmentID := getString(t, created.JSON, "environmentId")
	require.NotEmpty(t, environmentID)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, environmentID, true)
	})

	got, err := client.Environment.Get(ctx, spaceID, environmentID)
	require.NoError(t, err)
	require.Equal(t, code, getString(t, getMap(t, got.JSON, "environment"), "bcsProjectCode"))

	exported, err := client.Environment.ExportYAMLWithVersion(ctx, spaceID, environmentID, "1")
	require.NoError(t, err)
	exportedYAML := getString(t, exported.JSON, "yamlContent")
	require.Contains(t, exportedYAML, "bcsProject")
	var exportedDoc map[string]interface{}
	require.NoError(t, yaml.Unmarshal([]byte(exportedYAML), &exportedDoc))
	exportedMeta, ok := exportedDoc["metadata"].(map[string]interface{})
	require.True(t, ok)
	require.Equal(t, code, exportedMeta["bcsProject"])

	repeated, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": yamlWithBcs,
	})
	require.NoError(t, err)
	require.Equal(t, environmentID, getString(t, repeated.JSON, "environmentId"))

	changed, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": applyBcsProjectManifest(envName, "e2e-apply-other-"+fixtures.RandomSuffix()),
	})
	require.Error(t, err)
	require.NotNil(t, changed)
	require.Equal(t, 400, changed.StatusCode)

	omitted, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": applyBcsProjectManifest(envName, ""),
	})
	require.Error(t, err)
	require.NotNil(t, omitted)
	require.Equal(t, 400, omitted.StatusCode)

	gotAfterReject, err := client.Environment.Get(ctx, spaceID, environmentID)
	require.NoError(t, err)
	require.Equal(t, code, getString(t, getMap(t, gotAfterReject.JSON, "environment"), "bcsProjectCode"))

	unboundID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, unboundID, true)
	})
	unbound, err := client.Environment.ApplyYAML(ctx, unboundID, map[string]interface{}{
		"yamlContent": applyBcsProjectManifest("apply-bcs-unbound-"+fixtures.RandomSuffix(), code),
	})
	require.Error(t, err)
	require.NotNil(t, unbound)
	require.Equal(t, 400, unbound.StatusCode)
}

func applyBcsProjectManifest(environmentName, bcsProject string) string {
	bcsLine := ""
	if bcsProject != "" {
		bcsLine = "  bcsProject: " + bcsProject + "\n"
	}
	return fmt.Sprintf(`version: "1"
kind: Environment
metadata:
  name: %s
  displayName: Apply BCS
%scomponents: []
`, environmentName, bcsLine)
}

func applyImportedManifest(environmentName, templateName, componentName string, withDeleteHook bool) string {
	deleteHook := ""
	if withDeleteHook {
		deleteHook = `
    hooks:
      - name: before-delete
        hookEvent: beforeDelete
        templateRef: http-hook
        required: false
        inputConfig:
          url: http://127.0.0.1:1/delete
          method: POST`
	}
	return fmt.Sprintf(`version: "1"
kind: Environment
metadata:
  name: %s
components:
  - name: %s
    componentRef: %s
    provider: system
    instanceType: imported%s
`, environmentName, componentName, templateName, deleteHook)
}
