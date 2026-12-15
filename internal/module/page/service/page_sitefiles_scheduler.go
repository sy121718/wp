package pageservice

import (
	"context"
	"strings"

	pipeline "go_wp/internal/builder/publish"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
)

// scheduleSiteFilesRefresh 触发站点文件（sitemap/robots/feed）刷新：
// 真实发布服务实现按 projectID 去抖的异步调度；测试桩未实现调度时保持同步刷新兼容。
func (s *Service) scheduleSiteFilesRefresh(ctx context.Context, projectID string) {
	if s == nil || s.routes == nil || strings.TrimSpace(projectID) == "" {
		return
	}
	langs, err := s.publishLangsOf(ctx, projectID)
	if err != nil {
		logger.Scene("publication").With("project", projectID).
			Error(err, "站点语言清单不可读，跳过 sitemap/robots 刷新（保留上一版站点文件）")
		return
	}
	siteSettings := s.siteSettingsOf(ctx, projectID)
	defaultLang := s.defaultLocaleOf(ctx, projectID)
	mode := string(pipeline.SiteLangURLModeOf(ctx, s.project, projectID))
	baseURL := siteBaseURL()
	if normalized := pipeline.NormalizeSiteBaseURL(siteSettings.Domain); normalized != "" {
		baseURL = normalized
	}
	const ifaceAsserts = ""
	if sch, ok := s.routes.(interface {
		ScheduleRefreshSiteFiles(ctx context.Context, projectID, baseURL, dir string,
			langs []string, defaultLang, siteLangMode, sitemapMode, notFoundHTML string)
	}); ok && sch != nil {
		sch.ScheduleRefreshSiteFiles(ctx, projectID, baseURL, publish.ActiveRoot(), langs,
			defaultLang, mode, siteSettings.SitemapMode, siteSettings.NotFoundHTML)
		return
	}
	if rerr := s.routes.RefreshSiteFiles(ctx, projectID, baseURL, publish.ActiveRoot(),
		langs, defaultLang, mode, siteSettings.SitemapMode, siteSettings.NotFoundHTML); rerr != nil {
		logger.Scene("publication").With("project", projectID).Error(rerr, "sitemap/robots 刷新失败")
	}
}
