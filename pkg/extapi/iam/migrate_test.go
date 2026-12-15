package iam

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-migrate/migrate/v4/database"
	"github.com/stretchr/testify/require"
)

func TestMigrate(t *testing.T) {
	t.Parallel()

	t.Run("rejects missing required fields", func(t *testing.T) {
		t.Parallel()
		full := MigrateVars{
			GatewayURL: "http://127.0.0.1:1",
			SystemID:   "bk-env-governance",
			AppCode:    "bk-env-governance",
			AppSecret:  "secret",
			Host:       "http://env-gov.example.com",
		}
		cases := []struct {
			name string
			vars MigrateVars
			want string
		}{
			{name: "gateway url", vars: MigrateVars{SystemID: full.SystemID, AppCode: full.AppCode, AppSecret: full.AppSecret, Host: full.Host}, want: "gateway url"},
			{name: "system_id", vars: MigrateVars{GatewayURL: full.GatewayURL, AppCode: full.AppCode, AppSecret: full.AppSecret, Host: full.Host}, want: "system_id"},
			{name: "app_code", vars: MigrateVars{GatewayURL: full.GatewayURL, SystemID: full.SystemID, AppSecret: full.AppSecret, Host: full.Host}, want: "app_code"},
			{name: "app_secret", vars: MigrateVars{GatewayURL: full.GatewayURL, SystemID: full.SystemID, AppCode: full.AppCode, Host: full.Host}, want: "app_secret"},
			{name: "host", vars: MigrateVars{GatewayURL: full.GatewayURL, SystemID: full.SystemID, AppCode: full.AppCode, AppSecret: full.AppSecret}, want: "provider_host"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				err := Migrate(context.Background(), nil, tc.vars)
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.want)
			})
		}
	})

	t.Run("creates system when it does not exist", func(t *testing.T) {
		t.Parallel()
		var (
			gotMethod string
			gotPath   string
			gotBody   map[string]any
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/ping":
				w.WriteHeader(http.StatusOK)
			case r.Method == http.MethodGet && r.URL.Path == "/api/v1/model/systems/bk-env-governance/query":
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":1,"message":"not found","data":{}}`))
			case r.Method == http.MethodPost && r.URL.Path == "/api/v1/model/systems":
				gotMethod = r.Method
				gotPath = r.URL.Path
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(body, &gotBody))
				_, _ = w.Write([]byte(`{"code":0,"message":"ok","data":{}}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(ts.Close)

		d := newVersionDriver()
		err := applyIAMMigrations(context.Background(), d, testMigrateVars(ts.URL))
		require.NoError(t, err)
		require.Equal(t, 0, d.version)
		require.Equal(t, http.MethodPost, gotMethod)
		require.Equal(t, "/api/v1/model/systems", gotPath)
		require.Equal(t, "bk-env-governance", gotBody["id"])
		require.Equal(t, "bk-env-governance", gotBody["clients"])
		require.Equal(t, "环境治理平台", gotBody["name"])
		provider := gotBody["provider_config"].(map[string]any)
		require.Equal(t, "http://env-gov.example.com", provider["host"])
		require.Equal(t, "basic", provider["auth"])
	})

	t.Run("updates system when it already exists", func(t *testing.T) {
		t.Parallel()
		var (
			gotMethod string
			gotPath   string
			gotBody   map[string]any
		)
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/ping":
				w.WriteHeader(http.StatusOK)
			case r.Method == http.MethodGet && r.URL.Path == "/api/v1/model/systems/bk-env-governance/query":
				_, _ = w.Write([]byte(`{"code":0,"message":"ok","data":{"base_info":{"id":"bk-env-governance"},"resource_types":[],"actions":[],"instance_selections":[]}}`))
			case r.Method == http.MethodPut && r.URL.Path == "/api/v1/model/systems/bk-env-governance":
				gotMethod = r.Method
				gotPath = r.URL.Path
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(body, &gotBody))
				_, _ = w.Write([]byte(`{"code":0,"message":"ok","data":{}}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(ts.Close)

		d := newVersionDriver()
		err := applyIAMMigrations(context.Background(), d, testMigrateVars(ts.URL))
		require.NoError(t, err)
		require.Equal(t, 0, d.version)
		require.Equal(t, http.MethodPut, gotMethod)
		require.Equal(t, "/api/v1/model/systems/bk-env-governance", gotPath)
		require.Equal(t, "bk-env-governance", gotBody["id"])
		require.Equal(t, "bk-env-governance", gotBody["clients"])
		provider := gotBody["provider_config"].(map[string]any)
		require.Equal(t, "http://env-gov.example.com", provider["host"])
	})

	t.Run("skips iam when version already applied", func(t *testing.T) {
		t.Parallel()
		var hits int
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(ts.Close)

		d := newVersionDriver()
		d.version = 0
		err := applyIAMMigrations(context.Background(), d, testMigrateVars(ts.URL))
		require.NoError(t, err)
		require.Equal(t, 0, hits)
	})

	t.Run("returns error when ping fails", func(t *testing.T) {
		t.Parallel()
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(ts.Close)

		err := applyIAMMigrations(context.Background(), newVersionDriver(), testMigrateVars(ts.URL))
		require.Error(t, err)
		require.Contains(t, err.Error(), "iam service is not available")
	})
}

func testMigrateVars(gatewayURL string) MigrateVars {
	return MigrateVars{
		GatewayURL: gatewayURL,
		SystemID:   "bk-env-governance",
		AppCode:    "bk-env-governance",
		AppSecret:  "secret",
		Host:       "http://env-gov.example.com",
	}
}

type versionDriver struct {
	version int
	dirty   bool
}

func newVersionDriver() *versionDriver {
	return &versionDriver{version: database.NilVersion}
}

func (d *versionDriver) Open(string) (database.Driver, error) { return d, nil }
func (d *versionDriver) Close() error                         { return nil }
func (d *versionDriver) Lock() error                          { return nil }
func (d *versionDriver) Unlock() error                        { return nil }
func (d *versionDriver) Run(io.Reader) error                  { return nil }
func (d *versionDriver) Drop() error                          { return nil }

func (d *versionDriver) SetVersion(version int, dirty bool) error {
	d.version = version
	d.dirty = dirty
	return nil
}

func (d *versionDriver) Version() (int, bool, error) {
	return d.version, d.dirty, nil
}
