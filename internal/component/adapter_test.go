// Package component provides package functionality.
package component

import (
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
)

func TestConvertProtoDepsToSimpleDeps_Nil(t *testing.T) {
	if convertProtoDepsToSimpleDeps(nil) != nil {
		t.Fatal("nil input should return nil")
	}
}

func TestConvertProtoDepsToSimpleDeps_Slice(t *testing.T) {
	got := convertProtoDepsToSimpleDeps([]*pb.ComponentDependency{
		{ComponentId: "c1", ComponentRef: "r1", IsRequired: true},
		{ComponentId: "c2", ComponentRef: "r2", IsRequired: false},
	})
	if len(got) != 2 {
		t.Fatalf("len=%d", len(got))
	}
	if got[0] != (depgraph.SimpleDependency{ID: "c1", Ref: "r1", Required: true}) {
		t.Errorf("got %#v", got[0])
	}
}

func TestConvertProtoDepsToModelDeps_Nil(t *testing.T) {
	if convertProtoDepsToModelDeps(nil) != nil {
		t.Fatal("nil input should return nil")
	}
}

func TestConvertProtoDepsToModelDeps_Slice(t *testing.T) {
	got := convertProtoDepsToModelDeps([]*pb.ComponentDependency{
		{ComponentId: "c1", ComponentRef: "ref", IsRequired: true},
	})
	if len(got) != 1 || got[0].ComponentID != "c1" || got[0].ComponentRef != "ref" || !got[0].IsRequired {
		t.Fatalf("got %#v", got[0])
	}
}
