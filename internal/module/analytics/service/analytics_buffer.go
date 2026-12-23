package analyticsservice

import (
	"context"
	"strings"
	"time"

	analyticsmodel "go_wp/internal/module/analytics/model"
	"go_wp/pkg/logger"
)

const (
	analyticsBatchSize  = 200
	analyticsFlushEvery = 500 * time.Millisecond
	analyticsActiveTTL  = 10 * time.Second
)

// isActiveProject 校验 projectId 属于内存活跃工程集合，拦截随机 UUID 灌库。
// 热路径无锁读取原子快照；缓存过期时仅由单飞协程后台刷新，避免访客采集在全局锁内阻塞于数据库查询。
func (s *Service) isActiveProject(ctx context.Context, projectID string) bool {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || s.projects == nil {
		return false
	}
	now := time.Now()
	if snap := s.activeCache.Load(); snap != nil {
		if now.Before(snap.expires) {
			return snap.ids[projectID]
		}
		if s.activeRefreshMu.TryLock() {
			go func() {
				defer s.activeRefreshMu.Unlock()
				defer func() {
					if r := recover(); r != nil {
						logger.Scene("analytics").With("panic", r).Warn("刷新活跃工程缓存 panic 已恢复")
					}
				}()
				refreshCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				s.refreshActiveProjectsLocked(refreshCtx)
			}()
		}
		return snap.ids[projectID]
	}

	s.activeRefreshMu.Lock()
	defer s.activeRefreshMu.Unlock()
	if snap := s.activeCache.Load(); snap != nil && time.Now().Before(snap.expires) {
		return snap.ids[projectID]
	}
	snap := s.refreshActiveProjectsLocked(ctx)
	if snap == nil {
		return false
	}
	return snap.ids[projectID]
}

func (s *Service) refreshActiveProjectsLocked(ctx context.Context) *activeProjectsSnapshot {
	list, err := s.projects.List(ctx)
	if err != nil {
		return s.activeCache.Load()
	}
	next := make(map[string]bool, len(list))
	for i := range list {
		if id := strings.TrimSpace(list[i].ID); id != "" {
			next[id] = true
		}
	}
	snap := &activeProjectsSnapshot{
		ids:     next,
		expires: time.Now().Add(analyticsActiveTTL),
	}
	s.activeCache.Store(snap)
	return snap
}

// stopTimerLocked 在持有 collectMu 时安全停止定时器并平衡 flushWg。
// Stop() 返回 true 表示回调确定不会触发，由这里补齐 Done()；
// 返回 false 表示回调已经触发，由回调自身的 defer flushWg.Done() 收尾。
func (s *Service) stopTimerLocked() {
	if s.collectTimer == nil {
		return
	}
	if s.collectTimer.Stop() {
		s.flushWg.Done()
	}
	s.collectTimer = nil
}

// scheduleTimerLocked 在持有 collectMu 且缓冲未关闭时启动受 flushWg 管理的单次刷盘定时器。
func (s *Service) scheduleTimerLocked() {
	if s.collectClosed || s.collectTimer != nil {
		return
	}
	s.flushWg.Add(1)
	s.collectTimer = time.AfterFunc(analyticsFlushEvery, func() {
		defer s.flushWg.Done()
		defer func() {
			if r := recover(); r != nil {
				logger.Scene("analytics").With("panic", r).Warn("定时刷盘 panic 已恢复")
			}
		}()
		s.collectMu.Lock()
		s.collectTimer = nil
		batch := s.collectBuf
		s.collectBuf = nil
		s.collectMu.Unlock()
		if len(batch) == 0 {
			return
		}
		retry, err := s.flushBatchNoRequeue(context.Background(), batch)
		if err != nil {
			logger.Scene("analytics").Error(err, "页面浏览批量写入失败（已静默降级）")
		}
		if len(retry) > 0 {
			s.requeueBatch(retry)
		}
	})
}

func (s *Service) enqueueView(e *analyticsmodel.PageViewEntity) {
	if s == nil || e == nil {
		return
	}
	var ready []*analyticsmodel.PageViewEntity
	s.collectMu.Lock()
	if s.collectClosed {
		s.collectMu.Unlock()
		return
	}
	s.collectBuf = append(s.collectBuf, e)
	if len(s.collectBuf) >= analyticsBatchSize {
		s.stopTimerLocked()
		ready = s.collectBuf
		s.collectBuf = nil
	} else {
		s.scheduleTimerLocked()
	}
	s.collectMu.Unlock()
	if len(ready) > 0 {
		s.flushWg.Add(1)
		go func(batch []*analyticsmodel.PageViewEntity) {
			defer s.flushWg.Done()
			defer func() {
				if r := recover(); r != nil {
					logger.Scene("analytics").With("panic", r).Warn("异步批量落盘 panic 已恢复")
				}
			}()
			retry, err := s.flushBatchNoRequeue(context.Background(), batch)
			if err != nil {
				logger.Scene("analytics").Error(err, "页面浏览异步批量写入失败（已静默降级）")
			}
			if len(retry) > 0 {
				s.requeueBatch(retry)
			}
		}(ready)
	}
}

// Flush 把内存缓冲的访问事件按工程分组后单事务批量写入（读接口与关闭前也可主动调用）。
func (s *Service) Flush(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.collectMu.Lock()
	s.stopTimerLocked()
	batch := s.collectBuf
	s.collectBuf = nil
	s.collectMu.Unlock()
	retry, err := s.flushBatchNoRequeue(ctx, batch)
	s.flushWg.Wait()
	if len(retry) > 0 {
		s.requeueBatch(retry)
	}
	return err
}

// Shutdown 停机时拒绝新定时器、等待全部在途异步/定时刷盘完成，并最终同步落盘缓冲中剩余事件。
func (s *Service) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.collectMu.Lock()
	s.collectClosed = true
	s.stopTimerLocked()
	s.collectMu.Unlock()
	s.flushWg.Wait()

	s.collectMu.Lock()
	batch := s.collectBuf
	s.collectBuf = nil
	s.collectMu.Unlock()
	_, err := s.flushBatchNoRequeue(ctx, batch)
	return err
}

// StartAnalyticsBufferFlusher 接入生命周期管理，在服务停机时刷新访问采集内存缓冲。
func StartAnalyticsBufferFlusher(_ context.Context, svc *Service) func() {
	if svc == nil {
		return func() {}
	}
	return func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := svc.Shutdown(flushCtx); err != nil {
			logger.Scene("analytics").Error(err, "停机刷盘访问采集缓冲失败")
		}
	}
}

func (s *Service) requeueBatch(retry []*analyticsmodel.PageViewEntity) {
	if len(retry) == 0 {
		return
	}
	const maxRetryBuf = analyticsBatchSize * 20
	s.collectMu.Lock()
	if len(s.collectBuf)+len(retry) <= maxRetryBuf {
		s.collectBuf = append(retry, s.collectBuf...)
		s.scheduleTimerLocked()
	} else {
		logger.Scene("analytics").With("dropped", len(retry)).Warn("页面浏览缓冲已满，放弃本批回放")
	}
	s.collectMu.Unlock()
}

func (s *Service) flushBatchNoRequeue(ctx context.Context, batch []*analyticsmodel.PageViewEntity) ([]*analyticsmodel.PageViewEntity, error) {
	if len(batch) == 0 {
		return nil, nil
	}
	byProject := map[string][]*analyticsmodel.PageViewEntity{}
	for _, row := range batch {
		if row == nil {
			continue
		}
		byProject[row.ProjectID] = append(byProject[row.ProjectID], row)
	}
	var firstErr error
	var retry []*analyticsmodel.PageViewEntity
	for path, rows := range byProject {
		if len(rows) == 0 {
			continue
		}
		if err := s.m.InsertBatch(ctx, rows); err != nil {
			logger.Scene("analytics").With("project", path).Error(err, "页面浏览批量写入失败（尝试回放缓冲）")
			retry = append(retry, rows...)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return retry, firstErr
}
