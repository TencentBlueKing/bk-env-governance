package txcmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestGetLevel2BusinessDetail(t *testing.T) {
	t.Parallel()

	t.Run("parses operational product and signs request", func(t *testing.T) {
		t.Parallel()

		var (
			gotPath  string
			gotBody  map[string]any
			gotAppID string
			gotSign  string
			gotTs    string
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotAppID = r.Header.Get("x-app-id")
			gotSign = r.Header.Get("x-signature")
			gotTs = r.Header.Get("x-timestamp")
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			_, _ = w.Write([]byte(`{
				"data": {
					"list": [{
						"businessLevel1Id": 10,
						"businessLevel1Name": "一级",
						"businessLevel2Id": 2001,
						"businessLevel2Name": "二级",
						"operationProductId": 88,
						"operationProductName": "蓝鲸"
					}],
					"scrollId": "1",
					"total": 1
				}
			}`))
		}))
		t.Cleanup(ts.Close)

		detail, err := NewClient(Config{BaseURL: ts.URL, AppID: "app", AppKey: "key"}, zap.NewNop()).
			GetLevel2BusinessDetail(context.Background(), 2001)
		require.NoError(t, err)
		require.Equal(t, pathQueryLevel2BusinessDetail, gotPath)
		require.Equal(t, "app", gotAppID)
		require.NotEmpty(t, gotSign)
		require.NotEmpty(t, gotTs)
		require.Equal(t, "88", detail.ObsProductID)
		require.Equal(t, "蓝鲸", detail.ObsProductName)
		require.Equal(t, "2001", detail.Level2BizID)
	})

	t.Run("returns nil when list is empty", func(t *testing.T) {
		t.Parallel()

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"data":{"list":[]}}`))
		}))
		t.Cleanup(ts.Close)

		detail, err := NewClient(Config{BaseURL: ts.URL, AppID: "app", AppKey: "key"}, zap.NewNop()).
			GetLevel2BusinessDetail(context.Background(), 2001)
		require.NoError(t, err)
		require.Nil(t, detail)
	})

	t.Run("unconfigured client is nil", func(t *testing.T) {
		t.Parallel()
		require.Nil(t, NewClient(Config{}, zap.NewNop()))
	})
}
