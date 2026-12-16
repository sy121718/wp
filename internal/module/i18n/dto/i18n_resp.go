package i18ndto

import (
	"net/url"
	"strings"

	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/i18n"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"go_wp/pkg/web/reqparams"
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

// ComputeHasFilter 判断词条列表当前是否启用了任意筛选条件。
func (v *I18nListView) ComputeHasFilter() bool {
	if v == nil {
		return false
	}
	return v.Keyword != "" ||
		len(v.CatFilters) > 0 || v.CatFilter != "" ||
		len(v.ScopeFilters) > 0 || v.ScopeFilter != "" ||
		len(v.MissingLangs) > 0 || v.MissingLang != "" ||
		v.OnlyCustomized
}

// BuildListView 把同一次请求的查询事实与词库事实装配成渲染数据。
//
// 分页 Base 带上全部筛选条件：翻页时不能丢掉 scope / 仅看已改 / 缺译语言。
func BuildListView(req *I18nListReq, facts i18n.KeyPageFacts, langs []string, langOptions []sysconfigcontract.DictOption) *I18nListView {
	cats := utils.MergeTrimmedStrings(req.Category, req.Categories)
	scopes := utils.MergeTrimmedStrings(req.Scope, req.Scopes)
	missing := utils.MergeTrimmedStrings(req.MissingLang, req.MissingLangs)
	vals := url.Values{}
	vals.Set("keyword", strings.TrimSpace(req.Keyword))
	for _, cat := range cats {
		vals.Add("category", cat)
	}
	for _, sc := range scopes {
		vals.Add("scope", sc)
	}
	vals.Set("customized", req.Customized)
	for _, ml := range missing {
		vals.Add("missing", ml)
	}
	base := reqparams.FilterBaseURLValues("/admin/i18n", vals)
	view := &I18nListView{
		Rows:           facts.Result.Items,
		Langs:          langs,
		Keyword:        strings.TrimSpace(req.Keyword),
		CatFilter:      firstI18nVal(cats),
		CatFilters:     cats,
		ScopeFilter:    firstI18nVal(scopes),
		ScopeFilters:   scopes,
		OnlyCustomized: req.OnlyCustomized(),
		MissingLang:    firstI18nVal(missing),
		MissingLangs:   missing,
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
	view.HasFilter = view.ComputeHasFilter()
	return view
}
