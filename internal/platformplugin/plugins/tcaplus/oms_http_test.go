package tcaplus

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
)

// testOMSContext 返回携带测试签名密钥的 ctx。
func testOMSContext() context.Context {
	return WithOMSCredential(context.Background(), OMSCredential{SecretID: "test-secret-id", SecretKey: "test-secret-key"})
}

// newTestOMSClient 构造一个连到 httptest.Server 的 httpOMSClient，复用在所有用例中。
func newTestOMSClient(t *testing.T, server *httptest.Server) OMSClient {
	t.Helper()
	client, err := NewHTTPOMSClient(OMSConfig{APIURL: server.URL}, zap.NewNop())
	require.NoError(t, err)
	return client
}

func TestHTTPOMSClientListTables_ValidResponse_ShouldReturnTableNames(t *testing.T) {
	// 测试场景：HTTP OMS client 查询 Zone 内表列表。
	// 前置条件：OMS 返回 POST /table/table-list 的嵌套 data.list 结构。
	// 输入数据：set_id=100、app_id=200、zone_id=8001。
	// 预期结果：按计划路径发起 POST 请求，并解析出表名列表。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v2/webservice/table/table-list", r.URL.Path)
		assert.NotEmpty(t, r.Header.Get("X-Tcaplus-secretid"), "X-Tcaplus-secretid header missing")
		assert.NotEmpty(t, r.Header.Get("X-Tcaplus-timestamp"), "X-Tcaplus-timestamp header missing")
		assert.NotEmpty(t, r.Header.Get("X-Tcaplus-nonce"), "X-Tcaplus-nonce header missing")
		assert.NotEmpty(t, r.Header.Get("X-Tcaplus-signature"), "X-Tcaplus-signature header missing")
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"code": 0,
			"data": map[string]any{
				"list": []map[string]any{
					{"table_name": "Item"},
					{"name": "Player"},
				},
			},
		}))
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	tables, err := client.ListTables(testOMSContext(), 100, 200, 8001)

	require.NoError(t, err)
	require.Len(t, tables, 2)
	assert.Equal(t, "Item", tables[0].Name)
	assert.Equal(t, "Player", tables[1].Name)
}

func TestHTTPOMSClientListTables_UnexpectedResponse_ShouldReturnError(t *testing.T) {
	// 测试场景：OMS HTTP 200 但响应缺少明确表列表字段。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{"unexpected": []any{}},
		}))
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	tables, err := client.ListTables(testOMSContext(), 100, 200, 8001)

	require.Error(t, err)
	assert.Nil(t, tables)
	assert.Contains(t, err.Error(), "table list")
}

func TestHTTPOMSClientGetZone_FoundAndNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v2/webservice/zone/zone-list", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = w.Write([]byte(`{"code":0,"data":{"list":[{"set_id":100,"zone_id":9001,"zone_name":"prod-1","zone_tag":"bkenv-cmp1-deadbeef"}]}}`))
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	zone, err := client.GetZone(testOMSContext(), 200, 9001)
	require.NoError(t, err)
	require.NotNil(t, zone)
	assert.Equal(t, int64(100), zone.SetID)
	assert.Equal(t, int64(9001), zone.ZoneID)
	assert.Equal(t, "prod-1", zone.ZoneName)
	assert.Equal(t, "bkenv-cmp1-deadbeef", zone.ZoneTag)

	_, err = client.GetZone(testOMSContext(), 200, 9999)
	require.ErrorIs(t, err, ErrOMSZoneNotFound)
}

func TestHTTPOMSClientCreateZone_ShouldReturnZoneInfo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v2/webservice/zone/add", r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		assert.Contains(t, string(body), `"zone_tag":["bkenv-cmp1-xyz"]`)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"total":1}}`))
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	zone, err := client.CreateZone(testOMSContext(), CreateZoneRequest{
		SetID:    100,
		AppID:    200,
		ZoneID:   9001,
		ZoneName: "prod-1",
		ZoneTag:  "bkenv-cmp1-xyz",
	})
	require.NoError(t, err)
	require.NotNil(t, zone)
	assert.Equal(t, int64(9001), zone.ZoneID)
}

func TestHTTPOMSClientGetTransaction_StatusMapping(t *testing.T) {
	// 测试场景：新版 POST /task/task-info 接口的 task_status 状态码映射。
	// 1-4、6-8: running; 5 或 10: failed; 9: succeeded；未知状态码见 UnknownStatus 用例。
	cases := []struct {
		taskStatus int
		expect     TransactionPhase
	}{
		{1, TransactionPhaseRunning},
		{2, TransactionPhaseRunning},
		{3, TransactionPhaseRunning},
		{4, TransactionPhaseRunning},
		{5, TransactionPhaseFailed},
		{6, TransactionPhaseRunning},
		{7, TransactionPhaseRunning},
		{8, TransactionPhaseRunning},
		{9, TransactionPhaseSucceeded},
		{10, TransactionPhaseFailed},
	}
	for _, c := range cases {
		c := c
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodPost, r.Method)
			require.Equal(t, "/v2/webservice/task/task-info", r.URL.Path)
			w.Header().Set("Content-Type", "application/json")
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"status": c.taskStatus,
					"reason": "phase",
				},
			}))
		}))
		client := newTestOMSClient(t, server)
		status, err := client.GetTransaction(testOMSContext(), 12345)
		require.NoError(t, err)
		assert.Equal(t, c.expect, status.Phase, "task_status=%d", c.taskStatus)
		server.Close()
	}
}

func TestHTTPOMSClientApplyTables_UploadAndApply(t *testing.T) {
	// 测试场景：ApplyTables 完整流程：upload → analyze → list(空) → apply-add-table。
	tmpFile := filepath.Join(t.TempDir(), "Item.xml")
	require.NoError(t, os.WriteFile(tmpFile, []byte("<tdr/>"), 0o600))

	var (
		uploadCount   int
		analyzeCalled bool
		appliedBody   string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/webservice/file/upload":
			uploadCount++
			require.NoError(t, r.ParseMultipartForm(1<<20))
			assert.Equal(t, "200", r.FormValue("app_id"))
			assert.Equal(t, "9001", r.FormValue("zone_id"))
			_, _ = w.Write([]byte(`{"code":0,"attach_id":42}`))
		case "/v2/webservice/apply/analyze-add-table-file":
			analyzeCalled = true
			_, _ = w.Write([]byte(`{"code":0,"data":[{"table_name":"Item","status":1}]}`))
		case "/v2/webservice/table/table-list":
			// 幂等检查：首次创建时 Zone 内无表
			_, _ = w.Write([]byte(`{"code":0,"data":{"list":[],"total":0}}`))
		case "/v2/webservice/apply/apply-add-table":
			body, _ := io.ReadAll(r.Body)
			appliedBody = string(body)
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_list":[{"table_name":"Item","task_id":9001}]}}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	results, err := client.ApplyTables(testOMSContext(), ApplyTablesRequest{
		SetID:  100,
		AppID:  200,
		ZoneID: 9001,
		Tables: []bkrepo.TableFile{{Name: "Item", LocalPath: tmpFile}},
	})
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "Item", results[0].TableName)
	assert.Equal(t, "9001", results[0].TransactionID)
	assert.Equal(t, 1, uploadCount)
	assert.True(t, analyzeCalled)
	assert.Contains(t, appliedBody, `"attach_id"`)
	assert.Contains(t, appliedBody, `"app_id":200`)
	assert.Contains(t, appliedBody, `"table_name":"Item"`)
}

func TestHTTPOMSClientApplyTables_LegacyListTable_SendsTypeAndMaxNum(t *testing.T) {
	// 测试场景：一个文件定义旧写法 List 表 OldList 与新写法 List 表 NewList。
	// 预期结果：apply-add-table 只为 OldList 携带 table_type=1、table_maxnum=500；NewList 不带这两个参数。
	file := writeXMLTableFile(t, "game.xml", `
  <struct name="OldList" version="1" primarykey="uin" customattr="TableType=LIST;ListNum=500">
    <entry name="uin" type="uint64"/>
  </struct>
  <struct name="NewList" version="1" primarykey="uin" customattr2="TableType=LIST;ListNum=300">
    <entry name="uin" type="uint64"/>
  </struct>`)

	var applied struct {
		Tables []map[string]any `json:"tables"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/webservice/file/upload":
			_, _ = w.Write([]byte(`{"code":0,"attach_id":42}`))
		case "/v2/webservice/apply/analyze-add-table-file":
			_, _ = w.Write([]byte(`{"code":0,"data":[{"table_name":"OldList","status":1},{"table_name":"NewList","status":1}]}`))
		case "/v2/webservice/table/table-list":
			_, _ = w.Write([]byte(`{"code":0,"data":{"list":[],"total":0}}`))
		case "/v2/webservice/apply/apply-add-table":
			require.NoError(t, json.NewDecoder(r.Body).Decode(&applied))
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_list":[` +
				`{"table_name":"OldList","task_id":1},{"table_name":"NewList","task_id":2}]}}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	_, err := newTestOMSClient(t, server).ApplyTables(testOMSContext(), ApplyTablesRequest{
		SetID: 2, AppID: 440, ZoneID: 9001, Tables: []bkrepo.TableFile{file},
	})

	require.NoError(t, err)
	byName := map[string]map[string]any{}
	for _, item := range applied.Tables {
		byName[item["table_name"].(string)] = item
	}
	require.Len(t, byName, 2)
	assert.EqualValues(t, 1, byName["OldList"]["table_type"])
	assert.EqualValues(t, 500, byName["OldList"]["table_maxnum"])
	assert.NotContains(t, byName["NewList"], "table_type")
	assert.NotContains(t, byName["NewList"], "table_maxnum")
}

func TestHTTPOMSClientApplyTables_IdempotentRetry_TablesAlreadyExist(t *testing.T) {
	// 测试场景：多区建表时首个区成功后重试。
	// ApplyTables 应在 apply-add-table 前调 ListTables 检测已存在的表，
	// 已存在的表直接返回 ready（无 TransactionID），不再重复提交。
	tmpFile := filepath.Join(t.TempDir(), "Item.xml")
	require.NoError(t, os.WriteFile(tmpFile, []byte("<tdr/>"), 0o600))

	var applyCalled bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/webservice/file/upload":
			_, _ = w.Write([]byte(`{"code":0,"attach_id":42}`))
		case "/v2/webservice/apply/analyze-add-table-file":
			_, _ = w.Write([]byte(`{"code":0,"data":[{"table_name":"Item","status":1}]}`))
		case "/v2/webservice/table/table-list":
			// 幂等检查：Zone 内 Item 表已存在（上次 Create 已建成）
			_, _ = w.Write([]byte(`{"code":0,"data":{"list":[{"table_name":"Item","table_idx":1}],"total":1}}`))
		case "/v2/webservice/apply/apply-add-table":
			applyCalled = true
			t.Error("apply-add-table should NOT be called when table already exists")
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)
	results, err := client.ApplyTables(testOMSContext(), ApplyTablesRequest{
		SetID:  100,
		AppID:  200,
		ZoneID: 9001,
		Tables: []bkrepo.TableFile{{Name: "Item", LocalPath: tmpFile}},
	})
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "Item", results[0].TableName)
	assert.Empty(t, results[0].TransactionID, "already-existing table has no pending transaction")
	assert.False(t, applyCalled, "apply-add-table must not be called for already-existing tables")
}

func TestHTTPOMSClientCleanZoneTrans_NoPendingApplies_IsNoop(t *testing.T) {
	// 测试场景：apply-list 返回空列表时，CleanZoneTrans 不调用 withdraw-table-apply，直接返回空结果。
	// 这是首次 Create 的正常路径。
	var listCalled, withdrawCalled bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/webservice/apply/apply-list":
			listCalled = true
			_, _ = w.Write([]byte(`{"code":0,"data":{"list":[],"total":0}}`))
		case "/v2/webservice/apply/withdraw-table-apply":
			withdrawCalled = true
			_, _ = w.Write([]byte(`{"code":0,"data":{"effect_rows":0,"msg":"成功"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	res, err := client.CleanZoneTrans(testOMSContext(), CleanZoneTransRequest{
		SetID:  100,
		AppID:  200,
		ZoneID: 9001,
	})
	require.NoError(t, err)
	assert.True(t, listCalled, "apply-list should be called")
	assert.False(t, withdrawCalled, "withdraw should NOT be called when no pending applies")
	assert.Empty(t, res.AbortedApplyIDs)
}

func TestHTTPOMSClientCleanZoneTrans_WithPendingApplies_WithdrawsThem(t *testing.T) {
	// 测试场景：apply-list 返回两个待审核工单时，CleanZoneTrans 应调用 withdraw-table-apply
	// 并携带这两个 apply_id，返回的 AbortedApplyIDs 与之对应。
	var capturedWithdrawBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/webservice/apply/apply-list":
			// 返回两个待审核工单 ID: 101, 102
			_, _ = w.Write([]byte(`{"code":0,"data":{"list":[{"id":101,"execute_status":0},{"id":102,"execute_status":0}],"total":2}}`))
		case "/v2/webservice/apply/withdraw-table-apply":
			raw, _ := io.ReadAll(r.Body)
			capturedWithdrawBody = string(raw)
			_, _ = w.Write([]byte(`{"code":0,"data":{"effect_rows":2,"msg":"成功"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	res, err := client.CleanZoneTrans(testOMSContext(), CleanZoneTransRequest{SetID: 100, AppID: 200, ZoneID: 9001})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"101", "102"}, res.AbortedApplyIDs)
	assert.Contains(t, capturedWithdrawBody, "101")
	assert.Contains(t, capturedWithdrawBody, "102")
}

func TestHTTPOMSClientCleanZoneTrans_Code102FromWithdraw_TreatedAsSuccess(t *testing.T) {
	// 测试场景：withdraw-table-apply 返回 code=102（单据不是待处理状态）时
	// 应视为成功（工单已被 OMS 自动处理），不报错。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/webservice/apply/apply-list":
			_, _ = w.Write([]byte(`{"code":0,"data":{"list":[{"id":55}],"total":1}}`))
		case "/v2/webservice/apply/withdraw-table-apply":
			// OMS 返回 code=102 但 HTTP 200 → 应视为幂等成功
			_, _ = w.Write([]byte(`{"code":102,"message":"单据不是待处理状态"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	res, err := client.CleanZoneTrans(testOMSContext(), CleanZoneTransRequest{SetID: 100, AppID: 200, ZoneID: 9001})
	require.NoError(t, err, "code=102 should be treated as idempotent success")
	assert.ElementsMatch(t, []string{"55"}, res.AbortedApplyIDs)
}

func TestHTTPOMSClientTdrModifyCheck_ParsesThreeBuckets(t *testing.T) {
	// 新接口路径: POST /apply/analyze-modify-table
	// 请求体: {app_id, attach_ids:[int64], tables:[{zone_id, table_names:[]}]}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v2/webservice/apply/analyze-modify-table", r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		assert.Contains(t, string(body), `"attach_ids"`)
		assert.Contains(t, string(body), "42")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":[{"zone_id":9001,` +
			`"invaild_modify_table":["BadProto"],` +
			`"diff_field_table":["Player"],"only_file_table":["NewTable"]}]}`))
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	res, err := client.TdrModifyCheck(testOMSContext(), TdrModifyCheckRequest{
		SetID:         100,
		AppID:         200,
		ZoneID:        9001,
		Tables:        []bkrepo.TableFile{{Name: "Item"}},
		AttachmentIDs: map[string]int64{"Item": 42},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"BadProto"}, res.InvalidModifyTables)
	assert.Equal(t, []string{"Player"}, res.DiffFieldTables)
	assert.Equal(t, []string{"NewTable"}, res.OnlyFileTables)
}

func TestHTTPOMSClientTdrModifyCheck_RejectsMissingAttachments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("should not reach OMS without attachments")
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	_, err := client.TdrModifyCheck(testOMSContext(), TdrModifyCheckRequest{
		SetID:  100,
		AppID:  200,
		ZoneID: 9001,
		Tables: []bkrepo.TableFile{{Name: "Item"}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "attachment_ids")
}

func TestHTTPOMSClientModifyAndRebuild_SubmitTransactions(t *testing.T) {
	// 新接口路径: POST /apply/apply-modify-table 和 /apply/apply-rebuild-table
	// 响应: {data: {task_list: [{table_name, task_id}]}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/webservice/apply/apply-modify-table":
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_list":[{"table_name":"Player","task_id":201}]}}`))
		case "/v2/webservice/apply/apply-rebuild-table":
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_list":[{"table_name":"Player","task_id":202}]}}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	req := TableMutationRequest{
		SetID:         100,
		AppID:         200,
		ZoneID:        9001,
		Tables:        []bkrepo.TableFile{{Name: "Player"}},
		AttachmentIDs: map[string]int64{"Player": 1},
	}
	mods, err := client.ModifyTables(testOMSContext(), req)
	require.NoError(t, err)
	require.Len(t, mods, 1)
	assert.Equal(t, "201", mods[0].TransactionID) // task_id=201 → "201"

	rebs, err := client.RebuildTables(testOMSContext(), req)
	require.NoError(t, err)
	require.Len(t, rebs, 1)
	assert.Equal(t, "202", rebs[0].TransactionID) // task_id=202 → "202"
}

func TestHTTPOMSClientModifyTables_RejectsMissingAttachments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("should not reach OMS without attachments")
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	_, err := client.ModifyTables(testOMSContext(), TableMutationRequest{
		SetID:  100,
		AppID:  200,
		ZoneID: 9001,
		Tables: []bkrepo.TableFile{{Name: "Player"}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "attachment_ids")
}

func TestHTTPOMSClientDeleteAndTruncateTables(t *testing.T) {
	// 新接口路径: POST /apply/apply-delete-table 和 /apply/apply-truncate-table
	// 响应: {data: {task_list: [{table_name, task_id}]}}
	var lastBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		lastBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/webservice/apply/apply-delete-table":
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_list":[{"table_name":"Item","task_id":301}]}}`))
		case "/v2/webservice/apply/apply-truncate-table":
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_list":[{"table_name":"Item","task_id":302}]}}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	dels, err := client.DeleteTables(testOMSContext(), DeleteTablesRequest{
		SetID:      100,
		AppID:      200,
		ZoneID:     9001,
		TableNames: []string{"Item"},
	})
	require.NoError(t, err)
	require.Len(t, dels, 1)
	assert.Equal(t, "301", dels[0].TransactionID) // task_id=301 → "301"
	assert.Contains(t, lastBody, `"table_name":"Item"`)

	truncs, err := client.TruncateTables(testOMSContext(), TruncateTablesRequest{
		SetID:      100,
		AppID:      200,
		ZoneID:     9001,
		TableNames: []string{"Item"},
	})
	require.NoError(t, err)
	require.Len(t, truncs, 1)
	assert.Equal(t, "302", truncs[0].TransactionID) // task_id=302 → "302"

	// empty tables 不应实际调 OMS
	empty, err := client.DeleteTables(testOMSContext(), DeleteTablesRequest{SetID: 100, AppID: 200, ZoneID: 9001})
	require.NoError(t, err)
	assert.Nil(t, empty)
}

func TestHTTPOMSClientDeleteZones_ReturnsTransactionPerZone(t *testing.T) {
	// 新接口路径: POST /zone/delete
	// 响应: {data: {success: [{zone_id, trans_id}]}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v2/webservice/zone/delete", r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		assert.Contains(t, string(body), "9001")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"success":[{"zone_id":9001,"trans_id":"tr-zone-9001"},{"zone_id":9002,"trans_id":"tr-zone-9002"}]}}`))
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	results, err := client.DeleteZones(testOMSContext(), DeleteZonesRequest{
		SetID:   100,
		AppID:   200,
		ZoneIDs: []int64{9001, 9002},
	})
	require.NoError(t, err)
	require.Len(t, results, 2)
	got := map[int64]string{}
	for _, r := range results {
		got[r.ZoneID] = r.TransactionID
	}
	assert.Equal(t, map[int64]string{9001: "tr-zone-9001", 9002: "tr-zone-9002"}, got)
}

func TestHTTPOMSClientDeleteZones_NestedSuccess_ReturnsTransactionID(t *testing.T) {
	// 测试场景：实测 zone/delete 成功响应把结果放在 data.data.success 下。
	// 预期结果：解析出每个 Zone 的删区事务 ID（整数 trans_id 转为字符串）。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"message":"提交事务成功, 请查看事务执行情况",` +
			`"data":{"success":[{"app_id":440,"zone_id":98702,"trans_id":58148915,"result":0}],"failed":[]}}}`))
	}))
	defer server.Close()

	results, err := newTestOMSClient(t, server).DeleteZones(testOMSContext(), DeleteZonesRequest{
		AppID:   440,
		ZoneIDs: []int64{98702},
	})

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "58148915", results[0].TransactionID)
}

func TestHTTPOMSClientPostJSON_BusinessErrorMessageFields(t *testing.T) {
	// 测试场景：zone/add 的错误信息在 msg 字段，zone/delete 等接口在 message 字段。
	// 预期结果：两种响应都能提取出非空的 OMSBusinessError.Message。
	cases := []struct {
		name string
		body string
		want string
	}{
		{name: "msg", body: `{"code":102,"msg":"这些zone_id已存在"}`, want: "这些zone_id已存在"},
		{name: "message", body: `{"code":102,"message":"存在未完结的事务"}`, want: "存在未完结的事务"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			_, err := newTestOMSClient(t, server).CreateZone(testOMSContext(), CreateZoneRequest{
				SetID: 2, AppID: 440, ZoneID: 98701, ZoneName: "bkenv_cmp1",
			})

			var businessErr *OMSBusinessError
			require.ErrorAs(t, err, &businessErr)
			assert.Equal(t, 102, businessErr.RawCode)
			assert.Equal(t, tc.want, businessErr.Message)
		})
	}
}

func TestHTTPOMSClientListAppZones_ShouldNotSendSetID(t *testing.T) {
	// 测试场景：不带 set_id、infinite=true 列举整个 App 的 Zone。
	// 预期结果：请求只带 app_id 与 infinite；返回每个 Zone 的 zone_id / zone_name / 实际 set_id。
	var reqBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"list":[` +
			`{"zone_id":4,"zone_name":"legacy","set_id":2},` +
			`{"zone_id":10001,"zone_name":"bkenv_cmp1","set_id":3}]}}`))
	}))
	defer server.Close()

	zones, err := newTestOMSClient(t, server).ListAppZones(testOMSContext(), 440)

	require.NoError(t, err)
	assert.NotContains(t, reqBody, "set_id")
	assert.EqualValues(t, 440, reqBody["app_id"])
	assert.Equal(t, true, reqBody["infinite"])
	assert.Equal(t, []ZoneInfo{
		{SetID: 2, ZoneID: 4, ZoneName: "legacy"},
		{SetID: 3, ZoneID: 10001, ZoneName: "bkenv_cmp1"},
	}, zones)
}

func TestHTTPOMSClient_HTTPErrorPropagates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("internal oops"))
	}))
	defer server.Close()

	client := newTestOMSClient(t, server)

	_, err := client.CleanZoneTrans(testOMSContext(), CleanZoneTransRequest{
		SetID:  100,
		AppID:  200,
		ZoneID: 9001,
	})
	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "status 500"))
}

func TestSignHeaders_Format(t *testing.T) {
	// 测试场景：signHeaders 生成的签名格式与 HMAC-SHA256 参考算法完全对齐。
	// 前置条件：注入固定的 nowFunc 和 nonceFunc，让签名可重现。
	// 输入数据：固定 timestamp=1700000000、nonce="1700000000-123456"。
	// 预期结果：nonce 长度 ≤ 20、signature 长度 64 hex、签名值与手算一致。
	const (
		secretID  = "test-sid"
		secretKey = "test-skey"
		ts        = int64(1700000000)
		nonce     = "1700000000-123456"
	)
	fixedNow := time.Unix(ts, 0)

	c := &httpOMSClient{
		cfg:       OMSConfig{APIURL: "http://localhost"},
		nowFunc:   func() time.Time { return fixedNow },
		nonceFunc: func() string { return nonce },
	}

	sid, timestamp, gotNonce, sig := c.signHeaders(OMSCredential{SecretID: secretID, SecretKey: secretKey})

	assert.Equal(t, secretID, sid)
	assert.Equal(t, strconv.FormatInt(ts, 10), timestamp)
	assert.Equal(t, nonce, gotNonce)
	assert.LessOrEqual(t, len(gotNonce), 20, "nonce 长度不能超过 20")
	assert.Len(t, sig, 64, "签名应为 64 字符 hex")

	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write([]byte(secretID + "\n" + strconv.FormatInt(ts, 10) + "\n" + nonce))
	expected := hex.EncodeToString(h.Sum(nil))
	assert.Equal(t, expected, sig)
}

func TestHTTPOMSClientGetTransaction_UnknownStatus_ShouldReturnError(t *testing.T) {
	// 测试场景：task-info 返回任务状态字典之外的状态码。
	// 预期结果：返回错误，不把未知状态当作失败终态。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"status":1000}}`))
	}))
	defer server.Close()

	status, err := newTestOMSClient(t, server).GetTransaction(testOMSContext(), 12345)

	require.Error(t, err)
	assert.Nil(t, status)
	assert.Contains(t, err.Error(), "unknown status 1000")
}

func TestHTTPOMSClientGetZone_ShouldNotSendSetIDAndReturnActualSetID(t *testing.T) {
	// 测试场景：Zone 9001 实际位于 Set 300。
	// 预期结果：请求不携带 set_id（ZoneID 在 App 内唯一）；返回 OMS 响应中的 SetID，由调用方核验归属。
	var reqBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"list":[{"set_id":300,"zone_id":9001,"zone_tag":"bkenv-other-1"}]}}`))
	}))
	defer server.Close()

	zone, err := newTestOMSClient(t, server).GetZone(testOMSContext(), 200, 9001)

	require.NoError(t, err)
	assert.NotContains(t, reqBody, "set_id")
	assert.Equal(t, int64(300), zone.SetID)
}

func TestHTTPOMSClientGetZone_MissingSetID_ShouldReturnError(t *testing.T) {
	// 测试场景：OMS Zone 精确查询响应条目缺少 set_id。
	// 预期结果：返回错误，无法核验 Zone 归属时不当作命中。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"list":[{"zone_id":9001,"zone_tag":"bkenv-cmp1-1"}]}}`))
	}))
	defer server.Close()

	_, err := newTestOMSClient(t, server).GetZone(testOMSContext(), 200, 9001)

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrOMSZoneNotFound)
	assert.Contains(t, err.Error(), "set_id")
}

func TestHTTPOMSClientListZones_ShouldSendSetIDWithoutRequiringItInResponse(t *testing.T) {
	// 测试场景：ListZones 以 infinite=true 查询，OMS 只返回 zone_id/zone_name。
	// 预期结果：请求携带 set_id 由 OMS 筛选；响应缺 set_id 时正常返回，SetID 取请求值。
	var reqBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"list":[{"zone_id":9001,"zone_name":"cmp1_9001"}]}}`))
	}))
	defer server.Close()

	zones, err := newTestOMSClient(t, server).ListZones(testOMSContext(), 100, 200)

	require.NoError(t, err)
	assert.EqualValues(t, 100, reqBody["set_id"])
	assert.Equal(t, true, reqBody["infinite"])
	require.Len(t, zones, 1)
	assert.Equal(t, int64(100), zones[0].SetID)
	assert.Equal(t, "cmp1_9001", zones[0].ZoneName)
}

func TestHTTPOMSClientListTables_ShouldNotSendSetID(t *testing.T) {
	// 测试场景：table-list 文档未定义 set_id 请求参数。
	// 预期结果：请求体只按 app_id + zone_id 查询，不携带 set_id。
	var reqBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"list":[{"set_id":100,"table_name":"Item"}]}}`))
	}))
	defer server.Close()

	tables, err := newTestOMSClient(t, server).ListTables(testOMSContext(), 100, 200, 9001)

	require.NoError(t, err)
	assert.NotContains(t, reqBody, "set_id")
	assert.EqualValues(t, 9001, reqBody["zone_id"])
	assert.Equal(t, []TableInfo{{Name: "Item"}}, tables)
}

func TestHTTPOMSClientCleanZoneTrans_ShouldSendSetID(t *testing.T) {
	// 测试场景：查询待审核工单。
	// 预期结果：apply-list 请求携带 set_id，并撤回返回的工单。
	var listBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/webservice/apply/apply-list":
			require.NoError(t, json.NewDecoder(r.Body).Decode(&listBody))
			_, _ = w.Write([]byte(`{"code":0,"data":{"list":[{"id":101,"set_id":100}]}}`))
		case "/v2/webservice/apply/withdraw-table-apply":
			_, _ = w.Write([]byte(`{"code":0,"data":{"effect_rows":1}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	res, err := newTestOMSClient(t, server).CleanZoneTrans(testOMSContext(),
		CleanZoneTransRequest{SetID: 100, AppID: 200, ZoneID: 9001})

	require.NoError(t, err)
	assert.EqualValues(t, 100, listBody["set_id"])
	assert.Equal(t, []string{"101"}, res.AbortedApplyIDs)
}

func TestHTTPOMSClientApplyTables_MultiTableFile_ShouldMapSourceFile(t *testing.T) {
	// 测试场景：game.xml 定义 tb_user/tb_role，Item.xml 定义 Item。
	// 预期结果：analyze 按附件逐个调用；每张表的 SourceFile 指向其来源文件；apply-add-table 仍一次提交。
	dir := t.TempDir()
	gamePath := filepath.Join(dir, "game.xml")
	itemPath := filepath.Join(dir, "Item.xml")
	require.NoError(t, os.WriteFile(gamePath, []byte("<tdr/>"), 0o600))
	require.NoError(t, os.WriteFile(itemPath, []byte("<tdr/>"), 0o600))

	var (
		nextAttach   int64
		analyzeCalls int
		applyCalls   int
	)
	tablesByAttach := map[int64][]string{1: {"tb_user", "tb_role"}, 2: {"Item"}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/webservice/file/upload":
			nextAttach++
			_, _ = w.Write([]byte(`{"code":0,"attach_id":` + strconv.FormatInt(nextAttach, 10) + `}`))
		case "/v2/webservice/apply/analyze-add-table-file":
			analyzeCalls++
			var body struct {
				AttachID []int64 `json:"attach_id"`
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.Len(t, body.AttachID, 1, "analyze must be called per attachment")
			items := make([]map[string]any, 0)
			for _, name := range tablesByAttach[body.AttachID[0]] {
				items = append(items, map[string]any{"table_name": name, "status": 1})
			}
			require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": items}))
		case "/v2/webservice/table/table-list":
			_, _ = w.Write([]byte(`{"code":0,"data":{"list":[]}}`))
		case "/v2/webservice/apply/apply-add-table":
			applyCalls++
			_, _ = w.Write([]byte(`{"code":0,"data":{"task_list":[` +
				`{"table_name":"tb_user","task_id":11},{"table_name":"tb_role","task_id":12},` +
				`{"table_name":"Item","task_id":13}]}}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	results, err := newTestOMSClient(t, server).ApplyTables(testOMSContext(), ApplyTablesRequest{
		SetID:  100,
		AppID:  200,
		ZoneID: 9001,
		Tables: []bkrepo.TableFile{
			{Name: "game", SourceFile: "tables/game.xml", LocalPath: gamePath},
			{Name: "Item", SourceFile: "tables/Item.xml", LocalPath: itemPath},
		},
	})

	require.NoError(t, err)
	assert.Equal(t, 2, analyzeCalls)
	assert.Equal(t, 1, applyCalls)
	sourceByTable := map[string]string{}
	for _, res := range results {
		sourceByTable[res.TableName] = res.SourceFile
	}
	assert.Equal(t, map[string]string{
		"tb_user": "tables/game.xml",
		"tb_role": "tables/game.xml",
		"Item":    "tables/Item.xml",
	}, sourceByTable)
}

func TestHTTPOMSClient_SharedAttachmentSubmittedOnce(t *testing.T) {
	// 测试场景：一个文件定义 tb_user / tb_role，两张表共用同一附件 77。
	// 预期结果：兼容性检查、改表、重建请求中 attach_ids 只出现一次 77，tables 按表名各一条。
	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":[{"zone_id":9001}]}`))
	}))
	defer server.Close()
	client := newTestOMSClient(t, server)
	tables := []bkrepo.TableFile{{Name: "tb_user"}, {Name: "tb_role"}}
	attachments := map[string]int64{"tb_user": 77, "tb_role": 77}

	_, err := client.TdrModifyCheck(testOMSContext(), TdrModifyCheckRequest{
		AppID: 200, ZoneID: 9001, Tables: tables, AttachmentIDs: attachments,
	})
	require.NoError(t, err)
	for _, mutate := range []func(context.Context, TableMutationRequest) ([]TableTransactionResult, error){
		client.ModifyTables, client.RebuildTables,
	} {
		_, err := mutate(testOMSContext(), TableMutationRequest{
			AppID: 200, ZoneID: 9001, Tables: tables, AttachmentIDs: attachments,
		})
		require.NoError(t, err)
	}

	require.Len(t, bodies, 3)
	for _, body := range bodies {
		assert.Equal(t, []any{float64(77)}, body["attach_ids"])
	}
	assert.Len(t, bodies[1]["tables"], 2)
}
