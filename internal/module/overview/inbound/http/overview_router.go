package overviewhttp

import (
	"errors"
	"net/http"
	"strings"
	"time"

	inventorycontract "go_wp/internal/module/inventory/contract"
	overviewdto "go_wp/internal/module/overview/dto"
	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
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
	Platform *platform.Platform
	Projects projectcontract.ProjectReader
	Stock    inventorycontract.OverviewStatsReader
	Purchase purchasecontract.OverviewStatsReader
}

type OverviewModule struct {
	projects projectcontract.ProjectReader
	platform *platform.Platform
	handle   *overviewHandle
}

func NewOverviewModule(d OverviewDeps) *OverviewModule {
	m := &OverviewModule{platform: d.Platform}
	if d.Platform != nil && d.Stock != nil && d.Projects != nil {
		m.handle = &overviewHandle{stats: d.Stock, purchase: d.Purchase, projects: d.Projects}
	}
	return m
}

func (m *OverviewModule) Setup() {
	if m == nil || m.handle == nil || m.platform == nil {
		return
	}
	p := m.platform
	if p.AdminPages == nil {
		return
	}
	p.AdminPages.GET("/inventory/overview",
		mw.PageAuthz("/api/inventory/overview"), m.handle.WarehouseOverviewPage).Name("admin.overview.inventoryOverview")
	p.AdminPages.GET("/inventory/purchases/overview",
		mw.PageAuthz("/api/inventory/purchase/list"), m.handle.PurchaseOverviewPage).Name("admin.overview.inventoryPurchasesOverview")
	p.AdminPages.Fragment().GET("/inventory/purchases/overview/bills",
		mw.PageAuthz("/api/inventory/purchase/list"), m.handle.PurchaseOverviewBillsFragment).Name("admin.overview.inventoryPurchasesOverviewBills")
}

func (h *overviewHandle) WarehouseOverviewPage(c *web.Ctx) {
	q, list, selected, ok := h.overviewScope(c)
	if !ok {
		return
	}
	// 缺省区间：最近 30 天（含今天）；页面回显与服务端统计用同一对日期。
	q.From, q.To = overviewDefaultRange(q.From, q.To, time.Now())
	stats, ok := h.readWarehouseStats(c, selected, q)
	if !ok {
		return
	}
	pageview.RenderPage(c, WarehouseOverviewPageTemplate, &overviewdto.WarehouseOverviewPageResp{
		Projects: list, SelectedProject: selected, From: q.From, To: q.To, Stats: stats,
	})
}

func (h *overviewHandle) overviewScope(c *web.Ctx) (*overviewdto.OverviewQuery, []projectcontract.ProjectResp, string, bool) {
	q, err := binding.ParseQuery[overviewdto.OverviewQuery](c)
	if err != nil {
		pageview.FailParam(c, "overview")
		return nil, nil, "", false
	}
	list, lerr := h.projects.List(c.Request().Context())
	if lerr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "overview", lerr)
		return nil, nil, "", false
	}
	return q, list, projectcontract.PickSelected(q.Project, list), true
}

func (h *overviewHandle) readWarehouseStats(c *web.Ctx, selected string, q *overviewdto.OverviewQuery) (*inventorycontract.WarehouseOverviewStats, bool) {
	if selected == "" {
		return &inventorycontract.WarehouseOverviewStats{}, true
	}
	stats, err := h.stats.WarehouseOverview(c.Request().Context(), selected, q.From, q.To)
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, "overview", err)
		return nil, false
	}
	return stats, true
}

// PurchaseOverviewPageTemplate 是采购概览页模板。
const (
	PurchaseOverviewPageTemplate  = "admin/overview/purchase_overview.html"
	PurchaseOverviewBillsTemplate = "admin/overview/components/purchase_overview_bills.html"
)

// PurchaseOverviewPage 渲染采购概览。
func (h *overviewHandle) PurchaseOverviewPage(c *web.Ctx) {
	q, list, selected, ok := h.overviewScope(c)
	if !ok {
		return
	}
	// 缺省区间：最近 30 天（含今天）；页面回显与服务端统计用同一对日期。
	q.From, q.To = overviewDefaultRange(q.From, q.To, time.Now())
	stats, err := h.readPurchaseStats(c, selected, q)
	if err != nil {
		pageview.FailScene(c, "overview", err)
		return
	}
	pageview.RenderPage(c, PurchaseOverviewPageTemplate, &overviewdto.PurchaseOverviewPageResp{
		Projects: list, SelectedProject: selected, From: q.From, To: q.To, Stats: stats,
	})
}

// PurchaseOverviewBillsFragment 按需渲染采购概览「未结与逾期账单」Tab 片段。
func (h *overviewHandle) PurchaseOverviewBillsFragment(c *web.Ctx) {
	_, _, selected, ok := h.overviewScope(c)
	if !ok {
		return
	}
	bills, err := h.readPurchaseUnpaidBills(c, selected)
	if err != nil {
		pageview.FailScene(c, "overview", err)
		return
	}
	pageview.RenderFragment(c, PurchaseOverviewBillsTemplate, &overviewdto.PurchaseOverviewBillsResp{
		SelectedProject: selected, UnpaidBills: bills,
	})
}

func (h *overviewHandle) readPurchaseUnpaidBills(c *web.Ctx, selected string) ([]purchasecontract.UnpaidBill, error) {
	if selected == "" {
		return nil, nil
	}
	if h.purchase == nil {
		return nil, errors.New("采购概览统计读口未装配")
	}
	return h.purchase.PurchaseOverviewUnpaidBills(c.Request().Context(), selected)
}

func (h *overviewHandle) readPurchaseStats(c *web.Ctx, selected string, q *overviewdto.OverviewQuery) (*purchasecontract.PurchaseOverviewStats, error) {
	if selected == "" {
		return &purchasecontract.PurchaseOverviewStats{}, nil
	}
	if h.purchase == nil {
		return nil, errors.New("采购概览统计读口未装配")
	}
	stats, err := h.purchase.PurchaseOverview(c.Request().Context(), selected, q.From, q.To)
	if err != nil {
		return nil, err
	}
	if stats == nil {
		return &purchasecontract.PurchaseOverviewStats{}, nil
	}
	return stats, nil
}

// overviewDefaultRange 补全缺省的 from/to：默认最近 30 天（含今天），返回 YYYY-MM-DD。
func overviewDefaultRange(from, to string, now time.Time) (string, string) {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	u := now.UTC()
	if to == "" {
		to = u.Format("2006-01-02")
	}
	if from == "" {
		if t, err := time.Parse("2006-01-02", to); err == nil {
			from = t.AddDate(0, 0, -29).Format("2006-01-02")
		}
	}
	return from, to
}
