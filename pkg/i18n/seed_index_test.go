package i18n

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestSeedIndexSparseLanguages(t *testing.T) {
	files := fstest.MapFS{
		"zh-CN/a.json": {Data: []byte(`{"module":"a","lang":"zh-CN","entries":[{"key":"a","value":"key","scope":"enum"},{"key":"both","value":"中","scope":"response","httpCode":400}]}`)},
		"en-US/b.json": {Data: []byte(`{"module":"b","lang":"en-US","entries":[{"ke\u0079":"both","value":"English","scope":"enum","httpCode":401},{"key":"c","value":"last","scope":"enum"}]}`)},
	}
	seed, err := LoadSeed(files)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		lang, key, value string
		code             int
	}{
		{"zh-CN", " a ", "key", 0}, {"zh-CN", "both", "中", 400}, {" en-US ", "both", "English", 401}, {"en-US", "c", "last", 0},
		{"en-US", "a", "", 0}, {"zh-CN", "c", "", 0}, {"fr-FR", "both", "", 0},
	} {
		e, ok := seed.Lookup(tc.lang, tc.key)
		if ok != (tc.value != "") || e.Value != tc.value || e.HTTPCode != tc.code {
			t.Fatalf("%s/%s 取得 %+v，存在 %t", tc.lang, tc.key, e, ok)
		}
	}
	entries := seed.Entries("en-US")
	if len(entries) != 2 || entries[0].Key != "both" || entries[1].Key != "c" {
		t.Fatalf("分片排序或缺词错误 %+v", entries)
	}
	entries[0].Value = "changed"
	words, _ := indexTranslations([]translationRow{
		{ItemKey: "both", Lang: "en-US", Value: "edited"},
		{ItemKey: "both", Lang: "fr-FR", Value: "autre"},
	}, seed)
	orig, ok := seed.Lookup("en-US", "both")
	if !ok || orig.Value != "English" || words["en-US"]["both"] != "edited" || words["fr-FR"]["both"] != "autre" || len(words["zh-CN"]) != 0 {
		t.Fatalf("运营值或出厂值被覆盖 %+v %+v", orig, words)
	}
	files["zh-CN/dup.json"] = files["zh-CN/a.json"]
	if _, err := LoadSeed(files); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("没有拒绝同语言跨分片重复键 %v", err)
	}
}

func TestTranslationHTTPCodePriority(t *testing.T) {
	zero, success, failed := 0, 200, 400
	codes := []*int{nil, &zero, &success, &failed}
	for _, a := range codes {
		for _, b := range codes {
			for _, c := range codes {
				rows := []translationRow{{ItemKey: "k", Lang: LangEnUS, HttpCode: a}, {ItemKey: "k", Lang: LangZhCN, HttpCode: b}, {ItemKey: "k", Lang: "fr-FR", HttpCode: c}}
				want := 200
				for _, row := range rows {
					if row.HttpCode != nil {
						want = *row.HttpCode
						if want != 0 {
							break
						}
					}
				}
				byLang, actual := indexTranslations(rows, nil)
				cache := newMemoryCache()
				cache.replaceLocked(byLang, actual, 1)
				if got := cache.Get("k", "fr-FR").HttpCode; got != want {
					t.Fatalf("状态码得到 %d，期望 %d", got, want)
				}
			}
		}
	}
}

func TestSeedIndexInterleavedFiles(t *testing.T) {
	// 同一语言的两个分片各自有序，但拼接后需要重新排序。英文分片只含部分同名词条。
	files := fstest.MapFS{
		"zh-CN/a.json": {Data: []byte(`{"module":"a","lang":"zh-CN","entries":[{"key":"b","value":"第二","scope":"enum"},{"key":"zABCDEFGHIJKLMN","value":"末尾","scope":"enum"}]}`)},
		"zh-CN/b.json": {Data: []byte(`{"module":"b","lang":"zh-CN","entries":[{"key":"a","value":"第一","scope":"enum"},{"key":"d","value":"第四","scope":"enum"}]}`)},
		"en-US/a.json": {Data: []byte(`{"module":"a","lang":"en-US","entries":[{"key":"b","value":"second","scope":"enum"}]}`)},
	}
	seed, err := LoadSeed(files)
	if err != nil {
		t.Fatal(err)
	}
	words := seed.Entries(LangZhCN)
	if len(words) != 4 || seed.Files[1].Entries[0].Key != "b" {
		t.Fatal("缺少分片词条或改写了原始分片顺序")
	}
	for i, key := range []string{"a", "b", "d", "zABCDEFGHIJKLMN"} {
		entry, ok := seed.Lookup(LangZhCN, key)
		if !ok || words[i].Key != key || words[i] != entry {
			t.Fatalf("词条 %q 的有序索引与单项查询不一致", key)
		}
	}
	for _, key := range []string{"", "A", "c", "zABCDEFGHIJKLMNO", "b\x00"} {
		if _, ok := seed.Lookup(LangZhCN, key); ok {
			t.Fatalf("不存在的 key %q 命中", key)
		}
	}
	files["zh-CN/dup.json"] = files["zh-CN/a.json"]
	if _, err := LoadSeed(files); err == nil || !strings.Contains(err.Error(), "zh-CN/dup.json") || !strings.Contains(err.Error(), `"b"`) {
		t.Fatalf("同一 key 在两种语言出现后，没有定位后一个中文分片中的重复项 %v", err)
	}
}
