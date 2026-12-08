package contentcontract

import "testing"

func TestArticleFieldWhitelistIncludesCategory(t *testing.T) {
	if !IsValidField("article", "category") {
		t.Fatalf("文章白名单应接受 category: %v", FieldWhitelist("article"))
	}
	if IsTranslatableField("article", "category") {
		t.Fatal("分类是单值分类标识，不参与内容翻译")
	}
	if !IsCollectionField("article", "category") {
		t.Fatal("分类应可作为集合字段输出")
	}
}

func TestArticleCollectionFilters(t *testing.T) {
	filters := CollectionFilters("article")
	if len(filters) != 3 || filters[0].Key != "category" || filters[1].Key != "categoryId" || filters[2].Key != "categorySlug" {
		t.Fatalf("文章集合过滤键应包含 category / categoryId / categorySlug: %+v", filters)
	}
	if len(filters[0].Enum) != 0 || filters[0].Prefix {
		t.Fatalf("分类是自由文本等值匹配，不应声明枚举或前缀: %+v", filters[0])
	}
	if got := CollectionFilters("unknown"); len(got) != 0 {
		t.Fatalf("未知类型不应有过滤键: %+v", got)
	}
}

func TestArticleCollectionOrderBy(t *testing.T) {
	got := CollectionOrderBy("article")
	want := []string{"newest", "oldest"}
	if len(got) != len(want) {
		t.Fatalf("文章集合排序键应为 %v: %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("文章集合排序键应为 %v: %v", want, got)
		}
	}

	got[0] = "__mutated__"
	if CollectionOrderBy("article")[0] != "newest" {
		t.Fatal("排序键返回了内部切片，调用方可篡改定义")
	}

	filters := CollectionFilters("article")
	filters[0].Key = "__mutated__"
	if CollectionFilters("article")[0].Key != "category" {
		t.Fatal("过滤键返回了内部切片，调用方可篡改定义")
	}
}
