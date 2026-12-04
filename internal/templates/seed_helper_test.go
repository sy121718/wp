package templates

import (
	"testing"

	"go_wp/public/lang"
)

// seedLangPairs 返回内嵌出厂词库的 key → 语言集合。
//
// 词条出厂值已从 public/schema 的 data 段迁到 public/lang（go:embed 进 pkg/i18n），
// 模板测试不再解析 SQL 快照。
func seedLangPairs(t *testing.T) map[string]map[string]bool {
	t.Helper()
	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("加载内嵌词条种子失败：%v", err)
	}
	out := make(map[string]map[string]bool, 4096)
	for _, code := range seed.Langs() {
		for _, e := range seed.Entries(code) {
			if out[e.Key] == nil {
				out[e.Key] = map[string]bool{}
			}
			out[e.Key][code] = true
		}
	}
	if len(out) == 0 {
		t.Fatal("内嵌出厂词库为空")
	}
	return out
}

// seedValueOf 返回该 key 在指定语言的出厂译文；没有返回 ok=false。
func seedValueOf(t *testing.T, langCode, key string) (string, bool) {
	t.Helper()
	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("加载内嵌词条种子失败：%v", err)
	}
	e, ok := seed.Lookup(langCode, key)
	if !ok {
		return "", false
	}
	return e.Value, true
}
