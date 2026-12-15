package action

import (
	"testing"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestSandboxDelete_AsyncPoll(t *testing.T) {
	output, err := structpb.NewStruct(map[string]any{"sandbox_operation": "delete"})
	require.NoError(t, err)
	resp := &plugin.ExecuteComponentResponse{Success: true, ComponentPhase: "Deleting", Output: output}
	require.True(t, shouldAwaitAsyncComponent(&ComponentInstanceParams{Action: ActionDelete, ComponentType: "sandbox"}, resp))
	require.False(t, shouldAwaitAsyncComponent(&ComponentInstanceParams{Action: ActionDelete, ComponentType: "cvm"}, resp))
}
