package bcs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkci"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	"github.com/Tencent/bk-env-governance/pkg/extapi/tof"
	"github.com/Tencent/bk-env-governance/pkg/extapi/txcmdb"
)

// teGateway TE 建项目走蓝盾、不经 BCS 网关，但 gw 是 client 的必需依赖，
// 且要用于取操作人身份。
func teGateway(t *testing.T) *gateway.Client {
	t.Helper()
	gw, err := gateway.New(gateway.Config{URLTmpl: "http://127.0.0.1:1"}, APIName, zap.NewNop())
	require.NoError(t, err)
	return gw
}

func TestCreateProject_TE(t *testing.T) {
	t.Parallel()

	t.Run("creates via bkci with org and product", func(t *testing.T) {
		t.Parallel()

		bkciFake := &fakeBkciClient{}
		cc := &fakeBkcc{
			result: &bkcc.SearchBusinessesResult{
				Businesses: []bkcc.Business{{BkBizID: 1001, Level2BizID: "2001"}},
			},
		}

		err := NewClient(teGateway(t), WithTECreator(
			bkciFake,
			testTOF(t, tofOrgOK),
			cc,
			testTxCMDB(t, txcmdbProductJSON),
		)).CreateProject(
			aliceCtx(auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")),
			&CreateProjectRequest{
				ProjectCode: "bkenv-demo",
				ProjectName: "演示项目",
				BkBizID:     "1001",
			},
		)
		require.NoError(t, err)
		require.Equal(t, "演示项目", bkciFake.req.ProjectName)
		require.Equal(t, "bkenv-demo", bkciFake.req.EnglishName)
		require.Equal(t, "88", bkciFake.req.ProductID)
		require.Equal(t, "蓝鲸", bkciFake.req.ProductName)
		require.Equal(t, "1", bkciFake.req.Organization.BgID)
		require.Equal(t, "2", bkciFake.req.Organization.DeptID)
	})

	t.Run("omits org and product when lookups return empty", func(t *testing.T) {
		t.Parallel()

		bkciFake := &fakeBkciClient{}
		err := NewClient(teGateway(t), WithTECreator(bkciFake, nil, nil, nil)).CreateProject(
			aliceCtx(auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")),
			&CreateProjectRequest{ProjectCode: "bkenv-demo"},
		)
		require.NoError(t, err)
		require.Equal(t, "bkenv-demo", bkciFake.req.ProjectName)
		require.Equal(t, "bkenv-demo", bkciFake.req.EnglishName)
		require.Nil(t, bkciFake.req.Organization)
		require.Empty(t, bkciFake.req.ProductID)
	})

	t.Run("fails when organization lookup errors", func(t *testing.T) {
		t.Parallel()

		err := NewClient(teGateway(t), WithTECreator(
			&fakeBkciClient{},
			testTOF(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"code":1,"message":"tof down"}`))
			}),
			nil,
			nil,
		)).CreateProject(
			aliceCtx(auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")),
			&CreateProjectRequest{ProjectCode: "bkenv-demo"},
		)
		require.Error(t, err)
		require.Contains(t, err.Error(), "tof down")
	})

	t.Run("rejects empty username", func(t *testing.T) {
		t.Parallel()

		err := NewClient(teGateway(t), WithTECreator(&fakeBkciClient{}, nil, nil, nil)).CreateProject(
			context.Background(),
			&CreateProjectRequest{ProjectCode: "bkenv-demo"},
		)
		require.ErrorIs(t, err, gateway.ErrUsernameRequired)
	})

}

func TestWithTE_selectsTECreator(t *testing.T) {
	t.Parallel()

	err := NewClient(teGateway(t), WithTE(TEDeps{Logger: zap.NewNop()})).CreateProject(
		context.Background(),
		&CreateProjectRequest{ProjectCode: "bkenv-demo"},
	)
	require.ErrorIs(t, err, gateway.ErrUsernameRequired)
}

func TestCCProductLookup(t *testing.T) {
	t.Parallel()

	t.Run("returns product from txcmdb via cc level2 id", func(t *testing.T) {
		t.Parallel()

		cc := &fakeBkcc{
			result: &bkcc.SearchBusinessesResult{
				Businesses: []bkcc.Business{{BkBizID: 1001, Level2BizID: "2001"}},
			},
		}
		var gotLevel2 int64
		tx := testTxCMDBHandler(t, func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			require.NoError(t, jsonDecode(r, &body))
			gotLevel2 = int64(body["condition"].(map[string]any)["businessLevel2Id"].(map[string]any)["value"].([]any)[0].(float64))
			_, _ = w.Write([]byte(txcmdbProductJSON))
		})
		product, err := newCCProductLookup(cc, tx).Lookup(context.Background(), "1001")
		require.NoError(t, err)
		require.Equal(t, int64(1001), cc.got.BkBizID)
		require.Equal(t, int64(2001), gotLevel2)
		require.Equal(t, Product{ID: "88", Name: "蓝鲸"}, product)
	})

	t.Run("empty business id skips lookup", func(t *testing.T) {
		t.Parallel()

		cc := &fakeBkcc{}
		product, err := newCCProductLookup(cc, testTxCMDB(t, `{"data":{"list":[]}}`)).
			Lookup(context.Background(), "")
		require.NoError(t, err)
		require.Equal(t, Product{}, product)
		require.False(t, cc.called)
	})

	t.Run("omits product when txcmdb is not configured", func(t *testing.T) {
		t.Parallel()

		product, err := newCCProductLookup(&fakeBkcc{}, nil).Lookup(context.Background(), "1001")
		require.NoError(t, err)
		require.Equal(t, Product{}, product)
	})

	t.Run("omits product when level2 id missing", func(t *testing.T) {
		t.Parallel()

		cc := &fakeBkcc{
			result: &bkcc.SearchBusinessesResult{
				Businesses: []bkcc.Business{{BkBizID: 1001}},
			},
		}
		txCalled := false
		tx := testTxCMDBHandler(t, func(http.ResponseWriter, *http.Request) {
			txCalled = true
		})
		product, err := newCCProductLookup(cc, tx).Lookup(context.Background(), "1001")
		require.NoError(t, err)
		require.Equal(t, Product{}, product)
		require.False(t, txCalled)
	})

	t.Run("omits product when txcmdb returns empty detail", func(t *testing.T) {
		t.Parallel()

		cc := &fakeBkcc{
			result: &bkcc.SearchBusinessesResult{
				Businesses: []bkcc.Business{{BkBizID: 1001, Level2BizID: "2001"}},
			},
		}
		product, err := newCCProductLookup(cc, testTxCMDB(t, `{"data":{"list":[]}}`)).
			Lookup(context.Background(), "1001")
		require.NoError(t, err)
		require.Equal(t, Product{}, product)
	})

	t.Run("fails when txcmdb errors", func(t *testing.T) {
		t.Parallel()

		cc := &fakeBkcc{
			result: &bkcc.SearchBusinessesResult{
				Businesses: []bkcc.Business{{BkBizID: 1001, Level2BizID: "2001"}},
			},
		}
		tx := testTxCMDBHandler(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("tx down"))
		})
		_, err := newCCProductLookup(cc, tx).Lookup(context.Background(), "1001")
		require.Error(t, err)
		require.Contains(t, err.Error(), "tx down")
	})
}

type fakeBkciClient struct {
	req *bkci.CreateProjectRequest
	err error
}

func (f *fakeBkciClient) CreateProject(_ context.Context, req *bkci.CreateProjectRequest) error {
	f.req = req
	return f.err
}

type fakeBkcc struct {
	result *bkcc.SearchBusinessesResult
	err    error
	got    bkcc.SearchBusinessesParams
	called bool
}

func (f *fakeBkcc) SearchBusinesses(_ context.Context, params bkcc.SearchBusinessesParams) (*bkcc.SearchBusinessesResult, error) {
	f.called = true
	f.got = params
	if f.result == nil {
		return &bkcc.SearchBusinessesResult{}, f.err
	}
	return f.result, f.err
}

const txcmdbProductJSON = `{
	"data": {
		"list": [{
			"businessLevel1Id": 10,
			"businessLevel2Id": 2001,
			"operationProductId": 88,
			"operationProductName": "蓝鲸"
		}]
	}
}`

func tofOrgOK(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/component/compapi/tof/get_staff_info/":
		_, _ = w.Write([]byte(`{"code":0,"data":{"DepartmentId":"2","DepartmentName":"技术部","GroupId":"3","GroupName":"平台组"}}`))
	case "/component/compapi/tof/get_parent_dept_infos/":
		_, _ = w.Write([]byte(`{"code":0,"data":[{"TypeId":"6","ID":"1","Name":"IEG"}]}`))
	default:
		http.NotFound(w, r)
	}
}

func testTOF(t *testing.T, handler http.HandlerFunc) *tof.Client {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return tof.NewClient(tof.Config{Endpoint: ts.URL, AppCode: "app", AppSecret: "secret"}, zap.NewNop())
}

func testTxCMDB(t *testing.T, body string) *txcmdb.Client {
	t.Helper()
	return testTxCMDBHandler(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	})
}

func testTxCMDBHandler(t *testing.T, handler http.HandlerFunc) *txcmdb.Client {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return txcmdb.NewClient(txcmdb.Config{BaseURL: ts.URL, AppID: "app", AppKey: "key"}, zap.NewNop())
}

func jsonDecode(r *http.Request, dest any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dest)
}
