// Package variable provides package functionality.
package variable

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/variable"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	storevar "github.com/Tencent/bk-env-governance/pkg/store/variable"
)

// --- converter + errors ---

func TestConvertResolvedVariable_MaskAndPlain(t *testing.T) {
	t.Parallel()
	r1 := ConvertResolvedVariable("K", "secret", "secret", "space", "", false, true, true)
	require.NotNil(t, r1)
	assert.Equal(t, crypto.MaskSecret("secret"), r1.Value)

	r2 := ConvertResolvedVariable("K", "v", "plain", "space", "", false, false, true)
	assert.Equal(t, "v", r2.Value)
}

func TestConvertModelToProto_Nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, ConvertModelToProto(nil, true))
}

func TestConvertValidationToProto_Nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, ConvertValidationToProto(nil))
}

func TestConvertHistoryToProto_Nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, ConvertHistoryToProto(nil, true))
}

func TestConvertValidationFromProto_Nil(t *testing.T) {
	t.Parallel()
	v := ConvertValidationFromProto(nil)
	assert.False(t, v.Required)
}

func TestErrorCode(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "", ErrorCode(nil))
	assert.Equal(t, "VAR-VAL-001", ErrorCode(ErrValidationFailed))
	assert.Equal(t, "VAR-INT-001", ErrorCode(errors.New("no code here")))
}

func TestParseID_Invalid(t *testing.T) {
	t.Parallel()
	_, err := ParseID("abc")
	assert.Error(t, err)
	_, err = ParseID("0")
	assert.Error(t, err)
}

// --- importer ---

func TestImporter_Export_Parse_DetermineFormat(t *testing.T) {
	t.Parallel()
	imp := NewImporter()
	enc := crypto.NewSimpleEncryption()
	ct, kid, _ := enc.Encrypt("x")

	vars := []*model.Variable{
		{Key: "P", Value: "a b", Type: model.VariableTypePlain, Description: "d"},
		{Key: "S", Value: ct, Type: model.VariableTypeSecret, IsEncrypted: true, EncryptionKeyID: kid},
	}
	vars[0].ID = 1
	vars[1].ID = 2

	outYAML, err := imp.Export(vars, FormatYAML, false)
	require.NoError(t, err)
	assert.Contains(t, outYAML, "variables:")

	outEnv, err := imp.Export(vars, FormatEnv, false)
	require.NoError(t, err)
	assert.Contains(t, outEnv, "P=")
	assert.Contains(t, outEnv, "secret")

	_, err = imp.Export(vars, ImportFormat("unknown"), false)
	require.NoError(t, err)

	parsed, err := imp.ParseImport(`{"variables":[{"key":"K","value":"v","type":"plain"}]}`, FormatJSON)
	require.NoError(t, err)
	assert.Len(t, parsed, 1)

	yamlContent := "variables:\n  - key: YK\n    value: yv\n    type: plain\n"
	parsedY, err := imp.ParseImport(yamlContent, FormatYAML)
	require.NoError(t, err)
	require.NotEmpty(t, parsedY)

	envContent := "# c\nFOO=bar\nQUOTED=\"x y\"\n"
	parsedE, err := imp.ParseImport(envContent, FormatEnv)
	require.NoError(t, err)
	assert.True(t, len(parsedE) >= 1)

	assert.Equal(t, FormatJSON, DetermineFormat(`{"a":1}`))
	assert.Equal(t, FormatJSON, DetermineFormat(`[]`))
	assert.Equal(t, FormatYAML, DetermineFormat("variables:\n  x: y"))
	assert.Equal(t, FormatYAML, DetermineFormat("k:\n  v: 1"))
	assert.Equal(t, FormatEnv, DetermineFormat("KEY=val"))
}

func TestImporter_ParseJSON_Error(t *testing.T) {
	t.Parallel()
	imp := NewImporter()
	_, err := imp.ParseImport(`{`, FormatJSON)
	assert.Error(t, err)
}

// --- renderer ---

func TestRenderer_RenderWithoutMasking(t *testing.T) {
	t.Parallel()
	r := NewRenderer()
	res, err := r.RenderWithoutMasking("{{ .A }}", map[string]string{"A": "1"}, map[string]string{"B": "2"})
	require.NoError(t, err)
	assert.Equal(t, "1", res.Rendered)
}

func TestRenderer_Render_EncryptedKeyMaskingInOutput(t *testing.T) {
	t.Parallel()
	r := NewRenderer()
	encVal := "real-secret-123"
	vars := map[string]string{"SEC": encVal}
	encKeys := map[string]bool{"SEC": true}
	res, err := r.Render("x={{ .SEC }}", vars, nil, encKeys)
	require.NoError(t, err)
	assert.Contains(t, res.Rendered, crypto.MaskSecret(encVal))
	assert.NotContains(t, res.Rendered, encVal)
}

// --- resolver ---

func TestResolver_ListSpaceVariables_Error(t *testing.T) {
	t.Parallel()
	ms := new(MockVariableStore)
	ms.On("ListSpaceVariables", mock.Anything, "s").Return(nil, errors.New("db"))
	r := NewResolver(ms, crypto.NewSimpleEncryption())
	_, err := r.ResolveVariables(context.Background(), "s", "", "", nil, true)
	assert.Error(t, err)
}

func TestResolver_ListEnvironmentVariables_Error(t *testing.T) {
	t.Parallel()
	ms := new(MockVariableStore)
	ms.On("ListSpaceVariables", mock.Anything, "s").Return([]*model.Variable{}, nil)
	ms.On("ListEnvironmentVariables", mock.Anything, "s", "e").Return(nil, errors.New("db"))
	r := NewResolver(ms, crypto.NewSimpleEncryption())
	_, err := r.ResolveVariables(context.Background(), "s", "e", "", nil, true)
	assert.Error(t, err)
}

func TestResolver_ListComponentVariables_Error(t *testing.T) {
	t.Parallel()
	ms := new(MockVariableStore)
	ms.On("ListSpaceVariables", mock.Anything, "s").Return([]*model.Variable{}, nil)
	ms.On("ListEnvironmentVariables", mock.Anything, "s", "e").Return([]*model.Variable{}, nil)
	ms.On("ListComponentVariables", mock.Anything, "s", "c").Return(nil, errors.New("db"))
	r := NewResolver(ms, crypto.NewSimpleEncryption())
	_, err := r.ResolveVariables(context.Background(), "s", "e", "c", nil, true)
	assert.Error(t, err)
}

type decryptAlwaysFails struct {
	ok crypto.EncryptionService
}

func (d *decryptAlwaysFails) Encrypt(p string) (string, string, error) { return d.ok.Encrypt(p) }
func (d *decryptAlwaysFails) Decrypt(string, string) (string, error) {
	return "", errors.New("decrypt failed")
}
func (d *decryptAlwaysFails) GetCurrentKeyID() string    { return d.ok.GetCurrentKeyID() }
func (d *decryptAlwaysFails) RotateKey() (string, error) { return d.ok.RotateKey() }
func (d *decryptAlwaysFails) Algorithm() string          { return d.ok.Algorithm() }

type encryptAlwaysFails struct{}

func (encryptAlwaysFails) Encrypt(string) (string, string, error) {
	return "", "", errors.New("encrypt failed")
}
func (encryptAlwaysFails) Decrypt(string, string) (string, error) { return "", errors.New("no") }
func (encryptAlwaysFails) GetCurrentKeyID() string                { return "k" }
func (encryptAlwaysFails) RotateKey() (string, error)             { return "k", nil }
func (encryptAlwaysFails) Algorithm() string                      { return "simple" }

func TestResolver_GetValue_DecryptFails_ReturnsMasked(t *testing.T) {
	t.Parallel()
	inner := crypto.NewSimpleEncryption()
	ct, kid, _ := inner.Encrypt("plain")
	ms := new(MockVariableStore)
	ms.On("ListSpaceVariables", mock.Anything, "s").Return([]*model.Variable{
		{Key: "K", Value: ct, Type: model.VariableTypeSecret, IsEncrypted: true, EncryptionKeyID: kid},
	}, nil)
	r := NewResolver(ms, &decryptAlwaysFails{ok: inner})
	res, err := r.ResolveVariables(context.Background(), "s", "", "", nil, true)
	require.NoError(t, err)
	assert.Equal(t, crypto.MaskSecret(ct), res["K"].Value)
}

func TestResolver_GetValue_NilEncryption_ReturnsRawCipher(t *testing.T) {
	t.Parallel()
	ms := new(MockVariableStore)
	ms.On("ListSpaceVariables", mock.Anything, "s").Return([]*model.Variable{
		{Key: "K", Value: "cipherblob", IsEncrypted: true, EncryptionKeyID: "kid"},
	}, nil)
	r := NewResolver(ms, nil)
	res, err := r.ResolveVariables(context.Background(), "s", "", "", nil, true)
	require.NoError(t, err)
	assert.Equal(t, "cipherblob", res["K"].Value)
}

// --- validator (exhaustive branches) ---

func TestValidateCreateRequest_Errors(t *testing.T) {
	t.Parallel()
	assert.Error(t, ValidateCreateRequest(&pb.CreateVariableRequest{Scope: "space", Key: "k", Type: "plain"}))
	assert.Error(t, ValidateCreateRequest(&pb.CreateVariableRequest{SpaceId: "s", Key: "k", Type: "plain"}))
	assert.Error(t, ValidateCreateRequest(&pb.CreateVariableRequest{SpaceId: "s", Scope: "bad", Key: "k", Type: "plain"}))
	assert.Error(t, ValidateCreateRequest(&pb.CreateVariableRequest{
		SpaceId: "s", Scope: "environment", Key: "k", Type: "plain",
	}))
	assert.Error(t, ValidateCreateRequest(&pb.CreateVariableRequest{SpaceId: "s", Scope: "space", Key: "", Type: "plain"}))
	assert.Error(t, ValidateCreateRequest(&pb.CreateVariableRequest{SpaceId: "s", Scope: "space", Key: "k", Type: ""}))
	assert.Error(t, ValidateCreateRequest(&pb.CreateVariableRequest{
		SpaceId: "s", Scope: "space", Key: "k", Type: "badtype",
	}))
}

func TestValidateUpdateRequest_Errors(t *testing.T) {
	t.Parallel()
	assert.Error(t, ValidateUpdateRequest(&pb.UpdateVariableRequest{VariableId: "1"}))
	assert.Error(t, ValidateUpdateRequest(&pb.UpdateVariableRequest{SpaceId: "s"}))
}

func TestValidateResolveRenderExportImportHistoryRollbackSecret_Errors(t *testing.T) {
	t.Parallel()
	assert.Error(t, ValidateResolveRequest(&pb.ResolveVariablesRequest{}))
	assert.Error(t, ValidateRenderRequest(&pb.RenderTemplateRequest{SpaceId: "s"}))
	assert.Error(t, ValidateRenderRequest(&pb.RenderTemplateRequest{Template: "t"}))
	assert.Error(t, ValidateExportRequest(&pb.ExportVariablesRequest{}))
	assert.Error(t, ValidateExportRequest(&pb.ExportVariablesRequest{SpaceId: "s", Format: "xml"}))
	assert.Error(t, ValidateImportRequest(&pb.ImportVariablesRequest{}))
	assert.Error(t, ValidateImportRequest(&pb.ImportVariablesRequest{SpaceId: "s"}))
	assert.Error(t, ValidateImportRequest(&pb.ImportVariablesRequest{SpaceId: "s", Scope: "x", Content: "{}"}))
	assert.Error(t, ValidateImportRequest(&pb.ImportVariablesRequest{SpaceId: "s", Scope: "space", Content: ""}))
	assert.Error(t, ValidateImportRequest(&pb.ImportVariablesRequest{
		SpaceId: "s", Scope: "space", Content: "{}", Format: "xml",
	}))
	assert.Error(t, ValidateImportRequest(&pb.ImportVariablesRequest{
		SpaceId: "s", Scope: "space", Content: "{}", ConflictStrategy: "nope",
	}))
	assert.Error(t, ValidateGetHistoryRequest(&pb.GetVariableHistoryRequest{}))
	assert.Error(t, ValidateGetHistoryRequest(&pb.GetVariableHistoryRequest{SpaceId: "s"}))
	assert.Error(t, ValidateRollbackRequest(&pb.RollbackVariableRequest{SpaceId: "s"}))
	assert.Error(t, ValidateRollbackRequest(&pb.RollbackVariableRequest{SpaceId: "s", VariableId: "1", TargetVersion: 0}))
	assert.Error(t, ValidateGetSecretRequest(&pb.GetSecretValueRequest{}))
	assert.Error(t, ValidateGetSecretRequest(&pb.GetSecretValueRequest{SpaceId: "s", VariableId: "1"}))
}

func TestValidateVariableValue_AllRules(t *testing.T) {
	t.Parallel()
	assert.Empty(t, ValidateVariableValue("x", nil))
	assert.NotEmpty(t, ValidateVariableValue("", &pb.VariableValidation{Required: true}))
	assert.NotEmpty(t, ValidateVariableValue("ab", &pb.VariableValidation{MinLength: 5}))
	assert.NotEmpty(t, ValidateVariableValue("abcdef", &pb.VariableValidation{MaxLength: 3}))
	assert.NotEmpty(t, ValidateVariableValue("x", &pb.VariableValidation{Pattern: "["}))
	assert.NotEmpty(t, ValidateVariableValue("x", &pb.VariableValidation{Pattern: "^z+$"}))
	assert.Empty(t, ValidateVariableValue("ok", &pb.VariableValidation{EnumValues: []string{"ok", "no"}}))
	assert.NotEmpty(t, ValidateVariableValue("bad", &pb.VariableValidation{EnumValues: []string{"ok"}}))
}

func TestValidateKey_Length(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 257)
	assert.Error(t, ValidateKey(long))
}

// --- service edge cases ---

func TestService_CreateVariable_ExistsError_EncryptError_CreateError(t *testing.T) {
	t.Parallel()
	ms, mh := new(MockVariableStore), new(MockVariableHistoryStore)
	svc := NewService(ms, mh, crypto.NewSimpleEncryption())
	ctx := context.Background()

	ms.On("Exists", mock.Anything, "s", "space", "", "K").Return(false, errors.New("e"))
	_, err := svc.CreateVariable(ctx, &pb.CreateVariableRequest{
		SpaceId: "s", Scope: "space", Key: "K", Value: "v", Type: "plain",
	})
	assert.Error(t, err)

	ms2, mh2 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc2 := NewService(ms2, mh2, encryptAlwaysFails{})
	ms2.On("Exists", mock.Anything, "s", "space", "", "SK").Return(false, nil)
	_, err = svc2.CreateVariable(ctx, &pb.CreateVariableRequest{
		SpaceId: "s", Scope: "space", Key: "SK", Value: "v", Type: model.VariableTypeSecret,
	})
	assert.Error(t, err)

	ms3, mh3 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc3 := NewService(ms3, mh3, crypto.NewSimpleEncryption())
	ms3.On("Exists", mock.Anything, "s", "space", "", "K2").Return(false, nil)
	ms3.On("Create", mock.Anything, mock.Anything).Return(errors.New("fail"))
	_, err = svc3.CreateVariable(ctx, &pb.CreateVariableRequest{
		SpaceId: "s", Scope: "space", Key: "K2", Value: "v", Type: "plain",
	})
	assert.Error(t, err)
}

func TestService_GetVariable_ByKey_AndErrors(t *testing.T) {
	t.Parallel()
	ms, mh := new(MockVariableStore), new(MockVariableHistoryStore)
	svc := NewService(ms, mh, crypto.NewSimpleEncryption())
	ctx := context.Background()

	_, err := svc.GetVariable(ctx, &pb.GetVariableRequest{})
	assert.Error(t, err)

	_, err = svc.GetVariable(ctx, &pb.GetVariableRequest{VariableId: "abc"})
	assert.Error(t, err)

	ms.On("Get", mock.Anything, uint64(1)).Return(nil, errors.New("db"))
	_, err = svc.GetVariable(ctx, &pb.GetVariableRequest{SpaceId: "s", VariableId: "1"})
	assert.Error(t, err)

	ms2, mh2 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc2 := NewService(ms2, mh2, crypto.NewSimpleEncryption())
	v := &model.Variable{SpaceID: "s", Key: "KK", Value: "v", Type: "plain"}
	v.ID = 0
	ms2.On("GetByKey", mock.Anything, "s", "space", "", "KK").Return(v, nil)
	resp, err := svc2.GetVariable(ctx, &pb.GetVariableRequest{SpaceId: "s", Scope: "space", Key: "KK"})
	require.NoError(t, err)
	assert.Equal(t, "KK", resp.Variable.Key)
}

func TestService_UpdateDelete_List_Scope(t *testing.T) {
	t.Parallel()
	ms, mh := new(MockVariableStore), new(MockVariableHistoryStore)
	svc := NewService(ms, mh, crypto.NewSimpleEncryption())
	ctx := context.Background()

	_, err := svc.UpdateVariable(ctx, &pb.UpdateVariableRequest{SpaceId: "s", VariableId: "abc"})
	assert.Error(t, err)

	v := &model.Variable{SpaceID: "other", Key: "k", Version: 1}
	v.ID = 5
	ms.On("Get", mock.Anything, uint64(5)).Return(v, nil)
	_, err = svc.UpdateVariable(ctx, &pb.UpdateVariableRequest{SpaceId: "s", VariableId: "5", Value: "n"})
	assert.ErrorIs(t, err, ErrVariableNotFound)

	ms2, mh2 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc2 := NewService(ms2, mh2, crypto.NewSimpleEncryption())
	enc := crypto.NewSimpleEncryption()
	ct, kid, _ := enc.Encrypt("s")
	sv := &model.Variable{
		SpaceID: "s", Key: "sec", Value: "old", Type: model.VariableTypeSecret,
		IsEncrypted: true, EncryptionKeyID: kid, Version: 1,
	}
	sv.ID = 8
	ms2.On("Get", mock.Anything, uint64(8)).Return(sv, nil)
	ms2.On("Update", mock.Anything, mock.Anything).Return(nil)
	mh2.On("Create", mock.Anything, mock.Anything).Return(nil)
	_, err = svc2.UpdateVariable(ctx, &pb.UpdateVariableRequest{SpaceId: "s", VariableId: "8", Value: "newsecret"})
	require.NoError(t, err)

	ms3 := new(MockVariableStore)
	svc3 := NewService(ms3, new(MockVariableHistoryStore), encryptAlwaysFails{})
	sv2 := &model.Variable{
		SpaceID: "s", Key: "sec", Value: ct, Type: model.VariableTypeSecret,
		IsEncrypted: true, EncryptionKeyID: kid, Version: 1,
	}
	sv2.ID = 9
	ms3.On("Get", mock.Anything, uint64(9)).Return(sv2, nil)
	_, err = svc3.UpdateVariable(ctx, &pb.UpdateVariableRequest{SpaceId: "s", VariableId: "9", Value: "x"})
	assert.Error(t, err)

	err = svc.DeleteVariable(ctx, &pb.DeleteVariableRequest{})
	assert.Error(t, err)
	err = svc.DeleteVariable(ctx, &pb.DeleteVariableRequest{SpaceId: "s", VariableId: "bad"})
	assert.Error(t, err)

	dv := &model.Variable{SpaceID: "x", Version: 1}
	dv.ID = 3
	ms4, mh4 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc4 := NewService(ms4, mh4, crypto.NewSimpleEncryption())
	ms4.On("Get", mock.Anything, uint64(3)).Return(dv, nil)
	err = svc4.DeleteVariable(ctx, &pb.DeleteVariableRequest{SpaceId: "s", VariableId: "3"})
	assert.ErrorIs(t, err, ErrVariableNotFound)

	_, err = svc.ListVariables(ctx, &pb.ListVariablesRequest{})
	assert.Error(t, err)

	ms5 := new(MockVariableStore)
	svc5 := NewService(ms5, new(MockVariableHistoryStore), crypto.NewSimpleEncryption())
	ms5.On("ListByScope", mock.Anything, "s", "environment", "e", mock.Anything).
		Return([]*model.Variable{{Key: "Z"}}, int64(1), nil)
	resp, err := svc5.ListVariables(ctx, &pb.ListVariablesRequest{SpaceId: "s", Scope: "environment", ScopeId: "e"})
	require.NoError(t, err)
	assert.Len(t, resp.Variables, 1)
}

func TestService_BatchUpdate_BatchDelete_Edges(t *testing.T) {
	t.Parallel()
	ms, mh := new(MockVariableStore), new(MockVariableHistoryStore)
	svc := NewService(ms, mh, crypto.NewSimpleEncryption())
	ctx := context.Background()

	_, err := svc.BatchUpdateVariables(ctx, &pb.BatchUpdateVariablesRequest{})
	assert.Error(t, err)
	_, err = svc.BatchDeleteVariables(ctx, &pb.BatchDeleteVariablesRequest{})
	assert.Error(t, err)

	_, err = svc.BatchUpdateVariables(ctx, &pb.BatchUpdateVariablesRequest{
		SpaceId: "s", Variables: []*pb.UpdateVariableItem{{VariableId: "x", Value: "v"}},
	})
	require.NoError(t, err)

	v := &model.Variable{SpaceID: "s", Key: "k", Version: 1}
	v.ID = 2
	ms.On("Get", mock.Anything, uint64(2)).Return(v, nil).Once()
	ms.On("Update", mock.Anything, mock.Anything).Return(errors.New("u")).Once()
	mh.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()
	out, err := svc.BatchUpdateVariables(ctx, &pb.BatchUpdateVariablesRequest{
		SpaceId: "s", Variables: []*pb.UpdateVariableItem{{VariableId: "2", Value: "nv"}},
	})
	require.NoError(t, err)
	assert.Equal(t, int32(0), out.SuccessCount)

	wrong := &model.Variable{SpaceID: "other", Key: "k", Version: 1}
	wrong.ID = 4
	ms.On("Get", mock.Anything, uint64(4)).Return(wrong, nil)
	out2, err := svc.BatchUpdateVariables(ctx, &pb.BatchUpdateVariablesRequest{
		SpaceId: "s", Variables: []*pb.UpdateVariableItem{{VariableId: "4", Value: "nv"}},
	})
	require.NoError(t, err)
	assert.Equal(t, int32(1), out2.FailedCount)

	enc := crypto.NewSimpleEncryption()
	ct, kid, _ := enc.Encrypt("z")
	sv := &model.Variable{
		SpaceID: "s", Key: "sk", Value: ct, Type: model.VariableTypeSecret,
		IsEncrypted: true, EncryptionKeyID: kid, Version: 1,
	}
	sv.ID = 6
	ms6 := new(MockVariableStore)
	ms6.On("Get", mock.Anything, uint64(6)).Return(sv, nil)
	svc6 := NewService(ms6, new(MockVariableHistoryStore), encryptAlwaysFails{})
	outE, err := svc6.BatchUpdateVariables(ctx, &pb.BatchUpdateVariablesRequest{
		SpaceId: "s", Variables: []*pb.UpdateVariableItem{{VariableId: "6", Value: "nv"}},
	})
	require.NoError(t, err)
	assert.Equal(t, int32(1), outE.FailedCount)

	ms3, mh3 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc3 := NewService(ms3, mh3, crypto.NewSimpleEncryption())
	_, err = svc3.BatchDeleteVariables(ctx, &pb.BatchDeleteVariablesRequest{SpaceId: "s", VariableIds: []string{"bad"}})
	require.NoError(t, err)

	dv := &model.Variable{SpaceID: "s", Key: "d", Version: 1}
	dv.ID = 7
	ms3.On("Get", mock.Anything, uint64(7)).Return(dv, nil)
	ms3.On("Delete", mock.Anything, uint64(7)).Return(errors.New("d"))
	mh3.On("Create", mock.Anything, mock.Anything).Return(nil)
	out3, err := svc3.BatchDeleteVariables(ctx, &pb.BatchDeleteVariablesRequest{SpaceId: "s", VariableIds: []string{"7"}})
	require.NoError(t, err)
	assert.Equal(t, int32(1), out3.FailedCount)
}

func TestService_Resolve_Render_Validate_Export_Import_Rotate_More(t *testing.T) {
	t.Parallel()
	ms, mh := new(MockVariableStore), new(MockVariableHistoryStore)
	svc := NewService(ms, mh, crypto.NewSimpleEncryption())
	ctx := context.Background()

	_, err := svc.ResolveVariables(ctx, &pb.ResolveVariablesRequest{})
	assert.Error(t, err)

	ms.On("ListSpaceVariables", mock.Anything, "s").Return(nil, errors.New("e"))
	_, err = svc.ResolveVariables(ctx, &pb.ResolveVariablesRequest{SpaceId: "s"})
	assert.Error(t, err)

	ms2, mh2 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc2 := NewService(ms2, mh2, crypto.NewSimpleEncryption())
	ms2.On("ListSpaceVariables", mock.Anything, "s").Return(nil, errors.New("e2"))
	_, err = svc2.RenderTemplate(ctx, &pb.RenderTemplateRequest{SpaceId: "s", Template: "{{ .X }}"})
	assert.Error(t, err)

	ms3, mh3 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc3 := NewService(ms3, mh3, crypto.NewSimpleEncryption())
	ms3.On("ListSpaceVariables", mock.Anything, "s").Return([]*model.Variable{}, nil)
	_, err = svc3.RenderTemplate(ctx, &pb.RenderTemplateRequest{SpaceId: "s", Template: "{{ .bad"})
	assert.Error(t, err)

	_, err = svc.ValidateVariable(ctx, &pb.ValidateVariableRequest{})
	assert.Error(t, err)
	_, err = svc.ValidateVariable(ctx, &pb.ValidateVariableRequest{VariableId: "1", Value: "v"})
	assert.Error(t, err)
	_, err = svc.ValidateVariable(ctx, &pb.ValidateVariableRequest{SpaceId: "s", VariableId: "bad", Value: "v"})
	assert.Error(t, err)

	ms4, mh4 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc4 := NewService(ms4, mh4, crypto.NewSimpleEncryption())
	ms4.On("Get", mock.Anything, uint64(2)).Return(nil, nil)
	_, err = svc4.ValidateVariable(ctx, &pb.ValidateVariableRequest{SpaceId: "s", VariableId: "2", Value: "v"})
	assert.ErrorIs(t, err, ErrVariableNotFound)

	v := &model.Variable{SpaceID: "s", Key: "k", Validation: model.VariableValidation{Required: true}}
	v.ID = 3
	ms5, mh5 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc5 := NewService(ms5, mh5, crypto.NewSimpleEncryption())
	ms5.On("Get", mock.Anything, uint64(3)).Return(v, nil)
	resp, err := svc5.ValidateVariable(ctx, &pb.ValidateVariableRequest{SpaceId: "s", VariableId: "3", Value: ""})
	require.NoError(t, err)
	assert.False(t, resp.Valid)

	vOther := &model.Variable{SpaceID: "other", Key: "k"}
	vOther.ID = 31
	ms5b, mh5b := new(MockVariableStore), new(MockVariableHistoryStore)
	svc5b := NewService(ms5b, mh5b, crypto.NewSimpleEncryption())
	ms5b.On("Get", mock.Anything, uint64(31)).Return(vOther, nil)
	_, err = svc5b.ValidateVariable(ctx, &pb.ValidateVariableRequest{SpaceId: "s", VariableId: "31", Value: "v"})
	assert.ErrorIs(t, err, ErrVariableNotFound)

	ms6, mh6 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc6 := NewService(ms6, mh6, crypto.NewSimpleEncryption())
	ms6.On("ListBySpace", mock.Anything, "s", mock.Anything).Return(nil, int64(0), errors.New("le"))
	_, err = svc6.ExportVariables(ctx, &pb.ExportVariablesRequest{SpaceId: "s", Format: "json"})
	assert.Error(t, err)

	ms7, mh7 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc7 := NewService(ms7, mh7, crypto.NewSimpleEncryption())
	ms7.On("ListByScope", mock.Anything, "s", "environment", "e", mock.Anything).
		Return([]*model.Variable{{Key: "Q", Value: "v", Type: "plain"}}, int64(1), nil)
	exp, err := svc7.ExportVariables(ctx, &pb.ExportVariablesRequest{
		SpaceId: "s", Scope: "environment", ScopeId: "e", Format: "env",
	})
	require.NoError(t, err)
	assert.Contains(t, exp.Content, "Q=")

	ms8, mh8 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc8 := NewService(ms8, mh8, crypto.NewSimpleEncryption())
	exist := &model.Variable{SpaceID: "s", Key: "E", Value: "old", Type: "plain"}
	exist.ID = 1
	ms8.On("GetByKey", mock.Anything, "s", "space", "", "E").Return(exist, nil)
	ms8.On("Update", mock.Anything, mock.Anything).Return(nil)
	mh8.On("Create", mock.Anything, mock.Anything).Return(nil)
	imp, err := svc8.ImportVariables(ctx, &pb.ImportVariablesRequest{
		SpaceId: "s", Scope: "space", Format: "json",
		Content:          `{"variables":[{"key":"E","value":"new","type":"plain"}]}`,
		ConflictStrategy: "overwrite",
	})
	require.NoError(t, err)
	assert.Equal(t, int32(1), imp.UpdatedCount)

	ms9, mh9 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc9 := NewService(ms9, mh9, crypto.NewSimpleEncryption())
	exE2 := &model.Variable{SpaceID: "s", Key: "E2", Value: "old", Type: "plain"}
	exE2.ID = 11
	ms9.On("GetByKey", mock.Anything, "s", "space", "", "E2").Return(exE2, nil)
	out9, err := svc9.ImportVariables(ctx, &pb.ImportVariablesRequest{
		SpaceId: "s", Scope: "space", Format: "json",
		Content:          `{"variables":[{"key":"E2","value":"new","type":"plain"}]}`,
		ConflictStrategy: "error",
	})
	require.NoError(t, err)
	assert.Equal(t, int32(1), out9.FailedCount)

	ms10, mh10 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc10 := NewService(ms10, mh10, crypto.NewSimpleEncryption())
	ms10.On("GetByKey", mock.Anything, "s", "space", "", "NEW").Return(nil, nil)
	ms10.On("Create", mock.Anything, mock.Anything).Return(errors.New("c"))
	mh10.On("Create", mock.Anything, mock.Anything).Return(nil)
	out10, err := svc10.ImportVariables(ctx, &pb.ImportVariablesRequest{
		SpaceId: "s", Scope: "space",
		Content: "NEW=v\n",
		Format:  "",
	})
	require.NoError(t, err)
	assert.Equal(t, int32(1), out10.FailedCount)

	_, err = svc.RotateEncryptionKey(ctx, &pb.RotateEncryptionKeyRequest{})
	assert.Error(t, err)
	ms11, mh11 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc11 := NewService(ms11, mh11, crypto.NewSimpleEncryption())
	ms11.On("ListBySpace", mock.Anything, "s", (*storevar.ListOptions)(nil)).Return(nil, int64(0), errors.New("ls"))
	_, err = svc11.RotateEncryptionKey(ctx, &pb.RotateEncryptionKeyRequest{SpaceId: "s"})
	assert.Error(t, err)
}

func TestService_GetHistory_Rollback_Secret_Decrypt_More(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	_, err := NewService(new(MockVariableStore), new(MockVariableHistoryStore), crypto.NewSimpleEncryption()).
		GetVariableHistory(ctx, &pb.GetVariableHistoryRequest{SpaceId: "s", VariableId: "bad"})
	assert.Error(t, err)

	ms, mh := new(MockVariableStore), new(MockVariableHistoryStore)
	svc := NewService(ms, mh, crypto.NewSimpleEncryption())
	ms.On("Get", mock.Anything, uint64(1)).Return(nil, errors.New("db"))
	_, err = svc.GetVariableHistory(ctx, &pb.GetVariableHistoryRequest{SpaceId: "s", VariableId: "1"})
	assert.Error(t, err)

	v := &model.Variable{SpaceID: "x", Key: "k"}
	v.ID = 2
	ms2, mh2 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc2 := NewService(ms2, mh2, crypto.NewSimpleEncryption())
	ms2.On("Get", mock.Anything, uint64(2)).Return(v, nil)
	_, err = svc2.GetVariableHistory(ctx, &pb.GetVariableHistoryRequest{SpaceId: "s", VariableId: "2"})
	assert.ErrorIs(t, err, ErrVariableNotFound)

	v3 := &model.Variable{SpaceID: "s", Key: "k"}
	v3.ID = 3
	ms3, mh3 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc3 := NewService(ms3, mh3, crypto.NewSimpleEncryption())
	ms3.On("Get", mock.Anything, uint64(3)).Return(v3, nil)
	mh3.On("ListByVariable", mock.Anything, uint64(3), mock.Anything).Return(nil, int64(0), errors.New("h"))
	_, err = svc3.GetVariableHistory(ctx, &pb.GetVariableHistoryRequest{SpaceId: "s", VariableId: "3"})
	assert.Error(t, err)

	ms4, mh4 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc4 := NewService(ms4, mh4, crypto.NewSimpleEncryption())
	ms4.On("Get", mock.Anything, uint64(4)).Return(nil, errors.New("db"))
	_, err = svc4.RollbackVariable(ctx, &pb.RollbackVariableRequest{SpaceId: "s", VariableId: "4", TargetVersion: 1})
	assert.Error(t, err)

	ms5, mh5 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc5 := NewService(ms5, mh5, crypto.NewSimpleEncryption())
	v5 := &model.Variable{SpaceID: "x", Version: 1}
	v5.ID = 5
	ms5.On("Get", mock.Anything, uint64(5)).Return(v5, nil)
	_, err = svc5.RollbackVariable(ctx, &pb.RollbackVariableRequest{SpaceId: "s", VariableId: "5", TargetVersion: 1})
	assert.ErrorIs(t, err, ErrVariableNotFound)

	v6 := &model.Variable{SpaceID: "s", Version: 1}
	v6.ID = 6
	ms6, mh6 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc6 := NewService(ms6, mh6, crypto.NewSimpleEncryption())
	ms6.On("Get", mock.Anything, uint64(6)).Return(v6, nil)
	mh6.On("GetVersion", mock.Anything, uint64(6), 1).Return(nil, errors.New("hv"))
	_, err = svc6.RollbackVariable(ctx, &pb.RollbackVariableRequest{SpaceId: "s", VariableId: "6", TargetVersion: 1})
	assert.Error(t, err)

	v7 := &model.Variable{SpaceID: "s", Version: 1}
	v7.ID = 7
	h7 := &model.VariableHistory{Value: "old", Type: "plain", Key: "k"}
	ms7, mh7 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc7 := NewService(ms7, mh7, crypto.NewSimpleEncryption())
	ms7.On("Get", mock.Anything, uint64(7)).Return(v7, nil)
	mh7.On("GetVersion", mock.Anything, uint64(7), 1).Return(h7, nil)
	ms7.On("Update", mock.Anything, mock.Anything).Return(errors.New("u"))
	_, err = svc7.RollbackVariable(ctx, &pb.RollbackVariableRequest{SpaceId: "s", VariableId: "7", TargetVersion: 1})
	assert.Error(t, err)

	enc := crypto.NewSimpleEncryption()
	ct, kid, _ := enc.Encrypt("x")
	sec := &model.Variable{
		SpaceID: "s", Value: ct, Type: model.VariableTypeSecret,
		IsEncrypted: true, EncryptionKeyID: kid,
	}
	sec.ID = 8
	ms8, mh8 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc8 := NewService(ms8, mh8, &decryptAlwaysFails{ok: enc})
	ms8.On("Get", mock.Anything, uint64(8)).Return(sec, nil)
	_, err = svc8.GetSecretValue(ctx, &pb.GetSecretValueRequest{SpaceId: "s", VariableId: "8", Purpose: "p"})
	assert.Error(t, err)
}

func TestService_BatchCreate_ListVariables_Error_BatchEncryptFail(t *testing.T) {
	t.Parallel()
	ms, mh := new(MockVariableStore), new(MockVariableHistoryStore)
	svc := NewService(ms, mh, crypto.NewSimpleEncryption())
	ctx := context.Background()

	_, err := svc.BatchCreateVariables(ctx, &pb.BatchCreateVariablesRequest{})
	assert.Error(t, err)

	_, err = svc.BatchCreateVariables(ctx, &pb.BatchCreateVariablesRequest{
		SpaceId: "s", Scope: "space",
		Variables: []*pb.CreateVariableItem{{Key: "1bad", Value: "v", Type: "plain"}},
	})
	require.NoError(t, err)

	ms2, mh2 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc2 := NewService(ms2, mh2, encryptAlwaysFails{})
	ms2.On("Exists", mock.Anything, "s", "space", "", "SK").Return(false, nil)
	_, err = svc2.BatchCreateVariables(ctx, &pb.BatchCreateVariablesRequest{
		SpaceId: "s", Scope: "space",
		Variables: []*pb.CreateVariableItem{{Key: "SK", Value: "v", Type: model.VariableTypeSecret}},
	})
	require.NoError(t, err)

	ms3, mh3 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc3 := NewService(ms3, mh3, crypto.NewSimpleEncryption())
	ms3.On("Exists", mock.Anything, "s", "space", "", "CK").Return(false, nil)
	ms3.On("Create", mock.Anything, mock.Anything).Return(errors.New("c"))
	_, err = svc3.BatchCreateVariables(ctx, &pb.BatchCreateVariablesRequest{
		SpaceId: "s", Scope: "space",
		Variables: []*pb.CreateVariableItem{{Key: "CK", Value: "v", Type: "plain"}},
	})
	require.NoError(t, err)

	ms4 := new(MockVariableStore)
	svc4 := NewService(ms4, new(MockVariableHistoryStore), crypto.NewSimpleEncryption())
	ms4.On("ListBySpace", mock.Anything, "s", mock.Anything).Return(nil, int64(0), errors.New("l"))
	_, err = svc4.ListVariables(ctx, &pb.ListVariablesRequest{SpaceId: "s"})
	assert.Error(t, err)
}

func TestService_createHistoryRecord_NilStore(t *testing.T) {
	t.Parallel()
	ms := new(MockVariableStore)
	svc := NewService(ms, nil, crypto.NewSimpleEncryption())
	ms.On("Exists", mock.Anything, "s", "space", "", "K").Return(false, nil)
	ms.On("Create", mock.Anything, mock.Anything).Return(nil)
	_, err := svc.CreateVariable(context.Background(), &pb.CreateVariableRequest{
		SpaceId: "s", Scope: "space", Key: "K", Value: "v", Type: "plain",
	})
	require.NoError(t, err)
}

func TestService_Import_Overwrite_UpdateFail_SecretPlain(t *testing.T) {
	t.Parallel()
	ms, mh := new(MockVariableStore), new(MockVariableHistoryStore)
	svc := NewService(ms, mh, crypto.NewSimpleEncryption())
	ctx := context.Background()
	exist := &model.Variable{SpaceID: "s", Key: "S", Value: "old", Type: "plain"}
	exist.ID = 1
	ms.On("GetByKey", mock.Anything, "s", "space", "", "S").Return(exist, nil)
	ms.On("Update", mock.Anything, mock.Anything).Return(errors.New("u"))
	out, err := svc.ImportVariables(ctx, &pb.ImportVariablesRequest{
		SpaceId: "s", Scope: "space", Format: "json",
		Content:          `{"variables":[{"key":"S","value":"n","type":"plain"}]}`,
		ConflictStrategy: "overwrite",
	})
	require.NoError(t, err)
	assert.Equal(t, int32(1), out.FailedCount)

	ms2, mh2 := new(MockVariableStore), new(MockVariableHistoryStore)
	svc2 := NewService(ms2, mh2, crypto.NewSimpleEncryption())
	ms2.On("GetByKey", mock.Anything, "s", "space", "", "NEW2").Return(nil, nil)
	ms2.On("Create", mock.Anything, mock.Anything).Return(nil)
	mh2.On("Create", mock.Anything, mock.Anything).Return(nil)
	out2, err := svc2.ImportVariables(ctx, &pb.ImportVariablesRequest{
		SpaceId: "s", Scope: "space",
		Content: "variables:\n" +
			"  - key: NEW2\n" +
			"    value: vv\n",
		Format: "",
	})
	require.NoError(t, err)
	assert.Equal(t, int32(1), out2.CreatedCount)

	ms3, mh3 := new(MockVariableStore), new(MockVariableHistoryStore)
	enc := crypto.NewSimpleEncryption()
	svc3 := NewService(ms3, mh3, enc)
	ct, kid, _ := enc.Encrypt("old")
	ex := &model.Variable{
		SpaceID: "s", Key: "SE", Value: ct, Type: model.VariableTypeSecret,
		IsEncrypted: true, EncryptionKeyID: kid,
	}
	ex.ID = 2
	ms3.On("GetByKey", mock.Anything, "s", "space", "", "SE").Return(ex, nil)
	ms3.On("Update", mock.Anything, mock.Anything).Return(nil)
	mh3.On("Create", mock.Anything, mock.Anything).Return(nil)
	_, err = svc3.ImportVariables(ctx, &pb.ImportVariablesRequest{
		SpaceId: "s", Scope: "space", Format: "json",
		Content:          `{"variables":[{"key":"SE","value":"nv","type":"plain"}]}`,
		ConflictStrategy: "overwrite",
	})
	require.NoError(t, err)
}
