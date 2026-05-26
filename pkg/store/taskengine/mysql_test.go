// Package taskengine provides package functionality.
package taskengine

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func TestMetadataStore_CRUDAndCAS(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	s := NewMySQLMetadataStore(db)
	ctx := context.Background()

	row := &model.TaskEngineMetadata{
		ProjectID: "p1",
		TaskID:    "t1",
		Status:    "init",
		DagJSON:   model.JSON([]byte(`{"id":"t1","name":"t1","tasks":[]}`)),
	}
	if err := s.Create(ctx, row); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetByProjectAndTask(ctx, "p1", "t1")
	if err != nil || got == nil || got.Status != "init" {
		t.Fatalf("GetByProjectAndTask: %+v err=%v", got, err)
	}
	ok, err := s.TryTransitionStatus(ctx, "p1", "t1", "init", "starting")
	if err != nil || !ok {
		t.Fatalf("TryTransitionStatus: ok=%v err=%v", ok, err)
	}
	ok, err = s.TryTransitionStatus(ctx, "p1", "t1", "init", "running")
	if err != nil || ok {
		t.Fatalf("second transition from init should fail: ok=%v err=%v", ok, err)
	}
	claimed, err := s.TryClaimCallbackNotified(ctx, "p1", "t1")
	if err != nil || !claimed {
		t.Fatalf("TryClaimCallbackNotified first: %v %v", claimed, err)
	}
	claimed, err = s.TryClaimCallbackNotified(ctx, "p1", "t1")
	if err != nil || claimed {
		t.Fatalf("TryClaimCallbackNotified second should fail: %v %v", claimed, err)
	}
}

// TestMetadataStore_FreshAutoMigrate_DefaultCallbackNotifiedFalse 空库 AutoMigrate 后插入行，
// callback_notified 默认为 false，满足 hook / GetTask fallback 去重 CAS 的前置条件。
func TestMetadataStore_FreshAutoMigrate_DefaultCallbackNotifiedFalse(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	s := NewMySQLMetadataStore(db)
	ctx := context.Background()

	row := &model.TaskEngineMetadata{
		ProjectID: "p0",
		TaskID:    "t0",
		Status:    "success",
		DagJSON:   model.JSON([]byte(`{"id":"t0","name":"t0","tasks":[]}`)),
	}
	require.NoError(t, s.Create(ctx, row))
	got, err := s.GetByProjectAndTask(ctx, "p0", "t0")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.False(t, got.CallbackNotified)
}
