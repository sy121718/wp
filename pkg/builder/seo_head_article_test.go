package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/source"
)

func TestArticleMetadataUsesCanonicalAndSafeByline(t *testing.T) {
	const author = `编委会 </script><script>alert("x")</script> & 朋友`
	meta := source.ArticleMetadata{Author: author, PublishedAt: "2024-02-29", UpdatedAt: "2024-03-01"}
	opts := SEOHeadOptions{BaseURL: "https://journal.example", Article: &meta}
	seo := SEO{Title: "报道", SchemaType: "article", Canonical: "/news/index.html"}
	head := BuildSEOHeadWithOptions(seo, "/other", "", "", "", nil, opts)
	if strings.Count(head, "</script>") != 1 || strings.Contains(head, "<script>") {
		t.Fatalf("署名打断了 JSON-LD 脚本：%s", head)
	}
	doc := headJSONLD(t, head)
	byline, _ := doc["author"].(map[string]any)
	page, _ := doc["mainEntityOfPage"].(map[string]any)
	if len(byline) != 1 || byline["name"] != author || page["@type"] != "WebPage" ||
		page["@id"] != "https://journal.example/news" || doc["url"] != page["@id"] {
		t.Fatalf("署名或规范地址不符：%#v", doc)
	}
	for _, schema := range []string{"product", "website", "", "article"} {
		seo.SchemaType = schema
		if schema == "article" {
			opts.Article = nil // 独立页面只选择了文章类型，没有文章实体。
		}
		other := headJSONLD(t, BuildSEOHeadWithOptions(seo, "/other", "", "", "", nil, opts))
		for _, key := range []string{"author", "datePublished", "dateModified", "mainEntityOfPage"} {
			if _, ok := other[key]; ok {
				t.Errorf("非文章实例 %q 携带 %s：%#v", schema, key, other)
			}
		}
	}
}

func TestArticleMetadataDatePrecision(t *testing.T) {
	for _, tc := range []struct {
		published, modified string
		wantPub, wantMod    any
	}{
		{"", "", nil, nil},
		{"0001-01-01", "0000-01-01", nil, nil},
		{"2025-02-29", "2025-03-01", nil, "2025-03-01"},
		{"2025-01-01T01:00:00", "2025-03-01T01:00:00+24:00", nil, nil},
		{"2024-02-29", "2024-02-28", "2024-02-29", nil},
		{"2024-02-29T23:59:59Z", "2024-02-29", "2024-02-29T23:59:59Z", "2024-02-29"},
		{"2024-03-01T01:00:00+08:00", "2024-02-29T17:00:00.1Z", "2024-03-01T01:00:00+08:00", "2024-02-29T17:00:00.1Z"},
		{"2024-02-29T20:00:00Z", "2024-03-01T01:00:00+08:00", "2024-02-29T20:00:00Z", nil},
	} {
		doc := map[string]any{}
		addArticleMetadata(doc, "", source.ArticleMetadata{Author: " ", PublishedAt: tc.published, UpdatedAt: tc.modified})
		if doc["author"] != nil || doc["datePublished"] != tc.wantPub || doc["dateModified"] != tc.wantMod {
			t.Errorf("日期输入 %+v，得到 %#v", tc, doc)
		}
	}
}
