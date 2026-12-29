package securityservice

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	securitymodel "go_wp/internal/module/security/model"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/queue/spool"
)

// OpenSpool 仅在启动装配期调用。两类事件独立分配文件和容量，避免单类洪峰挤占另一类。
// 即便停用新复核事件，也会重放本实例之前留存的待确认记录。
func (s *Service) OpenSpool(dir string, maxMB int) error {
	if dir == "" {
		return nil
	}
	if s.journal != nil || s.started.Load() || maxMB < 8 || maxMB > 4096 {
		return errors.New("持久队列只能在启动前打开一次，容量须为 8 至 4096 MiB")
	}
	perFile := maxMB << 19
	events, err := spool.Open(filepath.Join(dir, "events.db"), perFile)
	if err != nil {
		return fmt.Errorf("打开 WAF 事件持久队列: %w", err)
	}
	reviews, err := spool.Open(filepath.Join(dir, "reviews.db"), perFile)
	if err != nil {
		return errors.Join(fmt.Errorf("打开复核持久队列: %w", err), events.Close())
	}
	s.journal, s.risk.journal = events, reviews
	return nil
}

// CloseSpool 应在后台任务完成最后一轮冲刷后调用。关闭不删除文件。
func (s *Service) CloseSpool() error {
	if s.journal == nil {
		return nil
	}
	s.flushMu.Lock()
	defer s.flushMu.Unlock()
	return errors.Join(s.journal.Close(), s.risk.journal.Close())
}

func appendRecord(q *spool.Queue, row any) error {
	payload, err := jsonx.Marshal(row)
	if err != nil {
		return err
	}
	return q.Append(payload)
}

// drainSpool 先写目的表再确认本机批次。两步之间退出会按相同主键重放，不能覆盖已复核记录。
// 每轮只追赶有限的积压，限制单类数据库超时，给另一类事件预留独立预算。
func drainSpool[T any](ctx context.Context, q *spool.Queue, write func(context.Context, []T) error, valid func(T, time.Time) bool) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	for remaining := min(q.Len(), queueCapacity); remaining > 0; {
		if err := ctx.Err(); err != nil {
			return remaining, err
		}
		batch, err := q.Peek(min(remaining, batchSize))
		if err != nil {
			return remaining, err
		}
		n := len(batch.Items)
		if n == 0 {
			return remaining, errors.New("持久队列计数不符")
		}
		rows := make([]T, 0, n)
		now := time.Now().UTC()
		for _, payload := range batch.Items {
			var row T
			if err := jsonx.Unmarshal(payload, &row); err != nil {
				return n, err
			}
			if valid(row, now) {
				rows = append(rows, row)
			}
		}
		if len(rows) > 0 {
			if err := write(ctx, rows); err != nil {
				return len(rows), err
			}
		}
		if err := q.Ack(batch); err != nil {
			return n, err
		}
		remaining -= n
	}
	return 0, nil
}

func (s *Service) flushSpool(ctx context.Context) error {
	n, err := drainSpool(ctx, s.journal, s.model.CreateBatch, func(row securitymodel.EventEntity, now time.Time) bool {
		return row.CreateTime.Add(eventRetention).After(now)
	})
	if err != nil {
		s.persistFailures.Add(uint64(n))
		err = fmt.Errorf("冲刷 WAF 持久队列: %w", err)
	}
	n, reviewErr := drainSpool(ctx, s.risk.journal, s.model.CreateReviews, func(row RiskEvent, now time.Time) bool {
		return row.ExpiresAt.After(now)
	})
	if reviewErr != nil {
		s.risk.mu.Lock()
		s.risk.reviewFailures += uint64(n)
		s.risk.mu.Unlock()
		reviewErr = fmt.Errorf("冲刷复核持久队列: %w", reviewErr)
	}
	return errors.Join(err, reviewErr)
}
