package i18ndto

import (
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/i18n"
	"go_wp/pkg/pagination"
)

// I18nListView 是词条管理页的渲染数据。
type I18nListView struct {
	Entries     []i18n.Entry
	Keyword     string
	LangFilter  string
	CatFilter   string
	Categories  []string
	LangOptions []sysconfigcontract.DictOption
	Pagination  pagination.Page
}
