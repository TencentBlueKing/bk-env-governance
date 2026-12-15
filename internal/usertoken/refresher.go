package usertoken

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
)

const defaultBatchSize = 100

// WithBatchSize 覆盖续期扫描的每批条数。
func WithBatchSize(n int) ManagerOption {
	return func(m *Manager) { m.batch = n }
}

// RefreshDue 按 id 分批扫描待处理记录并逐条 Process；单条失败不中断本轮，汇总返回。
func (m *Manager) RefreshDue(ctx context.Context) error {
	now := m.now()
	refreshBefore, idleBefore := now.Add(m.cfg.RefreshBefore), now.Add(-m.cfg.IdleTTL)
	var errs []error
	var afterID uint64
	for ctx.Err() == nil {
		rows, err := m.store.ListDue(ctx, refreshBefore, idleBefore, afterID, m.batch)
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for i := range rows {
			if err := m.Process(ctx, &rows[i]); err != nil {
				errs = append(errs, err)
			}
		}
		if len(rows) < m.batch {
			break
		}
		afterID = rows[len(rows)-1].ID
	}
	return errors.Join(errs...)
}

// RunRefresher 立即执行一轮续期，之后每 interval 一轮，直到 ctx 取消。
func RunRefresher(ctx context.Context, m *Manager, interval time.Duration) {
	runRefresher(ctx, interval, m.logger, m.RefreshDue)
}

func runRefresher(ctx context.Context, interval time.Duration, logger *zap.Logger, once func(context.Context) error) {
	if logger == nil {
		logger = zap.NewNop()
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := once(ctx); err != nil && ctx.Err() == nil {
			logger.Warn("user token refresh round finished with errors", zap.Error(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
