package tcaplus

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

func (e *e2eEnv) customAction(t *testing.T, name string, cfg map[string]any) map[string]any {
	t.Helper()
	executor, ok := e.Plugin.(pkgplugin.CustomActionExecutor)
	require.True(t, ok)
	res, err := executor.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{Name: name}, cfg)
	require.NoError(t, err)
	return outputToConfig(res.(*TcaplusOutput), cfg)
}

func lastApplyOf(cfg map[string]any) map[string]any {
	la, _ := cfg["last_apply"].(map[string]any)
	return la
}

func TestE2E_TcaplusTruncate_PollsToReadyAndRetryDoesNotResubmit(t *testing.T) {
	env := newE2EEnv(t)
	settled := env.pollUntilReady(t, mustCreate(t, env, createCfg(nil)), 5)

	submitted := env.customAction(t, "truncate", settled)
	assert.ElementsMatch(t, []string{"Item", "Player"}, env.OMS.TruncatedTables())
	assert.False(t, readyFromCfg(submitted))

	// 任务中断后重试：输出已持久化 pending_tasks，同名操作只推进不再提单
	retried := env.customAction(t, "truncate", submitted)
	assert.Len(t, env.OMS.TruncatedTables(), 2, "重试不重复提交清档事务")

	done := env.pollUntilReady(t, retried, 5)
	assert.True(t, readyFromCfg(done))
	assert.Equal(t, "truncate", lastApplyOf(done)["action"])
	assert.Equal(t, "success", lastApplyOf(done)["result"])
	assert.Equal(t, "pkg-sha-v1", lastApplyOf(done)["package_sha256"])

	// 清档完成后以未修改的配置再次发布：sha 一致判定为 noop，不再写 OMS
	res, err := env.Plugin.Update(context.Background(), done)
	require.NoError(t, err)
	assert.Equal(t, "noop", res.(*TcaplusOutput).LastApply.Result)
}

func TestE2E_TcaplusRebuild_ThenTruncateAfterWait(t *testing.T) {
	env := newE2EEnv(t)
	env.resolver.manifest = &bkrepo.Manifest{
		FullPath: "/tcaplus/639/main/1.0.0/schema.tgz", PackageSHA256: "pkg-sha-xml", ManifestHash: "manifest-xml",
		Tables: []bkrepo.TableFile{
			{Name: "Item", Format: "xml", SourceFile: "tables/Item.xml",
				LocalPath: localProtoFile(t, "Item"), SHA256: "item-sha-xml"},
		},
	}
	settled := env.pollUntilReady(t, mustCreate(t, env, createCfg(nil)), 5)

	cfg := env.customAction(t, "rebuild", settled)
	assert.Equal(t, "rebuild", lastApplyOf(cfg)["action"])
	assert.Empty(t, env.OMS.TruncatedTables(), "重建成功前不清档")

	// 推进 Get：重建事务成功后登记 180s 等待，到期后提交清档并等待清档事务成功
	for i := 0; i < 10 && !readyFromCfg(cfg); i++ {
		res, err := env.Plugin.Get(context.Background(), cfg)
		require.NoError(t, err)
		cfg = outputToConfig(res.(*TcaplusOutput), cfg)
		env.advanceClock(100 * time.Second)
	}
	require.True(t, readyFromCfg(cfg))
	assert.Equal(t, []string{"Item"}, env.OMS.TruncatedTables())
	assert.Equal(t, "rebuild", lastApplyOf(cfg)["action"])
	assert.Equal(t, "success", lastApplyOf(cfg)["result"])
	assert.Equal(t, "pkg-sha-xml", lastApplyOf(cfg)["package_sha256"])
	assert.True(t, env.OMS.HasTable(9001, "Item"))
}
