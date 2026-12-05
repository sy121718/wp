package sysconfighttp

import (
	"github.com/gin-gonic/gin"

	"go_wp/internal/appcore"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigi18nvalues "go_wp/internal/module/sysconfig/outbound/i18nvalues"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

// RegisterI18nValueLoader 把系统配置接成 i18n 的运行期读数来源；服务构造后由启动层调用一次。
func RegisterI18nValueLoader(svc *sysconfigservice.Service) {
	if svc == nil {
		return
	}
	i18n.SetValueLoader(sysconfigi18nvalues.New(svc).Load)
}

// SysConfigDeps 是 sysconfig 模块构造与挂载所需的依赖。
type SysConfigDeps struct {
	Core        *appcore.Core
	OnChanged   func()
	Diagnostics sysconfigcontract.DiagnosticsReader
}

// SysConfigModule 是 sysconfig 模块的装配结果。
type SysConfigModule struct {
	Service *sysconfigservice.Service

	core *appcore.Core

	diagnostics sysconfigcontract.DiagnosticsReader
}

// NewSysConfigModule 构造 sysconfig 服务。
func NewSysConfigModule(d SysConfigDeps) *SysConfigModule {
	return &SysConfigModule{
		Service:     sysconfigservice.NewService(d.Core.DB, d.OnChanged),
		core:        d.Core,
		diagnostics: d.Diagnostics,
	}
}

// Setup 是 sysconfig 模块唯一入口：API 与后台页面在这里一次挂完。
func (m *SysConfigModule) Setup() {
	if m == nil || m.Service == nil || m.core == nil || m.core.Platform == nil {
		return
	}
	p := m.core.Platform
	RegisterI18nValueLoader(m.Service)
	h := NewAdminHandle(m.Service, m.diagnostics)

	if p.API != nil {
		group := p.API.Group("/sysconfig")
		group.GET("/get", h.APIList)
		group.POST("/save", h.APISave)
		group.POST("/system/save", pageview.HTMLFragment, h.APISystemSave)
	}
	if p.AdminPages != nil {
		p.AdminPages.GET("/system", mw.PageAuthz("/api/sysconfig/get"), h.SystemPage)
		p.AdminPages.GET("/system/diagnostics", mw.PageAuthz("/admin/system/diagnostics"), h.DiagnosticsPage)
		// 组件陈列页是开发工具：release 模式不注册，生产环境不存在该入口。
		if gin.Mode() != gin.ReleaseMode {
			p.AdminPages.GET("/dev/ui-kit", mw.PageAuthz("/admin/dev/ui-kit"), h.UIKitPage)
			p.AdminPages.GET("/dev/ui-kit/stream", mw.PageAuthz("/admin/dev/ui-kit/stream"), h.UIKitStream)
		}
	}
}
