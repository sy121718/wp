package i18ndto

import (
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/i18n"
	"go_wp/pkg/pagination"
)

// I18nFormPageView 是词条新建 / 编辑页的数据：Entry 为 nil 表示新建。
type I18nFormPageView struct {
	Entry       *i18n.Entry
	LangOptions []sysconfigcontract.DictOption
	CancelHref  string
}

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
