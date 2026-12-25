package templates

import (
	"strings"
	"testing"
)

// l10nTestScore 复刻文章编辑页用到的 SEO 评分事实形状。
type l10nTestScore struct {
	OK    bool
	Total int
	Grade string
}

// l10nTestSlot 复刻一枚译文槽位的渲染事实。
type l10nTestSlot struct {
	Path, Kind, Source, Approved, ApprovedSource, Draft, DraftEngine string
	Version                                                          int64
	Missing, Stale, Synced, DraftStale                               bool
	Suggestions                                                      []l10nTestSuggestion
}

// l10nTestSuggestion 复刻翻译记忆建议的渲染事实。
type l10nTestSuggestion struct {
	SourceText, Text string
}

// l10nTestFacts 复刻编辑页语种与槽位事实（与 l10ncontract.EditFacts 同形）。
type l10nTestFacts struct {
	ProjectID, EntityType, EntityID string
	Langs                           []string
	DefaultLang, Lang               string
	Localized                       bool
	Rows                            []l10nTestSlot
}

func l10nEditorFacts(localized bool) l10nTestFacts {
	return l10nTestFacts{
		ProjectID: "pr1", EntityType: "article", EntityID: "a1", Lang: "en-US",
		DefaultLang: "zh-CN", Langs: []string{"zh-CN", "en-US"}, Localized: localized,
		Rows: []l10nTestSlot{{
			Path: "title", Kind: "plain", Source: "夏季新品", Approved: "Summer picks",
			ApprovedSource: "夏季新品", Version: 3, Synced: true,
		}},
	}
}

// TestArticleEditPageLocksMainFormInLocalizedMode 断言非主语言编辑态锁定主表单并渲染译文槽位。
func TestArticleEditPageLocksMainFormInLocalizedMode(t *testing.T) {
	data := groupDData(map[string]any{
		"title": "编辑文章", "IsNew": false, "EditUnavailable": false, "ListURL": "/admin/articles",
		"Form":  map[string]any{"ProjectID": "pr1", "ID": "a1", "Slug": "summer", "Title": "夏季新品", "Revision": "3", "UpdatedAt": "2026-12-05"},
		"Score": l10nTestScore{OK: false}, "Err": map[string]any{"Key": "", "Fallback": ""}, "ImportHint": map[string]any{"Key": "", "Fallback": ""},
		"L10n": l10nEditorFacts(true),
	})
	out, err := render(t, groupDSet(t), "admin/content/article_edit", data, groupDRenderScope())
	if err != nil {
		t.Fatalf("文章编辑页渲染失败: %v", err)
	}
	form := indexOf(out, "<form class=\"article-edit-main\"")
	if form < 0 {
		t.Fatalf("文章编辑页缺少主表单")
	}
	if !strings.Contains(out[form:indexOfOr(out, ">", form)+1], "inert") {
		t.Fatalf("非主语言编辑态主表单应带 inert（锁定非本地化字段）")
	}
	for _, want := range []string{"id=\"l10n-slots\"", "Summer picks", "/api/translations/save", "&amp;lang=zh-CN", "&amp;lang=en-US"} {
		if !strings.Contains(out, want) {
			t.Fatalf("文章编辑页缺少 %q", want)
		}
	}
}

// TestArticleEditPageKeepsMainFormEditableInPrimaryLang 断言主语言编辑态不锁定、不渲染槽位区。
func TestArticleEditPageKeepsMainFormEditableInPrimaryLang(t *testing.T) {
	data := groupDData(map[string]any{
		"title": "编辑文章", "IsNew": false, "EditUnavailable": false, "ListURL": "/admin/articles",
		"Form":  map[string]any{"ProjectID": "pr1", "ID": "a1", "Slug": "summer", "Title": "夏季新品", "Revision": "3", "UpdatedAt": "2026-12-05"},
		"Score": l10nTestScore{OK: false}, "Err": map[string]any{"Key": "", "Fallback": ""}, "ImportHint": map[string]any{"Key": "", "Fallback": ""},
		"L10n": l10nEditorFacts(false),
	})
	out, err := render(t, groupDSet(t), "admin/content/article_edit", data, groupDRenderScope())
	if err != nil {
		t.Fatalf("文章编辑页渲染失败: %v", err)
	}
	if strings.Contains(out, "id=\"l10n-slots\"") {
		t.Fatalf("主语言编辑态不应渲染译文槽位区")
	}
	if !strings.Contains(out, "&amp;lang=en-US") {
		t.Fatalf("主语言编辑态仍应给出语种切换入口，缺 lang=en-US 链接")
	}
}

// TestNavigationEditPageRendersLanguageBar 断言导航编辑页的语种切换栏与锁定文案。
func TestNavigationEditPageRendersLanguageBar(t *testing.T) {
	// 真实控制器传递 dto.NavigationEditEcho（含 SiteID 字段，空串或已选站点 ID）。
	data := groupDData(map[string]any{
		"Echo":        map[string]any{"ID": "n1", "ProjectID": "pr1", "SiteID": "", "Kind": "main", "Title": "首页", "Path": "/", "Target": "", "UpdatedAt": "2026-12-05", "PanelBlockID": "", "PanelWidth": ""},
		"Projects":    groupDProjects(),
		"PanelAvail":  false,
		"PanelBlocks": []map[string]any{},
		"L10n":        l10nEditorFacts(true),
	})
	out, err := render(t, groupDSet(t), "admin/navigation/navigation_edit", data, groupDRenderScope())
	if err != nil {
		t.Fatalf("导航编辑页渲染失败: %v", err)
	}
	for _, want := range []string{"编辑语种", "&amp;lang=en-US", "id=\"l10n-slots\"", "btn-primary"} {
		if !strings.Contains(out, want) {
			t.Fatalf("导航编辑页缺少 %q", want)
		}
	}
	if strings.Contains(out, "siteId=") {
		t.Fatalf("SiteID 为空时返回链接不应带 siteId=")
	}

	dataWithSite := groupDData(map[string]any{
		"Echo":        map[string]any{"ID": "n1", "ProjectID": "pr1", "SiteID": "s1", "Kind": "main", "Title": "首页", "Path": "/", "Target": "", "UpdatedAt": "2026-12-05", "PanelBlockID": "", "PanelWidth": ""},
		"Projects":    groupDProjects(),
		"PanelAvail":  false,
		"PanelBlocks": []map[string]any{},
		"L10n":        l10nEditorFacts(true),
	})
	outSite, err := render(t, groupDSet(t), "admin/navigation/navigation_edit", dataWithSite, groupDRenderScope())
	if err != nil {
		t.Fatalf("导航编辑页（带站点）渲染失败: %v", err)
	}
	if !strings.Contains(outSite, "&amp;siteId=s1") {
		t.Fatalf("导航编辑页（带站点）返回链接缺少 &amp;siteId=s1")
	}
}

func indexOf(s, sub string) int { return strings.Index(s, sub) }

func indexOfOr(s, sub string, from int) int {
	if from < 0 || from >= len(s) {
		return len(s) - 1
	}
	if i := strings.Index(s[from:], sub); i >= 0 {
		return from + i
	}
	return len(s) - 1
}
