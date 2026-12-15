package binaryapp

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	app "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp/spec"
	"github.com/Tencent/bk-env-governance/pkg/extapi/job"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

func TestExternalJob_OperationScopeAndRetry(t *testing.T) {
	f := newFakeJOB()
	p := newPlugin(testConfig(), nil, WithJOB(f))
	raw := baseBinaryAppConfig()
	raw["deploy"] = map[string]any{"scripts": []any{
		map[string]any{"name": "stop", "content": "echo stop"},
	}}
	f.jobs[9] = &fakeJob{id: 9, name: "bkenv-t1-op-stop-stop"}
	f.existing = []job.JobInstance{{JobInstanceID: 9, Name: "bkenv-t1-op-stop-stop", CreateTime: 1}}
	execute := func(key string, legacy bool) {
		t.Helper()
		_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: app.ActionStop, TaskID: "t1", StepKey: key, LegacyJobNames: legacy,
		}, raw)
		require.NoError(t, err)
	}

	execute("legacy", true)
	assert.Empty(t, f.scripts, "历史任务继续复用旧作业")
	execute("first-stop", false)
	require.Len(t, f.scripts, 1, "新计划不应复用旧作业")
	first := f.scripts[0].TaskName
	f.existing = append(f.existing, job.JobInstance{JobInstanceID: f.nextID, Name: first, CreateTime: 2})
	assert.Regexp(t, `^bkenv-t1-op-[0-9a-f]{12}-op-stop-stop$`, first)
	execute("second-stop", false)
	require.Len(t, f.scripts, 2)
	assert.NotEqual(t, first, f.scripts[1].TaskName)
	execute("first-stop", false)
	assert.Len(t, f.scripts, 2, "同一步重试应复用作业")
}

func TestExternalJob_ReleaseScopeAndSandboxState(t *testing.T) {
	f := newFakeE2B()
	zero := 0
	f.box("sbx-1").scripts[deployDir] = &fakeScript{started: true, exitCode: &zero}
	e := newTestE2BExecutor(f, 1)
	req := ScriptRequest{Step: "deploy", Body: "first", Timeout: time.Minute, Hosts: sandboxHosts(1)}

	e.scope = newExternalJobScope("rel", "app-a#release#deploy", false)
	_, err := e.RunScript(context.Background(), req)
	require.NoError(t, err)
	firstDir := e.scope.stateDir(e.taskID, req.Step)
	assert.NotEqual(t, deployDir, firstDir)
	assert.Contains(t, string(f.sandboxes["sbx-1"].files[firstDir+"/script.sh"]), "first")

	e.scope = newExternalJobScope("rel", "app-b#release#deploy", false)
	req.Body = "second"
	_, err = e.RunScript(context.Background(), req)
	require.NoError(t, err)
	secondDir := e.scope.stateDir(e.taskID, req.Step)
	assert.NotEqual(t, firstDir, secondDir)
	assert.Contains(t, string(f.sandboxes["sbx-1"].files[secondDir+"/script.sh"]), "second")

	req.Body = "must not overwrite"
	_, err = e.RunScript(context.Background(), req)
	require.NoError(t, err)
	assert.NotContains(t, string(f.sandboxes["sbx-1"].files[secondDir+"/script.sh"]), req.Body)
}

func TestExternalJob_ReleaseSubJobsAndStagingAreScoped(t *testing.T) {
	f := newFakeJOB()
	p := newPlugin(testConfig(), nil, WithJOB(f))
	raw := appConfig("cvm", bkrepoPackage(), cvmCarrier())
	for _, hostKey := range []string{"app-a", "app-b"} {
		for _, stepName := range []string{app.StepPreparePackage, app.StepPushConfig} {
			_, err := p.ExecuteReleaseStep(context.Background(), &pkgplugin.ReleaseStepContext{
				Step: stepName, Action: app.ActionCreate, TaskID: "t1", StepKey: hostKey + "#release#" + stepName,
			}, raw)
			require.NoError(t, err)
		}
	}
	require.Len(t, f.transfers, 2)
	assert.Regexp(t, `^bkenv-t1-rel-[0-9a-f]{12}-prepare_package-transfer$`, f.transfers[0].TaskName)
	assert.NotEqual(t, f.transfers[0].TaskName, f.transfers[1].TaskName)
	assert.NotEqual(t, f.transfers[0].TargetPath, f.transfers[1].TargetPath)
	require.Len(t, f.pushes, 4)
	assert.Regexp(t, `^bkenv-t1-rel-[0-9a-f]{12}-push_config-push-1$`, f.pushes[0].TaskName)
	assert.NotEqual(t, f.pushes[0].TaskName, f.pushes[1].TaskName)
	assert.NotEqual(t, f.pushes[0].TaskName, f.pushes[2].TaskName)
	assert.NotEqual(t, f.pushes[1].TaskName, f.pushes[3].TaskName)
	require.Len(t, f.scripts, 4)
	assert.NotEqual(t, f.scripts[0].TaskName, f.scripts[2].TaskName)
	assert.Contains(t, f.scripts[0].Script, f.transfers[0].TargetPath)
	assert.Contains(t, f.scripts[2].Script, f.transfers[1].TargetPath)
	assert.NotEqual(t, f.scripts[1].TaskName, f.scripts[3].TaskName)
}

func TestExternalJob_BoundedNameRetainsUniqueness(t *testing.T) {
	scope := newExternalJobScope("rel", "app-a#release#deploy", false)
	long := strings.Repeat("long", 50)
	first := scope.jobName("task-"+long, long+"-1")
	assert.LessOrEqual(t, len(first), 100)
	assert.Contains(t, first, "-rel-")
	assert.NotEqual(t, first, scope.jobName("task-"+long, long+"-2"))
	assert.NotEqual(t, first, scope.jobName("task-"+long+"-2", long+"-1"))
	assert.NotEqual(t, first, newExternalJobScope("op", "app-a#release#deploy", false).jobName("task-"+long, long+"-1"))
}
