// Package config provides package functionality.
//
// 本文件测试不可加 t.Parallel()：LoadEnvironmentServerConfig 会写 config.EnvSrv
// 包级变量，并行执行会 data race。
package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadEnvironmentServerConfig_SpaceAuthBypassFromYAML(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte("\n" +
		"service:\n" +
		"  name: test-env\n" +
		"  version: v1\n" +
		"server:\n" +
		"  grpc:\n" +
		"    address: 127.0.0.1\n" +
		"    port: 8081\n" +
		"  http:\n" +
		"    address: 127.0.0.1\n" +
		"    port: 8080\n" +
		"database:\n" +
		"  driver: mysql\n" +
		"  host: localhost\n" +
		"  port: 3306\n" +
		"  username: root\n" +
		"  password: root\n" +
		"  database: test\n" +
		"space_auth:\n" +
		"  bypass_business_role_check: true\n" +
		"  global_admin_user_ids:\n" +
		"    - admin-1\n" +
		"    - admin-2\n")
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	cfg, err := LoadEnvironmentServerConfig(configPath)
	require.NoError(t, err)
	require.True(t, cfg.SpaceAuth.BypassBusinessRoleCheck)
	require.Equal(t, []string{"admin-1", "admin-2"}, cfg.SpaceAuth.GlobalAdminUserIDs)
}

func TestLoadEnvironmentServerConfig_SpaceAuthBypassFromEnv(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte("\n" +
		"service:\n" +
		"  name: test-env\n" +
		"  version: v1\n" +
		"server:\n" +
		"  grpc:\n" +
		"    address: 127.0.0.1\n" +
		"    port: 8081\n" +
		"  http:\n" +
		"    address: 127.0.0.1\n" +
		"    port: 8080\n" +
		"database:\n" +
		"  driver: mysql\n" +
		"  host: localhost\n" +
		"  port: 3306\n" +
		"  username: root\n" +
		"  password: root\n" +
		"  database: test\n")
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	t.Setenv("SPACE_AUTH_BYPASS_BUSINESS_ROLE_CHECK", "true")
	t.Setenv("SPACE_AUTH_GLOBAL_ADMIN_USER_IDS", "root-1,root-2")

	cfg, err := LoadEnvironmentServerConfig(configPath)
	require.NoError(t, err)
	require.True(t, cfg.SpaceAuth.BypassBusinessRoleCheck)
	require.Equal(t, []string{"root-1", "root-2"}, cfg.SpaceAuth.GlobalAdminUserIDs)
}

func TestLoadEnvironmentServerConfig_EncryptFromYAML(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte(`
service:
  name: test-env
  version: v1
server:
  grpc:
    address: 127.0.0.1
    port: 8081
  http:
    address: 127.0.0.1
    port: 8080
database:
  driver: mysql
  host: localhost
  port: 3306
  username: root
  password: root
  database: test
encrypt:
  algorithm: SM4
  key: "0123456789abcdef"
`)
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	cfg, err := LoadEnvironmentServerConfig(configPath)
	require.NoError(t, err)
	require.Equal(t, "SM4", cfg.Encrypt.Algorithm)
	require.Equal(t, "0123456789abcdef", cfg.Encrypt.Key)
}

func TestLoadEnvironmentServerConfig_EncryptFromEnv(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte(`
service:
  name: test-env
  version: v1
server:
  grpc:
    address: 127.0.0.1
    port: 8081
  http:
    address: 127.0.0.1
    port: 8080
database:
  driver: mysql
  host: localhost
  port: 3306
  username: root
  password: root
  database: test
`)
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	t.Setenv("ENCRYPT_ALGORITHM", "AES-GCM")
	t.Setenv("ENCRYPT_KEY", "0123456789abcdef0123456789abcdef")

	cfg, err := LoadEnvironmentServerConfig(configPath)
	require.NoError(t, err)
	require.Equal(t, "AES-GCM", cfg.Encrypt.Algorithm)
	require.Equal(t, "0123456789abcdef0123456789abcdef", cfg.Encrypt.Key)
}

func TestLoadEnvironmentServerConfig_ExtAPI(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte(`
service:
  name: test-env
  version: v1
server:
  grpc:
    address: 127.0.0.1
    port: 8081
  http:
    address: 127.0.0.1
    port: 8080
database:
  driver: mysql
  host: localhost
  port: 3306
  username: root
  password: root
  database: test
extapi:
  bk_apigw:
    url_tmpl: "http://bkapi.example.com/api/{{ apiName }}/{{ stage }}"
    stage: prod
    app_code: bk-env-governance
    app_secret: s3cret
  iam:
    system_id: bk-env-governance
    bcs_system_id: bk_bcs_app
    provider_host: http://env-gov.example.com
`)
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	cfg, err := LoadEnvironmentServerConfig(configPath)
	require.NoError(t, err)
	require.Equal(t, "bk-env-governance", cfg.ExtAPI.BkAPIGW.AppCode)
	require.Equal(t, "s3cret", cfg.ExtAPI.BkAPIGW.AppSecret)
	require.Equal(t, "http://bkapi.example.com/api/{{ apiName }}/{{ stage }}", cfg.ExtAPI.BkAPIGW.URLTmpl)
	require.Equal(t, "prod", cfg.ExtAPI.BkAPIGW.Stage)
	require.Equal(t, "bk-env-governance", cfg.ExtAPI.IAM.SystemID)
	require.Equal(t, "bk_bcs_app", cfg.ExtAPI.IAM.BCSSystemID)
	require.Equal(t, "http://env-gov.example.com", cfg.ExtAPI.IAM.ProviderHost)
}

func TestLoadEnvironmentServerConfig_GatewayStageOverride(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte(`
service:
  name: test-env
  version: v1
server:
  grpc:
    address: 127.0.0.1
    port: 8081
  http:
    address: 127.0.0.1
    port: 8080
database:
  driver: mysql
  host: localhost
  port: 3306
  username: root
  password: root
  database: test
extapi:
  bk_apigw:
    url_tmpl: "http://bkapi.example.com/api/{{ apiName }}/{{ stage }}"
    stage: prod
    app_code: bk-env-governance
    app_secret: s3cret
  bkcc:
    stage: stag
  iam:
    stage: test
    system_id: bk-env-governance
    bcs_system_id: bk_bcs_app
`)
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	cfg, err := LoadEnvironmentServerConfig(configPath)
	require.NoError(t, err)
	require.Equal(t, "prod", cfg.ExtAPI.BkAPIGW.Stage)
	require.Equal(t, "stag", cfg.ExtAPI.BKCC.Stage)
	require.Empty(t, cfg.ExtAPI.BCS.Stage)
	require.Empty(t, cfg.ExtAPI.BKCI.Stage)
	require.Equal(t, "test", cfg.ExtAPI.IAM.Stage)
}

func TestBkAPIGWConfig_WithStage(t *testing.T) {
	base := BkAPIGWConfig{
		URLTmpl:   "http://bkapi.example.com/api/{{ apiName }}/{{ stage }}",
		Stage:     "prod",
		AppCode:   "bk-env-governance",
		AppSecret: "s3cret",
	}
	tests := []struct {
		name  string
		stage string
		want  string
	}{
		{name: "空 stage 保持原值", stage: "", want: "prod"},
		{name: "非空 stage 覆盖", stage: "stag", want: "stag"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := base.WithStage(tt.stage)
			require.Equal(t, tt.want, got.Stage)
			require.Equal(t, "prod", base.Stage)
			require.Equal(t, base.URLTmpl, got.URLTmpl)
			require.Equal(t, base.AppCode, got.AppCode)
			require.Equal(t, base.AppSecret, got.AppSecret)
		})
	}
}

func TestBkAPIGWConfig_WithGateway(t *testing.T) {
	base := BkAPIGWConfig{Stage: "prod", AppCode: "bk-env", AppSecret: "s3cret"}
	tests := []struct {
		name       string
		gw         ExtAPIGatewayStage
		wantStage  string
		wantCode   string
		wantSecret string
	}{
		{name: "未覆盖沿用共用配置", wantStage: "prod", wantCode: "bk-env", wantSecret: "s3cret"},
		{name: "仅覆盖 stage", gw: ExtAPIGatewayStage{Stage: "stag"},
			wantStage: "stag", wantCode: "bk-env", wantSecret: "s3cret"},
		{name: "成对覆盖应用凭证", gw: ExtAPIGatewayStage{AppCode: "other", AppSecret: "other-secret"},
			wantStage: "prod", wantCode: "other", wantSecret: "other-secret"},
		{name: "仅配 app_code 不覆盖", gw: ExtAPIGatewayStage{AppCode: "other"},
			wantStage: "prod", wantCode: "bk-env", wantSecret: "s3cret"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := base.WithGateway(tt.gw)
			require.Equal(t, tt.wantStage, got.Stage)
			require.Equal(t, tt.wantCode, got.AppCode)
			require.Equal(t, tt.wantSecret, got.AppSecret)
			require.Equal(t, "bk-env", base.AppCode)
		})
	}
}

func TestLoadEnvironmentServerConfig_Edition(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte(`
service:
  name: test-env
  version: v1
server:
  grpc:
    address: 127.0.0.1
    port: 8081
  http:
    address: 127.0.0.1
    port: 8080
database:
  driver: mysql
  host: localhost
  port: 3306
  username: root
  password: root
  database: test
edition: te
extapi:
  bk_apigw:
    url_tmpl: "http://bkapi.example.com/api/{{ apiName }}/{{ stage }}"
    stage: prod
    app_code: bk-env-governance
    app_secret: s3cret
`)
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	cfg, err := LoadEnvironmentServerConfig(configPath)
	require.NoError(t, err)
	require.Equal(t, "te", cfg.Edition)
	require.Equal(t, "prod", cfg.ExtAPI.BkAPIGW.Stage)
}

func TestLoadEnvironmentServerConfig_TOFAndTxCMDB(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte(`
service:
  name: test-env
  version: v1
server:
  grpc:
    address: 127.0.0.1
    port: 8081
  http:
    address: 127.0.0.1
    port: 8080
database:
  driver: mysql
  host: localhost
  port: 3306
  username: root
  password: root
  database: test
edition: TE
extapi:
  bk_apigw:
    url_tmpl: "http://bkapi.example.com/api/{{ apiName }}/{{ stage }}"
    stage: prod
    app_code: gw-app
    app_secret: gw-secret
  tof:
    endpoint: http://paas.example.com
  txcmdb:
    base_url: http://txcmdb.example.com
    app_id: cmdb-app
    app_key: cmdb-key
`)
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	cfg, err := LoadEnvironmentServerConfig(configPath)
	require.NoError(t, err)
	require.Equal(t, EditionTE, cfg.Edition)
	require.Equal(t, "gw-app", cfg.ExtAPI.BkAPIGW.AppCode)
	require.Equal(t, "gw-secret", cfg.ExtAPI.BkAPIGW.AppSecret)
	require.Equal(t, "http://paas.example.com", cfg.ExtAPI.TOF.Endpoint)
	require.Equal(t, "http://txcmdb.example.com", cfg.ExtAPI.TxCMDB.BaseURL)
	require.Equal(t, "cmdb-app", cfg.ExtAPI.TxCMDB.AppID)
	require.Equal(t, "cmdb-key", cfg.ExtAPI.TxCMDB.AppKey)
}

func TestLoadEnvironmentServerConfig_InvalidEdition(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte(`
service:
  name: test-env
  version: v1
server:
  grpc:
    address: 127.0.0.1
    port: 8081
  http:
    address: 127.0.0.1
    port: 8080
database:
  driver: mysql
  host: localhost
  port: 3306
  username: root
  password: root
  database: test
edition: ee
`)
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	_, err := LoadEnvironmentServerConfig(configPath)
	require.Error(t, err)
	require.Contains(t, err.Error(), "edition")
}
