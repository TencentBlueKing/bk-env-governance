package e2e

import (
	"strings"
	"testing"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
	"github.com/stretchr/testify/require"
)

func TestE2ETokenConfigurationAutomaticMode(t *testing.T) {
	cfg, err := loadConfigWithEnv(func(string) string { return "" })

	require.NoError(t, err)
	require.Empty(t, cfg.BaseURL)
	require.NotEmpty(t, cfg.Token)
	require.NotEmpty(t, cfg.ViewerToken)
	require.NotEqual(t, cfg.Token, cfg.ViewerToken)

	adminClaims, err := middleware.ValidateToken(E2EJWTConfig(), cfg.Token)
	require.NoError(t, err)
	require.Equal(t, E2EAdminUserID, adminClaims.Subject)
	viewerClaims, err := middleware.ValidateToken(E2EJWTConfig(), cfg.ViewerToken)
	require.NoError(t, err)
	require.Equal(t, E2EViewerUserID, viewerClaims.Subject)
}

func TestReadonlyExternalRequiresAllGates(t *testing.T) {
	values := map[string]string{
		"E2E_REPORT_PROFILE": "production-readonly",
	}
	_, err := loadConfigWithEnv(func(key string) string { return values[key] })
	require.Error(t, err)
	require.Contains(t, err.Error(), "E2E_BASE_URL")
	require.Contains(t, err.Error(), "COMPONENT_READONLY_DSN")

	values = map[string]string{
		"E2E_BASE_URL":           "https://gateway.example.test",
		"E2E_TOKEN":              "admin-token",
		"E2E_VIEWER_TOKEN":       "viewer-token",
		"COMPONENT_READONLY_DSN": "user:pass@tcp(127.0.0.1:3306)/frozen",
		"E2E_REPORT_PROFILE":     "production-readonly",
	}
	cfg, err := loadConfigWithEnv(func(key string) string { return values[key] })
	require.NoError(t, err)
	require.True(t, cfg.ReadonlyExternal)
	require.Equal(t, values["COMPONENT_READONLY_DSN"], cfg.ReadonlyDSN)
	require.Equal(t, values["E2E_BASE_URL"], cfg.BaseURL)
}

func TestE2ETokenConfigurationExternalModeRequiresBothTokens(t *testing.T) {
	values := map[string]string{
		"E2E_BASE_URL": "https://gateway.example.test",
		"E2E_TOKEN":    "admin-token",
	}
	_, err := loadConfigWithEnv(func(key string) string { return values[key] })
	require.Error(t, err)
	require.Contains(t, err.Error(), "E2E_VIEWER_TOKEN")

	values["E2E_TOKEN"] = ""
	values["E2E_VIEWER_TOKEN"] = "viewer-token"
	_, err = loadConfigWithEnv(func(key string) string { return values[key] })
	require.Error(t, err)
	require.Contains(t, err.Error(), "E2E_TOKEN")

	values["E2E_TOKEN"] = "admin-token"
	cfg, err := loadConfigWithEnv(func(key string) string { return values[key] })
	require.NoError(t, err)
	require.Equal(t, "admin-token", cfg.Token)
	require.Equal(t, "viewer-token", cfg.ViewerToken)
}

func TestE2EJWTConfigIsFixedAndGatewayCompatible(t *testing.T) {
	jwtCfg := E2EJWTConfig()
	require.Equal(t, config.JWTConfig{
		Enabled:       true,
		SecretKey:     "bk-env-governance-e2e-only-fixed-jwt-secret",
		Issuer:        "bk-env-governance-e2e",
		AccessExpiry:  e2eJWTAccessExpiry,
		RefreshExpiry: e2eJWTRefreshExpiry,
	}, jwtCfg)
}

func TestDefaultConfigPaths_DoesNotReferenceE2ETestYAML(t *testing.T) {
	paths := defaultConfigPaths()
	for _, path := range paths {
		if strings.Contains(path, "e2e-test.yaml") {
			t.Fatalf("default config paths should not reference e2e-test.yaml, got %q", path)
		}
	}
}

func TestLoadConfig_UsesCodeDefaultsInsteadOfConfigFile(t *testing.T) {
	t.Setenv("E2E_BASE_URL", "")
	t.Setenv("E2E_PLATFORM_PLUGIN_GRPC", "")
	t.Setenv("E2E_BCS_CLUSTER_ID", "")
	t.Setenv("E2E_HELM_PROJECT_CODE", "")
	t.Setenv("E2E_HELM_REPOSITORY", "")
	t.Setenv("E2E_HELM_CHART", "")
	t.Setenv("E2E_HELM_VERSION", "")

	cfg := loadConfig()

	if cfg.BaseURL != "" {
		t.Fatalf("BaseURL should default to empty so E2E starts local services, got %q", cfg.BaseURL)
	}
	if cfg.BCS.ClusterID == "" {
		t.Fatalf("BCS cluster default should be provided in code")
	}
	if cfg.Helm.ProjectCode == "" || cfg.Helm.Repository == "" || cfg.Helm.Chart == "" || cfg.Helm.Version == "" {
		t.Fatalf("Helm defaults should be provided in code, got %+v", cfg.Helm)
	}
}

func TestLoadConfig_EnvironmentOverridesCodeDefaults(t *testing.T) {
	t.Setenv("E2E_BASE_URL", "http://example.test:8080")
	t.Setenv("E2E_PLATFORM_PLUGIN_GRPC", "[::1]:18081")
	t.Setenv("E2E_BCS_CLUSTER_ID", "BCS-K8S-12345")
	t.Setenv("E2E_HELM_PROJECT_CODE", "project-a")
	t.Setenv("E2E_HELM_REPOSITORY", "repo-a")
	t.Setenv("E2E_HELM_CHART", "chart-a")
	t.Setenv("E2E_HELM_VERSION", "1.2.3")

	cfg := loadConfig()

	if cfg.BaseURL != "http://example.test:8080" {
		t.Fatalf("BaseURL env override mismatch: got %q", cfg.BaseURL)
	}
	if cfg.PlatformPluginGRPC != "[::1]:18081" {
		t.Fatalf("PlatformPluginGRPC env override mismatch: got %q", cfg.PlatformPluginGRPC)
	}
	if cfg.BCS.ClusterID != "BCS-K8S-12345" {
		t.Fatalf("BCS cluster env override mismatch: got %q", cfg.BCS.ClusterID)
	}
	if cfg.Helm.ProjectCode != "project-a" ||
		cfg.Helm.Repository != "repo-a" ||
		cfg.Helm.Chart != "chart-a" ||
		cfg.Helm.Version != "1.2.3" {
		t.Fatalf("Helm env override mismatch: got %+v", cfg.Helm)
	}
}
