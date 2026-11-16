package sysconfighttp

import (
	"context"

	pagecontract "go_wp/internal/module/page/contract"
	sysconfigmodel "go_wp/internal/module/sysconfig/model"
	sysconfigi18nvalues "go_wp/internal/module/sysconfig/outbound/i18nvalues"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/wiring"
)

// Assemble 是 sysconfig 模块的装配入口。
//
// 系统配置是平台共享能力（词库取值、字典读口），构造与回调都在本模块内闭环；
// 保存配置后要标记全站待重建，那一步依赖页面模块，按延迟绑定处理。
func Assemble(caps *wiring.Caps) {
	svc := sysconfigservice.NewService(sysconfigmodel.NewSysConfigModel(wiring.DB(caps)), func() {
		i18n.Invalidate()
		pages, ok := wiring.Try[pagecontract.PageService](caps, pagecontract.CapPageService)
		if !ok {
			return
		}
		if err := pages.MarkStaleForI18n(context.Background()); err != nil {
			logger.Scene("sysconfig").Error(err, "系统配置保存后标记全站待重建失败")
		}
	})
	i18n.SetValueLoader(sysconfigi18nvalues.New(svc).Load)

	caps.Provide(wiring.KeySysConfigService, svc)
	caps.Provide(wiring.KeySysConfigDict, svc)
	SetupSysConfigRoutes(wiring.AuthorizedAPI(caps), wiring.AdminPages(caps), svc)
}
