package executor

import "testing"

func TestDefaultRegistryAndHTTPMeta(t *testing.T) {
	if DefaultRegistry() == nil {
		t.Fatal("DefaultRegistry must not be nil")
	}
	httpExec := NewBuiltinHTTP()
	if httpExec.Name() != "builtin-http" {
		t.Fatalf("unexpected name: %s", httpExec.Name())
	}
	if httpExec.ComponentType() != "" {
		t.Fatalf("unexpected component type: %q", httpExec.ComponentType())
	}
}
