package templates

import (
	"regexp"
	"sort"
	"testing"

	"go_wp/pkg/view/jet"
)

func TestBlockRowLabelsComeFromSeededKeys(t *testing.T) {
	anyKeyRe := regexp.MustCompile(`\bt\(\s*"([^"]+)"`)
	kindKeyRe := regexp.MustCompile(`\bt\(\s*"(blkKind[A-Z][A-Za-z0-9]*)"`)

	// 先按生产规则展开 t 属性与正文指令，再对账实际取词调用。
	expanded := func(name string) string {
		t.Helper()
		src, err := jet.ExpandAdminSugar(adminTemplatePath(t, name), adminTemplateSource(t, name))
		if err != nil {
			t.Fatal(err)
		}
		return src
	}
	rowSrc := expanded("block_row.html")
	rowKind := keySetOf(kindKeyRe, rowSrc)
	dropKind := keySetOf(kindKeyRe, expanded("block_new.html"))

	if len(rowKind) < 10 || len(dropKind) < 10 {
		t.Fatalf("kind key 解析结果过少（行内 %d / 下拉 %d），判据已退化成空转", len(rowKind), len(dropKind))
	}
	if !equalKeySets(rowKind, dropKind) {
		t.Fatalf("行内 kind 文案与类型下拉不是同一批 key：行内多 %v，下拉多 %v",
			missingIn(dropKind, rowKind), missingIn(rowKind, dropKind))
	}

	seeded := seededI18nKeys(t)
	rowKeys := sortedKeys(keySetOf(anyKeyRe, rowSrc))
	if len(rowKeys) < 15 {
		t.Fatalf("block_row.html 只解析出 %d 个取词 key，判据已退化成空转", len(rowKeys))
	}
	for _, key := range rowKeys {
		langs := seeded[key]
		if langs == nil {
			t.Errorf("block_row.html 用了 key %s，但 public/lang 里没有这条词条", key)
			continue
		}
		for _, lang := range []string{"zh-CN", "en-US"} {
			if !langs[lang] {
				t.Errorf("key %s 缺 %s 词条（模板里的中文只是 t() 兜底）", key, lang)
			}
		}
	}
}

func keySetOf(re *regexp.Regexp, src string) map[string]bool {
	set := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(src, -1) {
		set[m[1]] = true
	}
	return set
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func missingIn(want, have map[string]bool) []string {
	var out []string
	for k := range want {
		if !have[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func equalKeySets(a, b map[string]bool) bool {
	return len(a) == len(b) && len(missingIn(a, b)) == 0
}

func seededI18nKeys(t *testing.T) map[string]map[string]bool {
	t.Helper()
	return seedLangPairs(t)
}
