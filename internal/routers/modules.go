package routers

// 应用装配分两步：装平台基础（platform.go），再按清单调用各模块的 Assemble。
// 模块之间「我需要什么 / 我能提供什么」由 pkg/wiring 的能力容器在收尾统一解析，
// 这里不写跨模块的构造与注入细节：加一个模块只加一行 Assemble 调用。

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	adminhttp "go_wp/internal/module/admin/inbound/http"
	aihttp "go_wp/internal/module/ai/inbound/http"
	analyticshttp "go_wp/internal/module/analytics/inbound/http"
	artifacthttp "go_wp/internal/module/artifact/inbound/http"
	blockhttp "go_wp/internal/module/block/inbound/http"
	blueprinthttp "go_wp/internal/module/blueprint/inbound/http"
	buildhttp "go_wp/internal/module/build/inbound/http"
	carthttp "go_wp/internal/module/cart/inbound/http"
	"go_wp/internal/module/comment/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	masterdatahttp "go_wp/internal/module/masterdata/inbound/http"
	mediahttp "go_wp/internal/module/media/inbound/http"
	membershiphttp "go_wp/internal/module/membership/inbound/http"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	orderhttp "go_wp/internal/module/order/inbound/http"
	pagehttp "go_wp/internal/module/page/inbound/http"
	pluginhttp "go_wp/internal/module/plugin/inbound/http"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	producthttp "go_wp/internal/module/product/inbound/http"
	projecthttp "go_wp/internal/module/project/inbound/http"
	pubhttp "go_wp/internal/module/publication/inbound/http"
	purchasehttp "go_wp/internal/module/purchase/inbound/http"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	webhookhttp "go_wp/internal/module/webhook/inbound/http"
	workbenchhttp "go_wp/internal/module/workbench/inbound/http"
	"go_wp/pkg/logger"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/publish"
	"go_wp/pkg/readyz"
	"go_wp/pkg/wiring"
)

// assembly 是一次装配的实例状态：只有平台句柄与能力容器，没有业务字段。
type assembly struct {
	router   *gin.Engine
	registry *mw.Registry
	toolReg  *mcp.Registry
	db       *gorm.DB

	api           *gin.RouterGroup
	authorizedAPI *mw.RouteGroup

	bgCtx    context.Context
	bgCancel context.CancelFunc

	backgroundStop func()

	caps *wiring.Caps
}

// runAssembly 先装平台基础，再按清单装配模块，最后统一解析能力接线。
func runAssembly(a *assembly, ready func() error) {
	if a == nil {
		return
	}
	// 页面渲染的请求事实（CSRF / 授权菜单树）与模板渲染作用域由应用注入 pkg/view。
	wireAdminViewPort()
	wireViewRenderScope()

	if !a.buildPlatform(ready) {
		// 没有数据库就没有业务路由可装配：只装基础链路的实例（模板/静态资源测试）直接返回。
		return
	}

	assembleModules(a.caps)

	// 收尾统一解析：必需能力缺失一次性报全，不在装配途中断在半截。
	if err := a.caps.Resolve(); err != nil {
		logger.Scene("init").Error(err, "模块装配失败：能力接线未接满")
		panic(err)
	}

	// 权限索引只来自数据库 casbin 策略（p = sub, obj, act, code）：AI/MCP 入口
	// 据此校验令牌 scope 对应的路径是否真实存在，代码里不声明权限码。
	if slot := wiring.Must[*wiring.Slot[*mw.PermIndex]](a.caps, wiring.KeyAIBindings); slot != nil {
		slot.V = buildPermIndexFromPolicy()
	}

	// 全部 MCP 工具注册完成后冻结：之后任何迟到注册都会明确报错。
	if a.toolReg != nil {
		a.toolReg.Freeze()
	}

	requirePublishSources(a.caps)
	logDegradedCaps(a.caps)
	a.startBackgroundTasks()
}

// requirePublishSources 检查依赖扇出是否两个发布来源都已注册。
//
// 缺一个来源，那个来源的内容更新既不会被标记也不会自动重建（审计 AR2-001）。
// 注册本身归各模块（page / presentation 在自己的 Assemble 里登记），这里只判结果。
func requirePublishSources(caps *wiring.Caps) {
	fanout := wiring.Must[*publish.Fanout](caps, wiring.KeyPublishFanout)
	registered := map[string]bool{}
	for _, name := range fanout.RegisteredSourceTypes() {
		registered[name] = true
	}
	for _, want := range []string{publish.SourceTypePage, publish.SourceTypePresentation} {
		if !registered[want] {
			panic("依赖扇出缺少发布来源 " + want + "：该来源的内容更新既不会被标记也不会自动重建（审计 AR2-001）")
		}
	}
}

// assembleModules 是模块装配清单。顺序只表达「谁先提供、谁后取用」，
// 模块之间的依赖不写在这里：需要什么由模块自己向容器要。
func assembleModules(caps *wiring.Caps) {
	// 平台服务：权限目录（admin）与配置字典（sysconfig）先于其他模块提供。
	adminhttp.Assemble(caps)
	sysconfighttp.Assemble(caps)
	aihttp.Assemble(caps)

	// 内容与发布主链：工程 / 媒体 / 产物 / 发布 / 构建 / 蓝图 / 导航 / 区块 / 内容 / 模板。
	projecthttp.Assemble(caps)
	mediahttp.Assemble(caps)
	artifacthttp.Assemble(caps)
	pubhttp.Assemble(caps)
	buildhttp.Assemble(caps)
	blueprinthttp.Assemble(caps)
	navigationhttp.Assemble(caps)
	blockhttp.Assemble(caps)
	contenthttp.Assemble(caps)
	contenttemplatehttp.Assemble(caps)

	// 两类发布来源与工作台。
	presentationhttp.Assemble(caps)
	pluginhttp.Assemble(caps)
	pagehttp.Assemble(caps)

	// 主数据与商品链。
	masterdatahttp.Assemble(caps)
	inventoryhttp.Assemble(caps)
	producthttp.Assemble(caps)
	purchasehttp.Assemble(caps)

	// 身份与交易链。
	mailhttp.Assemble(caps)
	userhttp.Assemble(caps)
	webhookhttp.Assemble(caps)
	orderhttp.Assemble(caps)
	carthttp.Assemble(caps)
	membershiphttp.Assemble(caps)

	// 后台工作台与运营分析。
	workbenchhttp.Assemble(caps)
	commenthttp.Assemble(caps)
	analyticshttp.Assemble(caps)
}

// logDegradedCaps 记录「可选能力没接上」：装配仍是成功的，但要有人知道降级了什么。
func logDegradedCaps(caps *wiring.Caps) {
	for _, note := range caps.Degraded() {
		logger.Scene("init").Warn("可选能力未接上（降级运行）：" + note)
	}
}

// providePlatformCaps 把平台句柄交给能力容器；模块只按能力键取用，不认装配实例。
func (a *assembly) providePlatformCaps() {
	caps := a.caps
	caps.Provide(wiring.KeyDB, a.db)
	caps.Provide(wiring.KeyRouter, a.router)
	caps.Provide(wiring.KeyAPI, a.api)
	caps.Provide(wiring.KeyAuthorizedAPI, a.authorizedAPI)
	caps.Provide(wiring.KeyToolRegistry, a.toolReg)
	caps.Provide(wiring.KeyRouteRegistry, a.registry)
	// AI/MCP 入口的权限索引：装配收尾按数据库策略写入，模块先拿槽。
	caps.Provide(wiring.KeyAIBindings, &wiring.Slot[*mw.PermIndex]{})
	// 依赖失效扇出与待收敛回执观测：平台持有空壳，模块自己注册来源。
	caps.Provide(wiring.KeyPublishFanout, publish.NewFanout())
	caps.Provide(wiring.KeyReadyzRegistry, readyz.NewRegistry())
}