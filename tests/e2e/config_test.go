// Package e2e provides package functionality.
package e2e

import (
	"strings"
	"testing"
)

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
