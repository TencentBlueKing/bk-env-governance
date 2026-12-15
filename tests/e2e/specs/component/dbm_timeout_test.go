package component

import (
	"strings"
	"testing"
	"time"
)

func TestDBMTimeoutsAreShortForMockMode(t *testing.T) {
	t.Parallel()

	if dbmDeployTimeout > 20*time.Second {
		t.Fatalf("dbmDeployTimeout = %s, want <= 20s for mock mode", dbmDeployTimeout)
	}
	if dbmDeleteTimeout > 30*time.Second {
		t.Fatalf("dbmDeleteTimeout = %s, want <= 30s for mock mode", dbmDeleteTimeout)
	}
	if dbmPollInterval != time.Second {
		t.Fatalf("dbmPollInterval = %s, want 1s", dbmPollInterval)
	}
}

func TestPatchDBMConfigShortensMockPollTimeout(t *testing.T) {
	t.Parallel()

	const mockURL = "http://host.docker.internal:12345"
	input := `server:
  port: 8080
dbm:
  api_url: https://dbm.example.com
  app_code: old
  app_secret: old
  bk_username: old
  poll_interval: 10s
  poll_timeout: 1800s
plugin:
  name: platform-plugin
`

	got := patchDBMConfig(input, mockURL)
	for _, want := range []string{
		"api_url: " + mockURL,
		"poll_interval: 1s",
		"poll_timeout: 15s",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("patched config missing %q:\n%s", want, got)
		}
	}
}
