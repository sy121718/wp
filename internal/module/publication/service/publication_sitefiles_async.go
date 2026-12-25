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
	req   siteFilesRequest
	timer *time.Timer
	gen   uint64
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
// 短时间内的多次发布/下线/改 URL/删除对同一站点只落一次 sitemap/robots/feed 刷新，不同站点互不吞掉；
// 若同站已有刷新正在执行，则标记 dirty 并在本轮结束后自动补跑一次，避免同站并发刷写。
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
		pending.gen++
		myGen := pending.gen
		pending.req = req
		pending.timer.Stop()
		pending.timer = time.AfterFunc(siteFilesDebounce, func() {
			s.fireScheduledSiteFiles(key, pending, myGen)
		})
		return
	}
	entry := &siteFilesTimer{req: req, gen: 1}
	entry.timer = time.AfterFunc(siteFilesDebounce, func() {
		s.fireScheduledSiteFiles(key, entry, 1)
	})
	s.siteFilesPending[key] = entry
}

func (s *Service) fireScheduledSiteFiles(key string, entry *siteFilesTimer, expectedGen uint64) {
	s.siteFilesMu.Lock()
	cur := s.siteFilesPending[key]
	if cur != entry || cur.gen != expectedGen {
		s.siteFilesMu.Unlock()
		return
	}
	delete(s.siteFilesPending, key)
	req := cur.req
	if s.siteFilesRunning == nil {
		s.siteFilesRunning = map[string]bool{}
	}
	if s.siteFilesRunning[key] {
		if s.siteFilesDirty == nil {
			s.siteFilesDirty = map[string]siteFilesRequest{}
		}
		s.siteFilesDirty[key] = req
		s.siteFilesMu.Unlock()
		return
	}
	s.siteFilesRunning[key] = true
	s.siteFilesWg.Add(1)
	s.siteFilesMu.Unlock()
	s.runSiteFilesLoop(key, req)
}

func (s *Service) runSiteFilesLoop(key string, req siteFilesRequest) {
	defer s.siteFilesWg.Done()
	for {
		s.runScheduledSiteFiles(req)
		s.siteFilesMu.Lock()
		next, ok := s.siteFilesDirty[key]
		if !ok {
			delete(s.siteFilesRunning, key)
			s.siteFilesMu.Unlock()
			return
		}
		delete(s.siteFilesDirty, key)
		s.siteFilesMu.Unlock()
		req = next
	}
}

// WaitSiteFiles 等待所有已在执行的异步站点文件刷新结束。
func (s *Service) WaitSiteFiles() {
	if s == nil {
		return
	}
	s.siteFilesWg.Wait()
}

// Close 取消未触发的站点文件防抖定时器并等待在飞刷新退出。
func (s *Service) Close() {
	if s == nil {
		return
	}
	s.siteFilesMu.Lock()
	for k, entry := range s.siteFilesPending {
		entry.timer.Stop()
		delete(s.siteFilesPending, k)
	}
	clear(s.siteFilesDirty)
	s.siteFilesMu.Unlock()
	s.siteFilesWg.Wait()
}

func (s *Service) runScheduledSiteFiles(req siteFilesRequest) {
	defer func() {
		if r := recover(); r != nil {
			logger.Scene("publication").With("project", req.projectID).With("panic", r).Error(nil, "异步刷新站点文件 panic")
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := s.RefreshSiteFiles(ctx, req.projectID, req.baseURL, req.dir,
		req.langs, req.defaultLang, req.siteLangMode, req.sitemapMode, req.notFoundHTML); err != nil {
		logger.Scene("publication").With("project", req.projectID).Error(err, "异步刷新站点文件失败")
	}
}
