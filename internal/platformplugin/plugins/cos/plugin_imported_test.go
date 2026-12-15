package cos

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// importedConfig 构造导入已有 Bucket 的运行时配置
func importedConfig() map[string]any {
	return map[string]any{
		"instance_type": string(types.InstanceTypeImported),
		"bk_biz_id":     float64(213),
		"region":        "ap-guangzhou",
		"account_id":    "acc-001",
		"cloud_name":    "legacy-bucket-1258344700",
	}
}

func TestCreate_Imported_NonDefaultAccountUsesNoBizListPath(t *testing.T) {
	// 测试场景：imported 显式非默认 account_id 时，List 应走无业务路径（FR-012 / AC-007）
	var listPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		listPath = r.URL.Path
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/api/v1/cloud/cos/buckets/list", r.URL.Path)

		var body hcm.ListCOSBucketsReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "acc-001", body.AccountID)
		assert.NotContains(t, string(mustJSON(t, body)), "bk_biz_id")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":true,"code":0,"message":"","data":{"buckets":[{"cloud_name":"legacy-bucket-1258344700"}]}}`))
	}))
	t.Cleanup(server.Close)

	hcmClient := hcm.NewClient(&hcm.Config{
		APIURL:     server.URL,
		AppCode:    "test-app",
		AppSecret:  "secret",
		BkUsername: "user",
		AccountID:  "platform-default",
		Vendor:     "tcloud",
		Timeout:    5 * time.Second,
	}, zap.NewNop())
	p := New(hcmClient, zap.NewNop())

	output, err := p.Create(context.Background(), importedConfig())
	require.NoError(t, err)
	assert.Equal(t, "/api/v1/cloud/cos/buckets/list", listPath)

	cosOutput := output.(*types.COSOutput)
	assert.True(t, cosOutput.Status.Ready)
	assert.Equal(t, "acc-001", cosOutput.AccountID)
}

func TestCreate_Imported_EmptyAccountUsesBizListPath(t *testing.T) {
	// 测试场景：imported 留空 account_id 时，List 应走业务路径
	var listPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		listPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":true,"code":0,"message":"","data":{"buckets":[{"cloud_name":"legacy-bucket-1258344700"}]}}`))
	}))
	t.Cleanup(server.Close)

	hcmClient := hcm.NewClient(&hcm.Config{
		APIURL:     server.URL,
		AppCode:    "test-app",
		AppSecret:  "secret",
		BkUsername: "user",
		AccountID:  "platform-default",
		Vendor:     "tcloud",
		Timeout:    5 * time.Second,
	}, zap.NewNop())
	p := New(hcmClient, zap.NewNop())

	config := importedConfig()
	delete(config, "account_id")

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)
	assert.Equal(t, "/api/v1/cloud/bizs/213/cos/buckets/list", listPath)
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return b
}

// ==================== Imported Create Tests ====================

func TestCreate_Imported_Success(t *testing.T) {
	// 测试场景：导入云上已存在的 Bucket，应查询成功并回填就绪输出
	mock := &mockHCMClient{
		listBuckets: []hcm.COSBucketInfo{{CloudName: "legacy-bucket-1258344700"}},
	}
	p := newTestPlugin(mock)

	output, err := p.Create(context.Background(), importedConfig())
	require.NoError(t, err)

	cosOutput, ok := output.(*types.COSOutput)
	require.True(t, ok)
	assert.Equal(t, "legacy-bucket-1258344700", cosOutput.CloudName)
	assert.Equal(t, "ap-guangzhou", cosOutput.Region)
	assert.Equal(t, "acc-001", cosOutput.AccountID)
	assert.True(t, cosOutput.Status.Ready)
	assert.Equal(t, "running", cosOutput.Status.Phase)

	// 导入路径不应调用创建接口
	assert.Nil(t, mock.lastCreateReq)
	// 查询请求应携带账号与地域
	require.NotNil(t, mock.lastListReq)
	assert.Equal(t, "acc-001", mock.lastListReq.AccountID)
	assert.Equal(t, "ap-guangzhou", mock.lastListReq.Region)
}

func TestCreate_Imported_WithoutAccountID(t *testing.T) {
	// 测试场景：导入时留空云账号，应正常查询导入；插件层透传空值，由 HCM client 回退平台默认账号
	mock := &mockHCMClient{
		listBuckets: []hcm.COSBucketInfo{{CloudName: "legacy-bucket-1258344700"}},
	}
	p := newTestPlugin(mock)

	config := importedConfig()
	delete(config, "account_id")

	output, err := p.Create(context.Background(), config)
	require.NoError(t, err)

	cosOutput := output.(*types.COSOutput)
	assert.True(t, cosOutput.Status.Ready)
	assert.Empty(t, cosOutput.AccountID)

	require.NotNil(t, mock.lastListReq)
	assert.Empty(t, mock.lastListReq.AccountID)
	assert.Equal(t, "ap-guangzhou", mock.lastListReq.Region)
}

func TestCreate_Imported_NotFound(t *testing.T) {
	// 测试场景：导入的 Bucket 在云上不存在，应返回 NotFound 错误使部署失败
	p := newTestPlugin(&mockHCMClient{listBuckets: []hcm.COSBucketInfo{}})

	_, err := p.Create(context.Background(), importedConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestCreate_Imported_MissingCloudName(t *testing.T) {
	// 测试场景：导入时缺少 cloud_name，应返回校验错误
	p := newTestPlugin(&mockHCMClient{})

	config := importedConfig()
	delete(config, "cloud_name")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cloud_name")
}

func TestCreate_Imported_MissingRegion(t *testing.T) {
	// 测试场景：导入时缺少 region，应返回校验错误
	p := newTestPlugin(&mockHCMClient{})

	config := importedConfig()
	delete(config, "region")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "region")
}

func TestCreate_Imported_MissingBkBizID(t *testing.T) {
	// 测试场景：导入时缺少 bk_biz_id，应返回校验错误
	p := newTestPlugin(&mockHCMClient{})

	config := importedConfig()
	delete(config, "bk_biz_id")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bk_biz_id")
}

func TestCreate_Imported_ListError(t *testing.T) {
	// 测试场景：查询云上 Bucket 列表失败，应返回内部错误
	p := newTestPlugin(&mockHCMClient{listErr: fmt.Errorf("hcm unavailable")})

	_, err := p.Create(context.Background(), importedConfig())
	assert.Error(t, err)
}

// ==================== Imported Get Tests ====================

func TestGet_Imported_Found(t *testing.T) {
	// 测试场景：查询已导入且存在的 Bucket，应返回就绪状态
	p := newTestPlugin(&mockHCMClient{
		listBuckets: []hcm.COSBucketInfo{{CloudName: "legacy-bucket-1258344700"}},
	})

	output, err := p.Get(context.Background(), importedConfig())
	require.NoError(t, err)

	cosOutput := output.(*types.COSOutput)
	assert.True(t, cosOutput.Status.Ready)
	assert.Equal(t, "running", cosOutput.Status.Phase)
}

func TestGet_Imported_NotFound_ShouldReturnError(t *testing.T) {
	// 测试场景：已导入的 Bucket 在云上消失，Get 应返回 NotFound 错误（如实映射）
	p := newTestPlugin(&mockHCMClient{listBuckets: []hcm.COSBucketInfo{}})

	_, err := p.Get(context.Background(), importedConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

// ==================== Imported Delete Tests ====================

func TestDelete_Imported_OnlyUnbinds(t *testing.T) {
	// 测试场景：删除导入的 Bucket，应仅解除纳管，不调用云上删除接口
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	output, err := p.Delete(context.Background(), importedConfig())
	require.NoError(t, err)
	assert.Nil(t, output)
	assert.Nil(t, mock.lastDeleteReq)
}

// ==================== Imported Template Tests ====================

func TestTemplate_ImportedInstanceType(t *testing.T) {
	// 测试场景：模板应声明 imported 实例类型及其生命周期
	p := newTestPlugin(&mockHCMClient{})

	tmpl := p.Template()
	imported, ok := tmpl.InstanceTypes[types.InstanceTypeImported]
	require.True(t, ok, "template should declare imported instance type")
	require.NotNil(t, imported.Lifecycle)
	assert.NotNil(t, imported.Lifecycle.Create)
	assert.NotNil(t, imported.Lifecycle.Get)
	assert.NotNil(t, imported.Lifecycle.Delete)
	assert.NotNil(t, imported.Lifecycle.HealthCheck)

	schema := imported.Lifecycle.Create.InputSchema
	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	account, ok := properties["account_id"].(map[string]any)
	require.True(t, ok, "account_id field should exist as optional")
	uiComponent := account["ui:component"].(map[string]any)
	assert.Equal(t, true, uiComponent["clearable"], "account_id should be clearable (留空使用平台默认账号)")

	required, ok := schema["required"].([]string)
	require.True(t, ok)
	assert.ElementsMatch(t, []string{"bk_biz_id", "region", "cloud_name"}, required)
}
