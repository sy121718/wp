// Package datarules 在启动期注册 admin 的数据域与数据权限 GORM 插件。
package datarules

import (
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/datarule"
	"go_wp/pkg/logger"

	"gorm.io/gorm"
)

// Bootstrap 注册数据域与 datarule GORM 插件（进程内一次）。
func Bootstrap(svc *adminservice.Service, db *gorm.DB) {
	if svc == nil || db == nil {
		return
	}
	domain, err := adminmodel.AdminDataRuleDomain()
	if err != nil {
		panic("admin 数据域声明不合法: " + err.Error())
	}
	if err := datarule.RegisterDomain(domain); err != nil {
		panic("admin 数据域注册失败: " + err.Error())
	}
	datarule.SetProvider(svc)
	if err := datarule.RegisterPluginWithDB(db); err != nil {
		logger.Scene("init").Error(err, "注册 datarule GORM 插件失败")
	}
}
