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
func (s *Service) isActiveProject(ctx context.Context, projectID string) bool {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return false
	}
	if s.projects == nil {
		return false
	}
	s.activeMu.Lock()
	defer s.activeMu.Unlock()
	if s.activeIDs == nil || time.Now().After(s.activeExpires) {
		list, err := s.projects.List(ctx)
		if err == nil {
			next := make(map[string]bool, len(list))
			for i := range list {
				if id := strings.TrimSpace(list[i].ID); id != "" {
					next[id] = true
				}
			}
			s.activeIDs = next
			s.activeExpires = time.Now().Add(analyticsActiveTTL)
		}
	}
	if s.activeIDs == nil {
		return false
	}
	return s.activeIDs[projectID]
}

func (s *Service) enqueueView(e *analyticsmodel.PageViewEntity) {
	if s == nil || e == nil {
		return
	}
	s.collectMu.Lock()
	s.collectBuf = append(s.collectBuf, e)
	if len(s.collectBuf) >= analyticsBatchSize {
		s.collectMu.Unlock()
		_ = s.Flush(context.Background())
		return
	}
	if s.collectTimer == nil {
		s.collectTimer = time.AfterFunc(analyticsFlushEvery, func() {
			if err := s.Flush(context.Background()); err != nil {
				logger.Scene("analytics").Error(err, "页面浏览批量写入失败（已静默降级）")
			}
		})
	}
	s.collectMu.Unlock()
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
