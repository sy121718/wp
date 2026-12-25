package templates

import (
	"strings"
	"testing"
)

func TestClientFilterContractIsImplementedInAdminJS(t *testing.T) {
	src, err := AssetFile("js/admin.js")
	if err != nil {
		t.Fatalf("读 admin.js 失败: %v", err)
	}
	js := string(src)
	for _, want := range []string{"data-filter-input", "data-filter-text", "data-filter-empty"} {
		if !strings.Contains(js, want) {
			t.Errorf("admin.js 里没有消费 %q 的实现：模板里的筛选栏是死控件", want)
		}
	}
}

func TestContentListFilterI18nKeysSeeded(t *testing.T) {
	wantKeys := []string{
		"artsFilterLabel",
		"artsFilterHint",
		"artsFilterEmpty",
		"pgListFilterPrj",
		"pgListFltReset",
		"pgListNilPrjTtl",
		"blkFltKeyword",
		"blkFilterHint",
		"blkFilterEmpty",
		"navFltKeyword",
		"navFilterHint",
		"navFilterEmpty",
	}

	langs := seedLangPairs(t)

	for _, key := range wantKeys {
		got := langs[key]
		if got == nil {
			t.Errorf("词条 %q 不在 public/schema 里：英文界面上会一直显示中文", key)
			continue
		}
		if !got["zh-CN"] || !got["en-US"] {
			t.Errorf("词条 %q 语言不成对：zh-CN=%v en-US=%v", key, got["zh-CN"], got["en-US"])
		}
	}

	for _, key := range wantKeys {
		if !contentFilterTemplateUsesKey(t, key) {
			t.Errorf("词条 %q 没有任何模板取用（词条与模板失去同步）", key)
		}
	}
}

func contentFilterTemplateUsesKey(t *testing.T, key string) bool {
	t.Helper()
	for _, name := range []string{"articles.html", "pages.html", "blocks.html", "navigations.html"} {

		src := adminTemplateSource(t, name)
		// 原样取词：t("key","兜底") / t="key" / t:label="key|兜底" 三种写法都算真实取用。
		if strings.Contains(src, `"`+key+`"`) || strings.Contains(src, `"`+key+`|`) {
			return true
		}
	}
	return false
}
