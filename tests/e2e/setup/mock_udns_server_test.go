package setup

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockUDNSServer_HMACAuthRequired(t *testing.T) {
	server := NewMockUDNSServer()
	t.Cleanup(server.Close)
	require.True(t, server.DockerReachable() || server.URL() != "")

	body := []byte(`{"name":["a.example.com."]}`)
	resp, err := http.Post(server.URL()+"/openapi/v1/query_domain", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestMockUDNSServer_SeedAndQuery(t *testing.T) {
	server := NewMockUDNSServer()
	t.Cleanup(server.Close)

	server.SeedDomain(MockUDNSDomainRecord{
		Name:  "multi.example.com.",
		Owner: "owner1",
		UTTL:  600,
		Config: []MockUDNSDomainConfig{
			{Content: "1.1.1.1", Route: "0-0-0", UType: 1},
		},
	})
	server.SeedDomain(MockUDNSDomainRecord{
		Name:  "multi.example.com.",
		Owner: "owner2",
		UTTL:  300,
		Config: []MockUDNSDomainConfig{
			{Content: "2.2.2.2", Route: "0-0-0", UType: 1},
		},
	})
	server.SeedEmptyDomain("empty.example.com.")

	req, err := http.NewRequest(http.MethodPost, server.URL()+"/openapi/v1/query_domain",
		bytes.NewReader([]byte(`{"name":["multi.example.com."]}`)))
	require.NoError(t, err)
	setMockUDNSHMAC(req)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var out struct {
		Code int `json:"code"`
		Data struct {
			Count int `json:"count"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	assert.Equal(t, 0, out.Code)
	assert.Equal(t, 2, out.Data.Count, "同名多条 Seed 应返回 count>1")

	require.True(t, server.DomainExists("empty.example.com"))
}

func TestMockUDNSServer_ManagedLifecycleAndDelCount(t *testing.T) {
	server := NewMockUDNSServer()
	t.Cleanup(server.Close)

	addBody := []byte(`[{"name":"managed.example.com.","owner":"u","uTTL":600,"config":[{"content":"1.2.3.4","route":"0-0-0","uType":1}]}]`)
	req, err := http.NewRequest(http.MethodPost, server.URL()+"/openapi/v1/add_domain", bytes.NewReader(addBody))
	require.NoError(t, err)
	setMockUDNSHMAC(req)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.True(t, server.DomainExists("managed.example.com."))

	delBody := []byte(`{"name":["managed.example.com."],"reason":"test"}`)
	req, err = http.NewRequest(http.MethodPost, server.URL()+"/openapi/v1/del_domain", bytes.NewReader(delBody))
	require.NoError(t, err)
	setMockUDNSHMAC(req)
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	assert.Equal(t, 1, server.DelDomainCallCount())
	assert.False(t, server.DomainExists("managed.example.com."))
}

func setMockUDNSHMAC(req *http.Request) {
	req.Header.Set("Authorization", `hmac username="e2e", algorithm="hmac-sha256", headers="date digest", signature="x"`)
	req.Header.Set("Digest", "SHA-256=e2e")
	req.Header.Set("Date", "Wed, 12 Aug 2026 02:00:00 GMT")
	req.Header.Set("Content-Type", "application/json")
}
