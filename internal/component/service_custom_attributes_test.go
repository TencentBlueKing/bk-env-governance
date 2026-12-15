// Package component provides package functionality.
package component

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ─── CreateInstance 自定义属性测试 ────────────────────────────────────────────

// TestCreateInstance_CustomAttributes_PersistsValidAttrs 验证携带合法属性时，
// instanceStore.Create 收到的模型 CustomAttributes 字段包含正确的 JSON 内容。
func TestCreateInstance_CustomAttributes_PersistsValidAttrs(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil).Once()
	tplS.On("GetByTemplateID", mock.Anything, "t1").Return(publishedTemplate("t1"), nil).Once()
	inst.On("ExistsSpaceScopedName", mock.Anything, "s1", "mysql1").Return(false, nil).Once()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s1", 1).Return(nil).Once()

	var created *model.ComponentInstance
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) {
			created = args.Get(1).(*model.ComponentInstance)
		}).Return(nil).Once()

	attrs, err := structpb.NewStruct(map[string]any{"维护者": "张三", "team": "infra"})
	require.NoError(t, err)

	_, err = s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name:             "mysql1",
		TemplateId:       "t1",
		SpaceId:          "s1",
		CustomAttributes: attrs,
	})
	require.NoError(t, err)
	require.NotNil(t, created)

	// 断言 CustomAttributes 已写入模型（非 nil，且包含正确键值）
	require.NotNil(t, created.CustomAttributes)
	var got map[string]string
	require.NoError(t, json.Unmarshal(created.CustomAttributes, &got))
	assert.Equal(t, "张三", got["维护者"])
	assert.Equal(t, "infra", got["team"])
}

// TestCreateInstance_CustomAttributes_NilField_Success 验证字段缺失（nil）时，
// CustomAttributes 存储为 NULL（nil），操作仍然成功。
func TestCreateInstance_CustomAttributes_NilField_Success(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "s2").Return(&model.Space{SpaceID: "s2"}, nil).Once()
	tplS.On("GetByTemplateID", mock.Anything, "t2").Return(publishedTemplate("t2"), nil).Once()
	inst.On("ExistsSpaceScopedName", mock.Anything, "s2", "mysql2").Return(false, nil).Once()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s2", 1).Return(nil).Once()

	var created *model.ComponentInstance
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) {
			created = args.Get(1).(*model.ComponentInstance)
		}).Return(nil).Once()

	// 不传 CustomAttributes（nil）
	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name:       "mysql2",
		TemplateId: "t2",
		SpaceId:    "s2",
	})
	require.NoError(t, err)
	require.NotNil(t, created)
	// nil Struct → model.JSON nil（NULL 列）
	assert.Nil(t, created.CustomAttributes)
}

// TestCreateInstance_CustomAttributes_EmptyStruct_Success 验证传入空 Struct（0 条）时，
// CustomAttributes 存储为 JSON `{}`，操作仍然成功。
func TestCreateInstance_CustomAttributes_EmptyStruct_Success(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "s3").Return(&model.Space{SpaceID: "s3"}, nil).Once()
	tplS.On("GetByTemplateID", mock.Anything, "t3").Return(publishedTemplate("t3"), nil).Once()
	inst.On("ExistsSpaceScopedName", mock.Anything, "s3", "mysql3").Return(false, nil).Once()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s3", 1).Return(nil).Once()

	var created *model.ComponentInstance
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) {
			created = args.Get(1).(*model.ComponentInstance)
		}).Return(nil).Once()

	// 空 Struct
	emptyAttrs, err := structpb.NewStruct(map[string]any{})
	require.NoError(t, err)

	_, err = s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name:             "mysql3",
		TemplateId:       "t3",
		SpaceId:          "s3",
		CustomAttributes: emptyAttrs,
	})
	require.NoError(t, err)
	require.NotNil(t, created)
	// 空 Struct → JSON `{}`，不为 nil
	require.NotNil(t, created.CustomAttributes)
	assert.JSONEq(t, `{}`, string(created.CustomAttributes))
}

// TestCreateInstance_CustomAttributes_InvalidAttrs_RejectsAndNoCreate 验证属性非法时，
// 返回 ErrCustomAttributesInvalid，且 instanceStore.Create 一定不被调用。
func TestCreateInstance_CustomAttributes_InvalidAttrs_RejectsAndNoCreate(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "s4").Return(&model.Space{SpaceID: "s4"}, nil).Maybe()
	tplS.On("GetByTemplateID", mock.Anything, "t4").Return(publishedTemplate("t4"), nil).Maybe()
	inst.On("ExistsSpaceScopedName", mock.Anything, "s4", "mysql4").Return(false, nil).Maybe()

	// 构造 21 条属性（超过上限 20 条）
	fields := make(map[string]any, 21)
	for i := 0; i < 21; i++ {
		fields[string(rune('a'+i))] = "v"
	}
	invalidAttrs, err := structpb.NewStruct(fields)
	require.NoError(t, err)

	_, err = s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name:             "mysql4",
		TemplateId:       "t4",
		SpaceId:          "s4",
		CustomAttributes: invalidAttrs,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrCustomAttributesInvalid)

	// instanceStore.Create 一定不被调用
	inst.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

// TestCreateInstance_CustomAttributes_NonStringValue_Rejected 验证属性值为非字符串类型时，
// 返回 ErrCustomAttributesInvalid，且 instanceStore.Create 不被调用。
func TestCreateInstance_CustomAttributes_NonStringValue_Rejected(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "s5").Return(&model.Space{SpaceID: "s5"}, nil).Maybe()
	tplS.On("GetByTemplateID", mock.Anything, "t5").Return(publishedTemplate("t5"), nil).Maybe()
	inst.On("ExistsSpaceScopedName", mock.Anything, "s5", "mysql5").Return(false, nil).Maybe()

	// 数字值（非字符串）
	badAttrs, err := structpb.NewStruct(map[string]any{"port": 3306})
	require.NoError(t, err)

	_, err = s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name:             "mysql5",
		TemplateId:       "t5",
		SpaceId:          "s5",
		CustomAttributes: badAttrs,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrCustomAttributesInvalid)
	inst.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

// ─── ImportInstance 自定义属性测试 ────────────────────────────────────────────

// TestImportInstance_CustomAttributes_PersistsValidAttrs 验证导入实例时携带合法属性，
// instanceStore.Create 收到的模型 CustomAttributes 字段包含正确内容。
func TestImportInstance_CustomAttributes_PersistsValidAttrs(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "si1").Return(&model.Space{SpaceID: "si1"}, nil).Once()
	tplS.On("GetByTemplateID", mock.Anything, "ti1").Return(publishedTemplate("ti1"), nil).Once()
	inst.On("ExistsSpaceScopedName", mock.Anything, "si1", "redis1").Return(false, nil).Once()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "si1", 1).Return(nil).Once()

	var created *model.ComponentInstance
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) {
			created = args.Get(1).(*model.ComponentInstance)
		}).Return(nil).Once()

	externalInfo, err := structpb.NewStruct(map[string]any{"id": "ext-redis-1"})
	require.NoError(t, err)
	attrs, err := structpb.NewStruct(map[string]any{"环境": "生产", "owner": "alice"})
	require.NoError(t, err)

	_, err = s.ImportInstance(ctx, &pb.ImportInstanceRequest{
		Name:             "redis1",
		TemplateId:       "ti1",
		SpaceId:          "si1",
		ExternalInfo:     externalInfo,
		CustomAttributes: attrs,
	})
	require.NoError(t, err)
	require.NotNil(t, created)

	require.NotNil(t, created.CustomAttributes)
	var got map[string]string
	require.NoError(t, json.Unmarshal(created.CustomAttributes, &got))
	assert.Equal(t, "生产", got["环境"])
	assert.Equal(t, "alice", got["owner"])
}

// TestImportInstance_CustomAttributes_NilField_Success 验证导入实例时字段缺失，
// CustomAttributes 为 nil，操作成功。
func TestImportInstance_CustomAttributes_NilField_Success(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "si2").Return(&model.Space{SpaceID: "si2"}, nil).Once()
	tplS.On("GetByTemplateID", mock.Anything, "ti2").Return(publishedTemplate("ti2"), nil).Once()
	inst.On("ExistsSpaceScopedName", mock.Anything, "si2", "redis2").Return(false, nil).Once()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "si2", 1).Return(nil).Once()

	var created *model.ComponentInstance
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) {
			created = args.Get(1).(*model.ComponentInstance)
		}).Return(nil).Once()

	externalInfo, err := structpb.NewStruct(map[string]any{"id": "ext-redis-2"})
	require.NoError(t, err)

	_, err = s.ImportInstance(ctx, &pb.ImportInstanceRequest{
		Name:         "redis2",
		TemplateId:   "ti2",
		SpaceId:      "si2",
		ExternalInfo: externalInfo,
		// 不传 CustomAttributes
	})
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Nil(t, created.CustomAttributes)
}

// TestImportInstance_CustomAttributes_InvalidAttrs_RejectsAndNoCreate 验证导入实例时属性非法，
// 返回 ErrCustomAttributesInvalid，且 instanceStore.Create 不被调用。
func TestImportInstance_CustomAttributes_InvalidAttrs_RejectsAndNoCreate(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "si3").Return(&model.Space{SpaceID: "si3"}, nil).Maybe()
	tplS.On("GetByTemplateID", mock.Anything, "ti3").Return(publishedTemplate("ti3"), nil).Maybe()
	inst.On("ExistsSpaceScopedName", mock.Anything, "si3", "redis3").Return(false, nil).Maybe()

	externalInfo, err := structpb.NewStruct(map[string]any{"id": "ext-redis-3"})
	require.NoError(t, err)

	// 布尔值属性（非字符串）
	badAttrs, err := structpb.NewStruct(map[string]any{"active": true})
	require.NoError(t, err)

	_, err = s.ImportInstance(ctx, &pb.ImportInstanceRequest{
		Name:             "redis3",
		TemplateId:       "ti3",
		SpaceId:          "si3",
		ExternalInfo:     externalInfo,
		CustomAttributes: badAttrs,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrCustomAttributesInvalid)
	inst.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

// ─── UpdateInstance 自定义属性测试 ────────────────────────────────────────────
//
// 以下测试覆盖三态写入语义，以及属性更新不进 updateDesiredConfig、
// 不触发 pending/LastEdited 变更。多数测试桩使用 nil InputConfig/DesiredConfig
// 以确保 hooks 归一化路径为空操作，避免 hooks 差异干扰断言；
// TestUpdateInstance_CustomAttributesOnly_PreservesHooks 例外，专门覆盖带 hooks 的实例。

// attrUpdateInstance 构造属性更新测试的基础实例：nil InputConfig/DesiredConfig
// 使 hooks 路径不产生任何副作用。
func attrUpdateInstance(cid string, attrs model.JSON) *model.ComponentInstance {
	return &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 200},
		ComponentID:       cid,
		SpaceID:           "spc-attr",
		TemplateID:        "tpl-attr",
		ComponentType:     "mysql",
		InputConfig:       nil,
		DesiredConfig:     nil,
		HasPendingChanges: false,
		CustomAttributes:  attrs,
	}
}

// TestUpdateInstance_CustomAttributesOnly_PreservesHooks 锁定「纯属性请求绕开 hooks/配置链路」：
// 实例带 hooks 且已部署，只提交 customAttributes 时 hooks 必须原样保留，
// 且不得置 pending、不得刷新 LastEditedAt——否则仅改一条备注就会触发一次部署并丢掉 hooks。
func TestUpdateInstance_CustomAttributesOnly_PreservesHooks(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	const cfgWithHooks = `{"port":3306,"hooks":[{"name":"a","hookEvent":"afterCreate","orderIndex":0,` +
		`"templateRef":"http-hook","inputConfig":{"url":"https://example.invalid/a"},"timeoutSeconds":300}]}`
	existing := &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 210},
		ComponentID:       "cu-hooks",
		SpaceID:           "spc-attr",
		TemplateID:        "tpl-attr",
		ComponentType:     "mysql",
		InputConfig:       model.JSON(cfgWithHooks),
		DesiredConfig:     model.JSON(cfgWithHooks),
		HasPendingChanges: false,
	}
	inst.On("GetByComponentID", mock.Anything, "cu-hooks").Return(existing, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) { saved = args.Get(1).(*model.ComponentInstance) }).
		Return(nil).Once()

	newAttrs, err := structpb.NewStruct(map[string]any{"owner": "bob"})
	require.NoError(t, err)

	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:      "cu-hooks",
		CustomAttributes: newAttrs,
	})
	require.NoError(t, err)
	require.NotNil(t, saved)

	assert.Contains(t, string(saved.DesiredConfig), `"name":"a"`, "纯属性请求不得清空 hooks")
	assert.False(t, saved.HasPendingChanges, "纯属性请求不得置 pending")
	assert.Empty(t, saved.PendingChangeType)
	assert.Nil(t, saved.LastEditedAt, "纯属性请求不得刷新 LastEditedAt")

	var gotAttrs map[string]string
	require.NoError(t, json.Unmarshal(saved.CustomAttributes, &gotAttrs))
	assert.Equal(t, "bob", gotAttrs["owner"])
}

// TestUpdateInstance_CustomAttributes_OmitField_NoChange 验证字段缺失（nil）时，
// 现有属性保持不变，Update 仍被调用（基础字段可能被更新）。
func TestUpdateInstance_CustomAttributes_OmitField_NoChange(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	existing := attrUpdateInstance("cu1", model.JSON(`{"k1":"v1","k2":"v2"}`))
	inst.On("GetByComponentID", mock.Anything, "cu1").Return(existing, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) { saved = args.Get(1).(*model.ComponentInstance) }).
		Return(nil).Once()

	// 不传 CustomAttributes（nil）
	_, err := s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{ComponentId: "cu1"})
	require.NoError(t, err)
	require.NotNil(t, saved)

	// 字段缺失 → 属性不应被修改，仍为原始值
	assert.JSONEq(t, `{"k1":"v1","k2":"v2"}`, string(saved.CustomAttributes))
}

// TestUpdateInstance_CustomAttributes_FullReplace_OldKeysGone 验证非空 Struct 为全量替换：
// 原有键不在新集合中时必须消失（非 merge）。
func TestUpdateInstance_CustomAttributes_FullReplace_OldKeysGone(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	existing := attrUpdateInstance("cu2", model.JSON(`{"k1":"v1","k2":"v2"}`))
	inst.On("GetByComponentID", mock.Anything, "cu2").Return(existing, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) { saved = args.Get(1).(*model.ComponentInstance) }).
		Return(nil).Once()

	// 只传 k1，不传 k2 → 全量替换，k2 应消失
	newAttrs, err := structpb.NewStruct(map[string]any{"k1": "newV1"})
	require.NoError(t, err)

	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:      "cu2",
		CustomAttributes: newAttrs,
	})
	require.NoError(t, err)
	require.NotNil(t, saved)

	var got map[string]string
	require.NoError(t, json.Unmarshal(saved.CustomAttributes, &got))
	assert.Equal(t, "newV1", got["k1"])
	assert.NotContains(t, got, "k2", "全量替换后 k2 应被清除")
}

// TestUpdateInstance_CustomAttributes_EmptyStruct_ClearsAll 验证传入空 Struct 时，
// 全部属性被清空，stored value 为 JSON `{}`（不为 nil）。
func TestUpdateInstance_CustomAttributes_EmptyStruct_ClearsAll(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	existing := attrUpdateInstance("cu3", model.JSON(`{"k1":"v1","k2":"v2"}`))
	inst.On("GetByComponentID", mock.Anything, "cu3").Return(existing, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) { saved = args.Get(1).(*model.ComponentInstance) }).
		Return(nil).Once()

	emptyAttrs, err := structpb.NewStruct(map[string]any{})
	require.NoError(t, err)

	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:      "cu3",
		CustomAttributes: emptyAttrs,
	})
	require.NoError(t, err)
	require.NotNil(t, saved)
	require.NotNil(t, saved.CustomAttributes, "空 Struct 应写入 `{}` 而非 nil")
	assert.JSONEq(t, `{}`, string(saved.CustomAttributes))
}

// TestUpdateInstance_CustomAttributes_RemoveOneKey 验证两键集合中只保留一键的场景：
// 全量替换后仅剩余目标键，另一键消失。
func TestUpdateInstance_CustomAttributes_RemoveOneKey(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	existing := attrUpdateInstance("cu4", model.JSON(`{"owner":"alice","team":"infra"}`))
	inst.On("GetByComponentID", mock.Anything, "cu4").Return(existing, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) { saved = args.Get(1).(*model.ComponentInstance) }).
		Return(nil).Once()

	// 仅保留 owner，team 不传
	newAttrs, err := structpb.NewStruct(map[string]any{"owner": "alice"})
	require.NoError(t, err)

	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:      "cu4",
		CustomAttributes: newAttrs,
	})
	require.NoError(t, err)
	require.NotNil(t, saved)

	var got map[string]string
	require.NoError(t, json.Unmarshal(saved.CustomAttributes, &got))
	assert.Equal(t, "alice", got["owner"])
	assert.NotContains(t, got, "team", "team 键应被删除")
}

// TestUpdateInstance_CustomAttributes_EmptyStringValue 验证属性值设置为空字符串时，
// 键依然保留，值为 ""（区别于 nil/缺失语义）。
func TestUpdateInstance_CustomAttributes_EmptyStringValue(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	existing := attrUpdateInstance("cu5", model.JSON(`{"k1":"old"}`))
	inst.On("GetByComponentID", mock.Anything, "cu5").Return(existing, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) { saved = args.Get(1).(*model.ComponentInstance) }).
		Return(nil).Once()

	newAttrs, err := structpb.NewStruct(map[string]any{"k1": ""})
	require.NoError(t, err)

	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:      "cu5",
		CustomAttributes: newAttrs,
	})
	require.NoError(t, err)
	require.NotNil(t, saved)

	var got map[string]string
	require.NoError(t, json.Unmarshal(saved.CustomAttributes, &got))
	assert.Contains(t, got, "k1", "空字符串值时 k1 键应保留")
	assert.Equal(t, "", got["k1"])
}

// TestUpdateInstance_CustomAttributes_NoPendingChanges 验证仅改属性时：
//   - HasPendingChanges 保持 false
//   - PendingChangeType 不变
//   - LastEditedAt/LastEditedBy 不更新
//   - 属性本身被正确写入
func TestUpdateInstance_CustomAttributes_NoPendingChanges(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	// 使用 nil attrs 以确保 "属性已写入" 断言在 RED 阶段失败
	existing := attrUpdateInstance("cu6", nil)
	existing.HasPendingChanges = false
	existing.PendingChangeType = ""
	existing.LastEditedAt = nil
	existing.LastEditedBy = ""

	inst.On("GetByComponentID", mock.Anything, "cu6").Return(existing, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) { saved = args.Get(1).(*model.ComponentInstance) }).
		Return(nil).Once()

	newAttrs, err := structpb.NewStruct(map[string]any{"owner": "bob"})
	require.NoError(t, err)

	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:      "cu6",
		CustomAttributes: newAttrs,
	})
	require.NoError(t, err)
	require.NotNil(t, saved)

	// 属性已写入（RED 阶段此断言失败，因为 updateInstance 未处理 CustomAttributes）
	require.NotNil(t, saved.CustomAttributes)
	var gotAttrs map[string]string
	require.NoError(t, json.Unmarshal(saved.CustomAttributes, &gotAttrs))
	assert.Equal(t, "bob", gotAttrs["owner"])

	// pending 相关字段不变：属性更新不触发 pending
	assert.False(t, saved.HasPendingChanges)
	assert.Empty(t, saved.PendingChangeType)
	assert.Nil(t, saved.LastEditedAt)
	assert.Empty(t, saved.LastEditedBy)
}

// TestUpdateInstance_CustomAttributes_CommittedNoInputSchema_Success 验证已部署
// （create_committed=true）且模板无 InputSchema 的实例仅改属性时：
// 不触发 FailedPrecondition，属性被正确写入。
func TestUpdateInstance_CustomAttributes_CommittedNoInputSchema_Success(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	// 不挂载 templateStore：属性更新路径不需要查模板
	s := NewService(WithInstanceStore(inst))

	// DesiredConfig == InputConfig：使 normalizeComponentHooks 路径的 hasConfigChanged 返回 false，
	// 不产生额外 pending，测试焦点单纯在 committed 实例能否成功写入属性。
	existing := &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 201},
		ComponentID:       "cu7",
		SpaceID:           "spc-attr",
		TemplateID:        "tpl-committed",
		ComponentType:     "mysql",
		InputConfig:       model.JSON(`{"port":3306}`),
		DesiredConfig:     model.JSON(`{"port":3306}`),
		HasPendingChanges: false,
		Metadata:          model.JSON(`{"retry_control":{"create_committed":true}}`),
		CustomAttributes:  model.JSON(`{"old":"val"}`),
	}
	inst.On("GetByComponentID", mock.Anything, "cu7").Return(existing, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) { saved = args.Get(1).(*model.ComponentInstance) }).
		Return(nil).Once()

	newAttrs, err := structpb.NewStruct(map[string]any{"env": "prod"})
	require.NoError(t, err)

	// 只改属性，不传 InputConfig → 不走 updateDesiredConfig，不触发 FailedPrecondition
	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:      "cu7",
		CustomAttributes: newAttrs,
	})
	require.NoError(t, err, "committed 实例仅改属性不应返回 FailedPrecondition")
	require.NotNil(t, saved)

	var got map[string]string
	require.NoError(t, json.Unmarshal(saved.CustomAttributes, &got))
	assert.Equal(t, "prod", got["env"], "新属性应写入")
	assert.NotContains(t, got, "old", "旧属性应被全量替换")
}

// TestUpdateInstance_CustomAttributes_SimultaneousInput_PendingMatchesInputOnly
// 验证同时改 InputConfig 与 CustomAttributes 时，pending 行为与仅改 InputConfig 完全一致
// （属性写入不额外影响 HasPendingChanges/PendingChangeType）。
func TestUpdateInstance_CustomAttributes_SimultaneousInput_PendingMatchesInputOnly(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst))

	// 对照组：只改 input
	existingControl := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 202},
		ComponentID:   "cu8-ctrl",
		TemplateID:    "tpl-sim",
		ComponentType: "mysql",
		InputConfig:   model.JSON(`{"k":1}`),
	}
	// 实验组：同时改 input 和属性
	existingTest := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 203},
		ComponentID:   "cu8-test",
		TemplateID:    "tpl-sim",
		ComponentType: "mysql",
		InputConfig:   model.JSON(`{"k":1}`),
	}

	tplNoSchema := publishedTemplate("tpl-sim")
	tplNoSchema.InputSchema = nil
	tplS.On("GetByTemplateID", mock.Anything, "tpl-sim").Return(tplNoSchema, nil)

	inst.On("GetByComponentID", mock.Anything, "cu8-ctrl").Return(existingControl, nil)
	inst.On("GetByComponentID", mock.Anything, "cu8-test").Return(existingTest, nil)

	var savedCtrl, savedTest *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.MatchedBy(func(i *model.ComponentInstance) bool {
		return i.ComponentID == "cu8-ctrl"
	})).Run(func(args mock.Arguments) { savedCtrl = args.Get(1).(*model.ComponentInstance) }).Return(nil)
	inst.On("Update", mock.Anything, mock.MatchedBy(func(i *model.ComponentInstance) bool {
		return i.ComponentID == "cu8-test"
	})).Run(func(args mock.Arguments) { savedTest = args.Get(1).(*model.ComponentInstance) }).Return(nil)

	cfg, err := structpb.NewStruct(map[string]any{"k": float64(2)})
	require.NoError(t, err)
	attrs, err := structpb.NewStruct(map[string]any{"env": "dev"})
	require.NoError(t, err)

	// 对照组：只改 input
	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "cu8-ctrl",
		InputConfig: cfg,
	})
	require.NoError(t, err)

	// 实验组：同时改 input 和属性
	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:      "cu8-test",
		InputConfig:      cfg,
		CustomAttributes: attrs,
	})
	require.NoError(t, err)

	require.NotNil(t, savedCtrl)
	require.NotNil(t, savedTest)

	// pending 行为应与对照组完全一致
	assert.Equal(t, savedCtrl.HasPendingChanges, savedTest.HasPendingChanges)
	assert.Equal(t, savedCtrl.PendingChangeType, savedTest.PendingChangeType)

	// 属性被正确写入实验组（RED 阶段此断言失败）
	require.NotNil(t, savedTest.CustomAttributes)
	var gotAttrs map[string]string
	require.NoError(t, json.Unmarshal(savedTest.CustomAttributes, &gotAttrs))
	assert.Equal(t, "dev", gotAttrs["env"])
}

// TestUpdateInstance_CustomAttributes_ViewerRejected 验证只读权限主体被拒绝：
// 返回 PermissionDenied，Update 不被调用，属性不变。
func TestUpdateInstance_CustomAttributes_ViewerRejected(t *testing.T) {
	inst := new(mockInstanceStore)
	az := &recordingAuthorizer{allowed: map[string]bool{
		"viewer|spc-attr|component:read": true,
		// 无 component:update → 被拒绝
	}}
	s := NewService(WithInstanceStore(inst), WithAuthorizer(az))

	existing := attrUpdateInstance("cu9", model.JSON(`{"k":"v"}`))
	inst.On("GetByComponentID", mock.Anything, "cu9").Return(existing, nil)

	newAttrs, err := structpb.NewStruct(map[string]any{"k": "changed"})
	require.NoError(t, err)

	ctx := withUser(context.Background(), "viewer")
	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:      "cu9",
		CustomAttributes: newAttrs,
	})

	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.PermissionDenied, st.Code())

	// Update 不应被调用，属性不变
	inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestUpdateInstance_CustomAttributes_InvalidAttrs_RejectsAndNoUpdate(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	existing := attrUpdateInstance("cu-invalid", model.JSON(`{"k":"v"}`))
	inst.On("GetByComponentID", mock.Anything, "cu-invalid").Return(existing, nil)

	fields := make(map[string]any, 21)
	for i := 0; i < 21; i++ {
		fields[string(rune('a'+i))] = "v"
	}
	invalidAttrs, err := structpb.NewStruct(fields)
	require.NoError(t, err)

	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:      "cu-invalid",
		CustomAttributes: invalidAttrs,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrCustomAttributesInvalid)
	inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

// ─── 读取路径：GetInstance / ListInstances 返回属性 ─────────────────────────

// TestGetInstance_CustomAttributes_ReturnsAttrs 验证 GetInstance 返回的 proto
// 中 CustomAttributes 字段包含实例存储的属性数据（读取路径端到端）。
func TestGetInstance_CustomAttributes_ReturnsAttrs(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	attrsJSON, err := json.Marshal(map[string]string{"维护者": "张三", "team": "infra"})
	require.NoError(t, err)

	stored := &model.ComponentInstance{
		BaseModel:        model.BaseModel{ID: 1},
		ComponentID:      "cr1",
		Name:             "mysql1",
		SpaceID:          "sp1",
		CustomAttributes: model.JSON(attrsJSON),
	}
	inst.On("GetByComponentID", mock.Anything, "cr1").Return(stored, nil).Once()

	resp, err := s.GetInstance(ctx, &pb.GetInstanceRequest{ComponentId: "cr1"})
	require.NoError(t, err)
	require.NotNil(t, resp.GetInstance())

	// proto 中 CustomAttributes 必须非 nil 且包含正确键值
	got := resp.GetInstance().GetCustomAttributes()
	require.NotNil(t, got, "GetInstance 响应中 CustomAttributes 不应为 nil")
	assert.Equal(t, "张三", got.Fields["维护者"].GetStringValue())
	assert.Equal(t, "infra", got.Fields["team"].GetStringValue())
}

// TestGetInstance_CustomAttributes_NullColumn_ReturnsNil 验证 GetInstance 返回时，
// 若实例 CustomAttributes 列为 NULL，proto 中该字段为 nil（不得构造空对象）。
func TestGetInstance_CustomAttributes_NullColumn_ReturnsNil(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	stored := &model.ComponentInstance{
		BaseModel:        model.BaseModel{ID: 2},
		ComponentID:      "cr2",
		Name:             "redis1",
		SpaceID:          "sp1",
		CustomAttributes: nil, // NULL 列
	}
	inst.On("GetByComponentID", mock.Anything, "cr2").Return(stored, nil).Once()

	resp, err := s.GetInstance(ctx, &pb.GetInstanceRequest{ComponentId: "cr2"})
	require.NoError(t, err)
	require.NotNil(t, resp.GetInstance())
	assert.Nil(t, resp.GetInstance().GetCustomAttributes(),
		"NULL 列应在 proto 中保持 nil，不得构造空 Struct")
}

// TestListInstances_CustomAttributes_ReturnedInList 验证 ListInstances 返回的每个实例
// 均包含其 CustomAttributes 数据，不得在列表路径中剥离该字段。
// 这是画布编辑器与只读详情的共用读取路径。
func TestListInstances_CustomAttributes_ReturnedInList(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithInstanceStore(inst), WithSpaceStore(sp))

	attrsJSON, err := json.Marshal(map[string]string{"env": "prod"})
	require.NoError(t, err)

	sp.On("GetBySpaceID", mock.Anything, "sl1").Return(&model.Space{SpaceID: "sl1"}, nil).Once()
	inst.On("ListBySpace", mock.Anything, "sl1", mock.Anything).Return(
		[]*model.ComponentInstance{
			{
				BaseModel:        model.BaseModel{ID: 3},
				ComponentID:      "cl1",
				Name:             "app1",
				SpaceID:          "sl1",
				CustomAttributes: model.JSON(attrsJSON),
			},
		},
		int64(1),
		nil,
	).Once()

	resp, err := s.ListInstances(ctx, &pb.ListInstancesRequest{
		SpaceId: "sl1",
	})
	require.NoError(t, err)
	require.Len(t, resp.GetInstances(), 1)

	// 列表中的实例必须包含 CustomAttributes，不得被剥离
	got := resp.GetInstances()[0].GetCustomAttributes()
	require.NotNil(t, got, "ListInstances 响应中不应剥离 CustomAttributes 字段")
	assert.Equal(t, "prod", got.Fields["env"].GetStringValue())
}
