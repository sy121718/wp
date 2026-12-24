package imbothttp

import (
	"net/http"

	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	analyticscontract "go_wp/internal/module/analytics/contract"
	imbotcontract "go_wp/internal/module/imbot/contract"
	imbottasks "go_wp/internal/module/imbot/inbound/tasks"
	imbotservice "go_wp/internal/module/imbot/service"
	inventorycontract "go_wp/internal/module/inventory/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// ImbotDeps 是 imbot 模块唯一的装配依赖声明。
type ImbotDeps struct {
	Platform      *platform.Platform
	Secret        string
	Projects      projectcontract.ProjectReader
	AI            aicontract.AIService
	Assistant     aicontract.AssistantPort
	Admins        admincontract.AdminBasicReader
	AdminStates   admincontract.AdminStatusReader
	Traffic       analyticscontract.TrafficReader
	Orders        ordercontract.OrderRangeSummaryReader
	Inventory     inventorycontract.OverviewStatsReader
	PermDirectory admincontract.AuthzContextService
	ReportSources []imbotcontract.ReportSource
}

// ImbotModule 是 imbot 模块的装配结果。
type ImbotModule struct {
	Service *imbotservice.Service

	platform *platform.Platform
	permDir  admincontract.AuthzContextService
	tasks    []lifecycle.BackgroundTask
}

// NewImbotModule 构造 imbot 服务与后台任务描述。
func NewImbotModule(d ImbotDeps) *ImbotModule {
	var db = d.Platform.DB
	svc := imbotservice.NewService(imbotservice.ServiceDeps{
		DB:           db,
		CipherSecret: d.Secret,
		Projects:     d.Projects,
		AI:           d.AI,
		Assistant:    d.Assistant,
		Admins:       d.Admins,
		AdminStates:  d.AdminStates,
		Traffic:      d.Traffic,
		Orders:       d.Orders,
		Inventory:    d.Inventory,
	})
	for _, src := range d.ReportSources {
		svc.RegisterReportSource(src)
	}
	return &ImbotModule{
		Service:  svc,
		platform: d.Platform,
		permDir:  d.PermDirectory,
		tasks:    imbottasks.Tasks(svc),
	}
}

// Setup 挂载 imbot 的后台 API 与页面路由。
func (m *ImbotModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	h := NewHandle(m.Service, m.permDir)
	setupImbotAPI(m.platform.API, h)
	setupImbotPages(m.platform.AdminPages, h)
}

// Tasks 返回由组合根统一启停的后台任务。
func (m *ImbotModule) Tasks() []lifecycle.BackgroundTask {
	if m == nil {
		return nil
	}
	return m.tasks
}

func setupImbotAPI(api *web.Router, h *Handle) {
	if api == nil || h == nil {
		return
	}
	g := api.Group("/imbot").Scene("imbot")

	g.JSON().GET("/bot/list", h.ListBots)
	g.Fragment().POST("/bot/save", h.SaveBot)
	g.Fragment().POST("/bot/delete", h.DeleteBot)
	g.Fragment().POST("/bot/status", h.SetBotStatus)
	g.Fragment().POST("/bot/test", h.TestBotSend)

	g.JSON().GET("/report/list", h.ListReports)
	g.Fragment().POST("/report/save", h.SaveReport)
	g.Fragment().POST("/report/delete", h.DeleteReport)
	g.Fragment().POST("/report/run", h.RunReportNow)

	g.JSON().GET("/delivery/list", h.ListDeliveries)

	g.JSON().GET("/binding/list", h.ListBindings)
	g.POST("/binding/code", h.IssueBindCode).Fragment("admin/imbot/components/bind_code_result.html")
	g.Fragment().POST("/binding/direct", h.DirectBind)
	g.Fragment().POST("/binding/delete", h.DeleteBinding)
}

func setupImbotPages(pages *web.Router, h *Handle) {
	if pages == nil || h == nil {
		return
	}
	p := pages.Group("").Scene("imbot")

	p.GET("/imbot/bots", mw.PageAuthz("/api/imbot/bot/list"), h.BotsPage).Page().Name("admin.imbot.bots")
	p.GET("/imbot/bots/new", mw.PageAuthzAs("/api/imbot/bot/save", http.MethodPost), h.BotNewDrawer).Fragment().Name("admin.imbot.botNew")
	p.GET("/imbot/bots/edit", mw.PageAuthzAs("/api/imbot/bot/save", http.MethodPost), h.BotEditDrawer).Fragment().Name("admin.imbot.botEdit")
	p.GET("/imbot/bots/test", mw.PageAuthzAs("/api/imbot/bot/test", http.MethodPost), h.BotTestDrawer).Fragment("admin/imbot/drawers/bot_test.html").Name("admin.imbot.botTest")
	p.GET("/imbot/bots/capabilities", mw.PageAuthz("/api/imbot/bot/list"), h.BotCapabilitiesDrawer).Fragment("admin/imbot/drawers/bot_capabilities.html").Name("admin.imbot.botCaps")
	p.GET("/imbot/bindings/picker", mw.PageAuthzAs("/api/imbot/binding/direct", http.MethodPost), h.DirectBindDrawer).Fragment("admin/imbot/drawers/binding_picker.html").Name("admin.imbot.bindPicker")

	p.GET("/imbot/reports", mw.PageAuthz("/api/imbot/report/list"), h.ReportsPage).Page().Name("admin.imbot.reports")
	p.GET("/imbot/reports/new", mw.PageAuthzAs("/api/imbot/report/save", http.MethodPost), h.ReportNewDrawer).Fragment().Name("admin.imbot.reportNew")
	p.GET("/imbot/reports/edit", mw.PageAuthzAs("/api/imbot/report/save", http.MethodPost), h.ReportEditDrawer).Fragment().Name("admin.imbot.reportEdit")
}
