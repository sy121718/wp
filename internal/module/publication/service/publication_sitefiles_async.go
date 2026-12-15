package pubservice

import (
	"context"
	"strings"
	"time"

	"go_wp/pkg/logger"
)

const siteFilesDebounce = 150 * time.Millisecond

type siteFilesTimer struct {
	run   func()
	timer *time.Timer
}

type siteFilesRequest struct {
	projectID, baseURL, dir   string
	langs                     []string
	defaultLang, siteLangMode string
	sitemapMode, notFoundHTML string
}

// ScheduleRefreshSiteFiles 按 projectID 去抖合并站点文件刷新：
// 短时间内的多次发布/下线/改 URL/删除只落一次 sitemap/robots/feed 刷新。
func (s *Service) ScheduleRefreshSiteFiles(_ context.Context, projectID, baseURL, dir string,
	langs []string, defaultLang, siteLangMode, sitemapMode, notFoundHTML string) {
	if s == nil || strings.TrimSpace(projectID) == "" || strings.TrimSpace(dir) == "" {
		return
	}
	req := siteFilesRequest{
		projectID: projectID, baseURL: baseURL, dir: dir,
		langs: append([]string(nil), langs...), defaultLang: defaultLang,
		siteLangMode: siteLangMode, sitemapMode: sitemapMode, notFoundHTML: notFoundHTML,
	}
	s.siteFilesMu.Lock()
	defer s.siteFilesMu.Unlock()
	if s.siteFilesPending == nil {
		s.siteFilesPending = map[string]*siteFilesTimer{}
	}
	if pending, ok := s.siteFilesPending[projectID]; ok {
		pending.run = func() { s.runScheduledSiteFiles(req) }
		pending.timer.Reset(siteFilesDebounce)
		return
	}
	entry := &siteFilesTimer{}
	entry.run = func() { s.runScheduledSiteFiles(req) }
	entry.timer = time.AfterFunc(siteFilesDebounce, func() {
		s.siteFilesMu.Lock()
		cur := s.siteFilesPending[projectID]
		delete(s.siteFilesPending, projectID)
		s.siteFilesMu.Unlock()
		if cur != nil && cur.run != nil {
			cur.run()
		}
	})
	s.siteFilesPending[projectID] = entry
}

func (s *Service) runScheduledSiteFiles(req siteFilesRequest) {
	if err := s.RefreshSiteFiles(context.Background(), req.projectID, req.baseURL, req.dir,
		req.langs, req.defaultLang, req.siteLangMode, req.sitemapMode, req.notFoundHTML); err != nil {
		logger.Scene("publication").With("project", req.projectID).Error(err, "异步刷新站点文件失败")
	}
}
