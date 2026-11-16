package routers

// 应用装配分两步：装平台基础（platform.go），再把已 import 的模块全部交给容器构造。
//
// 这里没有模块清单，也没有启动顺序：每个模块在自己的路由文件里用 init 登记
// 「怎么造」，容器第一次取用时递归解析依赖。加一个模块 = 加一行 import。

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	// 模块注册：import 即登记构造配方，顺序不表达依赖。
	_ "go_wp/internal/module/admin/inbound/http"
	_ "go_wp/internal/module/ai/inbound/http"
	_ "go_wp/internal/module/analytics/inbound/http"
	_ "go_wp/internal/module/artifact/inbound/http"
	_ "go_wp/internal/module/block/inbound/http"
	_ "go_wp/internal/module/blueprint/inbound/http"
	_ "go_wp/internal/module/build/inbound/http"
	_ "go_wp/internal/module/cart/inbound/http"
	_ "go_wp/internal/module/comment/inbound/http"
	_ "go_wp/internal/module/content/inbound/http"
	_ "go_wp/internal/module/contenttemplate/inbound/http"
	_ "go_wp/internal/module/inventory/inbound/http"
	_ "go_wp/internal/module/mail/inbound/http"
	_ "go_wp/internal/module/masterdata/inbound/http"
	_ "go_wp/internal/module/media/inbound/http"
	_ "go_wp/internal/module/membership/inbound/http"
	_ "go_wp/internal/module/navigation/inbound/http"
	_ "go_wp/internal/module/order/inbound/http"
	_ "go_wp/internal/module/page/inbound/http"
	_ "go_wp/internal/module/plugin/inbound/http"
	_ "go_wp/internal/module/presentation/inbound/http"
	_ "go_wp/internal/module/product/inbound/http"
	_ "go_wp/internal/module/project/inbound/http"
	_ "go_wp/internal/module/publication/inbound/http"
	_ "go_wp/internal/module/purchase/inbound/http"
	_ "go_wp/internal/module/sysconfig/inbound/http"
	_ "go_wp/internal/module/user/inbound/http"
	_ "go_wp/internal/module/webhook/inbound/http"
	_ "go_wp/internal/module/workbench/inbound/http"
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
	// dbReady 是就绪探针的事实：数据库没起来时业务路由根本不装配，/readyz 必须自报未就绪。
	dbReady bool

	api           *gin.RouterGroup
	authorizedAPI *mw.RouteGroup

	bgCtx    context.Context
	bgCancel context.CancelFunc

	backgroundStop func()

	caps *wiring.Caps
}

// runAssembly 先装平台基础，再构造全部已登记模块，最后统一解析能力接线。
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

	bootModules(a.caps)

	// 收尾统一解析：必需能力缺失一次性报全，不在装配途中断在半截。
	if err := a.caps.Resolve(); err != nil {
		logger.Scene("init").Error(err, "模块装配失败：能力接线未接满")
		panic(err)
	}

	// 全部 MCP 工具注册完成后冻结：之后任何迟到注册都会明确报错。
	if a.toolReg != nil {
		a.toolReg.Freeze()
	}

	// 发布扇出必须同时接住页面与实例两个来源，缺一个那个来源的更新就不再传播。
	if err := wiring.Must[*publish.Fanout](a.caps, wiring.KeyPublishFanout).
		RequireSources(publish.SourceTypePage, publish.SourceTypePresentation); err != nil {
		logger.Scene("init").Error(err, "发布依赖扇出未接满")
		panic(err)
	}
	a.caps.LogDegraded("init")
	a.startBackgroundTasks()
}

// bootModules 构造全部已登记模块。谁先谁后由登记顺序决定，但结果与顺序无关：
// 模块在函数内部按需取依赖，容器就地构造还没造过的能力。
func bootModules(caps *wiring.Caps) {
	if err := caps.Boot(); err != nil {
		logger.Scene("init").Error(err, "模块装配失败：有构造函数没有交出能力")
		panic(err)
	}
}

// provideBaseCaps 提供与数据库无关的平台句柄：库没起来时探针与静态面也要能自报状态。
func (a *assembly) provideBaseCaps() {
	caps := a.caps
	caps.Provide(wiring.KeyRouter, a.router)
	caps.Provide(wiring.KeyToolRegistry, a.toolReg)
	caps.Provide(wiring.KeyRouteRegistry, a.registry)
	// AI/MCP 入口的权限索引：装配收尾按数据库策略写入，模块先拿槽。
	caps.Provide(wiring.KeyAIBindings, &wiring.Slot[*mw.PermIndex]{})
	// 依赖失效扇出与待收敛回执观测：平台持有空壳，模块自己注册来源。
	caps.Provide(wiring.KeyPublishFanout, publish.NewFanout())
	caps.Provide(wiring.KeyReadyzRegistry, readyz.NewRegistry())
}

// providePlatformCaps 提供依赖数据库就绪的平台句柄；模块只按能力键取用，不认装配实例。
func (a *assembly) providePlatformCaps() {
	caps := a.caps
	caps.Provide(wiring.KeyDB, a.db)
	caps.Provide(wiring.KeyAPI, a.api)
	caps.Provide(wiring.KeyAuthorizedAPI, a.authorizedAPI)
}
