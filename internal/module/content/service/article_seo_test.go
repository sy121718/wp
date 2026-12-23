package contentservice

import "testing"

func TestArticleSEOExplicitAndFallback(t *testing.T) {
	data := map[string]any{"title": "标题", "excerpt": "摘要", "seoTitle": "独立标题", "seoDescription": "搜索摘要"}
	mergeSEOFields("article", data)
	if data["seoTitle"] != "独立标题" || data["seoDescription"] != "搜索摘要" {
		t.Fatal(data)
	}
	data["seoTitle"] = " "
	delete(data, "seoDescription")
	mergeSEOFields("article", data)
	if data["seoTitle"] != "标题" || data["seoDescription"] != "摘要" {
		t.Fatal(data)
	}
}
