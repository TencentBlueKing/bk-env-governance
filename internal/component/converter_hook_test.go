package component

import (
	"testing"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/require"
)

func TestGetInstanceHooks(t *testing.T) {
	inst := &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cid-get",
		SpaceID:           "space-1",
		HasPendingChanges: true,
		DesiredConfig: model.JSON(
			`{"port":3306,"hooks":[{"name":"h1","hookEvent":"afterCreate","orderIndex":0,"templateRef":"http-hook",` +
				`"inputConfig":{"url":"https://example.invalid"},"timeoutSeconds":300}]}`,
		),
	}
	pbInst := InstanceToProto(inst)
	require.Equal(t, int32(1), pbInst.HookCount)
	require.Len(t, pbInst.Hooks, 1)
	require.Equal(t, "h1", pbInst.Hooks[0].GetName())
	require.Equal(t, "https://example.invalid", pbInst.Hooks[0].GetInputConfig().AsMap()["url"])
}

func TestGetSpaceScopedComponentHooks(t *testing.T) {
	inst := &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 2},
		ComponentID:       "cid-ss-get",
		SpaceID:           "space-1",
		HasPendingChanges: true,
		DesiredConfig: model.JSON(
			`{"hooks":[{"name":"s1","hookEvent":"afterCreate","orderIndex":0,"templateRef":"http-hook","timeoutSeconds":300}]}`,
		),
	}
	pbInst := InstanceToProto(inst)
	require.Equal(t, int32(1), pbInst.HookCount)
	require.Equal(t, "s1", pbInst.Hooks[0].GetName())
}

func TestListInstancesHookCount(t *testing.T) {
	instances := []*model.ComponentInstance{
		{
			BaseModel: model.BaseModel{ID: 1}, ComponentID: "c0", HasPendingChanges: true,
			DesiredConfig: model.JSON(`{"port":1}`),
			InputConfig:   model.JSON(`{"port":1}`),
		},
		{
			BaseModel: model.BaseModel{ID: 2}, ComponentID: "c1", HasPendingChanges: true,
			DesiredConfig: model.JSON(`{"hooks":[{"name":"a","hookEvent":"afterCreate","templateRef":"http-hook"}]}`),
			InputConfig:   model.JSON(`{"port":1}`),
		},
		{
			BaseModel: model.BaseModel{ID: 3}, ComponentID: "c3", HasPendingChanges: true,
			DesiredConfig: model.JSON(
				`{"hooks":[{"name":"a","hookEvent":"afterCreate","templateRef":"http-hook"},` +
					`{"name":"b","hookEvent":"afterCreate","orderIndex":1,"templateRef":"http-hook"},` +
					`{"name":"c","hookEvent":"afterDelete","templateRef":"http-hook"}]}`,
			),
		},
	}
	list := InstancesToProto(instances)
	require.Equal(t, int32(0), list[0].HookCount)
	require.Empty(t, list[0].Hooks)
	require.Equal(t, int32(1), list[1].HookCount)
	require.Empty(t, list[1].Hooks)
	require.NotNil(t, list[1].InputConfig)
	require.NotNil(t, list[1].DesiredConfig)
	require.Equal(t, int32(3), list[2].HookCount)
	require.Empty(t, list[2].Hooks)
}

func TestListSpaceScopedComponentsHookCount(t *testing.T) {
	instances := []*model.ComponentInstance{
		{
			BaseModel: model.BaseModel{ID: 4}, ComponentID: "ss1", HasPendingChanges: true,
			DesiredConfig: model.JSON(`{"hooks":[{"name":"x","hookEvent":"afterCreate","templateRef":"http-hook"}]}`),
		},
	}
	list := InstancesToProto(instances)
	require.Equal(t, int32(1), list[0].HookCount)
	require.Empty(t, list[0].Hooks)
}
