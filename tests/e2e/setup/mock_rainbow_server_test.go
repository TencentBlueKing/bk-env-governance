package setup

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockRainbowServer_ChangeEnvInfo_SuccessAndConflict(t *testing.T) {
	srv := NewMockRainbowServer()
	t.Cleanup(srv.Close)

	baseURL := strings.Replace(srv.URL(), "0.0.0.0", "127.0.0.1", 1)
	client := &http.Client{Transport: &http.Transport{Proxy: nil}}

	payload, err := json.Marshal(map[string]any{
		"app_id":  "app-1",
		"op_type": 1,
		"env_info": map[string]any{
			"env_name": "prod",
			"env_type": "PRODUCTION",
		},
		"user": "alice",
	})
	require.NoError(t, err)

	resp, err := client.Post(baseURL+"/adminapi.BasicInfo/ChangeEnvInfo", "application/json", bytes.NewReader(payload))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, 1, srv.ChangeEnvInfoRequestCount())
	assert.Equal(t, 1, srv.RequestCountForPath("/adminapi.BasicInfo/ChangeEnvInfo"))

	body := decodeJSON(t, resp.Body)
	assert.Equal(t, float64(0), body["ret_code"])

	srv.QueueChangeEnvInfoConflict()
	resp2, err := client.Post(baseURL+"/adminapi.BasicInfo/ChangeEnvInfo", "application/json",
		bytes.NewReader([]byte(`{"app_id":"app-1","op_type":1}`)))
	require.NoError(t, err)
	defer resp2.Body.Close()

	body2 := decodeJSON(t, resp2.Body)
	assert.Equal(t, float64(1400), body2["ret_code"])
	assert.Equal(t, "环境名已存在", body2["ret_msg"])
	assert.Equal(t, 2, srv.ChangeEnvInfoRequestCount())
}

func decodeJSON(t *testing.T, r io.Reader) map[string]any {
	t.Helper()
	var out map[string]any
	require.NoError(t, json.NewDecoder(r).Decode(&out))
	return out
}
