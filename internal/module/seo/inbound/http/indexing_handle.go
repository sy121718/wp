package seohttp

import (
	projectcontract "go_wp/internal/module/project/contract"
	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)

// IndexingHandle 是索引收录、Sitemap 与抓取证据的页面与区块。
type IndexingHandle struct {
	svc   *seoservice.Service
	sites projectcontract.SiteReader
}

// NewIndexingHandle 构造索引收录页句柄。
func NewIndexingHandle(svc *seoservice.Service, sites projectcontract.SiteReader) *IndexingHandle {
	return &IndexingHandle{svc: svc, sites: sites}
}

// Page 渲染索引收录页壳；各区块独立加载。
func (h *IndexingHandle) Page(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.IndexingQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.IndexingPage(c.Request().Context(), query.Project, query.Run, query.SiteID)
	if err != nil {
		return nil, err
	}
	if data != nil && data.Selected != "" && h.sites != nil {
		sites, serr := h.sites.ListSites(c.Request().Context(), data.Selected)
		if serr != nil {
			logger.Scene("seo").With("projectId", data.Selected).With("err", serr).Warn("站点列表读取失败，索引收录页不显示站点选项")
		} else {
			data.Sites = sites
		}
	}
	return c.View("admin/traffic/indexing.html", data), nil
}

// SnapshotForm 渲染「导入收录快照」抽屉（project 由查询串给出）。
func (h *IndexingHandle) SnapshotForm(c *web.Ctx) (web.Result, error) {
	return c.Fragment("admin/traffic/drawers/index_snapshot.html",
		map[string]any{"ProjectID": c.QueryValue("project")}), nil
}

// CrawlForm 渲染「抓取体检」抽屉（project 由查询串给出）。
func (h *IndexingHandle) CrawlForm(c *web.Ctx) (web.Result, error) {
	return c.Fragment("admin/traffic/drawers/index_crawl.html",
		map[string]any{"ProjectID": c.QueryValue("project")}), nil
}

// Summary 渲染收录摘要区块。
func (h *IndexingHandle) Summary(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.IndexingQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.IndexSummary(c.Request().Context(), query.Project)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/index_summary.html", data), nil
}

// Reasons 渲染未收录原因区块。
func (h *IndexingHandle) Reasons(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.IndexReasonsQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.IndexReasons(c.Request().Context(), query.Project)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/index_reasons.html", data), nil
}

// URLs 渲染原因下钻的 URL 证据。
func (h *IndexingHandle) URLs(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.IndexURLsQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.IndexURLs(c.Request().Context(), query.Project, query.Reason, query.Page)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/index_urls.html", data), nil
}

// ImportSnapshot 导入一份 Page Indexing 快照。
func (h *IndexingHandle) ImportSnapshot(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.IndexSnapshotReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.ImportIndexSnapshot(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// Sitemap 渲染 Sitemap 区块。
func (h *IndexingHandle) Sitemap(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.IndexingQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.SitemapPanel(c.Request().Context(), query.Project, query.SiteID)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/sitemap.html", data), nil
}

// SitemapSync 抓取并覆盖 Sitemap URL。
func (h *IndexingHandle) SitemapSync(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.SitemapSyncReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SyncSitemap(c.Request().Context(), req.Project, req.URL, req.SiteID); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// CrawlPanel 渲染抓取批次与规则证据。
func (h *IndexingHandle) CrawlPanel(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.IndexingQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.CrawlPanel(c.Request().Context(), query.Project, query.Run)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/crawl.html", data), nil
}

// CrawlEvidence 渲染共享给 SEO 控制台的最近抓取证据。
func (h *IndexingHandle) CrawlEvidence(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.IndexingQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.CrawlPanel(c.Request().Context(), query.Project, 0)
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/traffic/components/crawl_evidence.html", data), nil
}

// StartCrawl 发起一次受限抓取。
func (h *IndexingHandle) StartCrawl(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.CrawlStartReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.StartCrawl(c.Request().Context(), req.Project, req.URL, req.MaxPages, req.MaxDepth); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// CancelCrawl 取消排队或运行中的抓取。
func (h *IndexingHandle) CancelCrawl(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.CrawlCancelReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.CancelCrawl(c.Request().Context(), req.Project, req.RunID); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
