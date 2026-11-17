package sysconfighttp

import (
	"gorm.io/gorm"

	sysconfigi18nvalues "go_wp/internal/module/sysconfig/outbound/i18nvalues"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
)

// RegisterI18nValueLoader 把系统配置接成 i18n 的运行期读数来源；服务构造后由启动层调用一次。
func RegisterI18nValueLoader(svc *sysconfigservice.Service) {
	if svc == nil {
		return
	}
	i18n.SetValueLoader(sysconfigi18nvalues.New(svc).Load)
}

// SysConfigConfig 是 sysconfig 模块构造自身所需的依赖。
type SysConfigConfig struct {
	DB        *gorm.DB
	OnChanged func()
}

// SysConfigModule 是 sysconfig 模块的装配结果。
type SysConfigModule struct {
	Service *sysconfigservice.Service
}

// NewSysConfigModule 构造 sysconfig 服务。
func NewSysConfigModule(c SysConfigConfig) *SysConfigModule {
	return &SysConfigModule{Service: sysconfigservice.NewService(c.DB, c.OnChanged)}
}

// Setup 是 sysconfig 模块唯一入口：API 与后台页面在这里一次挂完。
func (m *SysConfigModule) Setup(p *platform.Platform) {
	if p == nil || m == nil || m.Service == nil {
		return
	}
	RegisterI18nValueLoader(m.Service)
	h := NewAdminHandle(m.Service)

	if p.API != nil {
		group := p.API.Group("/sysconfig")
		group.GET("/get", h.APIList)
		group.POST("/save", h.APISave)
		group.POST("/system/save", pageview.HTMLFragment, h.APISystemSave)
	}
	if p.AdminPages != nil {
		p.AdminPages.GET("/system", mw.PageAuthz("/api/sysconfig/get"), h.SystemPage)
	}
}
