package feature

import (
	"gorm.io/gorm"

	l10ncontract "go_wp/internal/module/l10n/contract"
	pageservice "go_wp/internal/module/page/service"
	presentationservice "go_wp/internal/module/presentation/service"
	"go_wp/pkg/l10n"
)

// pageL10nProviderForTest 经 Service 取页面本地化 Provider：
// 组合根与测试走同一条装配路径，不再有直接接收 *model.Model 的导出构造。
func pageL10nProviderForTest(db *gorm.DB) l10n.Provider {
	return pageservice.NewService(db, nil, nil, nil, nil, nil, nil, nil).L10nProvider()
}

func pageL10nDirectoryForTest(db *gorm.DB) l10ncontract.EntityLister {
	return pageservice.NewService(db, nil, nil, nil, nil, nil, nil, nil).L10nDirectory()
}

func presentationL10nProviderForTest(db *gorm.DB) l10n.Provider {
	return presentationservice.NewService(db, nil, nil, nil, nil, nil).L10nProvider()
}
