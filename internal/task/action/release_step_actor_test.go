package action

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
)

// contextRecordingClient 记录发布步骤收到的执行上下文。
type contextRecordingClient struct {
	contexts []map[string]string
}

func (c *contextRecordingClient) ExecuteComponent(
	_ context.Context, req *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	c.contexts = append(c.contexts, req.Context)
	out, _ := structpb.NewStruct(map[string]any{"ok": true})
	return &plugin.ExecuteComponentResponse{Success: true, Output: out}, nil
}

func TestReleaseStep_PassesStarterContext(t *testing.T) {
	// 发布步骤与普通组件步骤一样携带创建人 / 最后编辑人，插件据此还原发起人（异步任务里 operator 兜底为 system）
	for _, tc := range []struct {
		action     string
		lastEditor string
	}{
		{ActionCreate, ""},
		{ActionUpdate, "bob"},
		{ActionDelete, "bob"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			f := newAppFixture(t)
			client := &contextRecordingClient{}
			f.action.pluginClient = client
			inst, _ := f.instStore.GetByComponentID(context.Background(), "cmp-app")
			inst.CreatedBy, inst.LastEditedBy, inst.SpaceID = "alice", "bob", "space-1"
			p := releaseParams(0)
			p.Action = tc.action

			require.NoError(t, f.action.Run(createMockExecuteContext(t, "wf-1", "task-1"), p))
			require.Len(t, client.contexts, 1)
			got := client.contexts[0]
			assert.Equal(t, "alice", got["created_by"])
			assert.Equal(t, "space-1", got["space_id"])
			assert.Equal(t, "app_svr", got["component_name"])
			assert.Equal(t, tc.lastEditor, got[auth.ExecutionContextLastEditedBy])
			assert.Equal(t, tc.lastEditor, got[auth.ExecutionContextUsername])
		})
	}
}
