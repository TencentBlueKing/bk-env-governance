// Package variable provides package functionality.
package variable

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "github.com/Tencent/bk-env-governance/api/proto/variable"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	storevar "github.com/Tencent/bk-env-governance/pkg/store/variable"
)

func newTestHandler() (*Handler, *MockVariableStore, *MockVariableHistoryStore) {
	ms := new(MockVariableStore)
	mh := new(MockVariableHistoryStore)
	enc := crypto.NewSimpleEncryption()
	return NewHandler(ms, mh, enc), ms, mh
}

func TestHandler_CreateVariable_Success(t *testing.T) {
	t.Parallel()
	h, ms, mh := newTestHandler()
	ctx := context.Background()

	ms.On("Exists", mock.Anything, "s1", "space", "", "K").Return(false, nil)
	ms.On("Create", mock.Anything, mock.AnythingOfType("*model.Variable")).Return(nil)
	mh.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	var rsp pb.CreateVariableResponse
	err := h.CreateVariable(ctx, &pb.CreateVariableRequest{
		SpaceId: "s1", Scope: "space", Key: "K", Value: "v", Type: "plain",
	}, &rsp)

	require.NoError(t, err)
	assert.Equal(t, "K", rsp.Variable.Key)
	ms.AssertExpectations(t)
}

func TestHandler_CreateVariable_ServiceError(t *testing.T) {
	t.Parallel()
	h, ms, _ := newTestHandler()
	ctx := context.Background()

	ms.On("Exists", mock.Anything, "s1", "space", "", "K").Return(true, nil)

	var rsp pb.CreateVariableResponse
	err := h.CreateVariable(ctx, &pb.CreateVariableRequest{
		SpaceId: "s1", Scope: "space", Key: "K", Value: "v", Type: "plain",
	}, &rsp)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrVariableKeyExists)
}

func TestHandler_GetVariable_Update_Delete_List(t *testing.T) {
	t.Parallel()
	h, ms, mh := newTestHandler()
	ctx := context.Background()

	v := &model.Variable{SpaceID: "s1", Scope: "space", Key: "K", Value: "old", Type: "plain", Version: 1}
	v.ID = 10
	ms.On("Get", mock.Anything, uint64(10)).Return(v, nil).Times(3)

	var getRsp pb.GetVariableResponse
	require.NoError(t, h.GetVariable(ctx, &pb.GetVariableRequest{SpaceId: "s1", VariableId: "10"}, &getRsp))
	assert.Equal(t, "K", getRsp.Variable.Key)

	ms.On("Update", mock.Anything, mock.MatchedBy(func(x *model.Variable) bool { return x.Value == "new" })).Return(nil)
	mh.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil).Times(2)

	var updRsp pb.UpdateVariableResponse
	require.NoError(t, h.UpdateVariable(ctx, &pb.UpdateVariableRequest{
		SpaceId: "s1", VariableId: "10", Value: "new",
	}, &updRsp))

	ms.On("Delete", mock.Anything, uint64(10)).Return(nil)

	var empty emptypb.Empty
	require.NoError(t, h.DeleteVariable(ctx, &pb.DeleteVariableRequest{SpaceId: "s1", VariableId: "10"}, &empty))

	ms.On("ListBySpace", mock.Anything, "s1", mock.Anything).
		Return([]*model.Variable{{Key: "A"}}, int64(1), nil)

	var listRsp pb.ListVariablesResponse
	require.NoError(t, h.ListVariables(ctx, &pb.ListVariablesRequest{SpaceId: "s1"}, &listRsp))
	assert.Len(t, listRsp.Variables, 1)
}

func TestHandler_BatchCreate_BatchUpdate_BatchDelete(t *testing.T) {
	t.Parallel()
	h, ms, mh := newTestHandler()
	ctx := context.Background()

	ms.On("Exists", mock.Anything, "s1", "space", "", "A").Return(false, nil)
	ms.On("Exists", mock.Anything, "s1", "space", "", "B").Return(false, nil)
	ms.On("Create", mock.Anything, mock.AnythingOfType("*model.Variable")).Return(nil).Twice()
	mh.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil).Twice()

	var batchCreateRsp pb.BatchCreateVariablesResponse
	require.NoError(t, h.BatchCreateVariables(ctx, &pb.BatchCreateVariablesRequest{
		SpaceId: "s1", Scope: "space",
		Variables: []*pb.CreateVariableItem{
			{Key: "A", Value: "1", Type: "plain"},
			{Key: "B", Value: "2", Type: "plain"},
		},
	}, &batchCreateRsp))
	assert.Equal(t, int32(2), batchCreateRsp.SuccessCount)

	upd := &model.Variable{SpaceID: "s1", Key: "A", Value: "x", Type: "plain", Version: 1}
	upd.ID = 1
	ms.On("Get", mock.Anything, uint64(1)).Return(upd, nil)
	ms.On("Update", mock.Anything, mock.Anything).Return(nil)
	mh.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	var batchUpdRsp pb.BatchUpdateVariablesResponse
	require.NoError(t, h.BatchUpdateVariables(ctx, &pb.BatchUpdateVariablesRequest{
		SpaceId: "s1",
		Variables: []*pb.UpdateVariableItem{
			{VariableId: "1", Value: "nv"},
		},
	}, &batchUpdRsp))
	assert.Equal(t, int32(1), batchUpdRsp.SuccessCount)

	delV := &model.Variable{SpaceID: "s1", Key: "A", Version: 2}
	delV.ID = 1
	ms.On("Get", mock.Anything, uint64(1)).Return(delV, nil)
	ms.On("Delete", mock.Anything, uint64(1)).Return(nil)
	mh.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	var batchDelRsp pb.BatchDeleteVariablesResponse
	require.NoError(t, h.BatchDeleteVariables(ctx, &pb.BatchDeleteVariablesRequest{
		SpaceId:     "s1",
		VariableIds: []string{"1"},
	}, &batchDelRsp))
	assert.Equal(t, int32(1), batchDelRsp.SuccessCount)
}

func TestHandler_Resolve_Render_Validate_Export_Import(t *testing.T) {
	t.Parallel()
	h, ms, mh := newTestHandler()
	ctx := context.Background()

	ms.On("ListSpaceVariables", mock.Anything, "s1").Return([]*model.Variable{
		{Key: "H", Value: "h", Type: "plain"},
	}, nil).Maybe()

	var resRsp pb.ResolveVariablesResponse
	require.NoError(t, h.ResolveVariables(ctx, &pb.ResolveVariablesRequest{SpaceId: "s1"}, &resRsp))

	var renRsp pb.RenderTemplateResponse
	require.NoError(t, h.RenderTemplate(ctx, &pb.RenderTemplateRequest{
		SpaceId: "s1", Template: "{{ .H }}",
	}, &renRsp))
	assert.Equal(t, "h", renRsp.Rendered)

	var valRsp pb.ValidateVariableResponse
	require.NoError(t, h.ValidateVariable(ctx, &pb.ValidateVariableRequest{
		Value:      "ok",
		Validation: &pb.VariableValidation{Required: true},
	}, &valRsp))
	assert.True(t, valRsp.Valid)

	ms.On("ListBySpace", mock.Anything, "s1", mock.Anything).Return([]*model.Variable{
		{Key: "E", Value: "v", Type: "plain"},
	}, int64(1), nil)

	var expRsp pb.ExportVariablesResponse
	require.NoError(t, h.ExportVariables(ctx, &pb.ExportVariablesRequest{
		SpaceId: "s1", Format: "yaml",
	}, &expRsp))
	assert.Equal(t, "yaml", expRsp.Format)

	ms.On("GetByKey", mock.Anything, "s1", "space", "", "NEWZ").Return(nil, nil)
	ms.On("Create", mock.Anything, mock.AnythingOfType("*model.Variable")).Return(nil)
	mh.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	var impRsp pb.ImportVariablesResponse
	require.NoError(t, h.ImportVariables(ctx, &pb.ImportVariablesRequest{
		SpaceId: "s1", Scope: "space", Format: "json",
		Content:          `{"variables":[{"key":"NEWZ","value":"z","type":"plain"}]}`,
		ConflictStrategy: "skip",
	}, &impRsp))
	assert.Equal(t, int32(1), impRsp.CreatedCount)
}

func TestHandler_History_Rollback_Secret_Rotate(t *testing.T) {
	t.Parallel()
	ms := new(MockVariableStore)
	mh := new(MockVariableHistoryStore)
	enc := crypto.NewSimpleEncryption()
	h := NewHandler(ms, mh, enc)
	ctx := context.Background()

	v := &model.Variable{SpaceID: "s1", Key: "S", Version: 2}
	v.ID = 5
	ms.On("Get", mock.Anything, uint64(5)).Return(v, nil).Once()
	mh.On("ListByVariable", mock.Anything, uint64(5), mock.Anything).
		Return([]*model.VariableHistory{{Version: 1, Key: "S"}}, int64(1), nil)

	var histRsp pb.GetVariableHistoryResponse
	require.NoError(t, h.GetVariableHistory(ctx, &pb.GetVariableHistoryRequest{
		SpaceId: "s1", VariableId: "5",
	}, &histRsp))
	assert.Len(t, histRsp.Records, 1)

	cur := &model.Variable{SpaceID: "s1", Key: "S", Value: "cur", Type: "plain", Version: 3}
	cur.ID = 5
	hist := &model.VariableHistory{VariableID: 5, Version: 1, Key: "S", Value: "old", Type: "plain"}
	ms.On("Get", mock.Anything, uint64(5)).Return(cur, nil).Once()
	mh.On("GetVersion", mock.Anything, uint64(5), 1).Return(hist, nil)
	ms.On("Update", mock.Anything, mock.Anything).Return(nil)
	mh.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	var rbRsp pb.RollbackVariableResponse
	require.NoError(t, h.RollbackVariable(ctx, &pb.RollbackVariableRequest{
		SpaceId: "s1", VariableId: "5", TargetVersion: 1,
	}, &rbRsp))

	ct, kid, _ := enc.Encrypt("topsecret")
	sec := &model.Variable{
		SpaceID: "s1", Key: "SEC", Value: ct, Type: model.VariableTypeSecret,
		IsEncrypted: true, EncryptionKeyID: kid,
	}
	sec.ID = 9
	ms.On("Get", mock.Anything, uint64(9)).Return(sec, nil).Once()

	var secRsp pb.GetSecretValueResponse
	require.NoError(t, h.GetSecretValue(ctx, &pb.GetSecretValueRequest{
		SpaceId: "s1", VariableId: "9", Purpose: "audit",
	}, &secRsp))
	assert.Equal(t, "topsecret", secRsp.Value)

	encVar := &model.Variable{
		SpaceID: "s1", Key: "E", Value: ct, Type: model.VariableTypeSecret,
		IsEncrypted: true, EncryptionKeyID: kid,
	}
	encVar.ID = 11
	plain := &model.Variable{SpaceID: "s1", Key: "P", Value: "pv", Type: "plain"}
	plain.ID = 12
	ms.On("ListBySpace", mock.Anything, "s1", (*storevar.ListOptions)(nil)).
		Return([]*model.Variable{plain, encVar}, int64(2), nil)
	ms.On("Update", mock.Anything, mock.MatchedBy(func(x *model.Variable) bool {
		return x.ID == 11 && x.IsEncrypted
	})).Return(nil)

	var rotRsp pb.RotateEncryptionKeyResponse
	require.NoError(t, h.RotateEncryptionKey(ctx, &pb.RotateEncryptionKeyRequest{SpaceId: "s1"}, &rotRsp))
	assert.GreaterOrEqual(t, rotRsp.RotatedCount, int32(1))
}
