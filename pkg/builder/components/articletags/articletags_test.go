package articletags

import "testing"

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	return s[field], nil
}

func TestBuildViewCurrentJSONAndCommaTags(t *testing.T) {
	v, err := BuildView(&Props{DataMode: ModeCurrent, ShowCopyLink: true}, stubContent{
		"article.tags": `["架构","性能","架构"]`,
	})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if len(v.Tags) != 2 || v.Tags[0].Name != "架构" {
		t.Fatalf("标签去重解析异常: %+v", v.Tags)
	}
}
