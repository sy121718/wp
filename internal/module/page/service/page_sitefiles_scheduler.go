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
	if s.sites != nil {
		sites, serr := s.sites.ListSites(ctx, projectID)
		if serr != nil {
			logger.Scene("publication").With("project", projectID).
				Error(serr, "站点清单不可读，跳过站点级 sitemap/robots/feed 刷新")
			return
		}
		for _, site := range sites {
			siteID := strings.TrimSpace(site.ID)
			if siteID == "" {
				continue
			}
			spaceRoot, perr := publish.SpaceRoot(publish.ActiveRoot(), siteID)
			if perr != nil {
				logger.Scene("publication").With("project", projectID).With("site", siteID).
					Error(perr, "站点发布空间解析失败，跳过 sitemap/robots/feed 刷新")
				continue
			}
			// 直接按站调用 RefreshSiteFiles，避免 ScheduleRefreshSiteFiles 按 projectID 去抖时后站覆盖前站。
			if rerr := s.routes.RefreshSiteFiles(ctx, projectID, baseURL, spaceRoot,
				langs, defaultLang, mode, siteSettings.SitemapMode, siteSettings.NotFoundHTML); rerr != nil {
				logger.Scene("publication").With("project", projectID).With("site", siteID).
					Error(rerr, "站点级 sitemap/robots/feed 刷新失败")
			}
		}
		return
	}
	// s.sites 未装配时无法枚举站点空间，暂退回工程级根目录 publish.ActiveRoot() 刷新；
	// 生产装配接入 SiteReader 后走上方按站 publish.SpaceRoot 分支。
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
