// Package engine provides package functionality.
package engine

import "testing"

func TestMarshalDAGJSON(t *testing.T) {
	dag := &WorkflowDAG{
		ID:   "wf-1",
		Name: "wf-1",
		Tasks: []WorkflowTaskDef{
			{Name: "step-a", ActionName: "ComponentInstance"},
		},
	}
	b, err := MarshalDAGJSON(dag)
	if err != nil {
		t.Fatal(err)
	}
	back, err := UnmarshalDAGJSON(b)
	if err != nil {
		t.Fatal(err)
	}
	if back.ID != dag.ID || len(back.Tasks) != 1 || back.Tasks[0].Name != "step-a" {
		t.Fatalf("round-trip mismatch: %+v", back)
	}
}
