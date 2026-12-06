package i18ndto

import (
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"strings"

	"go_wp/pkg/i18n"
	"go_wp/pkg/pagination"
	"go_wp/pkg/web/reqparams"
)

// I18nFormPageView 是词条新建 / 编辑页的数据：Entry 为 nil 表示新建。
type I18nFormPageView struct {
	Entry       *i18n.Entry
	LangOptions []sysconfigcontract.DictOption
	CancelHref  string
}

// I18nListView 是词条管理页的渲染数据。
//
// 一行代表一个 item_key，Cells 与 Langs 同序：同一词条的各语言译文并排对照。
type I18nListView struct {
	Rows           []i18n.KeyRow
	Langs          []string
	Keyword        string
	CatFilter      string
	ScopeFilter    string
	OnlyCustomized bool
	MissingLang    string
	Categories     []string
	Scopes         []string
	LangOptions    []sysconfigcontract.DictOption
	Pagination     pagination.Page
}

// BuildListView 把同一次请求的查询事实与词库事实装配成渲染数据。
//
// 分页 Base 带上全部筛选条件：翻页时不能丢掉 scope / 仅看已改 / 缺译语言。
func BuildListView(req *I18nListReq, facts i18n.KeyPageFacts, langs []string, langOptions []sysconfigcontract.DictOption) *I18nListView {
	base := reqparams.FilterBaseURL("/admin/i18n", map[string]string{
		"keyword":    strings.TrimSpace(req.Keyword),
		"category":   strings.TrimSpace(req.Category),
		"scope":      strings.TrimSpace(req.Scope),
		"customized": req.Customized,
		"missing":    strings.TrimSpace(req.MissingLang),
	})
	return &I18nListView{
		Rows:           facts.Result.Items,
		Langs:          langs,
		Keyword:        strings.TrimSpace(req.Keyword),
		CatFilter:      strings.TrimSpace(req.Category),
		ScopeFilter:    strings.TrimSpace(req.Scope),
		OnlyCustomized: req.OnlyCustomized(),
		MissingLang:    strings.TrimSpace(req.MissingLang),
		Categories:     facts.Categories,
		Scopes:         facts.Scopes,
		LangOptions:    langOptions,
		Pagination: pagination.Page{
			Total: facts.Result.Total,
			Page:  facts.Result.Page,
			Limit: facts.Result.Limit,
			Base:  base,
		},
	}
}
