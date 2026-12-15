package setup

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockGSLBServer_NSysIDRequiredExceptAutorun(t *testing.T) {
	server := NewMockGSLBServer()
	t.Cleanup(server.Close)

	// get_domain_conf 缺少 nSysId → Result != 0
	resp, err := http.Post(server.URL()+"/cgi-bin/gslb4/get_domain_conf",
		"application/json", bytes.NewReader([]byte(`{"sDomain":"x.com."}`)))
	require.NoError(t, err)
	defer resp.Body.Close()
	var base struct {
		Result int    `json:"Result"`
		ErrMsg string `json:"ErrMsg"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&base))
	assert.NotEqual(t, 0, base.Result)
	assert.Contains(t, base.ErrMsg, "nSysId")

	// autorun_idc_by_ip 禁止断言 nSysId：无 nSysId 也应成功
	autorunBody := []byte(`{"flag":0,"ip":"1.2.3.4","is_merged_by_city":1,"ip_type":"ipv4"}`)
	resp2, err := http.Post(server.URL()+"/cgi-bin/gslb4/autorun_idc_by_ip",
		"application/json", bytes.NewReader(autorunBody))
	require.NoError(t, err)
	defer resp2.Body.Close()
	var autorun struct {
		Result int `json:"Result"`
		IDC    []struct {
			IP string `json:"strIPlist"`
		} `json:"Tbl_Domain_IDCConfig"`
	}
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&autorun))
	assert.Equal(t, 0, autorun.Result)
	require.Len(t, autorun.IDC, 1)
	assert.Equal(t, "1.2.3.4", autorun.IDC[0].IP)
}

func TestMockGSLBServer_SeedEmptyAndNotFound(t *testing.T) {
	server := NewMockGSLBServer()
	t.Cleanup(server.Close)

	server.SeedEmptyDomain("empty.bk-env-governance.example.com.")

	body := []byte(`{"nSysId":1,"sDomain":"empty.bk-env-governance.example.com."}`)
	resp, err := http.Post(server.URL()+"/cgi-bin/gslb4/get_domain_conf",
		"application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	var conf struct {
		Result    int `json:"Result"`
		UDomainID int `json:"uDomainID"`
		URRCount  int `json:"uRRCount"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&conf))
	assert.Equal(t, 0, conf.Result)
	assert.Greater(t, conf.UDomainID, 0)
	assert.Equal(t, 0, conf.URRCount)

	missing := []byte(`{"nSysId":1,"sDomain":"nosuch.example.com."}`)
	resp2, err := http.Post(server.URL()+"/cgi-bin/gslb4/get_domain_conf",
		"application/json", bytes.NewReader(missing))
	require.NoError(t, err)
	defer resp2.Body.Close()
	var notFound struct {
		Result int `json:"Result"`
	}
	require.NoError(t, json.NewDecoder(resp2.Body).Decode(&notFound))
	assert.Equal(t, 16, notFound.Result)
}

func TestMockGSLBServer_DeleteCallCount(t *testing.T) {
	server := NewMockGSLBServer()
	t.Cleanup(server.Close)

	server.SeedDomain(MockGSLBDomain{
		SDomainName: "del.bk-env-governance.example.com.",
		UZoneID:     447,
		SZoneName:   "example.com.",
	})

	body := []byte(`{"nSysId":1,"sProposer":"u","sDomain":"del.bk-env-governance.example.com."}`)
	resp, err := http.Post(server.URL()+"/cgi-bin/gslb4/delete_domain",
		"application/json", bytes.NewReader(body))
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	assert.Equal(t, 1, server.DeleteDomainCallCount())
	assert.False(t, server.DomainExists("del.bk-env-governance.example.com."))
}
