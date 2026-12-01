package authorbox

import (
	"testing"
)

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	return s[field], nil
}

func TestBuildViewCurrentAndFallback(t *testing.T) {
	v, err := BuildView(&Props{
		DataMode: ModeCurrent,
		Name:     "默认作者",
		Role:     "编辑部",
		ShowRole: true,
		ShowBio:  true,
		LinkURL:  "javascript:alert(1)",
	}, stubContent{
		"article.authorName": "王维",
		"article.authorBio":  "特约专栏撰稿人",
	})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if v.Name != "王维" || v.Bio != "特约专栏撰稿人" || v.Role != "编辑部" || v.LinkHref != "" {
		t.Fatalf("作者框解析或链接过滤异常: %+v", v)
	}
}
