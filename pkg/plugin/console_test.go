package plugin

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/pkg/auth"
)

type stubConsoleClient struct {
	gotReq *ExecuteComponentRequest
	resp   *ExecuteComponentResponse
	err    error
}

func (s *stubConsoleClient) ExecuteComponent(
	_ context.Context,
	req *ExecuteComponentRequest,
) (*ExecuteComponentResponse, error) {
	s.gotReq = req
	return s.resp, s.err
}

func (s *stubConsoleClient) Close() error { return nil }

func TestClientConsole_OpenConsoleSession_Success(t *testing.T) {
	t.Parallel()

	out, err := structpb.NewStruct(map[string]any{
		"console_url":        "https://bcs.example.com/backend/web_console/?session_id=abc",
		"expires_in_seconds": float64(300),
		"bcs_request_id":     "req-123",
		"instance_name":      "sbx-game-1-0",
	})
	require.NoError(t, err)

	stub := &stubConsoleClient{resp: &ExecuteComponentResponse{Success: true, Output: out}}
	cli := ClientConsole{Client: stub}

	res, err := cli.OpenConsoleSession(context.Background(), &ConsoleSessionRequest{
		PluginService: "platform-plugin",
		Provider:      "system",
		ComponentType: "sandbox",
		ComponentID:   "cmp-1",
		InstanceType:  "managed",
		SpaceID:       "space-1",
		EnvironmentID: "env-1",
		Operator:      "alice",
		InstanceName:  "sbx-game-1-0",
		Timeout:       15,
	})
	require.NoError(t, err)
	assert.Equal(t, "https://bcs.example.com/backend/web_console/?session_id=abc", res.ConsoleURL)
	assert.EqualValues(t, 300, res.ExpiresInSeconds)
	assert.Equal(t, "req-123", res.BCSRequestID)
	assert.Equal(t, "sbx-game-1-0", res.InstanceName)

	require.NotNil(t, stub.gotReq)
	assert.Equal(t, ActionCustomAction, stub.gotReq.Action)
	assert.Equal(t, "space-1", stub.gotReq.Context["space_id"])
	assert.Equal(t, "env-1", stub.gotReq.Context["environment_id"])
	assert.Equal(t, "alice", stub.gotReq.Context[auth.ExecutionContextLastEditedBy])
}

func TestClientConsole_OpenConsoleSession_PluginError(t *testing.T) {
	t.Parallel()

	stub := &stubConsoleClient{resp: &ExecuteComponentResponse{
		Success:      false,
		ErrorCode:    "RESOURCE_NOT_OWNED",
		ErrorMessage: "not owned",
	}}
	cli := ClientConsole{Client: stub}

	_, err := cli.OpenConsoleSession(context.Background(), &ConsoleSessionRequest{
		ComponentID:  "cmp-1",
		InstanceName: "sbx-1",
		Operator:     "alice",
	})
	var cpe *ConsolePluginError
	require.True(t, errors.As(err, &cpe))
	assert.Equal(t, "RESOURCE_NOT_OWNED", cpe.Code)
	assert.Equal(t, "not owned", cpe.Message)
}
