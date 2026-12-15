// Package audit provides package functionality.
package audit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/audit"
	"github.com/Tencent/bk-env-governance/pkg/store/audit"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type MockAuditLogStore struct {
	mock.Mock
}

func (m *MockAuditLogStore) Create(ctx context.Context, log *model.AuditLog) error {
	args := m.Called(ctx, log)
	return args.Error(0)
}

func (m *MockAuditLogStore) BatchCreate(ctx context.Context, logs []*model.AuditLog) error {
	args := m.Called(ctx, logs)
	return args.Error(0)
}

func (m *MockAuditLogStore) Get(ctx context.Context, id uint64) (*model.AuditLog, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.AuditLog), args.Error(1)
}

func (m *MockAuditLogStore) GetByRequestID(ctx context.Context, requestID string) (*model.AuditLog, error) {
	args := m.Called(ctx, requestID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.AuditLog), args.Error(1)
}

func (m *MockAuditLogStore) List(
	ctx context.Context,
	opts *audit.AuditLogListOptions,
) ([]*model.AuditLog, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.AuditLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockAuditLogStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *audit.ListOptions,
) ([]*model.AuditLog, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.AuditLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockAuditLogStore) ListByResource(
	ctx context.Context,
	resourceType, resourceID string,
	opts *audit.ListOptions,
) ([]*model.AuditLog, int64, error) {
	args := m.Called(ctx, resourceType, resourceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.AuditLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockAuditLogStore) ListByOperator(
	ctx context.Context,
	operatorID string,
	opts *audit.ListOptions,
) ([]*model.AuditLog, int64, error) {
	args := m.Called(ctx, operatorID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.AuditLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockAuditLogStore) CountBySpace(
	ctx context.Context,
	spaceID string,
	rowAuthz *audit.RowAuthzFilter,
) (int64, error) {
	args := m.Called(ctx, spaceID, rowAuthz)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockAuditLogStore) CountByCategory(ctx context.Context, spaceID string, category string) (int64, error) {
	args := m.Called(ctx, spaceID, category)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockAuditLogStore) CountByResult(
	ctx context.Context,
	spaceID string,
	result string,
	rowAuthz *audit.RowAuthzFilter,
) (int64, error) {
	args := m.Called(ctx, spaceID, result, rowAuthz)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockAuditLogStore) GetStatistics(
	ctx context.Context,
	spaceID string,
	startTime, endTime time.Time,
	rowAuthz *audit.RowAuthzFilter,
) (map[string]int64, error) {
	args := m.Called(ctx, spaceID, startTime, endTime, rowAuthz)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]int64), args.Error(1)
}

func (m *MockAuditLogStore) DeleteOlderThan(ctx context.Context, before time.Time) (int64, error) {
	args := m.Called(ctx, before)
	return args.Get(0).(int64), args.Error(1)
}

type MockAlertRuleStore struct {
	mock.Mock
}

func (m *MockAlertRuleStore) Create(ctx context.Context, rule *model.AlertRule) error {
	args := m.Called(ctx, rule)
	return args.Error(0)
}

func (m *MockAlertRuleStore) Get(ctx context.Context, id uint64) (*model.AlertRule, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.AlertRule), args.Error(1)
}

func (m *MockAlertRuleStore) GetByName(ctx context.Context, name string) (*model.AlertRule, error) {
	args := m.Called(ctx, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.AlertRule), args.Error(1)
}

func (m *MockAlertRuleStore) Update(ctx context.Context, rule *model.AlertRule) error {
	args := m.Called(ctx, rule)
	return args.Error(0)
}

func (m *MockAlertRuleStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockAlertRuleStore) List(ctx context.Context, opts *audit.ListOptions) ([]*model.AlertRule, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.AlertRule), args.Get(1).(int64), args.Error(2)
}

func (m *MockAlertRuleStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *audit.ListOptions,
) ([]*model.AlertRule, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.AlertRule), args.Get(1).(int64), args.Error(2)
}

func (m *MockAlertRuleStore) ListActive(
	ctx context.Context,
	opts *audit.ListOptions,
) ([]*model.AlertRule, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.AlertRule), args.Get(1).(int64), args.Error(2)
}

func (m *MockAlertRuleStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockAlertRuleStore) UpdateLastTriggered(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockAlertRuleStore) Exists(ctx context.Context, name string) (bool, error) {
	args := m.Called(ctx, name)
	return args.Bool(0), args.Error(1)
}

type MockAlertStore struct {
	mock.Mock
}

func (m *MockAlertStore) Create(ctx context.Context, alert *model.Alert) error {
	args := m.Called(ctx, alert)
	return args.Error(0)
}

func (m *MockAlertStore) Get(ctx context.Context, id uint64) (*model.Alert, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Alert), args.Error(1)
}

func (m *MockAlertStore) GetByAlertID(ctx context.Context, alertID string) (*model.Alert, error) {
	args := m.Called(ctx, alertID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Alert), args.Error(1)
}

func (m *MockAlertStore) Update(ctx context.Context, alert *model.Alert) error {
	args := m.Called(ctx, alert)
	return args.Error(0)
}

func (m *MockAlertStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockAlertStore) List(ctx context.Context, opts *audit.ListOptions) ([]*model.Alert, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Alert), args.Get(1).(int64), args.Error(2)
}

func (m *MockAlertStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *audit.ListOptions,
) ([]*model.Alert, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Alert), args.Get(1).(int64), args.Error(2)
}

func (m *MockAlertStore) ListByRule(
	ctx context.Context,
	ruleID uint64,
	opts *audit.ListOptions,
) ([]*model.Alert, int64, error) {
	args := m.Called(ctx, ruleID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Alert), args.Get(1).(int64), args.Error(2)
}

func (m *MockAlertStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *audit.ListOptions,
) ([]*model.Alert, int64, error) {
	args := m.Called(ctx, status, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Alert), args.Get(1).(int64), args.Error(2)
}

func (m *MockAlertStore) ListUnresolved(ctx context.Context, opts *audit.ListOptions) ([]*model.Alert, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Alert), args.Get(1).(int64), args.Error(2)
}

func (m *MockAlertStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockAlertStore) Acknowledge(ctx context.Context, id uint64, acknowledger string) error {
	args := m.Called(ctx, id, acknowledger)
	return args.Error(0)
}

func (m *MockAlertStore) Resolve(ctx context.Context, id uint64, resolver, note string) error {
	args := m.Called(ctx, id, resolver, note)
	return args.Error(0)
}

func (m *MockAlertStore) CountByStatus(ctx context.Context, status string) (int64, error) {
	args := m.Called(ctx, status)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockAlertStore) CountUnresolved(ctx context.Context, spaceID string) (int64, error) {
	args := m.Called(ctx, spaceID)
	return args.Get(0).(int64), args.Error(1)
}

func TestService_RecordAuditLog_Success(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	service := NewService(WithAuditLogStore(logStore))

	before, _ := structpb.NewStruct(map[string]interface{}{
		"name":   "old",
		"status": "stopped",
	})
	after, _ := structpb.NewStruct(map[string]interface{}{
		"name":   "new",
		"status": "running",
	})

	req := &pb.RecordAuditLogRequest{
		SpaceId:      "1",
		RequestId:    "req-123",
		Category:     "resource",
		Action:       "update",
		ResourceType: "environment",
		ResourceId:   "env-1",
		ResourceName: "env",
		Operator: &pb.Operator{
			UserId:   "user-1",
			Username: "admin",
		},
		Result:      "success",
		BeforeState: before,
		AfterState:  after,
	}

	logStore.On("Create", mock.Anything, mock.MatchedBy(func(log *model.AuditLog) bool {
		return log.RequestID == "req-123" && len(log.ChangedFields) == 2
	})).Run(func(args mock.Arguments) {
		args.Get(1).(*model.AuditLog).ID = 100
	}).Return(nil)

	resp, err := service.RecordAuditLog(context.Background(), req)
	assert.NoError(t, err)
	assert.Equal(t, "100", resp.LogId)
	logStore.AssertExpectations(t)
}

func TestService_CreateAlertRule_NameExists(t *testing.T) {
	t.Parallel()

	ruleStore := new(MockAlertRuleStore)
	service := NewService(WithAlertRuleStore(ruleStore))

	ruleStore.On("Exists", mock.Anything, "duplicate").Return(true, nil)

	_, err := service.CreateAlertRule(context.Background(), &pb.CreateAlertRuleRequest{
		Name:      "duplicate",
		Condition: &pb.AlertCondition{},
		Notification: &pb.AlertNotification{
			Channels:   []string{"email"},
			Recipients: []string{"admin@example.com"},
		},
		Priority: "high",
	})
	assert.ErrorIs(t, err, ErrAlertRuleNameExists)
}

func TestService_AcknowledgeAlert_AlreadyResolved(t *testing.T) {
	t.Parallel()

	alertStore := new(MockAlertStore)
	service := NewService(WithAlertStore(alertStore))

	alertStore.On("Get", mock.Anything, uint64(10)).Return(
		&model.Alert{BaseModel: model.BaseModel{ID: 10}, Status: "resolved"},
		nil,
	)

	_, err := service.AcknowledgeAlert(context.Background(), &pb.AcknowledgeAlertRequest{AlertId: "10"})
	assert.ErrorIs(t, err, ErrAlertAlreadyProcessed)
}

func TestService_ResolveAlert_Success(t *testing.T) {
	t.Parallel()

	alertStore := new(MockAlertStore)
	service := NewService(WithAlertStore(alertStore))

	alertStore.On("Get", mock.Anything, uint64(11)).Return(
		&model.Alert{BaseModel: model.BaseModel{ID: 11}, Status: "pending"},
		nil,
	).Once()
	alertStore.On("Resolve", mock.Anything, uint64(11), "system", "done").Return(nil)
	alertStore.On("Get", mock.Anything, uint64(11)).Return(
		&model.Alert{BaseModel: model.BaseModel{ID: 11}, Status: "resolved"},
		nil,
	).Once()

	resp, err := service.ResolveAlert(context.Background(), &pb.ResolveAlertRequest{
		AlertId:        "11",
		ResolutionNote: "done",
	})
	assert.NoError(t, err)
	assert.NotNil(t, resp.Alert)
	assert.Equal(t, "resolved", resp.Alert.Status)
}

func TestCalculateDiff(t *testing.T) {
	t.Parallel()

	before := map[string]interface{}{"name": "old", "count": 1}
	after := map[string]interface{}{"name": "new", "count": 1, "extra": "x"}

	diff, fields := calculateDiff(before, after)
	assert.Len(t, diff.ChangedFields, 2)
	assert.Len(t, fields, 2)
}

func TestCalculateDiff_NilMapsAndRemovals(t *testing.T) {
	t.Parallel()

	d, f := calculateDiff(nil, nil)
	assert.Empty(t, d.ChangedFields)
	assert.Empty(t, f)

	d, _ = calculateDiff(nil, map[string]interface{}{"a": 1})
	assert.Len(t, d.ChangedFields, 1)
	assert.Equal(t, "a", d.ChangedFields[0].Field)

	d, _ = calculateDiff(map[string]interface{}{"x": 2}, nil)
	assert.Len(t, d.ChangedFields, 1)
	assert.Equal(t, "x", d.ChangedFields[0].Field)

	onlyBefore := map[string]interface{}{"gone": 1}
	onlyAfter := map[string]interface{}{"gone": 1}
	diffSame, _ := calculateDiff(onlyBefore, onlyAfter)
	assert.Empty(t, diffSame.ChangedFields)

	removedKey := map[string]interface{}{"k": 1}
	afterRemove := map[string]interface{}{}
	d, f = calculateDiff(removedKey, afterRemove)
	assert.Len(t, d.ChangedFields, 1)
	assert.Contains(t, f, "k")
}

func TestService_WithNow_OptionApplied(t *testing.T) {
	t.Parallel()

	fixed := time.Unix(100, 0).UTC()
	svc := NewService(WithAuditLogStore(new(MockAuditLogStore)), WithNow(func() time.Time { return fixed }))
	require.NotNil(t, svc)
}

func TestService_RecordAuditLog_NoStore(t *testing.T) {
	t.Parallel()

	svc := NewService()
	_, err := svc.RecordAuditLog(context.Background(), &pb.RecordAuditLogRequest{})
	assert.ErrorContains(t, err, "not initialized")
}

func TestService_RecordAuditLog_ValidationAndCreateError(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	svc := NewService(WithAuditLogStore(logStore))

	_, err := svc.RecordAuditLog(context.Background(), &pb.RecordAuditLogRequest{RequestId: ""})
	assert.ErrorContains(t, err, "request_id")

	req := validRecordReq(t)
	logStore.On("Create", mock.Anything, mock.Anything).Return(errors.New("db"))

	_, err = svc.RecordAuditLog(context.Background(), req)
	assert.Error(t, err)
}

func TestService_BatchRecordAuditLogs_Edges(t *testing.T) {
	t.Parallel()

	svc := NewService(WithAuditLogStore(new(MockAuditLogStore)))
	_, err := svc.BatchRecordAuditLogs(context.Background(), nil)
	assert.NoError(t, err)

	r, err := svc.BatchRecordAuditLogs(context.Background(), &pb.BatchRecordAuditLogsRequest{Logs: nil})
	assert.NoError(t, err)
	assert.Empty(t, r.LogIds)

	logStore := new(MockAuditLogStore)
	svc2 := NewService(WithAuditLogStore(logStore))
	_, err = svc2.BatchRecordAuditLogs(context.Background(), &pb.BatchRecordAuditLogsRequest{
		Logs: []*pb.RecordAuditLogRequest{{RequestId: ""}},
	})
	assert.Error(t, err)

	logStore2 := new(MockAuditLogStore)
	svc3 := NewService(WithAuditLogStore(logStore2))
	req := validRecordReq(t)
	logStore2.On("BatchCreate", mock.Anything, mock.Anything).Return(errors.New("batch err"))
	_, err = svc3.BatchRecordAuditLogs(context.Background(), &pb.BatchRecordAuditLogsRequest{
		Logs: []*pb.RecordAuditLogRequest{req},
	})
	assert.Error(t, err)
}

func TestService_ListAuditLogs_OrderSortAndErrors(t *testing.T) {
	t.Parallel()

	ctx := testIncomingCtxWithUser("u1")
	logStore := new(MockAuditLogStore)
	svc := auditTestSvc(logStore)

	_, err := svc.ListAuditLogs(ctx, &pb.ListAuditLogsRequest{
		SpaceId: "1", SortBy: "not_a_column",
	})
	assert.ErrorContains(t, err, "invalid sort_by")

	logStore.On("List", mock.Anything, mock.MatchedBy(func(o *audit.AuditLogListOptions) bool {
		return o.OrderBy == "created_at asc" && o.RowAuthz == nil
	})).Return([]*model.AuditLog{}, int64(0), nil)

	_, err = svc.ListAuditLogs(ctx, &pb.ListAuditLogsRequest{
		SpaceId: "1", SortBy: "created_at", SortOrder: "asc",
	})
	assert.NoError(t, err)

	logStore2 := new(MockAuditLogStore)
	svc2 := auditTestSvc(logStore2)
	logStore2.On("List", mock.Anything, mock.Anything).Return(([]*model.AuditLog)(nil), int64(0), errors.New("list"))

	_, err = svc2.ListAuditLogs(ctx, &pb.ListAuditLogsRequest{SpaceId: "1"})
	assert.Error(t, err)

	logStore3 := new(MockAuditLogStore)
	svc3 := auditTestSvc(logStore3)
	logStore3.On("List", mock.Anything, mock.Anything).Return([]*model.AuditLog{
		{BaseModel: model.BaseModel{ID: 1}, BeforeState: model.JSON("{")},
	}, int64(1), nil)

	_, err = svc3.ListAuditLogs(ctx, &pb.ListAuditLogsRequest{SpaceId: "1"})
	assert.Error(t, err) // invalid JSON for struct
}

func TestService_ListAuditLogs_Keyword(t *testing.T) {
	t.Parallel()

	ctx := testIncomingCtxWithUser("u1")
	logStore := new(MockAuditLogStore)
	svc := auditTestSvc(logStore)

	logStore.On("List", mock.Anything, mock.MatchedBy(func(o *audit.AuditLogListOptions) bool {
		return o.SpaceID == "1" && o.Keyword == "sandbox-01" && o.Category == ""
	})).Return([]*model.AuditLog{}, int64(0), nil)

	_, err := svc.ListAuditLogs(ctx, &pb.ListAuditLogsRequest{
		SpaceId: "1",
		Keyword: "  sandbox-01  ",
	})
	assert.NoError(t, err)
	logStore.AssertExpectations(t)
}

func TestService_GetAuditLog_Errors(t *testing.T) {
	t.Parallel()

	svc := NewService(WithAuditLogStore(new(MockAuditLogStore)))
	_, err := svc.GetAuditLog(context.Background(), &pb.GetAuditLogRequest{LogId: "abc"})
	assert.ErrorContains(t, err, "invalid log_id")

	logStore := new(MockAuditLogStore)
	svc2 := NewService(WithAuditLogStore(logStore))
	logStore.On("Get", mock.Anything, uint64(1)).Return((*model.AuditLog)(nil), errors.New("e"))
	_, err = svc2.GetAuditLog(context.Background(), &pb.GetAuditLogRequest{LogId: "1"})
	assert.Error(t, err)

	logStore2 := new(MockAuditLogStore)
	svc3 := NewService(WithAuditLogStore(logStore2))
	logStore2.On("Get", mock.Anything, uint64(2)).Return((*model.AuditLog)(nil), nil)
	_, err = svc3.GetAuditLog(context.Background(), &pb.GetAuditLogRequest{LogId: "2"})
	assert.ErrorIs(t, err, ErrAuditLogNotFound)
}

func TestService_GetResourceHistory_Errors(t *testing.T) {
	t.Parallel()

	svc := NewService(WithAuditLogStore(new(MockAuditLogStore)))
	_, err := svc.GetResourceHistory(context.Background(), &pb.GetResourceHistoryRequest{})
	assert.ErrorContains(t, err, "required")

	logStore := new(MockAuditLogStore)
	svc2 := NewService(WithAuditLogStore(logStore))
	logStore.On("List", mock.Anything, mock.Anything).Return(([]*model.AuditLog)(nil), int64(0), errors.New("x"))
	_, err = svc2.GetResourceHistory(context.Background(), &pb.GetResourceHistoryRequest{
		ResourceType: "t", ResourceId: "id",
	})
	assert.Error(t, err)
}

func TestService_GetAuditStatistics_CountAndGroupBy(t *testing.T) {
	t.Parallel()

	ctx := testIncomingCtxWithUser("u1")
	logStore := new(MockAuditLogStore)
	svc := auditTestSvc(logStore)

	logStore.On("CountBySpace", mock.Anything, "s", (*audit.RowAuthzFilter)(nil)).Return(int64(0), errors.New("c"))
	_, err := svc.GetAuditStatistics(ctx, &pb.GetAuditStatisticsRequest{SpaceId: "s"})
	assert.Error(t, err)

	logStore2 := new(MockAuditLogStore)
	svc2 := auditTestSvc(logStore2)
	logStore2.On("CountBySpace", mock.Anything, "s", (*audit.RowAuthzFilter)(nil)).Return(int64(4), nil)
	logStore2.On("CountByResult", mock.Anything, "s", "success", (*audit.RowAuthzFilter)(nil)).Return(int64(0), nil)
	logStore2.On("CountByResult", mock.Anything, "s", "failed", (*audit.RowAuthzFilter)(nil)).Return(int64(0), nil)
	logStore2.On("CountByResult", mock.Anything, "s", "denied", (*audit.RowAuthzFilter)(nil)).Return(int64(0), nil)
	logStore2.On(
		"GetStatistics",
		mock.Anything,
		"s",
		mock.Anything,
		mock.Anything,
		(*audit.RowAuthzFilter)(nil),
	).Return(map[string]int64{
		"category_a": 2, "category_b": 2,
	}, nil)

	out, err := svc2.GetAuditStatistics(ctx, &pb.GetAuditStatisticsRequest{
		SpaceId: "s", GroupBy: "category",
	})
	require.NoError(t, err)
	assert.Len(t, out.Items, 2)

	logStore3 := new(MockAuditLogStore)
	svc3 := auditTestSvc(logStore3)
	logStore3.On("CountBySpace", mock.Anything, "s", (*audit.RowAuthzFilter)(nil)).Return(int64(2), nil)
	logStore3.On("CountByResult", mock.Anything, "s", "success", (*audit.RowAuthzFilter)(nil)).Return(int64(0), nil)
	logStore3.On("CountByResult", mock.Anything, "s", "failed", (*audit.RowAuthzFilter)(nil)).Return(int64(0), nil)
	logStore3.On("CountByResult", mock.Anything, "s", "denied", (*audit.RowAuthzFilter)(nil)).Return(int64(0), nil)
	logStore3.On(
		"GetStatistics",
		mock.Anything,
		"s",
		mock.Anything,
		mock.Anything,
		(*audit.RowAuthzFilter)(nil),
	).Return(map[string]int64{
		"result_ok": 2,
	}, nil)

	out2, err := svc3.GetAuditStatistics(ctx, &pb.GetAuditStatisticsRequest{
		SpaceId: "s", GroupBy: "result",
	})
	require.NoError(t, err)
	assert.Len(t, out2.Items, 1)
}

func TestService_CreateAlertRule_Errors(t *testing.T) {
	t.Parallel()

	svc := NewService(WithAlertRuleStore(new(MockAlertRuleStore)))
	_, err := svc.CreateAlertRule(context.Background(), &pb.CreateAlertRuleRequest{Name: ""})
	assert.ErrorContains(t, err, "name is required")

	ruleStore := new(MockAlertRuleStore)
	svc2 := NewService(WithAlertRuleStore(ruleStore))
	ruleStore.On("Exists", mock.Anything, "n").Return(false, errors.New("exists err"))
	_, err = svc2.CreateAlertRule(context.Background(), &pb.CreateAlertRuleRequest{
		Name: "n", Condition: &pb.AlertCondition{}, Notification: &pb.AlertNotification{},
	})
	assert.Error(t, err)

	ruleStore2 := new(MockAlertRuleStore)
	svc3 := NewService(WithAlertRuleStore(ruleStore2))
	ruleStore2.On("Exists", mock.Anything, "n").Return(false, nil)
	ruleStore2.On("Create", mock.Anything, mock.MatchedBy(func(r *model.AlertRule) bool {
		return r.Priority == "medium"
	})).Return(nil).Run(func(a mock.Arguments) {
		a.Get(1).(*model.AlertRule).ID = 9
	})
	out, err := svc3.CreateAlertRule(context.Background(), &pb.CreateAlertRuleRequest{
		Name: "n", Condition: &pb.AlertCondition{}, Notification: &pb.AlertNotification{},
		Priority: "",
	})
	require.NoError(t, err)
	assert.Equal(t, "medium", out.Rule.Priority)
}

func TestService_UpdateAlertRule_Errors(t *testing.T) {
	t.Parallel()

	svc := NewService(WithAlertRuleStore(new(MockAlertRuleStore)))
	_, err := svc.UpdateAlertRule(context.Background(), &pb.UpdateAlertRuleRequest{RuleId: "x"})
	assert.ErrorContains(t, err, "invalid rule_id")

	ruleStore := new(MockAlertRuleStore)
	svc2 := NewService(WithAlertRuleStore(ruleStore))
	ruleStore.On("Get", mock.Anything, uint64(1)).Return((*model.AlertRule)(nil), nil)
	_, err = svc2.UpdateAlertRule(context.Background(), &pb.UpdateAlertRuleRequest{RuleId: "1"})
	assert.ErrorIs(t, err, ErrAlertRuleNotFound)

	ruleStore2 := new(MockAlertRuleStore)
	svc3 := NewService(WithAlertRuleStore(ruleStore2))
	ruleStore2.On("Get", mock.Anything, uint64(2)).Return(
		&model.AlertRule{BaseModel: model.BaseModel{ID: 2}, Name: "old"},
		nil,
	)
	ruleStore2.On("Exists", mock.Anything, "new").Return(true, nil)
	_, err = svc3.UpdateAlertRule(context.Background(), &pb.UpdateAlertRuleRequest{RuleId: "2", Name: "new"})
	assert.ErrorIs(t, err, ErrAlertRuleNameExists)
}

func TestService_DeleteAlertRule_Errors(t *testing.T) {
	t.Parallel()

	svc := NewService(WithAlertRuleStore(new(MockAlertRuleStore)))
	err := svc.DeleteAlertRule(context.Background(), &pb.DeleteAlertRuleRequest{RuleId: "z"})
	assert.ErrorContains(t, err, "invalid rule_id")
}

func TestService_GetAlertRule_NotFound(t *testing.T) {
	t.Parallel()

	ruleStore := new(MockAlertRuleStore)
	svc := NewService(WithAlertRuleStore(ruleStore))
	ruleStore.On("Get", mock.Anything, uint64(3)).Return((*model.AlertRule)(nil), nil)
	_, err := svc.GetAlertRule(context.Background(), &pb.GetAlertRuleRequest{RuleId: "3"})
	assert.ErrorIs(t, err, ErrAlertRuleNotFound)
}

func TestService_ListAlertRules_Filters(t *testing.T) {
	t.Parallel()

	ruleStore := new(MockAlertRuleStore)
	svc := NewService(WithAlertRuleStore(ruleStore))
	ruleStore.On("List", mock.Anything, mock.MatchedBy(func(o *audit.ListOptions) bool {
		return o.Filters["space_id"] == "sp" && o.Filters["status"] == "active" && o.Filters["priority"] == "high"
	})).Return([]*model.AlertRule{}, int64(0), nil)

	_, err := svc.ListAlertRules(context.Background(), &pb.ListAlertRulesRequest{
		SpaceId: "sp", Status: "active", Priority: "high",
	})
	assert.NoError(t, err)
}

func TestService_EnableDisableAlertRule_Errors(t *testing.T) {
	t.Parallel()

	ruleStore := new(MockAlertRuleStore)
	svc := NewService(WithAlertRuleStore(ruleStore))
	ruleStore.On("UpdateStatus", mock.Anything, uint64(1), model.StatusActive).Return(errors.New("us"))
	_, err := svc.EnableAlertRule(context.Background(), &pb.EnableAlertRuleRequest{RuleId: "1"})
	assert.Error(t, err)

	ruleStore2 := new(MockAlertRuleStore)
	svc2 := NewService(WithAlertRuleStore(ruleStore2))
	ruleStore2.On("UpdateStatus", mock.Anything, uint64(2), model.StatusActive).Return(nil)
	ruleStore2.On("Get", mock.Anything, uint64(2)).Return((*model.AlertRule)(nil), nil)
	_, err = svc2.EnableAlertRule(context.Background(), &pb.EnableAlertRuleRequest{RuleId: "2"})
	assert.ErrorIs(t, err, ErrAlertRuleNotFound)
}

func TestService_ListAlerts_InvalidRuleID(t *testing.T) {
	t.Parallel()

	svc := NewService(WithAlertStore(new(MockAlertStore)))
	_, err := svc.ListAlerts(context.Background(), &pb.ListAlertsRequest{RuleId: "bad"})
	assert.ErrorContains(t, err, "invalid rule_id")
}

func TestService_GetAlert_WithTriggeredLogs(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	alertStore := new(MockAlertStore)
	svc := NewService(WithAuditLogStore(logStore), WithAlertStore(alertStore))

	alertStore.On("Get", mock.Anything, uint64(7)).Return(&model.Alert{
		BaseModel:       model.BaseModel{ID: 7},
		AlertID:         "a7",
		Status:          "pending",
		TriggeredLogIDs: model.StringSlice{"notnum", "99"},
	}, nil)
	logStore.On("Get", mock.Anything, uint64(99)).Return(&model.AuditLog{
		BaseModel: model.BaseModel{ID: 99}, RequestID: "r", SpaceID: "1", Category: "c", Action: "a",
		ResourceType: "t", ResourceID: "i", ResourceName: "n", Result: "success",
	}, nil)

	out, err := svc.GetAlert(context.Background(), &pb.GetAlertRequest{AlertId: "7"})
	require.NoError(t, err)
	assert.Len(t, out.TriggeredLogs, 1)
}

func TestService_GetAlert_NotFound(t *testing.T) {
	t.Parallel()

	alertStore := new(MockAlertStore)
	svc := NewService(WithAlertStore(alertStore))
	alertStore.On("Get", mock.Anything, uint64(8)).Return((*model.Alert)(nil), nil)
	_, err := svc.GetAlert(context.Background(), &pb.GetAlertRequest{AlertId: "8"})
	assert.ErrorIs(t, err, ErrAlertNotFound)
}

func TestService_AcknowledgeAlert_Errors(t *testing.T) {
	t.Parallel()

	alertStore := new(MockAlertStore)
	svc := NewService(WithAlertStore(alertStore))
	alertStore.On("Get", mock.Anything, uint64(1)).Return((*model.Alert)(nil), nil)
	_, err := svc.AcknowledgeAlert(context.Background(), &pb.AcknowledgeAlertRequest{AlertId: "1"})
	assert.ErrorIs(t, err, ErrAlertNotFound)

	alertStore2 := new(MockAlertStore)
	svc2 := NewService(WithAlertStore(alertStore2))
	alertStore2.On("Get", mock.Anything, uint64(2)).Return(
		&model.Alert{BaseModel: model.BaseModel{ID: 2}, Status: "pending"},
		nil,
	)
	alertStore2.On("Acknowledge", mock.Anything, uint64(2), "system").Return(errors.New("ack"))
	_, err = svc2.AcknowledgeAlert(context.Background(), &pb.AcknowledgeAlertRequest{AlertId: "2"})
	assert.Error(t, err)
}

func TestService_ResolveAlert_AlreadyResolved(t *testing.T) {
	t.Parallel()

	alertStore := new(MockAlertStore)
	svc := NewService(WithAlertStore(alertStore))
	alertStore.On("Get", mock.Anything, uint64(3)).Return(
		&model.Alert{BaseModel: model.BaseModel{ID: 3}, Status: "resolved"},
		nil,
	)
	_, err := svc.ResolveAlert(context.Background(), &pb.ResolveAlertRequest{AlertId: "3"})
	assert.ErrorIs(t, err, ErrAlertAlreadyProcessed)
}

func TestConvertAuditLogToProto_DiffAndJSON(t *testing.T) {
	t.Parallel()

	log := &model.AuditLog{
		BaseModel: model.BaseModel{ID: 5}, RequestID: "r", SpaceID: "1", Category: "c", Action: "a",
		ResourceType: "t", ResourceID: "i", ResourceName: "n", Result: "success",
		Diff: model.JSON(`{"changed_fields":[{"field":"f","old_value":1,"new_value":2}]}`),
	}
	p, err := convertAuditLogToProto(log)
	require.NoError(t, err)
	require.NotNil(t, p.Diff)
	assert.Len(t, p.Diff.ChangedFields, 1)
}

func TestConvertAlertRuleToProto_Threshold(t *testing.T) {
	t.Parallel()

	rule := &model.AlertRule{
		BaseModel: model.BaseModel{ID: 1}, Name: "n", Status: "active",
		Condition:    model.AlertCondition{Threshold: 3, TimeWindow: 60},
		Notification: model.AlertNotification{Channels: []string{"email"}},
	}
	p, err := convertAlertRuleToProto(rule)
	require.NoError(t, err)
	require.NotNil(t, p.Condition.Threshold)
	assert.Equal(t, int32(3), p.Condition.Threshold.Count)
}

func TestConvertAlertToProto_RuleIDAndEmptyAlertID(t *testing.T) {
	t.Parallel()

	a := &model.Alert{
		BaseModel: model.BaseModel{ID: 12}, RuleID: 5, Status: "x",
		Details: model.JSON(`{"k":"v"}`),
	}
	p, err := convertAlertToProto(a)
	require.NoError(t, err)
	assert.Equal(t, "5", p.RuleId)
	assert.Equal(t, "12", p.Id)

	_, err = convertAlertToProto(&model.Alert{Details: model.JSON(`{`)})
	assert.Error(t, err)
}

func TestConditionNotificationFromPB(t *testing.T) {
	t.Parallel()

	assert.Equal(t, model.AlertCondition{}, conditionFromPB(nil))
	c := conditionFromPB(&pb.AlertCondition{
		Category: []string{"c"}, Threshold: &pb.AlertThreshold{Count: 2, TimeWindow: 9},
	})
	assert.Equal(t, 2, c.Threshold)
	assert.Equal(t, 9, c.TimeWindow)

	assert.Equal(t, model.AlertNotification{}, notificationFromPB(nil))
	n := notificationFromPB(&pb.AlertNotification{Channels: []string{"x"}, Recipients: []string{"y"}, Template: "t"})
	assert.Equal(t, model.StringSlice{"x"}, n.Channels)
}

func TestToTimestamp(t *testing.T) {
	t.Parallel()

	assert.Nil(t, toTimestamp(nil))
	tt := time.Unix(1, 0).UTC()
	assert.NotNil(t, toTimestamp(&tt))
}

func TestService_ListAuditLogs_TimestampFilter(t *testing.T) {
	t.Parallel()

	ctx := testIncomingCtxWithUser("u1")
	logStore := new(MockAuditLogStore)
	svc := auditTestSvc(logStore)
	ts := timestamppb.New(time.Unix(10, 0).UTC())
	logStore.On("List", mock.Anything, mock.MatchedBy(func(o *audit.AuditLogListOptions) bool {
		return o.StartTime != nil && o.EndTime != nil
	})).Return([]*model.AuditLog{}, int64(0), nil)

	_, err := svc.ListAuditLogs(ctx, &pb.ListAuditLogsRequest{
		SpaceId: "1", StartTime: ts, EndTime: ts,
	})
	assert.NoError(t, err)
}

func validRecordReq(t *testing.T) *pb.RecordAuditLogRequest {
	t.Helper()
	return &pb.RecordAuditLogRequest{
		RequestId: "r1", Category: "c", Action: "a", ResourceType: "t", ResourceId: "i", ResourceName: "n",
		Operator: &pb.Operator{UserId: "u", Username: "x"}, Result: "success",
	}
}
