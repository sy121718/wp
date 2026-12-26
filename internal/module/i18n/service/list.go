package i18nservice

import (
	"context"
	i18ndto "go_wp/internal/module/i18n/dto"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/i18n"
	"go_wp/pkg/utils"
	"strings"
)

// ListKeys 使用相同的类别、范围和缺译条件查询与回显词条。
func ListKeys(ctx context.Context, req *i18ndto.I18nListReq, opts []sysconfigcontract.DictOption) (*i18ndto.I18nListView, error) {
	f := keyFilter(req)
	langs := langCodes(ctx, opts)
	facts, err := i18n.ListKeyPageFacts(ctx, f, langs)
	if err != nil {
		return nil, err
	}
	return &i18ndto.I18nListView{
		Rows: facts.Result.Items, Langs: langs, Keyword: f.Keyword,
		CatFilter: f.Category, CatFilters: f.Categories, ScopeFilter: f.Scope, ScopeFilters: f.Scopes,
		OnlyCustomized: f.Customized, MissingLang: f.MissingLang, MissingLangs: f.MissingLangs,
		Categories: facts.Categories, Scopes: facts.Scopes, LangOptions: opts, Pagination: facts.Result.Pagination,
		HasFilter: f.Keyword != "" || f.Category != "" || f.Scope != "" || f.MissingLang != "" || f.Customized,
	}, nil
}
func keyFilter(r *i18ndto.I18nListReq) i18n.KeyFilter {
	cats := utils.MergeTrimmed(r.Category, r.Categories)
	scopes := utils.MergeTrimmed(r.Scope, r.Scopes)
	missing := utils.MergeTrimmed(r.MissingLang, r.MissingLangs)
	return i18n.KeyFilter{
		Keyword:      strings.TrimSpace(r.Keyword),
		Scope:        firstI18nVal(scopes),
		Scopes:       scopes,
		Category:     firstI18nVal(cats),
		Categories:   cats,
		Customized:   r.Customized == "1",
		MissingLang:  firstI18nVal(missing),
		MissingLangs: missing,
		Page:         max(1, r.Page),
		Limit:        50,
	}
}

func firstI18nVal(vals []string) string {
	if len(vals) > 0 {
		return vals[0]
	}
	return ""
}

// langCodes 决定对照视图的语言列顺序：出厂两种语言在前，再补齐 UI 已启用及词库中实际存在译文的语种。
func langCodes(ctx context.Context, opts []sysconfigcontract.DictOption) []string {
	out := make([]string, 0, 4)
	seen := make(map[string]bool, 4)
	add := func(code string) {
		code = strings.TrimSpace(code)
		if code == "" || seen[code] {
			return
		}
		seen[code] = true
		out = append(out, code)
	}
	add(i18n.LangZhCN)
	add(i18n.LangEnUS)
	for _, o := range opts {
		if o.UIAvailable {
			add(o.Code)
		}
	}
	if existing, err := i18n.ActiveLangs(ctx); err == nil {
		for _, code := range existing {
			add(code)
		}
	}
	return out
}
