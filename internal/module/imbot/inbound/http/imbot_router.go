package imbothttp

import (
	imbotenums "go_wp/internal/module/imbot/enums"
	"net/http"

	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	analyticscontract "go_wp/internal/module/analytics/contract"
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
	g.SuccessFragment().POST("/bot/save", h.SaveBot).OnSuccess(imbotenums.MsgImBotSaved, "机器人已保存")
	g.SuccessFragment().POST("/bot/delete", h.DeleteBot).OnSuccess(imbotenums.MsgImBotDel, "机器人已删除")
	g.SuccessFragment().POST("/bot/status", h.SetBotStatus).OnSuccess(imbotenums.MsgImStatusOk, "状态已更新")
	g.SuccessFragment().POST("/bot/test", h.TestBotSend).OnSuccess(imbotenums.MsgImTestSent, "测试消息已发送")

	g.JSON().GET("/report/list", h.ListReports)
	g.SuccessFragment().POST("/report/save", h.SaveReport).OnSuccess(imbotenums.MsgImRptSaved, "汇报任务已保存")
	g.SuccessFragment().POST("/report/delete", h.DeleteReport).OnSuccess(imbotenums.MsgImRptDel, "汇报任务已删除")
	g.SuccessFragment().POST("/report/run", h.RunReportNow).OnSuccess(imbotenums.MsgImRptSent, "汇报已发送")

	g.JSON().GET("/delivery/list", h.ListDeliveries)

	g.JSON().GET("/binding/list", h.ListBindings)
	g.POST("/binding/code", h.IssueBindCode).Fragment()
	g.SuccessFragment().POST("/binding/direct", h.DirectBind).OnSuccess(imbotenums.MsgImBindOk, "已完成 IM 绑定")
	g.SuccessFragment().POST("/binding/delete", h.DeleteBinding).OnSuccess(imbotenums.MsgImBindDel, "已解除 IM 绑定")
}

func setupImbotPages(pages *web.Router, h *Handle) {
	if pages == nil || h == nil {
		return
	}
	p := pages.Scene("imbot")

	p.GET("/imbot/bots", mw.PageAuthz("/api/imbot/bot/list"), h.BotsPage).Page().Name("admin.imbot.bots")
	p.GET("/imbot/bots/new", mw.PageAuthzAs("/api/imbot/bot/save", http.MethodPost), h.BotNewDrawer).Fragment().Name("admin.imbot.botNew")
	p.GET("/imbot/bots/edit", mw.PageAuthzAs("/api/imbot/bot/save", http.MethodPost), h.BotEditDrawer).Fragment().Name("admin.imbot.botEdit")
	p.GET("/imbot/bots/test", mw.PageAuthzAs("/api/imbot/bot/test", http.MethodPost), h.BotTestDrawer).Fragment().Name("admin.imbot.botTest")
	p.GET("/imbot/bots/capabilities", mw.PageAuthz("/api/imbot/bot/list"), h.BotCapabilitiesDrawer).Fragment().Name("admin.imbot.botCaps")
	p.GET("/imbot/bindings/picker", mw.PageAuthzAs("/api/imbot/binding/direct", http.MethodPost), h.DirectBindDrawer).Fragment().Name("admin.imbot.bindPicker")

	p.GET("/imbot/reports", mw.PageAuthz("/api/imbot/report/list"), h.ReportsPage).Page().Name("admin.imbot.reports")
	p.GET("/imbot/reports/new", mw.PageAuthzAs("/api/imbot/report/save", http.MethodPost), h.ReportNewDrawer).Fragment().Name("admin.imbot.reportNew")
	p.GET("/imbot/reports/edit", mw.PageAuthzAs("/api/imbot/report/save", http.MethodPost), h.ReportEditDrawer).Fragment().Name("admin.imbot.reportEdit")
}
