package component

import (
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// OrderedDeployFixture 为任务套件提供已发布的 binary-app 和可控制的 JOB。
type OrderedDeployFixture struct {
	Client                      *client.Client
	SpaceID, EnvID, ComponentID string
	JOB                         *setup.MockExtAPIServer
	ScriptMarker                string
	saveDraft                   func() error
}

// NewOrderedDeployFixture 复用本地 binary-app 夹具；仅在启动配置或 Mock 探测确认缺失时跳过。
func NewOrderedDeployFixture(t testctx.T) OrderedDeployFixture {
	t.Helper()
	e := newBinaryAppEnv(t)
	carrier := e.carrierSpec(e.seedHosts(1))
	const initialVersion = "2.3.1"
	const nextVersion = "2.3.2"
	require.NoError(t, e.saveCanvas(carrier, e.appSpec(e.inputConfig(bkrepoPackage(initialVersion)))))
	e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)
	return OrderedDeployFixture{
		Client: e.c, SpaceID: e.spaceID, EnvID: e.envID, ComponentID: componentID,
		JOB: e.job, ScriptMarker: e.marker,
		saveDraft: func() error {
			return e.saveCanvas(carrier, e.appSpec(e.inputConfig(bkrepoPackage(nextVersion))))
		},
	}
}

// SaveUpdate 保留待发布更新，以便普通发布确实有工作可执行。
func (f OrderedDeployFixture) SaveUpdate(t testctx.T) {
	t.Helper()
	require.NoError(t, f.saveDraft())
}
