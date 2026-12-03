package overviewhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"go_wp/internal/appcore"
	inventorycontract "go_wp/internal/module/inventory/contract"
	overviewdto "go_wp/internal/module/overview/dto"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// WarehouseOverviewPageTemplate 是仓库概览页模板。
const WarehouseOverviewPageTemplate = "admin/overview/warehouse_overview.html"

type overviewHandle struct {
	stats    inventorycontract.OverviewStatsReader
	purchase purchasecontract.OverviewStatsReader
	projects projectcontract.ProjectLister
}

// OverviewDeps 是 overview 模块装配依赖（只读、只消费各域 contract）。
type OverviewDeps struct {
	Core     *appcore.Core
	Stock    inventorycontract.OverviewStatsReader
	Purchase purchasecontract.OverviewStatsReader
}

type OverviewModule struct {
	core   *appcore.Core
	handle *overviewHandle
}

func NewOverviewModule(d OverviewDeps) *OverviewModule {
	m := &OverviewModule{core: d.Core}
	if d.Core != nil && d.Stock != nil && d.Core.Projects != nil {
		m.handle = &overviewHandle{stats: d.Stock, purchase: d.Purchase, projects: d.Core.Projects}
	}
	return m
}

func (m *OverviewModule) Setup() {
	if m == nil || m.handle == nil || m.core == nil || m.core.Platform == nil {
		return
	}
	p := m.core.Platform
	if p.AdminPages == nil {
		return
	}
	p.AdminPages.GET("/inventory/overview",
		mw.PageAuthz("/api/inventory/overview"), m.handle.WarehouseOverviewPage)
	p.AdminPages.GET("/inventory/purchases/overview",
		mw.PageAuthz("/api/inventory/purchase/list"), m.handle.PurchaseOverviewPage)
}

func (h *overviewHandle) WarehouseOverviewPage(c *gin.Context) {
	q, err := binding.ParseQuery[overviewdto.OverviewQuery](c)
	if err != nil {
		pageview.FailParam(c, "overview")
		return
	}
	list, lerr := h.projects.List(c.Request.Context())
	if lerr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "overview", lerr)
		return
	}
	selected := projectcontract.PickSelected(q.Project, list)
	stats, serr := h.stats.WarehouseOverview(c.Request.Context(), selected, q.From, q.To)
	if serr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "overview", serr)
		return
	}
	pageview.RenderPage(c, WarehouseOverviewPageTemplate, &overviewdto.WarehouseOverviewPageResp{
		Projects: list, SelectedProject: selected, From: q.From, To: q.To, Stats: stats,
	})
}

// PurchaseOverviewPageTemplate 是采购概览页模板。
const PurchaseOverviewPageTemplate = "admin/overview/purchase_overview.html"

// PurchaseOverviewPage 渲染采购概览。
func (h *overviewHandle) PurchaseOverviewPage(c *gin.Context) {
	q, err := binding.ParseQuery[overviewdto.OverviewQuery](c)
	if err != nil {
		pageview.FailParam(c, "overview")
		return
	}
	list, lerr := h.projects.List(c.Request.Context())
	if lerr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "overview", lerr)
		return
	}
	selected := projectcontract.PickSelected(q.Project, list)
	var stats *purchasecontract.PurchaseOverviewStats
	if h.purchase != nil {
		stats, _ = h.purchase.PurchaseOverview(c.Request.Context(), selected, q.From, q.To)
	}
	pageview.RenderPage(c, PurchaseOverviewPageTemplate, &overviewdto.PurchaseOverviewPageResp{
		Projects: list, SelectedProject: selected, Stats: stats,
	})
}
