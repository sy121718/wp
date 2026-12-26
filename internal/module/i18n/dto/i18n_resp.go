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
}

// I18nListView 是词条管理页的渲染数据。
//
// 一行代表一个 item_key，Cells 与 Langs 同序：同一词条的各语言译文并排对照。
type I18nListView struct {
	Rows           []i18n.KeyRow
	Langs          []string
	Keyword        string
	CatFilter      string
	CatFilters     []string
	ScopeFilter    string
	ScopeFilters   []string
	OnlyCustomized bool
	MissingLang    string
	MissingLangs   []string
	HasFilter      bool
	Categories     []string
	Scopes         []string
	LangOptions    []sysconfigcontract.DictOption
	Pagination     pagination.Page
}
