package knowledgeservice

import (
	"strings"
	"testing"

	knowledgecontract "go_wp/internal/module/knowledge/contract"
)

func TestDesignPresetKeys(t *testing.T) {
	files, err := designDocs.ReadDir("design")
	if err != nil || len(files) != 16 {
		t.Fatalf("设计文档数量 %d，读取错误 %v", len(files), err)
	}
	for _, file := range files {
		key := strings.TrimSuffix(file.Name(), ".md")
		hit, err := designPreset(key, "")
		if err != nil || hit == nil || hit.DocKey != key || hit.Title == "" || hit.Snippet == "" || !hit.ObservedAt.IsZero() || hit.DocumentID != "" {
			t.Errorf("预设 %s 返回错误 %+v %v", key, hit, err)
		}
	}
	for _, tc := range []struct{ query, site string }{
		{"design-dining", "site"}, {"design-missing", ""}, {"design-dining 选豆", ""}, {"咖啡", ""}, {"design-../design-dining", ""},
	} {
		if hit, err := designPreset(tc.query, tc.site); err != nil || hit != nil {
			t.Errorf("普通检索 %+v 错误匹配 %+v %v", tc, hit, err)
		}
	}
}

func TestDesignPresetRequiresAccount(t *testing.T) {
	hits, err := New(nil, nil).Search(t.Context(), knowledgecontract.SearchReq{Query: "design-dining"})
	if err == nil || len(hits) != 0 {
		t.Fatalf("匿名个人检索未拒绝 %+v %v", hits, err)
	}
}
