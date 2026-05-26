// Package depgraph provides package functionality.
package depgraph

import (
	"testing"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestComponentNodeAdapter_GetRefUsesInstanceName(t *testing.T) {
	adapter := NewComponentNodeAdapter(&model.ComponentInstance{
		ComponentID: "cmp-1",
		Name:        "mysql-main",
	})

	if got := adapter.GetRef(); got != "mysql-main" {
		t.Fatalf("GetRef() = %q, want %q", got, "mysql-main")
	}
}
