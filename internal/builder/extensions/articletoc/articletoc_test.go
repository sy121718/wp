package articletoc

import (
	"testing"
)

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	return s[field], nil
}

func TestBuildViewCurrentFiltersDepth(t *testing.T) {
	v, err := BuildView(&Props{DataMode: ModeCurrent, MaxDepth: 2}, stubContent{
		"article.toc": `[{"id":"h2-1","level":2,"text":"概览"},{"id":"h3-1","level":3,"text":"细节"}]`,
	})
	if err != nil {
		t.Fatalf("BuildView(current): %v", err)
	}
	if len(v.Items) != 1 || v.Items[0].ID != "h2-1" {
		t.Fatalf("MaxDepth=2 应过滤 H3，实际 %+v", v.Items)
	}
}
