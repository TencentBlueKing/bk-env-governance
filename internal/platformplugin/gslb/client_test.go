package gslb

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func testLogger() *zap.Logger {
	l, _ := zap.NewDevelopment()
	return l
}

func TestAddDomain_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/cgi-bin/gslb4/add_domain", r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)

		var req AddDomainReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, 123, req.NSysId)
		assert.True(t, len(req.SDomainName) > 0 && req.SDomainName[len(req.SDomainName)-1] == '.')

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(BaseResp{Result: 0, ErrMsg: "success"})
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	err := client.AddDomain(context.Background(), &AddDomainReq{
		SDomainName: "test.bk-env-governance.example.com",
		SProposer:   "user1",
		SOwner:      "user1",
		UZoneID:     447,
		SZoneName:   "example.com",
		UTTL:        600,
		SCountry:    "1",
		SISP:        "0-0",
		Idc:         []IdcRecord{{UIdcId: 1, UIdcFlag: 0, SIPList: "1.2.3.4"}},
		RR:          []RRRecord{{UCountry: 1, UISP: 0, UProvince: 0, UTTL: 600, UType: 1, SLocalDns: "0.0.0.0", SMasterIDCID: "1", SMasterList: "1.2.3.4"}},
	})
	assert.NoError(t, err)
}

func TestAddDomain_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(BaseResp{Result: 1, ErrMsg: "domain already exists"})
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	err := client.AddDomain(context.Background(), &AddDomainReq{SDomainName: "test.example.com"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "domain already exists")
}

func TestDeleteDomain_UsesDomainField(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/cgi-bin/gslb4/delete_domain", r.URL.Path)

		var req DeleteDomainReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, 123, req.NSysId)
		assert.Equal(t, "test.example.com.", req.SDomain)
		assert.Equal(t, "user1", req.SProposer)

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(BaseResp{Result: 0, ErrMsg: "success"})
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	err := client.DeleteDomain(context.Background(), &DeleteDomainReq{
		SProposer: "user1",
		SDomain:   "test.example.com",
	})
	assert.NoError(t, err)
}

func TestGetDomainConf_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/cgi-bin/gslb4/get_domain_conf", r.URL.Path)

		var req GetDomainConfReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, 123, req.NSysId)
		assert.Equal(t, "test.example.com.", req.SDomainName)

		resp := GetDomainConfResp{
			BaseResp:    BaseResp{Result: 0, ErrMsg: "success"},
			UDomainID:   42,
			SDomainName: "test.example.com.",
			UZoneID:     447,
			SZoneName:   "example.com.",
			UTTL:        600,
			SCountry:    "1",
			SISP:        "0-0",
			UIDCCount:   1,
			URRCount:    1,
		}
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	resp, err := client.GetDomainConf(context.Background(), &GetDomainConfReq{
		SDomainName: "test.example.com",
	})
	require.NoError(t, err)
	assert.Equal(t, 42, resp.UDomainID)
	assert.Equal(t, "test.example.com.", resp.SDomainName)
	assert.Equal(t, 447, resp.UZoneID)
}

func TestGetDomainConf_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(BaseResp{
			Result: 16,
			ErrMsg: "Domain [ test.bk-env-governance.example.com. ] is not exist in Tbl_Domain_IDCConfig",
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	_, err := client.GetDomainConf(context.Background(), &GetDomainConfReq{SDomainName: "notexist.com"})
	assert.Error(t, err)
	assert.True(t, errors.Is(err, ErrDomainNotFound))
	assert.Contains(t, err.Error(), "Tbl_Domain_IDCConfig")
}

func TestGetDomainConf_OtherAPIError_NotNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(BaseResp{Result: 2, ErrMsg: "internal gslb error"})
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	_, err := client.GetDomainConf(context.Background(), &GetDomainConfReq{SDomainName: "x.com"})
	assert.Error(t, err)
	assert.False(t, errors.Is(err, ErrDomainNotFound))
	assert.Contains(t, err.Error(), "get_domain_conf failed")
}

func TestModDomain_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/cgi-bin/gslb4/mod_domain", r.URL.Path)

		var req ModDomainReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, 123, req.NSysId)

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(BaseResp{Result: 0, ErrMsg: "success"})
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	err := client.ModDomain(context.Background(), &ModDomainReq{
		SDomainName: "test.example.com",
		SProposer:   "user1",
		SOwner:      "user1",
		UZoneID:     447,
		SZoneName:   "example.com",
		UTTL:        300,
		SCountry:    "1",
		SISP:        "0-0",
		Idc:         []IdcRecord{{UIdcId: 1, UIdcFlag: 0, SIPList: "1.2.3.4"}},
		RR:          []RRRecord{{UCountry: 1, UISP: 0, UProvince: 0, UTTL: 300, UType: 1}},
	})
	assert.NoError(t, err)
}

func TestHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal server error"))
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	err := client.AddDomain(context.Background(), &AddDomainReq{SDomainName: "test.com"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

func TestEnsureTrailingDot(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"example.com", "example.com."},
		{"example.com.", "example.com."},
		{"", ""},
		{" test.com ", "test.com."},
		{" test.com. ", "test.com."},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.expected, ensureTrailingDot(tt.input), "input: %q", tt.input)
	}
}

func TestAutorunIdcByIP_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/cgi-bin/gslb4/autorun_idc_by_ip", r.URL.Path)
		assert.Equal(t, http.MethodPost, r.Method)

		var req AutorunIdcByIPReq
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, "1.2.3.4;5.6.7.8", req.IP)
		assert.Equal(t, "ipv4", req.IPType)
		assert.Equal(t, 1, req.IsMergedByCity)

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(AutorunIdcByIPResp{
			BaseResp: BaseResp{Result: 0, ErrMsg: "success"},
			IDCConfigs: []IDCAutorunResult{
				{StrIPList: "1.2.3.4", IDCID: 2089, IDCFlag: 0},
				{StrIPList: "5.6.7.8", IDCID: 2518, IDCFlag: 0},
			},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	resp, err := client.AutorunIdcByIP(context.Background(), &AutorunIdcByIPReq{
		Flag:           0,
		IP:             "1.2.3.4;5.6.7.8",
		IsMergedByCity: 1,
		IPType:         "ipv4",
	})
	require.NoError(t, err)
	require.Len(t, resp.IDCConfigs, 2)
	assert.Equal(t, "1.2.3.4", resp.IDCConfigs[0].StrIPList)
	assert.Equal(t, 2089, resp.IDCConfigs[0].IDCID)
	assert.Equal(t, "5.6.7.8", resp.IDCConfigs[1].StrIPList)
	assert.Equal(t, 2518, resp.IDCConfigs[1].IDCID)
}

func TestAutorunIdcByIP_APIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(AutorunIdcByIPResp{
			BaseResp: BaseResp{Result: 1, ErrMsg: "invalid IP format"},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	_, err := client.AutorunIdcByIP(context.Background(), &AutorunIdcByIPReq{
		IP:     "invalid",
		IPType: "ipv4",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "autorun_idc_by_ip failed")
	assert.Contains(t, err.Error(), "invalid IP format")
}

func TestAutorunIdcByIP_HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal server error"))
	}))
	defer server.Close()

	client := NewClient(server.URL, 123, 0, testLogger())
	_, err := client.AutorunIdcByIP(context.Background(), &AutorunIdcByIPReq{
		IP:     "1.2.3.4",
		IPType: "ipv4",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}
