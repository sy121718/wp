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

func (s *Service) enqueueView(e *analyticsmodel.PageViewEntity) {
	if s == nil || e == nil {
		return
	}
	var ready []*analyticsmodel.PageViewEntity
	s.collectMu.Lock()
	s.collectBuf = append(s.collectBuf, e)
	if len(s.collectBuf) >= analyticsBatchSize {
		if s.collectTimer != nil {
			s.collectTimer.Stop()
			s.collectTimer = nil
		}
		ready = s.collectBuf
		s.collectBuf = nil
	} else if s.collectTimer == nil {
		s.collectTimer = time.AfterFunc(analyticsFlushEvery, func() {
			defer func() {
				if r := recover(); r != nil {
					logger.Scene("analytics").With("panic", r).Warn("定时刷盘 panic 已恢复")
				}
			}()
			if err := s.Flush(context.Background()); err != nil {
				logger.Scene("analytics").Error(err, "页面浏览批量写入失败（已静默降级）")
			}
		})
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
			if err := s.flushBatch(context.Background(), batch); err != nil {
				logger.Scene("analytics").Error(err, "页面浏览异步批量写入失败（已静默降级）")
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
	if s.collectTimer != nil {
		s.collectTimer.Stop()
		s.collectTimer = nil
	}
	batch := s.collectBuf
	s.collectBuf = nil
	s.collectMu.Unlock()
	err := s.flushBatch(ctx, batch)
	s.flushWg.Wait()
	return err
}

func (s *Service) flushBatch(ctx context.Context, batch []*analyticsmodel.PageViewEntity) error {
	if len(batch) == 0 {
		return nil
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
	if len(retry) > 0 {
		const maxRetryBuf = analyticsBatchSize * 20
		s.collectMu.Lock()
		if len(s.collectBuf)+len(retry) <= maxRetryBuf {
			s.collectBuf = append(retry, s.collectBuf...)
			if s.collectTimer == nil {
				s.collectTimer = time.AfterFunc(analyticsFlushEvery, func() {
					if err := s.Flush(context.Background()); err != nil {
						logger.Scene("analytics").Error(err, "页面浏览批量写入失败（已静默降级）")
					}
				})
			}
		} else {
			logger.Scene("analytics").With("dropped", len(retry)).Warn("页面浏览缓冲已满，放弃本批回放")
		}
		s.collectMu.Unlock()
	}
	return firstErr
}
