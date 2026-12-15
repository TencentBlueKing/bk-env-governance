package bkci

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/metadata"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

func TestCreateProject(t *testing.T) {
	t.Parallel()

	t.Run("posts project fields without business attributes", func(t *testing.T) {
		t.Parallel()

		var (
			gotMethod     string
			gotPath       string
			gotAuthHeader string
			gotBody       map[string]any
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotAuthHeader = r.Header.Get("X-Bkapi-Authorization")
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			_, _ = w.Write([]byte(`{"code": 0, "message": "ok", "data": true}`))
		}))
		t.Cleanup(ts.Close)

		err := newTestClient(t, ts.URL).CreateProject(
			aliceCtx(auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")),
			&CreateProjectRequest{
				ProjectName: "bkenv-demo",
				EnglishName: "bkenv-demo",
			},
		)
		require.NoError(t, err)
		require.Equal(t, http.MethodPost, gotMethod)
		require.Equal(t, "/v4/apigw-user/projects/project_create", gotPath)

		var payload map[string]string
		require.NoError(t, json.Unmarshal([]byte(gotAuthHeader), &payload))
		require.Equal(t, "alice", payload["bk_username"])
		require.Equal(t, "ticket-value", payload["bk_ticket"])

		require.Equal(t, "bkenv-demo", gotBody["projectName"])
		require.Equal(t, "bkenv-demo", gotBody["englishName"])
		require.Equal(t, float64(5), gotBody["projectType"])
		require.Equal(t, defaultProjectDescription, gotBody["description"])
		_, hasBizID := gotBody["bkBizId"]
		_, hasBusinessID := gotBody["businessID"]
		_, hasBgID := gotBody["bgId"]
		_, hasProductID := gotBody["productId"]
		require.False(t, hasBizID)
		require.False(t, hasBusinessID)
		require.False(t, hasBgID)
		require.False(t, hasProductID)
	})

	t.Run("includes product and organization when provided", func(t *testing.T) {
		t.Parallel()

		var gotBody map[string]any
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			_, _ = w.Write([]byte(`{"code": 0, "message": "ok", "data": true}`))
		}))
		t.Cleanup(ts.Close)

		err := newTestClient(t, ts.URL).CreateProject(
			aliceCtx(auth.NewCredential(auth.CredTypeBkTicket, "ticket-value")),
			&CreateProjectRequest{
				ProjectName: "bkenv-demo",
				EnglishName: "bkenv-demo",
				Description: "自定义描述",
				ProductID:   "p-1",
				ProductName: "运营产品",
				Organization: &Organization{
					BgID:     "1",
					BgName:   "IEG",
					DeptID:   "2",
					DeptName: "技术部",
				},
			},
		)
		require.NoError(t, err)
		require.Equal(t, "自定义描述", gotBody["description"])
		require.Equal(t, "p-1", gotBody["productId"])
		require.Equal(t, "运营产品", gotBody["productName"])
		require.Equal(t, "1", gotBody["bgId"])
		require.Equal(t, "IEG", gotBody["bgName"])
		require.Equal(t, "2", gotBody["deptId"])
		require.Equal(t, "技术部", gotBody["deptName"])
		_, hasBizID := gotBody["bkBizId"]
		require.False(t, hasBizID)
	})

	t.Run("rejects missing user credential", func(t *testing.T) {
		t.Parallel()

		err := newTestClient(t, "http://example.invalid").CreateProject(
			aliceCtx(auth.Credential{}),
			&CreateProjectRequest{ProjectName: "x", EnglishName: "x"},
		)
		require.ErrorIs(t, err, gateway.ErrCredentialRequired)
	})
}

func newTestClient(t *testing.T, urlTmpl string) Client {
	t.Helper()
	gw, err := gateway.New(gateway.Config{
		URLTmpl:   urlTmpl,
		AppCode:   "bk-env-governance",
		AppSecret: "secret",
	}, APIName, zap.NewNop())
	require.NoError(t, err)
	return NewClient(gw)
}

func aliceCtx(cred auth.Credential) context.Context {
	md := metadata.Pairs("x-user-name", "alice")
	if !cred.IsEmpty() {
		md.Set("x-user-credential-type", cred.Type)
		md.Set("x-user-credential-value", cred.Value)
	}
	return metadata.NewIncomingContext(context.Background(), md)
}
