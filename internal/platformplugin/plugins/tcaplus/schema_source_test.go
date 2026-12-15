package tcaplus

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

type fakeCredResolver struct {
	cred     *credgrpc.GenericCredential
	err      error
	requests []fakeCredRequest
}

type fakeCredRequest struct {
	spaceID, credentialID string
	opts                  credgrpc.ResolveOptions
}

func (f *fakeCredResolver) ResolveGeneric(
	_ context.Context, spaceID, credentialID string, opts credgrpc.ResolveOptions,
) (*credgrpc.GenericCredential, error) {
	f.requests = append(f.requests, fakeCredRequest{spaceID: spaceID, credentialID: credentialID, opts: opts})
	if f.err != nil {
		return nil, f.err
	}
	return f.cred, nil
}

func businessSchemaSource() map[string]interface{} {
	return map[string]interface{}{
		"type": "bkrepo", "credential_id": "cred-1", "project": "game-proj", "repo": "tcaplus-schema",
		"branch": "main", "version": "1.0.0", "artifact": "schema.tgz",
	}
}

func newCredPlugin(t *testing.T, oms *fakeOMSClient, resolver *fakeResolver, cred *fakeCredResolver) plugin.Plugin {
	t.Helper()
	return New(WithSchemaResolver(resolver), WithOMSClient(oms), WithCredentialResolver(cred),
		WithRuntimeDir(t.TempDir()), WithLogger(zap.NewNop()))
}

func TestCreate_BusinessRepo_ResolvesSpaceCredentialByID(t *testing.T) {
	// 测试场景：组件声明空间级 generic 凭证与业务仓库。
	// 预期结果：按 (space_id, credential_id) 解析凭证并带审计参数；拉包请求使用业务仓库与凭证账号。
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: validManifest()}
	cred := &fakeCredResolver{cred: &credgrpc.GenericCredential{Username: "biz-user", Password: "biz-pass"}}

	_, err := newCredPlugin(t, oms, resolver, cred).Create(context.Background(), validCreateConfig(map[string]interface{}{
		"space_id": "space-1", "schema_source": businessSchemaSource(),
	}))

	require.NoError(t, err)
	require.Len(t, cred.requests, 1)
	assert.Equal(t, fakeCredRequest{spaceID: "space-1", credentialID: "cred-1", opts: credgrpc.ResolveOptions{
		Purpose: "tcaplus_schema", ResourceType: "component_instance", ResourceID: "cmp-tcaplus-001",
	}}, cred.requests[0])
	require.Len(t, resolver.requests, 1)
	assert.Equal(t, &bkrepo.Repository{
		Project: "game-proj", Repo: "tcaplus-schema", Username: "biz-user", Password: "biz-pass",
	}, resolver.requests[0].Repository)
}

func TestCreate_NoBusinessRepo_UsesPlatformRepository(t *testing.T) {
	// 测试场景：存量组件未填写凭证、项目、仓库。
	// 预期结果：不解析凭证，拉包请求不覆盖仓库（沿用平台配置）。
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: validManifest()}
	cred := &fakeCredResolver{}

	_, err := newCredPlugin(t, oms, resolver, cred).Create(context.Background(), validCreateConfig(nil))

	require.NoError(t, err)
	assert.Empty(t, cred.requests)
	require.Len(t, resolver.requests, 1)
	assert.Nil(t, resolver.requests[0].Repository)
}

func TestCreate_BusinessRepoInvalid_ShouldFailBeforeOMSWrites(t *testing.T) {
	// 测试场景：仓库三项只填部分 / 凭证不可用 / 缺少 space_id。
	// 预期结果：返回错误，不列举、不建区、不建表。
	partial := businessSchemaSource()
	delete(partial, "repo")
	cases := map[string]struct {
		overrides map[string]interface{}
		credErr   error
		want      string
	}{
		"partial": {overrides: map[string]interface{}{"space_id": "space-1", "schema_source": partial}, want: "schema_source"},
		"unavailable": {overrides: map[string]interface{}{"space_id": "space-1", "schema_source": businessSchemaSource()},
			credErr: fmt.Errorf("%w: cred-1", credgrpc.ErrCredentialUnavailable), want: "凭证不存在或已禁用"},
		"no space": {overrides: map[string]interface{}{"schema_source": businessSchemaSource()}, want: "space_id"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			oms := newFakeOMSClient()
			cred := &fakeCredResolver{err: tc.credErr, cred: &credgrpc.GenericCredential{Username: "u", Password: "p"}}

			_, err := newCredPlugin(t, oms, &fakeResolver{manifest: validManifest()}, cred).
				Create(context.Background(), validCreateConfig(tc.overrides))

			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
			assert.Zero(t, oms.listAppZoneCalls)
			assert.Empty(t, oms.createZoneRequests)
			assert.Empty(t, oms.applyRequests)
		})
	}
}

func TestUpdate_BusinessRepo_UsesSpaceCredential(t *testing.T) {
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: &bkrepo.Manifest{
		PackageSHA256: "pkg-sha-v2",
		Tables:        []bkrepo.TableFile{{Name: "Item", Format: "proto", SHA256: "item-sha-new"}},
	}}
	cred := &fakeCredResolver{cred: &credgrpc.GenericCredential{Username: "biz-user", Password: "biz-pass"}}
	cfg := mergeMaps(updateBaseState("pkg-sha-v1"), updateInputConfig(map[string]any{
		"space_id": "space-1", "schema_source": businessSchemaSource(),
	}))

	_, err := newCredPlugin(t, oms, resolver, cred).Update(context.Background(), cfg)

	require.NoError(t, err)
	require.Len(t, cred.requests, 1)
	require.Len(t, resolver.requests, 1)
	assert.Equal(t, "game-proj", resolver.requests[0].Repository.Project)
}

func TestRebuild_BusinessRepo_UsesSpaceCredential(t *testing.T) {
	oms := newFakeOMSClient()
	resolver := &fakeResolver{manifest: xmlManifest("pkg-sha-v1")}
	cred := &fakeCredResolver{cred: &credgrpc.GenericCredential{Username: "biz-user", Password: "biz-pass"}}
	executor := newCredPlugin(t, oms, resolver, cred).(pkgplugin.CustomActionExecutor)

	_, err := runAction(t, executor, "rebuild", actionConfig(actionBaseState(), map[string]any{
		"keep_data": true, "space_id": "space-1", "schema_source": businessSchemaSource(),
	}))

	require.NoError(t, err)
	require.Len(t, cred.requests, 1)
	require.Len(t, resolver.requests, 1)
	assert.Equal(t, "tcaplus-schema", resolver.requests[0].Repository.Repo)
}

func TestEnrichConfig_InjectsSpaceID(t *testing.T) {
	// 测试场景：任务层在请求上下文中透传 space_id 与 environment_name。
	// 预期结果：Create / Update / 自定义动作（以 Get 身份补全）的配置都注入 space_id 与 environment_name，已有值不覆盖。
	enricher := New().(plugin.ConfigEnricher)
	reqCtx := map[string]string{"space_id": "space-1", "environment_name": "qa-daily"}
	for _, action := range []types.ActionType{types.ActionCreate, types.ActionUpdate, types.ActionGet} {
		cfg := map[string]interface{}{}
		enricher.EnrichConfig(action, cfg, plugin.ActionContext{RequestContext: reqCtx})
		assert.Equal(t, "space-1", cfg["space_id"], action)
		assert.Equal(t, "qa-daily", cfg["environment_name"], action)
	}
	cfg := map[string]interface{}{"space_id": "kept", "environment_name": "kept-env"}
	enricher.EnrichConfig(types.ActionCreate, cfg, plugin.ActionContext{RequestContext: reqCtx})
	assert.Equal(t, "kept", cfg["space_id"])
	assert.Equal(t, "kept-env", cfg["environment_name"])
}
