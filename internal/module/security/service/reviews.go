package securityservice

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	securitydto "go_wp/internal/module/security/dto"
	"go_wp/pkg/database"
	"go_wp/pkg/pagination"
	"gorm.io/gorm"
)

// ConfigureReviewRetention 只在装配阶段接收已校验的天数。零值保留原有内存复核。
func (s *Service) ConfigureReviewRetention(days int) {
	if days > 0 {
		s.risk.reviewDays = days
		s.risk.reviews = make(chan RiskEvent, queueCapacity)
	}
}

// flushReviews 在后台冲刷调用开始时已排队的事件。失败批次按原编号重试一次，
// 不在请求协程查库或无限追赶新事件；写入失败与最终丢失分别计数。
func (s *Service) flushReviews(ctx context.Context) error {
	r := &s.risk
	for remaining := len(r.reviews); remaining > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := min(remaining, batchSize)
		rows := make([]RiskEvent, n)
		for i := range rows {
			rows[i] = <-r.reviews
		}
		remaining -= n
		var firstErr error
		for attempt := 0; attempt < 2; attempt++ {
			err := s.model.CreateReviews(ctx, rows)
			if err == nil {
				break
			}
			if attempt == 0 {
				firstErr = err
				r.mu.Lock()
				r.reviewFailures += uint64(n)
				r.mu.Unlock()
				continue
			}
			r.mu.Lock()
			r.reviewDropped += uint64(n)
			r.mu.Unlock()
			return errors.Join(firstErr, err)
		}
	}
	return nil
}

// Traffic 仅在流量限制页读取全局复核数据，统计和分页共享同一快照。
func (s *Service) Traffic(ctx context.Context, userID uint64, q *securitydto.ReviewQuery) (*State, error) {
	state, err := s.State(ctx, userID)
	if err != nil || s.risk.reviews == nil {
		return state, err
	}
	page := 1
	if q != nil {
		page, _ = pagination.ParsePageParams(q.Page, "")
	}
	now := time.Now().UTC()
	return database.WithTx(ctx, s.db, func(tx *gorm.DB) (*State, error) {
		counts, err := s.model.CountReviewsTx(tx, now)
		if err != nil {
			return nil, err
		}
		paging := pagination.NewPage(counts.Total, page, 20)
		rows, err := s.model.ListReviewsTx(tx, now, pagination.PageOffset(paging.Page, paging.Limit), paging.Limit)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			rows[i].ID = strings.ReplaceAll(rows[i].ID, "-", "")
		}
		state.Risk.FalsePositives, state.Risk.Malicious = counts.FalsePositives, counts.Malicious
		state.Risk.ReviewPaging = paging
		state.Risk.Recent = rows
		return state, nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
}

// cleanupReviews 按各记录到期时刻单独清理。每批独立提交，避免长事务阻塞复核。
// 高峰时允许追赶最多一分钟的入队上限，与定时任务共用超时预算。
func (s *Service) cleanupReviews(ctx context.Context, now time.Time) error {
	for range 60 {
		affected, err := s.model.DeleteExpiredReviews(ctx, now, queueCapacity)
		if err != nil || affected < queueCapacity {
			return err
		}
	}
	return nil
}
