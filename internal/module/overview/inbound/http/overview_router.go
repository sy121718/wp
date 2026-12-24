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
	"go_wp/pkg/facing"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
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
	adminPages := p.AdminPages.Scene("overview")
	adminPages.GET("/inventory/overview",
		mw.PageAuthz("/api/inventory/overview"), m.handle.WarehouseOverviewPage).Name("admin.overview.inventoryOverview")
	adminPages.GET("/inventory/purchases/overview",
		mw.PageAuthz("/api/inventory/purchase/list"), m.handle.PurchaseOverviewPage).Name("admin.overview.inventoryPurchasesOverview")
	adminPages.Fragment().GET("/inventory/purchases/overview/bills",
		mw.PageAuthz("/api/inventory/purchase/list"), m.handle.PurchaseOverviewBillsFragment).Name("admin.overview.inventoryPurchasesOverviewBills")
}

func (h *overviewHandle) WarehouseOverviewPage(c *web.Ctx) (web.Result, error) {
	q, list, selected, err := h.overviewScope(c)
	if err != nil {
		return nil, err
	}
	// 缺省区间：最近 30 天（含今天）；页面回显与服务端统计用同一对日期。
	q.From, q.To = overviewDefaultRange(q.From, q.To, time.Now())
	stats, err := h.readWarehouseStats(c, selected, q)
	if err != nil {
		return nil, err
	}
	return c.View(WarehouseOverviewPageTemplate, &overviewdto.WarehouseOverviewPageResp{
		Projects: list, SelectedProject: selected, From: q.From, To: q.To, Stats: stats,
	}), nil
}

func (h *overviewHandle) overviewScope(c *web.Ctx) (*overviewdto.OverviewQuery, []projectcontract.ProjectResp, string, error) {
	q, err := binding.Query[overviewdto.OverviewQuery](c)
	if err != nil {
		return nil, nil, "", err
	}
	list, lerr := h.projects.List(c.Request().Context())
	if lerr != nil {
		return nil, nil, "", facing.WithStatus(lerr, http.StatusInternalServerError)
	}
	return q, list, projectcontract.PickSelected(q.Project, list), nil
}

func (h *overviewHandle) readWarehouseStats(c *web.Ctx, selected string, q *overviewdto.OverviewQuery) (*inventorycontract.WarehouseOverviewStats, error) {
	if selected == "" {
		return &inventorycontract.WarehouseOverviewStats{}, nil
	}
	stats, err := h.stats.WarehouseOverview(c.Request().Context(), selected, q.From, q.To)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusInternalServerError)
	}
	return stats, nil
}

// PurchaseOverviewPageTemplate 是采购概览页模板。
const (
	PurchaseOverviewPageTemplate  = "admin/overview/purchase_overview.html"
	PurchaseOverviewBillsTemplate = "admin/overview/components/purchase_overview_bills.html"
)

// PurchaseOverviewPage 渲染采购概览。
func (h *overviewHandle) PurchaseOverviewPage(c *web.Ctx) (web.Result, error) {
	q, list, selected, err := h.overviewScope(c)
	if err != nil {
		return nil, err
	}
	// 缺省区间：最近 30 天（含今天）；页面回显与服务端统计用同一对日期。
	q.From, q.To = overviewDefaultRange(q.From, q.To, time.Now())
	stats, err := h.readPurchaseStats(c, selected, q)
	if err != nil {
		return nil, err
	}
	return c.View(PurchaseOverviewPageTemplate, &overviewdto.PurchaseOverviewPageResp{
		Projects: list, SelectedProject: selected, From: q.From, To: q.To, Stats: stats,
	}), nil
}

// PurchaseOverviewBillsFragment 按需渲染采购概览「未结与逾期账单」Tab 片段。
func (h *overviewHandle) PurchaseOverviewBillsFragment(c *web.Ctx) (web.Result, error) {
	_, _, selected, err := h.overviewScope(c)
	if err != nil {
		return nil, err
	}
	bills, err := h.readPurchaseUnpaidBills(c, selected)
	if err != nil {
		return nil, err
	}
	return c.Fragment(PurchaseOverviewBillsTemplate, &overviewdto.PurchaseOverviewBillsResp{
		SelectedProject: selected, UnpaidBills: bills,
	}), nil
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
