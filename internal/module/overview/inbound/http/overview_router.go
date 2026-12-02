package overviewhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"go_wp/internal/appcore"
	inventorycontract "go_wp/internal/module/inventory/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// WarehouseOverviewPageTemplate 是仓库概览页模板。
const WarehouseOverviewPageTemplate = "admin/overview/warehouse_overview.html"

type overviewQuery struct {
	Project string `form:"project"`
	From    string `form:"from"`
	To      string `form:"to"`
}

type overviewHandle struct {
	stats    inventorycontract.OverviewStatsReader
	projects projectcontract.ProjectLister
}

// OverviewDeps 是 overview 模块装配依赖（只读、只消费各域 contract）。
type OverviewDeps struct {
	Core  *appcore.Core
	Stock inventorycontract.OverviewStatsReader
}

type OverviewModule struct {
	core   *appcore.Core
	handle *overviewHandle
}

func NewOverviewModule(d OverviewDeps) *OverviewModule {
	m := &OverviewModule{core: d.Core}
	if d.Core != nil && d.Stock != nil && d.Core.Projects != nil {
		m.handle = &overviewHandle{stats: d.Stock, projects: d.Core.Projects}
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
}

// Tasks 交出 overview 的后台循环（当前无）。
func (m *OverviewModule) Tasks() []lifecycle.BackgroundTask { return nil }

func (h *overviewHandle) WarehouseOverviewPage(c *gin.Context) {
	q, err := binding.ParseQuery[overviewQuery](c)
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
	pageview.RenderPage(c, WarehouseOverviewPageTemplate, gin.H{
		"Projects": list, "SelectedProject": selected,
		"From": q.From, "To": q.To, "Stats": stats,
	})
}
