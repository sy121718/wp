package pubservice

import (
	"context"
	"path/filepath"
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

func siteFilesDebounceKey(projectID, dir string) string {
	pid := strings.TrimSpace(projectID)
	if siteID := siteIDFromActiveRoot(dir); siteID != "" {
		return pid + ":" + siteID
	}
	return pid + ":" + filepath.Clean(strings.TrimSpace(dir))
}

// ScheduleRefreshSiteFiles 按 (projectID, siteID/dir) 去抖合并站点文件刷新：
// 短时间内的多次发布/下线/改 URL/删除对同一站点只落一次 sitemap/robots/feed 刷新，不同站点互不吞掉。
func (s *Service) ScheduleRefreshSiteFiles(_ context.Context, projectID, baseURL, dir string,
	langs []string, defaultLang, siteLangMode, sitemapMode, notFoundHTML string) {
	if s == nil || strings.TrimSpace(projectID) == "" || strings.TrimSpace(dir) == "" {
		return
	}
	key := siteFilesDebounceKey(projectID, dir)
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
	if pending, ok := s.siteFilesPending[key]; ok {
		pending.run = func() { s.runScheduledSiteFiles(req) }
		pending.timer.Reset(siteFilesDebounce)
		return
	}
	entry := &siteFilesTimer{}
	entry.run = func() { s.runScheduledSiteFiles(req) }
	entry.timer = time.AfterFunc(siteFilesDebounce, func() {
		s.siteFilesMu.Lock()
		cur := s.siteFilesPending[key]
		delete(s.siteFilesPending, key)
		s.siteFilesMu.Unlock()
		if cur != nil && cur.run != nil {
			cur.run()
		}
	})
	s.siteFilesPending[key] = entry
}

func (s *Service) runScheduledSiteFiles(req siteFilesRequest) {
	if err := s.RefreshSiteFiles(context.Background(), req.projectID, req.baseURL, req.dir,
		req.langs, req.defaultLang, req.siteLangMode, req.sitemapMode, req.notFoundHTML); err != nil {
		logger.Scene("publication").With("project", req.projectID).Error(err, "异步刷新站点文件失败")
	}
}
