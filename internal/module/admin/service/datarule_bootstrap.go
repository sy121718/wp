package adminservice

import (
	"gorm.io/gorm"

	adminmodel "go_wp/internal/module/admin/model"
	"go_wp/pkg/datarule"
	"go_wp/pkg/logger"
)

// BootstrapDataRules 注册 admin 数据域与 datarule GORM 插件（进程内一次）。
func (s *Service) BootstrapDataRules(db *gorm.DB) {
	if s == nil || db == nil {
		return
	}
	domain, err := adminmodel.AdminDataRuleDomain()
	if err != nil {
		panic("admin 数据域声明不合法: " + err.Error())
	}
	if err := datarule.RegisterDomain(domain); err != nil {
		panic("admin 数据域注册失败: " + err.Error())
	}
	datarule.SetProvider(s)
	if err := datarule.RegisterPluginWithDB(db); err != nil {
		logger.Scene("init").Error(err, "注册 datarule GORM 插件失败")
	}
}
