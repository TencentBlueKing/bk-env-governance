// Package audit provides package functionality.
package audit

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"

	pb "github.com/Tencent/bk-env-governance/api/proto/audit"
	"github.com/Tencent/bk-env-governance/pkg/store/audit"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
)

// mockExportStream implements pb.AuditService_ExportAuditLogsStream for testing.
type mockExportStream struct {
	ctx  context.Context
	sent []*pb.ExportAuditLogsResponse
}

func (m *mockExportStream) Context() context.Context  { return m.ctx }
func (m *mockExportStream) SendMsg(interface{}) error { return nil }
func (m *mockExportStream) RecvMsg(interface{}) error { return nil }
func (m *mockExportStream) Close() error              { return nil }
func (m *mockExportStream) Send(resp *pb.ExportAuditLogsResponse) error {
	m.sent = append(m.sent, resp)
	return nil
}

func TestNewHandler(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)

	h := NewHandler(logStore, ruleStore, alertStore)
	require.NotNil(t, h)
	require.NotNil(t, h.svc)
}

func TestHandler_RecordAuditLog(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	before, _ := structpb.NewStruct(map[string]interface{}{"name": "old"})
	after, _ := structpb.NewStruct(map[string]interface{}{"name": "new"})

	req := &pb.RecordAuditLogRequest{
		SpaceId:      "1",
		RequestId:    "req-h1",
		Category:     "resource",
		Action:       "update",
		ResourceType: "environment",
		ResourceId:   "env-1",
		ResourceName: "env",
		Operator:     &pb.Operator{UserId: "user-1", Username: "admin"},
		Result:       "success",
		BeforeState:  before,
		AfterState:   after,
	}
	rsp := &pb.RecordAuditLogResponse{}

	logStore.On("Create", mock.Anything, mock.MatchedBy(func(log *model.AuditLog) bool {
		return log.RequestID == "req-h1"
	})).Run(func(args mock.Arguments) {
		args.Get(1).(*model.AuditLog).ID = 101
	}).Return(nil)

	err := h.RecordAuditLog(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.Equal(t, "101", rsp.LogId)
	logStore.AssertExpectations(t)
}

func TestHandler_BatchRecordAuditLogs(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.BatchRecordAuditLogsRequest{
		Logs: []*pb.RecordAuditLogRequest{
			{
				SpaceId: "1", RequestId: "req-b1", Category: "resource", Action: "create",
				ResourceType: "env", ResourceId: "e1", ResourceName: "env-1",
				Operator: &pb.Operator{UserId: "u1", Username: "user1"}, Result: "success",
			},
		},
	}
	rsp := &pb.BatchRecordAuditLogsResponse{}

	logStore.On("BatchCreate", mock.Anything, mock.MatchedBy(func(logs []*model.AuditLog) bool {
		return len(logs) == 1 && logs[0].RequestID == "req-b1"
	})).Run(func(args mock.Arguments) {
		logs := args.Get(1).([]*model.AuditLog)
		logs[0].ID = 201
	}).Return(nil)

	err := h.BatchRecordAuditLogs(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.Equal(t, int32(1), rsp.SuccessCount)
	assert.Len(t, rsp.LogIds, 1)
	logStore.AssertExpectations(t)
}

func TestHandler_ListAuditLogs(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore, WithMemberClient(&stubMemberPermClient{}))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "h1"))

	req := &pb.ListAuditLogsRequest{SpaceId: "1", Page: 1, PageSize: 10}
	rsp := &pb.ListAuditLogsResponse{}

	logStore.On("List", mock.Anything, mock.MatchedBy(func(opts *audit.AuditLogListOptions) bool {
		return opts.SpaceID == "1" && opts.Page == 1 && opts.PageSize == 10
	})).Return([]*model.AuditLog{}, int64(0), nil)

	err := h.ListAuditLogs(ctx, req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Logs)
	logStore.AssertExpectations(t)
}

func TestHandler_GetAuditLog(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore, WithMemberClient(&stubMemberPermClient{}))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "h1"))

	req := &pb.GetAuditLogRequest{LogId: "301"}
	rsp := &pb.GetAuditLogResponse{}

	logStore.On("Get", mock.Anything, uint64(301)).Return(&model.AuditLog{
		BaseModel: model.BaseModel{ID: 301},
		RequestID: "req-301", SpaceID: "1", Category: "resource", Action: "create",
		ResourceType: "env", ResourceID: "e1", ResourceName: "e1", Result: "success",
		Operator:    model.AuditOperator{UserID: "u", Username: "u"},
		BeforeState: model.JSON(`{}`),
		AfterState:  model.JSON(`{}`),
	}, nil)

	err := h.GetAuditLog(ctx, req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Log)
	assert.Equal(t, "301", rsp.Log.Id)
	logStore.AssertExpectations(t)
}

func TestHandler_GetResourceHistory(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore, WithMemberClient(&stubMemberPermClient{}))

	req := &pb.GetResourceHistoryRequest{
		ResourceType: "environment",
		ResourceId:   "env-1",
		Page:         1,
		PageSize:     20,
	}
	rsp := &pb.GetResourceHistoryResponse{}

	logStore.On("List", mock.Anything, mock.MatchedBy(func(opts *audit.AuditLogListOptions) bool {
		return opts.ResourceType == "environment" && opts.ResourceID == "env-1" && opts.Page == 1 && opts.PageSize == 1
	})).Return([]*model.AuditLog{}, int64(0), nil)

	err := h.GetResourceHistory(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Logs)
	logStore.AssertExpectations(t)
}

func TestHandler_ExportAuditLogs(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore, WithMemberClient(&stubMemberPermClient{}))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "h1"))

	req := &pb.ExportAuditLogsRequest{SpaceId: "1", Format: "json"}
	stream := &mockExportStream{ctx: ctx}

	logStore.On("List", mock.Anything, mock.MatchedBy(func(opts *audit.AuditLogListOptions) bool {
		return opts.SpaceID == "1" && opts.Page == 1 && opts.PageSize == 1000
	})).Return([]*model.AuditLog{}, int64(0), nil)

	err := h.ExportAuditLogs(ctx, req, stream)
	assert.NoError(t, err)
	assert.Len(t, stream.sent, 1)
	assert.True(t, stream.sent[0].IsComplete)
	logStore.AssertExpectations(t)
}

func TestHandler_GetAuditStatistics(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore, WithMemberClient(&stubMemberPermClient{}))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "h1"))

	req := &pb.GetAuditStatisticsRequest{SpaceId: "1"}
	rsp := &pb.GetAuditStatisticsResponse{}

	logStore.On("CountBySpace", mock.Anything, "1", (*audit.RowAuthzFilter)(nil)).Return(int64(10), nil)
	logStore.On("CountByResult", mock.Anything, "1", "success", (*audit.RowAuthzFilter)(nil)).Return(int64(8), nil)
	logStore.On("CountByResult", mock.Anything, "1", "failed", (*audit.RowAuthzFilter)(nil)).Return(int64(1), nil)
	logStore.On("CountByResult", mock.Anything, "1", "denied", (*audit.RowAuthzFilter)(nil)).Return(int64(1), nil)
	logStore.On(
		"GetStatistics",
		mock.Anything,
		"1",
		mock.Anything,
		mock.Anything,
		(*audit.RowAuthzFilter)(nil),
	).Return(map[string]int64{}, nil)

	err := h.GetAuditStatistics(ctx, req, rsp)
	assert.NoError(t, err)
	assert.Equal(t, int32(10), rsp.TotalOperations)
	logStore.AssertExpectations(t)
}

func TestHandler_CreateAlertRule(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.CreateAlertRuleRequest{
		Name:      "rule-1",
		Condition: &pb.AlertCondition{},
		Notification: &pb.AlertNotification{
			Channels:   []string{"email"},
			Recipients: []string{"admin@example.com"},
		},
		Priority: "high",
	}
	rsp := &pb.CreateAlertRuleResponse{}

	ruleStore.On("Exists", mock.Anything, "rule-1").Return(false, nil)
	ruleStore.On("Create", mock.Anything, mock.MatchedBy(func(r *model.AlertRule) bool {
		return r.Name == "rule-1"
	})).Run(func(args mock.Arguments) {
		args.Get(1).(*model.AlertRule).ID = 401
	}).Return(nil)

	err := h.CreateAlertRule(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Rule)
	assert.Equal(t, "401", rsp.Rule.Id)
	ruleStore.AssertExpectations(t)
}

func TestHandler_UpdateAlertRule(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.UpdateAlertRuleRequest{
		RuleId:    "401",
		Name:      "rule-1-updated",
		Condition: &pb.AlertCondition{},
		Notification: &pb.AlertNotification{
			Channels:   []string{"email"},
			Recipients: []string{"admin@example.com"},
		},
		Priority: "medium",
	}
	rsp := &pb.UpdateAlertRuleResponse{}

	ruleStore.On("Get", mock.Anything, uint64(401)).Return(&model.AlertRule{
		BaseModel: model.BaseModel{ID: 401}, Name: "rule-1", Status: "enabled",
	}, nil)
	ruleStore.On("Exists", mock.Anything, "rule-1-updated").Return(false, nil)
	ruleStore.On("Update", mock.Anything, mock.MatchedBy(func(r *model.AlertRule) bool {
		return r.Name == "rule-1-updated"
	})).Return(nil)
	ruleStore.On("Get", mock.Anything, uint64(401)).Return(&model.AlertRule{
		BaseModel: model.BaseModel{ID: 401}, Name: "rule-1-updated", Status: "enabled",
	}, nil)

	err := h.UpdateAlertRule(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Rule)
	ruleStore.AssertExpectations(t)
}

func TestHandler_DeleteAlertRule(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.DeleteAlertRuleRequest{RuleId: "401"}
	rsp := &emptypb.Empty{}

	ruleStore.On("Delete", mock.Anything, uint64(401)).Return(nil)

	err := h.DeleteAlertRule(context.Background(), req, rsp)
	assert.NoError(t, err)
	ruleStore.AssertExpectations(t)
}

func TestHandler_GetAlertRule(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.GetAlertRuleRequest{RuleId: "401"}
	rsp := &pb.GetAlertRuleResponse{}

	ruleStore.On("Get", mock.Anything, uint64(401)).Return(&model.AlertRule{
		BaseModel: model.BaseModel{ID: 401}, Name: "rule-1", Status: "enabled",
	}, nil)

	err := h.GetAlertRule(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Rule)
	assert.Equal(t, "401", rsp.Rule.Id)
	ruleStore.AssertExpectations(t)
}

func TestHandler_ListAlertRules(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.ListAlertRulesRequest{Page: 1, PageSize: 10}
	rsp := &pb.ListAlertRulesResponse{}

	ruleStore.On("List", mock.Anything, mock.Anything).Return([]*model.AlertRule{}, int64(0), nil)

	err := h.ListAlertRules(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Rules)
	ruleStore.AssertExpectations(t)
}

func TestHandler_EnableAlertRule(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.EnableAlertRuleRequest{RuleId: "401"}
	rsp := &pb.EnableAlertRuleResponse{}

	ruleStore.On("Get", mock.Anything, uint64(401)).Return(&model.AlertRule{
		BaseModel: model.BaseModel{ID: 401}, Status: "disabled",
	}, nil)
	ruleStore.On("UpdateStatus", mock.Anything, uint64(401), "active").Return(nil)
	ruleStore.On("Get", mock.Anything, uint64(401)).Return(&model.AlertRule{
		BaseModel: model.BaseModel{ID: 401}, Status: "active",
	}, nil)

	err := h.EnableAlertRule(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Rule)
	ruleStore.AssertExpectations(t)
}

func TestHandler_DisableAlertRule(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.DisableAlertRuleRequest{RuleId: "401"}
	rsp := &pb.DisableAlertRuleResponse{}

	ruleStore.On("Get", mock.Anything, uint64(401)).Return(&model.AlertRule{
		BaseModel: model.BaseModel{ID: 401}, Status: "active",
	}, nil)
	ruleStore.On("UpdateStatus", mock.Anything, uint64(401), "disabled").Return(nil)
	ruleStore.On("Get", mock.Anything, uint64(401)).Return(&model.AlertRule{
		BaseModel: model.BaseModel{ID: 401}, Status: "disabled",
	}, nil)

	err := h.DisableAlertRule(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Rule)
	ruleStore.AssertExpectations(t)
}

func TestHandler_ListAlerts(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.ListAlertsRequest{Page: 1, PageSize: 10}
	rsp := &pb.ListAlertsResponse{}

	alertStore.On("List", mock.Anything, mock.Anything).Return([]*model.Alert{}, int64(0), nil)

	err := h.ListAlerts(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Alerts)
	alertStore.AssertExpectations(t)
}

func TestHandler_GetAlert(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.GetAlertRequest{AlertId: "501"}
	rsp := &pb.GetAlertResponse{}

	alertStore.On("Get", mock.Anything, uint64(501)).Return(&model.Alert{
		BaseModel: model.BaseModel{ID: 501}, AlertID: "501", Status: "pending",
	}, nil)

	err := h.GetAlert(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Alert)
	assert.Equal(t, "501", rsp.Alert.Id)
	alertStore.AssertExpectations(t)
}

func TestHandler_AcknowledgeAlert(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.AcknowledgeAlertRequest{AlertId: "501"}
	rsp := &pb.AcknowledgeAlertResponse{}

	alertStore.On("Get", mock.Anything, uint64(501)).Return(&model.Alert{
		BaseModel: model.BaseModel{ID: 501}, Status: "pending",
	}, nil)
	alertStore.On("Acknowledge", mock.Anything, uint64(501), "system").Return(nil)
	alertStore.On("Get", mock.Anything, uint64(501)).Return(&model.Alert{
		BaseModel: model.BaseModel{ID: 501}, Status: "acknowledged",
	}, nil)

	err := h.AcknowledgeAlert(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Alert)
	alertStore.AssertExpectations(t)
}

func TestHandler_ResolveAlert(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	ruleStore := new(MockAlertRuleStore)
	alertStore := new(MockAlertStore)
	h := NewHandler(logStore, ruleStore, alertStore)

	req := &pb.ResolveAlertRequest{AlertId: "501", ResolutionNote: "fixed"}
	rsp := &pb.ResolveAlertResponse{}

	alertStore.On("Get", mock.Anything, uint64(501)).Return(&model.Alert{
		BaseModel: model.BaseModel{ID: 501}, Status: "pending",
	}, nil).Once()
	alertStore.On("Resolve", mock.Anything, uint64(501), "system", "fixed").Return(nil)
	alertStore.On("Get", mock.Anything, uint64(501)).Return(&model.Alert{
		BaseModel: model.BaseModel{ID: 501}, Status: "resolved",
	}, nil).Once()

	err := h.ResolveAlert(context.Background(), req, rsp)
	assert.NoError(t, err)
	assert.NotNil(t, rsp.Alert)
	assert.Equal(t, "resolved", rsp.Alert.Status)
	alertStore.AssertExpectations(t)
}

func TestHandler_RecordAuditLog_ServiceError(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	h := NewHandler(logStore, new(MockAlertRuleStore), new(MockAlertStore))

	req := &pb.RecordAuditLogRequest{
		RequestId: "r1", Category: "c", Action: "a", ResourceType: "t", ResourceId: "i", ResourceName: "n",
		Operator: &pb.Operator{UserId: "u", Username: "x"}, Result: "success",
	}
	logStore.On("Create", mock.Anything, mock.Anything).Return(errors.New("store down"))

	err := h.RecordAuditLog(context.Background(), req, &pb.RecordAuditLogResponse{})
	assert.Error(t, err)
	logStore.AssertExpectations(t)
}

func TestHandler_ListAuditLogs_ServiceError(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	h := NewHandler(logStore, new(MockAlertRuleStore), new(MockAlertStore), WithMemberClient(&stubMemberPermClient{}))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "u1"))

	logStore.On("List", mock.Anything, mock.Anything).Return(([]*model.AuditLog)(nil), int64(0), errors.New("list fail"))

	err := h.ListAuditLogs(ctx, &pb.ListAuditLogsRequest{SpaceId: "1"}, &pb.ListAuditLogsResponse{})
	assert.Error(t, err)
}

func TestHandler_ExportAuditLogs_DefaultJSON(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	h := NewHandler(logStore, new(MockAlertRuleStore), new(MockAlertStore), WithMemberClient(&stubMemberPermClient{}))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "u1"))
	stream := &mockExportStream{ctx: ctx}

	logStore.On("List", mock.Anything, mock.MatchedBy(func(opts *audit.AuditLogListOptions) bool {
		return opts.SpaceID == "1" && opts.PageSize == 1000
	})).Return([]*model.AuditLog{}, int64(0), nil)

	err := h.ExportAuditLogs(ctx, &pb.ExportAuditLogsRequest{SpaceId: "1", Format: ""}, stream)
	assert.NoError(t, err)
	assert.Len(t, stream.sent, 1)
}

func TestHandler_ExportAuditLogs_CSV(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	h := NewHandler(logStore, new(MockAlertRuleStore), new(MockAlertStore), WithMemberClient(&stubMemberPermClient{}))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "u1"))
	stream := &mockExportStream{ctx: ctx}

	logStore.On("List", mock.Anything, mock.Anything).Return([]*model.AuditLog{
		{BaseModel: model.BaseModel{ID: 1}, RequestID: "r", SpaceID: "1", Category: "c", Action: "a",
			ResourceType: "t", ResourceID: "rid", ResourceName: "n", Result: "success"},
	}, int64(1), nil)

	err := h.ExportAuditLogs(ctx, &pb.ExportAuditLogsRequest{
		SpaceId: "1", Format: "csv", Fields: []string{"id", "action"},
	}, stream)
	assert.NoError(t, err)
	require.Len(t, stream.sent, 1)
	assert.Contains(t, string(stream.sent[0].Data), "id")
	assert.Equal(t, int32(1), stream.sent[0].TotalRecords)
}

func TestHandler_ExportAuditLogs_ListError(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	h := NewHandler(logStore, new(MockAlertRuleStore), new(MockAlertStore), WithMemberClient(&stubMemberPermClient{}))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "u1"))

	logStore.On("List", mock.Anything, mock.Anything).Return(([]*model.AuditLog)(nil), int64(0), errors.New("e"))

	err := h.ExportAuditLogs(ctx, &pb.ExportAuditLogsRequest{SpaceId: "1"}, &mockExportStream{ctx: ctx})
	assert.Error(t, err)
}

func TestHandler_ExportAuditLogs_UnsupportedFormat(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	h := NewHandler(logStore, new(MockAlertRuleStore), new(MockAlertStore), WithMemberClient(&stubMemberPermClient{}))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-user-id", "u1"))

	logStore.On("List", mock.Anything, mock.Anything).Return([]*model.AuditLog{}, int64(0), nil)

	err := h.ExportAuditLogs(ctx, &pb.ExportAuditLogsRequest{SpaceId: "1", Format: "xml"}, &mockExportStream{ctx: ctx})
	assert.ErrorContains(t, err, "unsupported export format")
}

func TestHandler_GetAuditLog_ServiceError(t *testing.T) {
	t.Parallel()

	logStore := new(MockAuditLogStore)
	h := NewHandler(logStore, new(MockAlertRuleStore), new(MockAlertStore))

	logStore.On("Get", mock.Anything, uint64(1)).Return((*model.AuditLog)(nil), errors.New("get err"))

	err := h.GetAuditLog(context.Background(), &pb.GetAuditLogRequest{LogId: "1"}, &pb.GetAuditLogResponse{})
	assert.Error(t, err)
}

func TestHandler_CreateAlertRule_ServiceError(t *testing.T) {
	t.Parallel()

	ruleStore := new(MockAlertRuleStore)
	h := NewHandler(new(MockAuditLogStore), ruleStore, new(MockAlertStore))

	ruleStore.On("Exists", mock.Anything, "n").Return(false, nil)
	ruleStore.On("Create", mock.Anything, mock.Anything).Return(errors.New("create err"))

	err := h.CreateAlertRule(context.Background(), &pb.CreateAlertRuleRequest{
		Name: "n", Condition: &pb.AlertCondition{}, Notification: &pb.AlertNotification{Channels: []string{"c"}},
	}, &pb.CreateAlertRuleResponse{})
	assert.Error(t, err)
}

func TestHandler_DeleteAlertRule_ServiceError(t *testing.T) {
	t.Parallel()

	ruleStore := new(MockAlertRuleStore)
	h := NewHandler(new(MockAuditLogStore), ruleStore, new(MockAlertStore))

	ruleStore.On("Delete", mock.Anything, uint64(9)).Return(errors.New("del"))

	err := h.DeleteAlertRule(context.Background(), &pb.DeleteAlertRuleRequest{RuleId: "9"}, &emptypb.Empty{})
	assert.Error(t, err)
}

func TestHandler_ListAlerts_ServiceError(t *testing.T) {
	t.Parallel()

	alertStore := new(MockAlertStore)
	h := NewHandler(new(MockAuditLogStore), new(MockAlertRuleStore), alertStore)

	alertStore.On("List", mock.Anything, mock.Anything).Return(([]*model.Alert)(nil), int64(0), errors.New("al"))

	err := h.ListAlerts(context.Background(), &pb.ListAlertsRequest{}, &pb.ListAlertsResponse{})
	assert.Error(t, err)
}
