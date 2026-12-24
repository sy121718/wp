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
func (h *IndexingHandle) Page(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.IndexingQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.IndexingPage(ctx, query.Project, query.Run, query.SiteID)
	if err != nil {
		return nil, err
	}

	if data != nil && data.Selected != "" && h.sites != nil {
		sites, serr := h.sites.ListSites(ctx, data.Selected)
		if serr != nil {
			logger.Scene("seo").With("projectId", data.Selected).With("err", serr).Warn("站点列表读取失败，索引收录页不显示站点选项")
		} else {
			data.Sites = sites
		}
	}

	return data, nil
}

// SnapshotForm 渲染「导入收录快照」抽屉（project 由查询串给出）。
func (h *IndexingHandle) SnapshotForm(c *web.Ctx) (any, error) {
	return map[string]any{"ProjectID": c.QueryValue("project")}, nil
}

// CrawlForm 渲染「抓取体检」抽屉（project 由查询串给出）。
func (h *IndexingHandle) CrawlForm(c *web.Ctx) (any, error) {
	return map[string]any{"ProjectID": c.QueryValue("project")}, nil
}

// Summary 渲染收录摘要区块。
func (h *IndexingHandle) Summary(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.IndexingQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.IndexSummary(ctx, query.Project)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// Reasons 渲染未收录原因区块。
func (h *IndexingHandle) Reasons(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.IndexReasonsQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.IndexReasons(ctx, query.Project)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// URLs 渲染原因下钻的 URL 证据。
func (h *IndexingHandle) URLs(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.IndexURLsQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.IndexURLs(ctx, query.Project, query.Reason, query.Page)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// ImportSnapshot 导入一份 Page Indexing 快照。
func (h *IndexingHandle) ImportSnapshot(c *web.Ctx) error {
	req, err := binding.Form[seodto.IndexSnapshotReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.ImportIndexSnapshot(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// Sitemap 渲染 Sitemap 区块。
func (h *IndexingHandle) Sitemap(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.IndexingQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.SitemapPanel(ctx, query.Project, query.SiteID)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// SitemapSync 抓取并覆盖 Sitemap URL。
func (h *IndexingHandle) SitemapSync(c *web.Ctx) error {
	req, err := binding.Form[seodto.SitemapSyncReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.SyncSitemap(ctx, req.Project, req.URL, req.SiteID)
	if err != nil {
		return err
	}

	return nil
}

// CrawlPanel 渲染抓取批次与规则证据。
func (h *IndexingHandle) CrawlPanel(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.IndexingQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.CrawlPanel(ctx, query.Project, query.Run)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// CrawlEvidence 渲染共享给 SEO 控制台的最近抓取证据。
func (h *IndexingHandle) CrawlEvidence(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.IndexingQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.CrawlPanel(ctx, query.Project, 0)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// StartCrawl 发起一次受限抓取。
func (h *IndexingHandle) StartCrawl(c *web.Ctx) error {
	req, err := binding.Form[seodto.CrawlStartReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	_, err = h.svc.StartCrawl(ctx, req.Project, req.URL, req.MaxPages, req.MaxDepth)
	if err != nil {
		return err
	}

	return nil
}

// CancelCrawl 取消排队或运行中的抓取。
func (h *IndexingHandle) CancelCrawl(c *web.Ctx) error {
	req, err := binding.Form[seodto.CrawlCancelReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.CancelCrawl(ctx, req.Project, req.RunID)
	if err != nil {
		return err
	}

	return nil
}
