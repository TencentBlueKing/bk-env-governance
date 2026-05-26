// Package environment provides package functionality.
package environment

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestErrorCode(t *testing.T) {
	assert.Equal(t, "", ErrorCode(nil))
	assert.Equal(t, "ENV-VAL-001", ErrorCode(ErrInvalidName))
	assert.Equal(t, "ENV-INT-001", ErrorCode(assert.AnError))
	assert.Equal(t, "ENV-INT-001", ErrorCode(errors.New("plain")))
}

func TestParseID(t *testing.T) {
	_, err := ParseID("")
	require.Error(t, err)
	_, err = ParseID("abc")
	require.Error(t, err)
	_, err = ParseID("0")
	require.Error(t, err)
	v, err := ParseID("42")
	require.NoError(t, err)
	assert.Equal(t, uint64(42), v)
}

func TestEnvironmentConfigFromProto_AndToProto_Quota(t *testing.T) {
	cfg := EnvironmentConfigFromProto(&pb.EnvironmentConfig{
		Namespace: "ns",
		ClusterId: "c1",
		Region:    "rg",
		ResourceQuota: &pb.ResourceQuota{
			MaxCpu: "2", MaxMemory: "4Gi", MaxStorage: "10Gi", MaxComponents: 8,
		},
	})
	assert.Equal(t, "ns", cfg.Namespace)
	assert.Equal(t, "c1", cfg.ClusterID)
	assert.NotEmpty(t, cfg.ResourceQuota)

	pbCfg := EnvironmentConfigToProto(&cfg)
	require.NotNil(t, pbCfg.ResourceQuota)
	assert.Equal(t, "2", pbCfg.ResourceQuota.MaxCpu)
	assert.Equal(t, "4Gi", pbCfg.ResourceQuota.MaxMemory)
	assert.Equal(t, "10Gi", pbCfg.ResourceQuota.MaxStorage)
	assert.Equal(t, int32(8), pbCfg.ResourceQuota.MaxComponents)

	assert.Nil(t, EnvironmentConfigToProto(nil))
}

func TestEnvironmentConfigToProto_InvalidQuotaJSON(t *testing.T) {
	m := &model.EnvironmentConfig{ResourceQuota: model.JSON(`not-json`)}
	p := EnvironmentConfigToProto(m)
	require.NotNil(t, p)
	assert.Nil(t, p.ResourceQuota)
}

func TestEnvironmentStatisticsToProto(t *testing.T) {
	assert.Nil(t, EnvironmentStatisticsToProto(nil))
	s := EnvironmentStatisticsToProto(&model.EnvironmentStatistics{
		TotalComponents: 1, RunningComponents: 1, FailedComponents: 0, HealthScore: 100,
	})
	require.NotNil(t, s)
	assert.Equal(t, int32(1), s.TotalComponents)
}

func TestEnvironmentTemplateToProto(t *testing.T) {
	assert.Nil(t, EnvironmentTemplateToProto(nil))
	now := time.Now()
	tmpl := &model.EnvironmentTemplate{
		BaseModel:   model.BaseModel{ID: 5, CreatedAt: now, UpdatedAt: now},
		AuditFields: model.AuditFields{CreatedBy: "u"},
		TemplateID:  "tpl-1",
		SpaceID:     "space-1",
		Name:        "n",
		DisplayName: "DN",
		Version:     "v1",
		Status:      model.StatusPublished,
		Enabled:     true,
		UsageCount:  3,
	}
	out := EnvironmentTemplateToProto(tmpl)
	require.NotNil(t, out)
	assert.Equal(t, "tpl-1", out.TemplateId)
	assert.Equal(t, int32(3), out.UsageCount)
}

func TestEnvironmentToProto_NilAndActiveTasks(t *testing.T) {
	assert.Nil(t, EnvironmentToProto(nil))
	now := time.Now()
	env := &model.Environment{
		BaseModel:     model.BaseModel{ID: 9, CreatedAt: now, UpdatedAt: now},
		EnvironmentID: "e1",
		SpaceID:       "s1",
		Name:          "n",
		Status:        model.StatusRunning,
		ActiveTasks:   model.ActiveTaskSlice{{TaskID: "t1", TaskType: "sync"}},
	}
	p := EnvironmentToProto(env)
	require.NotNil(t, p)
	require.Len(t, p.ActiveTasks, 1)
	assert.Equal(t, "t1", p.ActiveTasks[0].TaskId)
}

func TestComponentInstanceToEnvironmentComponentWithDraft(t *testing.T) {
	assert.Nil(t, componentInstanceToEnvironmentComponentWithDraft(nil))
	at := time.Now()
	inst := &model.ComponentInstance{
		ComponentID: "x", Name: "n", Category: "c",
		Status: model.StatusRunning, HealthStatus: "h",
		HasPendingChanges: true, PendingChangeType: "add",
		LastEditedAt: &at, LastEditedBy: "u",
	}
	c := componentInstanceToEnvironmentComponentWithDraft(inst)
	require.NotNil(t, c)
	assert.Equal(t, "x", c.ComponentId)
	assert.NotNil(t, c.LastEditedAt)
}

func TestApplyDraftChangesToSaveCanvas(t *testing.T) {
	inst := &model.ComponentInstance{InputConfig: model.JSON(`{"a":1}`)}
	applyDraftChangesToSaveCanvas(inst, model.JSON(`{"a":2}`), "editor")
	assert.True(t, inst.HasPendingChanges)
	assert.Equal(t, model.PendingChangeTypeConfigUpdate, inst.PendingChangeType)
	applyDraftChangesToSaveCanvas(inst, model.JSON(`{"a":1}`), "e2")
}

// 从未成功部署（InputConfig 为空）时草稿配置变更应保持 add，与已部署后的 config_update 区分。
func TestApplyDraftChangesToSaveCanvas_NilInputConfigKeepsAdd(t *testing.T) {
	inst := &model.ComponentInstance{InputConfig: nil}
	applyDraftChangesToSaveCanvas(inst, model.JSON(`{"a":1}`), "editor")
	assert.True(t, inst.HasPendingChanges)
	assert.Equal(t, model.PendingChangeTypeAdd, inst.PendingChangeType)
}

func TestCompareConfigTree_Coverage(t *testing.T) {
	var ch []*FieldChange
	compareConfigTree("r", nil, nil, &ch)
	assert.Empty(t, ch)

	compareConfigTree("a", nil, map[string]interface{}{"k": float64(1)}, &ch)
	compareConfigTree("b", map[string]interface{}{"k": float64(1)}, nil, &ch)

	ch = nil
	compareConfigTree("c", float64(1), "text", &ch)
	require.NotEmpty(t, ch)

	ch = nil
	compareConfigTree("d", []interface{}{float64(1)}, []interface{}{float64(2)}, &ch)

	ch = nil
	compareConfigTree("e", float64(1), float64(1), &ch)
	assert.Empty(t, ch)

	ch = nil
	compareConfigTree("f", float64(1), float64(2), &ch)
	require.NotEmpty(t, ch)

	ch = nil
	compareConfigTree("g", map[string]interface{}{"x": float64(1)}, map[string]interface{}{"x": float64(2)}, &ch)
	require.NotEmpty(t, ch)
}

func TestSpecToInputConfig_NonNil(t *testing.T) {
	st, err := structpb.NewStruct(map[string]interface{}{"k": "v"})
	require.NoError(t, err)
	b, err := specToInputConfig(&pb.CanvasComponentSpec{InputConfig: st})
	require.NoError(t, err)
	assert.Contains(t, string(b), "k")
}
