package sysconfighttp

import (
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	sysconfigenums "go_wp/internal/module/sysconfig/enums"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"net/http"
)

// RegisterI18nValueLoader 把系统配置接成 i18n 的运行期读数来源；服务构造后由启动层调用一次。
func RegisterI18nValueLoader(svc *sysconfigservice.Service) {
	if svc == nil {
		return
	}
	i18n.SetValueLoader(svc.LoadI18nRuntimeValues)
}

// SysConfigDeps 是 sysconfig 模块构造与挂载所需的依赖。
type SysConfigDeps struct {
	Platform     *platform.Platform
	Secret       string `wire:"secret"`
	OnChanged    func()
	Diagnostics  sysconfigcontract.DiagnosticsReader
	CaptureTrace func(reason string) (string, error)
}

// SysConfigModule 是 sysconfig 模块的装配结果。
type SysConfigModule struct {
	Service *sysconfigservice.Service

	platform *platform.Platform

	diagnostics  sysconfigcontract.DiagnosticsReader
	captureTrace func(reason string) (string, error)
}

// NewSysConfigModule 构造 sysconfig 服务。
func NewSysConfigModule(d SysConfigDeps) *SysConfigModule {
	return &SysConfigModule{
		Service:      sysconfigservice.NewServiceWithSecret(d.Platform.DB, d.OnChanged, d.Secret),
		platform:     d.Platform,
		diagnostics:  d.Diagnostics,
		captureTrace: d.CaptureTrace,
	}
}

// Setup 是 sysconfig 模块唯一入口：API 与后台页面在这里一次挂完。
func (m *SysConfigModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	RegisterI18nValueLoader(m.Service)
	h := NewAdminHandleWithTrace(m.Service, m.diagnostics, m.captureTrace)

	if p.API != nil {
		group := p.API.Group("/sysconfig")
		group.JSON().GET("/get", h.APIList)
		group.JSON().POST("/save", h.APISave).OnSuccess(sysconfigenums.MsgGroupSaved)
		group.POST("/system/save", h.APISystemSave)
	}
	if p.AdminPages != nil {
		adminPages := p.AdminPages.Scene("sysconfig")
		adminPages.GET("/system", mw.PageAuthz("/api/sysconfig/get"), h.SystemPage).Name("admin.sysconfig.system")
		adminPages.GET("/system/diagnostics", mw.PageAuthz("/admin/system/diagnostics"), h.DiagnosticsPage).Name("admin.sysconfig.systemDiagnostics")
		adminPages.JSON().POST("/system/diagnostics/capture", mw.CasbinMiddlewareForPathAs("/admin/system/diagnostics", http.MethodGet), h.DiagnosticsCapture).Name("admin.sysconfig.systemDiagnosticsCapture")
		// 组件陈列页是开发工具：release 模式不注册，生产环境不存在该入口，保留显式模板绑定。
		if mw.DevMode() {
			adminPages.GET("/dev/ui-kit", mw.PageAuthz("/admin/dev/ui-kit"), h.UIKitPage).Page("admin/system/ui_kit.html").Name("admin.sysconfig.devUiKit")
			adminPages.Stream().GET("/dev/ui-kit/stream", mw.PageAuthz("/admin/dev/ui-kit/stream"), h.UIKitStream).Name("admin.sysconfig.devUiKitStream")
		}
	}
}
