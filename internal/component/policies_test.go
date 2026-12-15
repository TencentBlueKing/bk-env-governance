package component

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/internal/subresource/testplugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func policyTemplate() *model.ComponentTemplate {
	tpl := testplugin.Template()
	tpl.Status = model.StatusPublished
	tpl.Enabled = true
	return tpl
}

func mustPB(t *testing.T, m map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(m)
	require.NoError(t, err)
	return s
}

func listeners(entries ...[2]any) map[string]any {
	items := make([]any, 0, len(entries))
	for _, e := range entries {
		items = append(items, map[string]any{"protocol": e[0], "port": e[1]})
	}
	return map[string]any{"listeners": items}
}

func newPolicyService(t *testing.T) (*Service, *mockInstanceStore) {
	t.Helper()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	tpl := policyTemplate()
	sp.On("GetBySpaceID", mock.Anything, "s").Return(&model.Space{SpaceID: "s"}, nil).Maybe()
	tplS.On("GetByTemplateID", mock.Anything, tpl.TemplateID).Return(tpl, nil).Maybe()
	inst.On("ExistsSpaceScopedName", mock.Anything, "s", mock.Anything).Return(false, nil).Maybe()
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Maybe()
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Maybe()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s", 1).Return(nil).Maybe()
	return NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp)), inst
}

func TestCreateInstance_PoliciesRoundTrip(t *testing.T) {
	// AC-006：inputConfig 与 policies 同级提交，读取时结构一致
	s, _ := newPolicyService(t)
	policies := listeners([2]any{"HTTP", float64(80)}, [2]any{"TCP", float64(9000)})
	resp, err := s.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
		Name: "clb_main", TemplateId: "tpl-policy-demo", SpaceId: "s",
		InputConfig: mustPB(t, map[string]any{"region": "ap-guangzhou"}),
		Policies:    mustPB(t, policies),
	})
	require.NoError(t, err)
	assert.Equal(t, policies, resp.Instance.Policies.AsMap())
	assert.NotContains(t, resp.Instance.DesiredConfig.AsMap(), "policies")
	assert.Equal(t, int64(1), resp.Instance.SpecVersion)
}

func TestCreateInstance_PoliciesUniqueConflict(t *testing.T) {
	// AC-001：两条 HTTP:80 监听器保存被拒绝
	s, _ := newPolicyService(t)
	_, err := s.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
		Name: "clb_main", TemplateId: "tpl-policy-demo", SpaceId: "s",
		InputConfig: mustPB(t, map[string]any{"region": "ap-guangzhou"}),
		Policies:    mustPB(t, listeners([2]any{"HTTP", float64(80)}, [2]any{"HTTP", float64(80)})),
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "草稿校验失败")
	assert.Contains(t, err.Error(), "唯一键")
}

func TestCreateInstance_RejectsNestedPolicies(t *testing.T) {
	s, _ := newPolicyService(t)
	_, err := s.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
		Name: "clb_main", TemplateId: "tpl-policy-demo", SpaceId: "s",
		InputConfig: mustPB(t, map[string]any{"region": "gz", "policies": map[string]any{}}),
	})
	require.ErrorIs(t, err, ErrInputConfigInvalid)
}

func deployedPolicyInstance(t *testing.T, inst *mockInstanceStore) *model.ComponentInstance {
	t.Helper()
	cfg, err := json.Marshal(map[string]any{"region": "ap-guangzhou", "policies": listeners([2]any{"HTTP", float64(80)})})
	require.NoError(t, err)
	instance := &model.ComponentInstance{
		ComponentID: "cmp-1", SpaceID: "s", Name: "clb_main", TemplateID: "tpl-policy-demo",
		InstanceType: model.InstanceTypeManaged, InputConfig: cfg, SpecVersion: 3, Status: model.StatusRunning,
	}
	inst.On("GetByComponentID", mock.Anything, "cmp-1").Return(instance, nil).Maybe()
	return instance
}

func TestUpdateInstance_ImmutableFieldRejected(t *testing.T) {
	// AC-002：immutable 字段修改被拒绝
	s, inst := newPolicyService(t)
	deployedPolicyInstance(t, inst)
	_, err := s.updateInstance(context.Background(), &pb.UpdateInstanceRequest{
		ComponentId: "cmp-1", InputConfig: mustPB(t, map[string]any{"region": "ap-shanghai"}),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "草稿校验失败")
	assert.Contains(t, err.Error(), "创建后不可修改")
}

func TestUpdateInstance_PoliciesOnlyKeepsInputAndBumpsVersion(t *testing.T) {
	s, inst := newPolicyService(t)
	instance := deployedPolicyInstance(t, inst)
	next := listeners([2]any{"HTTP", float64(80)}, [2]any{"HTTPS", float64(443)})
	resp, err := s.updateInstance(context.Background(), &pb.UpdateInstanceRequest{
		ComponentId: "cmp-1", Policies: mustPB(t, next), SpecVersion: 3,
	})
	require.NoError(t, err)
	assert.True(t, instance.HasPendingChanges)
	assert.Equal(t, int64(4), resp.Instance.SpecVersion)
	assert.Equal(t, next, resp.Instance.Policies.AsMap())
	assert.Equal(t, "ap-guangzhou", resp.Instance.DesiredConfig.AsMap()["region"])
}

func TestUpdateInstance_InputOnlyPreservesPolicies(t *testing.T) {
	s, inst := newPolicyService(t)
	deployedPolicyInstance(t, inst)
	resp, err := s.updateInstance(context.Background(), &pb.UpdateInstanceRequest{
		ComponentId: "cmp-1", InputConfig: mustPB(t, map[string]any{"region": "ap-guangzhou", "bandwidth": 200}),
	})
	require.NoError(t, err)
	assert.Equal(t, listeners([2]any{"HTTP", float64(80)}), resp.Instance.Policies.AsMap())
}

func TestUpdateInstance_SpecVersionConflict(t *testing.T) {
	s, inst := newPolicyService(t)
	deployedPolicyInstance(t, inst)
	_, err := s.updateInstance(context.Background(), &pb.UpdateInstanceRequest{
		ComponentId: "cmp-1", Policies: mustPB(t, listeners()), SpecVersion: 2,
	})
	require.Error(t, err)
	assert.Equal(t, codes.Aborted, status.Code(err))
	assert.Contains(t, err.Error(), "草稿已被修改")
}

func TestDiscardDraft_RestoresEffectiveConfig(t *testing.T) {
	// AC-005：放弃草稿后草稿恢复为生效配置，HasPendingChanges=false
	s, inst := newPolicyService(t)
	instance := deployedPolicyInstance(t, inst)
	instance.DesiredConfig = model.JSON(`{"region":"ap-guangzhou","bandwidth":500}`)
	instance.HasPendingChanges = true
	instance.PendingChangeType = model.PendingChangeTypeConfigUpdate

	resp, err := s.DiscardDraft(context.Background(), &pb.DiscardDraftRequest{ComponentId: "cmp-1", SpecVersion: 3})
	require.NoError(t, err)
	assert.False(t, resp.Instance.HasPendingChanges)
	assert.Nil(t, resp.Instance.DesiredConfig)
	assert.Equal(t, int64(4), resp.Instance.SpecVersion)
	assert.Equal(t, listeners([2]any{"HTTP", float64(80)}), resp.Instance.Policies.AsMap())
}

func TestDiscardDraft_NeverDeployedRejected(t *testing.T) {
	s, inst := newPolicyService(t)
	instance := deployedPolicyInstance(t, inst)
	instance.InputConfig = nil
	instance.HasPendingChanges = true
	instance.PendingChangeType = model.PendingChangeTypeAdd

	_, err := s.DiscardDraft(context.Background(), &pb.DiscardDraftRequest{ComponentId: "cmp-1"})
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestUpdateInstance_ReferenceCycleRejected(t *testing.T) {
	// AC-002：保存草稿时 clb_main ↔ app_web 成环被拒绝
	s, inst := newPolicyService(t)
	instance := deployedPolicyInstance(t, inst)
	envID := uint64(9)
	instance.EnvironmentID = &envID
	app := &model.ComponentInstance{
		ComponentID: "cmp-app", Name: "app_web", EnvironmentID: &envID,
		InputConfig: model.JSON(`{"lb":"{{ .clb_main.load_balancer_id }}"}`),
	}
	inst.On("ListByEnvironment", mock.Anything, envID, mock.Anything).
		Return([]*model.ComponentInstance{instance, app}, int64(2), nil).Maybe()

	_, err := s.updateInstance(context.Background(), &pb.UpdateInstanceRequest{
		ComponentId: "cmp-1",
		Policies: mustPB(t, map[string]any{"rules": []any{
			map[string]any{"listener": "HTTP-80", "backends": "{{ .app_web.service_endpoints }}"},
		}}),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "循环依赖")
	assert.Contains(t, err.Error(), "app_web")
}

func TestUpdateInstance_ExplicitDependencyAndReferenceCycleRejected(t *testing.T) {
	// app_web 显式依赖 clb_main，clb_main 规则再引用 app_web：合并后成环
	s, inst := newPolicyService(t)
	instance := deployedPolicyInstance(t, inst)
	envID := uint64(9)
	instance.EnvironmentID = &envID
	app := &model.ComponentInstance{
		ComponentID: "cmp-app", Name: "app_web", EnvironmentID: &envID, InputConfig: model.JSON(`{}`),
		Dependencies: model.JSON(`[{"component_id":"cmp-1","component_ref":"clb_main","is_required":true}]`),
	}
	inst.On("ListByEnvironment", mock.Anything, envID, mock.Anything).
		Return([]*model.ComponentInstance{instance, app}, int64(2), nil).Maybe()

	_, err := s.updateInstance(context.Background(), &pb.UpdateInstanceRequest{
		ComponentId: "cmp-1",
		Policies: mustPB(t, map[string]any{"rules": []any{
			map[string]any{"listener": "HTTP-80", "backends": "{{ .app_web.instance_ids }}"},
		}}),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "循环依赖")
}

// saltedCipher 每次加密附带递增序号，模拟真实算法的随机 IV（同一明文每次密文不同）。
type saltedCipher struct {
	seq int
}

func (c *saltedCipher) Encrypt(plaintext string) (string, string, error) {
	c.seq++
	return base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%d|%s", c.seq, plaintext))), "k1", nil
}

func (c *saltedCipher) Decrypt(ciphertext, _ string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}
	_, plain, _ := strings.Cut(string(raw), "|")
	return plain, nil
}

// secretPolicyTemplate 构造声明 accounts 策略、password 为 x-secret 的模板。
func secretPolicyTemplate(t *testing.T) *model.ComponentTemplate {
	t.Helper()
	itemSchema, err := structpb.NewStruct(map[string]any{"properties": map[string]any{
		"name":     map[string]any{"type": "string", "x-update": "immutable"},
		"password": map[string]any{"type": "string", "x-secret": true, "x-update": "immutable", "minLength": 6},
	}})
	require.NoError(t, err)
	contracts, err := json.Marshal([]*pb.PolicyContractDefinition{{
		Field: "accounts", UniqueBy: []string{"name"}, KeyFormat: "account/{name}",
		SubResourceTypes: []string{"account"}, ItemSchema: itemSchema,
	}})
	require.NoError(t, err)
	subTypes, err := json.Marshal([]*pb.SubResourceTypeDefinition{{Name: "account"}})
	require.NoError(t, err)
	return &model.ComponentTemplate{
		TemplateID: "tpl-secret", Name: "mysql", ComponentType: "mysql", Layer: "component",
		Status: model.StatusPublished, Enabled: true,
		PolicyContracts: contracts, SubResourceTypes: subTypes,
	}
}

func newSecretPolicyService(t *testing.T) (*Service, *mockInstanceStore) {
	t.Helper()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	tpl := secretPolicyTemplate(t)
	sp.On("GetBySpaceID", mock.Anything, "s").Return(&model.Space{SpaceID: "s"}, nil).Maybe()
	tplS.On("GetByTemplateID", mock.Anything, tpl.TemplateID).Return(tpl, nil).Maybe()
	inst.On("ExistsSpaceScopedName", mock.Anything, "s", mock.Anything).Return(false, nil).Maybe()
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Maybe()
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Maybe()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s", 1).Return(nil).Maybe()
	svc := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithSecretCipher(&saltedCipher{}))
	return svc, inst
}

func accountPolicies(password string) map[string]any {
	return map[string]any{"accounts": []any{map[string]any{"name": "app_user", "password": password}}}
}

func storedAccountPassword(t *testing.T, config model.JSON) string {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(config, &m))
	items := m["policies"].(map[string]any)["accounts"].([]any)
	return items[0].(map[string]any)["password"].(string)
}

func TestCreateInstance_SecretPolicyField_ShouldPersistCiphertext(t *testing.T) {
	// 测试场景：创建组件时策略条目中的密码加密后写入草稿配置，库中不出现明文
	s, inst := newSecretPolicyService(t)
	_, err := s.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
		Name: "mysql_main", TemplateId: "tpl-secret", SpaceId: "s",
		InputConfig: mustPB(t, map[string]any{}),
		Policies:    mustPB(t, accountPolicies("Secr3t_Pwd")),
	})
	require.NoError(t, err)

	created := inst.Calls[len(inst.Calls)-1].Arguments.Get(1).(*model.ComponentInstance)
	stored := storedAccountPassword(t, created.DesiredConfig)
	assert.True(t, subresource.IsSealed(stored))
	assert.NotContains(t, string(created.DesiredConfig), "Secr3t_Pwd")
	plain, err := subresource.Open(&saltedCipher{}, stored)
	require.NoError(t, err)
	assert.Equal(t, "Secr3t_Pwd", plain)
}

func TestCreateInstance_SecretPolicyFieldTooShort_ShouldReturnInvalidArgument(t *testing.T) {
	// 测试场景：密码不满足条目 Schema 的 minLength 时在加密前拒绝保存
	s, _ := newSecretPolicyService(t)
	_, err := s.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
		Name: "mysql_main", TemplateId: "tpl-secret", SpaceId: "s",
		InputConfig: mustPB(t, map[string]any{}),
		Policies:    mustPB(t, accountPolicies("Ab1")),
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "policies.accounts[0].password")
}

func TestUpdateInstance_SamePlaintextPassword_ShouldReuseCiphertext(t *testing.T) {
	// 测试场景：已部署组件再次提交相同明文密码时沿用旧密文，避免同文不同密导致发布时误判为修改密码
	s, inst := newSecretPolicyService(t)
	sealed, err := subresource.Seal(s.secretCipher, "Secr3t_Pwd")
	require.NoError(t, err)
	cfg, err := json.Marshal(map[string]any{"policies": accountPolicies(sealed)})
	require.NoError(t, err)
	instance := &model.ComponentInstance{
		ComponentID: "cmp-1", SpaceID: "s", Name: "mysql_main", TemplateID: "tpl-secret",
		InstanceType: model.InstanceTypeManaged, InputConfig: cfg, SpecVersion: 3, Status: model.StatusRunning,
	}
	inst.On("GetByComponentID", mock.Anything, "cmp-1").Return(instance, nil).Maybe()

	_, err = s.updateInstance(context.Background(), &pb.UpdateInstanceRequest{
		ComponentId: "cmp-1", Policies: mustPB(t, accountPolicies("Secr3t_Pwd")), SpecVersion: 3,
	})

	require.NoError(t, err)
	assert.Equal(t, sealed, storedAccountPassword(t, instance.GetEffectiveConfig()))
}
