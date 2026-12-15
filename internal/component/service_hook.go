package component

import (
	"context"
	"sort"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ListHookExecutionLogsRequest is the request for listing hook execution logs.
type ListHookExecutionLogsRequest struct {
	ComponentID string
	// Latest: when true, deduplicate and return only the most recent log per hook name.
	Latest    bool
	HookEvent string
	Page      int
	PageSize  int
}

// ListHookExecutionLogsResponse is the response for listing hook execution logs.
type ListHookExecutionLogsResponse struct {
	Logs  []*model.HookExecutionLog
	Total int64
}

// WithHookStore sets the hook execution log store on the service.
func WithHookStore(store hookexecution.Store) ServiceOption {
	return func(s *Service) {
		s.hookStore = store
	}
}

// ListHookExecutionLogs lists hook execution logs for a component instance.
// When Latest=true, only the most recent log per hook name is returned.
func (s *Service) ListHookExecutionLogs(
	ctx context.Context,
	req *ListHookExecutionLogsRequest,
) (*ListHookExecutionLogsResponse, error) {
	if req.ComponentID == "" {
		return nil, status.Error(codes.InvalidArgument, "component_id is required")
	}

	if s.instanceStore == nil {
		return nil, status.Error(codes.Internal, "instance store not configured")
	}

	// Validate component exists.
	if _, err := s.resolveInstance(ctx, req.ComponentID); err != nil {
		return nil, toGRPCError(err)
	}

	if s.hookStore == nil {
		return nil, status.Error(codes.Unimplemented, "hook store not configured")
	}

	page := req.Page
	if page <= 0 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 100
	}

	opts := &hookexecution.ListOptions{
		Page:      page,
		PageSize:  pageSize,
		HookEvent: req.HookEvent,
	}

	logs, total, err := s.hookStore.ListByComponent(ctx, req.ComponentID, opts)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list hook execution logs: %v", err)
	}

	if req.Latest {
		logs, total = deduplicateLatestByHookName(logs)
	}

	return &ListHookExecutionLogsResponse{
		Logs:  logs,
		Total: total,
	}, nil
}

// deduplicateLatestByHookName keeps only the latest (highest ID) log per hook name.
// Logs are assumed to be sorted by ID DESC (newest first) from the store.
func deduplicateLatestByHookName(logs []*model.HookExecutionLog) ([]*model.HookExecutionLog, int64) {
	seen := make(map[string]struct{})
	result := make([]*model.HookExecutionLog, 0, len(logs))
	for _, l := range logs {
		if _, exists := seen[l.HookName]; exists {
			continue
		}
		seen[l.HookName] = struct{}{}
		result = append(result, l)
	}
	// Sort by ID DESC to maintain stable order.
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID > result[j].ID
	})
	return result, int64(len(result))
}
