// Package credential provides package functionality.
package credential

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
)

func TestValidateCreateRequest_MissingFields(t *testing.T) {
	t.Parallel()
	data, _ := structpb.NewStruct(map[string]interface{}{"k": "v"})

	t.Run("space_id", func(t *testing.T) {
		err := ValidateCreateRequest(&pb.CreateCredentialRequest{
			Name: "ab", DisplayName: "d", Type: "t", Data: data, Scope: &pb.CredentialScope{Type: "space"},
		})
		assert.Error(t, err)
	})

	t.Run("display_name optional", func(t *testing.T) {
		err := ValidateCreateRequest(&pb.CreateCredentialRequest{
			SpaceId: "1", Name: "ab", Type: "t", Data: data, Scope: &pb.CredentialScope{Type: "space"},
		})
		assert.NoError(t, err)
	})

	t.Run("type", func(t *testing.T) {
		err := ValidateCreateRequest(&pb.CreateCredentialRequest{
			SpaceId: "1", Name: "ab", DisplayName: "d", Data: data, Scope: &pb.CredentialScope{Type: "space"},
		})
		assert.Error(t, err)
	})

	t.Run("data nil", func(t *testing.T) {
		err := ValidateCreateRequest(&pb.CreateCredentialRequest{
			SpaceId: "1", Name: "ab", DisplayName: "d", Type: "t", Scope: &pb.CredentialScope{Type: "space"},
		})
		assert.Error(t, err)
	})

	t.Run("data empty fields", func(t *testing.T) {
		empty, _ := structpb.NewStruct(map[string]interface{}{})
		err := ValidateCreateRequest(&pb.CreateCredentialRequest{
			SpaceId: "1", Name: "ab", DisplayName: "d", Type: "t", Data: empty, Scope: &pb.CredentialScope{Type: "space"},
		})
		assert.Error(t, err)
	})

	t.Run("scope nil", func(t *testing.T) {
		err := ValidateCreateRequest(&pb.CreateCredentialRequest{
			SpaceId: "1", Name: "ab", DisplayName: "d", Type: "t", Data: data,
		})
		assert.Error(t, err)
	})
}

func TestValidateCreateRequest_InvalidScope(t *testing.T) {
	t.Parallel()
	data, _ := structpb.NewStruct(map[string]interface{}{"k": "v"})
	err := ValidateCreateRequest(&pb.CreateCredentialRequest{
		SpaceId: "1", Name: "ab", DisplayName: "d", Type: "t", Data: data,
		Scope: &pb.CredentialScope{Type: "invalid"},
	})
	assert.Error(t, err)
}

func TestValidateUpdateRequest_MissingSpaceOrID(t *testing.T) {
	t.Parallel()
	assert.Error(t, ValidateUpdateRequest(&pb.UpdateCredentialRequest{CredentialId: "1"}))
	assert.Error(t, ValidateUpdateRequest(&pb.UpdateCredentialRequest{SpaceId: "1"}))
}

func TestValidateUpdateRequest_ScopeValidatedWhenPresent(t *testing.T) {
	t.Parallel()
	err := ValidateUpdateRequest(&pb.UpdateCredentialRequest{
		SpaceId: "1", CredentialId: "1",
		Scope: &pb.CredentialScope{Type: "environment"},
	})
	assert.Error(t, err)
}

func TestValidateScope_InvalidType(t *testing.T) {
	t.Parallel()
	err := ValidateScope(&pb.CredentialScope{Type: "bad"})
	assert.Error(t, err)
}

func TestValidateScope_EnvironmentWithoutIDs(t *testing.T) {
	t.Parallel()
	err := ValidateScope(&pb.CredentialScope{Type: "environment"})
	assert.Error(t, err)
}

func TestValidateGetDataRequest_MissingFields(t *testing.T) {
	t.Parallel()
	assert.Error(t, ValidateGetDataRequest(&pb.GetCredentialDataRequest{CredentialId: "1", Purpose: "p"}))
	assert.Error(t, ValidateGetDataRequest(&pb.GetCredentialDataRequest{SpaceId: "1", Purpose: "p"}))
	assert.Error(t, ValidateGetDataRequest(&pb.GetCredentialDataRequest{SpaceId: "1", CredentialId: "1"}))
}

func TestValidateRotationConfig_EnabledInvalidIntervals(t *testing.T) {
	t.Parallel()
	assert.Error(t, ValidateRotationConfig(&pb.RotationConfig{Enabled: true, IntervalDays: 0}))
	assert.Error(t, ValidateRotationConfig(&pb.RotationConfig{Enabled: true, IntervalDays: 400}))
	assert.Error(t, ValidateRotationConfig(&pb.RotationConfig{Enabled: true, IntervalDays: 10, NotifyBeforeDays: -1}))
	assert.Error(t, ValidateRotationConfig(&pb.RotationConfig{Enabled: true, IntervalDays: 10, NotifyBeforeDays: 40}))
}

func TestValidateRecordUsageRequest_MissingAndInvalid(t *testing.T) {
	t.Parallel()
	base := &pb.RecordUsageRequest{SpaceId: "1", UserId: "u", Action: "read", Result: "success"}
	assert.Error(t, ValidateRecordUsageRequest(&pb.RecordUsageRequest{
		SpaceId: base.SpaceId, UserId: base.UserId, Action: base.Action, Result: base.Result,
	}))
	assert.Error(t, ValidateRecordUsageRequest(&pb.RecordUsageRequest{
		CredentialId: "1", UserId: base.UserId, Action: base.Action, Result: base.Result,
	}))
	assert.Error(t, ValidateRecordUsageRequest(&pb.RecordUsageRequest{
		CredentialId: "1", SpaceId: base.SpaceId, Action: base.Action, Result: base.Result,
	}))
	assert.Error(t, ValidateRecordUsageRequest(&pb.RecordUsageRequest{
		CredentialId: "1", SpaceId: base.SpaceId, UserId: base.UserId, Result: base.Result,
	}))
	assert.Error(t, ValidateRecordUsageRequest(&pb.RecordUsageRequest{
		CredentialId: "1", SpaceId: base.SpaceId, UserId: base.UserId, Action: "bad", Result: base.Result,
	}))
	assert.Error(t, ValidateRecordUsageRequest(&pb.RecordUsageRequest{
		CredentialId: "1", SpaceId: base.SpaceId, UserId: base.UserId, Action: "read", Result: "bad",
	}))
}

func TestValidateListUsageLogsRequest_EmptySpace(t *testing.T) {
	t.Parallel()
	assert.Error(t, ValidateListUsageLogsRequest(&pb.ListUsageLogsRequest{}))
}
