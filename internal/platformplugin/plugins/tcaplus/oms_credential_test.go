package tcaplus

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

// mapCredResolver 按凭证 ID 返回不同的 generic 凭证，记录每次解析请求。
type mapCredResolver struct {
	creds    map[string]*credgrpc.GenericCredential
	err      error
	requests []fakeCredRequest
}

func (r *mapCredResolver) ResolveGeneric(
	_ context.Context, spaceID, credentialID string, opts credgrpc.ResolveOptions,
) (*credgrpc.GenericCredential, error) {
	r.requests = append(r.requests, fakeCredRequest{spaceID: spaceID, credentialID: credentialID, opts: opts})
	if r.err != nil {
		return nil, r.err
	}
	cred, ok := r.creds[credentialID]
	if !ok {
		return nil, fmt.Errorf("%w: %s", credgrpc.ErrCredentialUnavailable, credentialID)
	}
	return cred, nil
}

func (r *mapCredResolver) omsRequests() []fakeCredRequest {
	var out []fakeCredRequest
	for _, req := range r.requests {
		if req.opts.Purpose == credentialPurposeOMS {
			out = append(out, req)
		}
	}
	return out
}

func TestLifecycle_SignsOMSRequestsWithComponentCredential(t *testing.T) {
	// 测试场景：组件选择空间级 OMS 凭证后完成创建、轮询、清档与删除。
	// 预期结果：每个入口按 (space_id, oms_credential_id) 解析凭证并带审计参数，
	// 所有 OMS 请求都以该凭证的 SecretId 签名。
	env := newE2EEnv(t, withDeletePollInterval(5*time.Millisecond))

	settled := env.pollUntilReady(t, mustCreate(t, env, createCfg(nil)), 5)
	truncated := env.customAction(t, customActionTruncate, settled)
	settled = env.pollUntilReady(t, truncated, 5)
	_, err := env.Plugin.Delete(context.Background(), settled)
	require.NoError(t, err)

	assert.Equal(t, []string{e2eOMSSecretID}, env.OMS.SecretIDs())
	requests := env.creds.omsRequests()
	require.NotEmpty(t, requests)
	for _, req := range requests {
		assert.Equal(t, fakeCredRequest{spaceID: e2eSpaceID, credentialID: e2eOMSCredentialID, opts: credgrpc.ResolveOptions{
			Purpose: credentialPurposeOMS, ResourceType: "component_instance", ResourceID: "cmp-tcaplus-e2e",
		}}, req)
	}
}

func TestCreate_WithoutOMSCredential_FailsBeforeCallingOMS(t *testing.T) {
	// 测试场景：组件未选择 OMS 凭证（平台不再提供全局 OMS 密钥）。
	// 预期结果：Create 失败并提示选择凭证，不向 OMS 发出任何请求。
	env := newE2EEnv(t)
	cfg := createCfg(nil)
	delete(cfg, "oms_credential_id")

	_, err := env.Plugin.Create(context.Background(), cfg)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "oms_credential_id")
	assert.Empty(t, env.OMS.SecretIDs())
}

func TestCreate_OMSCredentialUnavailable_ReportsRecoveryHint(t *testing.T) {
	// 测试场景：组件引用的 OMS 凭证已被删除或禁用。
	// 预期结果：返回前置条件错误，提示恢复或更换凭证，不向 OMS 发出请求。
	env := newE2EEnv(t)

	_, err := env.Plugin.Create(context.Background(), createCfg(map[string]any{"oms_credential_id": "cred-removed"}))

	require.Error(t, err)
	assert.Equal(t, types.ErrCodePrerequisiteNotMet, types.GetErrorCode(err))
	assert.Contains(t, err.Error(), "Tcaplus OMS 凭证不存在或已禁用")
	assert.Contains(t, err.Error(), "cred-removed")
	assert.Empty(t, env.OMS.SecretIDs())
}

func TestCreate_OMSCredentialNotGeneric_ReturnsValidationError(t *testing.T) {
	// 测试场景：所选凭证不是 key / value 形态的 generic 凭证。
	// 预期结果：返回 oms_credential_id 参数错误。
	env := newE2EEnv(t)
	env.creds.err = fmt.Errorf("%w: missing value", credgrpc.ErrCredentialDataInvalid)

	_, err := env.Plugin.Create(context.Background(), createCfg(nil))

	require.Error(t, err)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	assert.Contains(t, err.Error(), "oms_credential_id")
}

func TestCreate_OMSCredentialWithoutSpace_ReturnsValidationError(t *testing.T) {
	// 测试场景：请求上下文缺少 space_id，无法限定凭证归属空间。
	// 预期结果：返回 space_id 参数错误，不解析凭证。
	env := newE2EEnv(t)
	cfg := createCfg(nil)
	delete(cfg, "space_id")

	_, err := env.Plugin.Create(context.Background(), cfg)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "space_id")
	assert.Empty(t, env.creds.omsRequests())
}

func TestHTTPOMSClient_WithoutCredentialInContext_DoesNotSendRequest(t *testing.T) {
	// 测试场景：调用方未在 ctx 中携带 OMS 签名密钥。
	// 预期结果：返回 ErrOMSCredentialMissing，不发出 HTTP 请求。
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client, err := NewHTTPOMSClient(OMSConfig{APIURL: server.URL}, zap.NewNop())
	require.NoError(t, err)

	_, err = client.ListSets(context.Background(), 200)

	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrOMSCredentialMissing))
	assert.Zero(t, hits.Load())
}

func TestHTTPOMSClient_SignsWithCredentialFromContext(t *testing.T) {
	// 测试场景：同一 OMS 客户端先后用两个凭证发起请求。
	// 预期结果：各请求分别以 ctx 中凭证的 SecretId 签名。
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("X-Tcaplus-secretid"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"set_list":[]}}`))
	}))
	defer server.Close()
	client, err := NewHTTPOMSClient(OMSConfig{APIURL: server.URL}, zap.NewNop())
	require.NoError(t, err)

	for _, sid := range []string{"sid-a", "sid-b"} {
		ctx := WithOMSCredential(context.Background(), OMSCredential{SecretID: sid, SecretKey: "key-" + sid})
		_, err := client.ListSets(ctx, 200)
		require.NoError(t, err)
	}

	assert.Equal(t, []string{"sid-a", "sid-b"}, got)
}
