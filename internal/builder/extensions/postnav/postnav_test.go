package postnav

import (
	"testing"
)

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	return s[field], nil
}

func TestBuildViewCurrentMissingNeighborsIsCleanEmpty(t *testing.T) {
	v, err := BuildView(&Props{DataMode: ModeCurrent}, stubContent{})
	if err != nil {
		t.Fatalf("缺邻篇应返回空态而非错误: %v", err)
	}
	if !v.Empty || v.HasPrev || v.HasNext {
		t.Fatalf("空态标记异常: %+v", v)
	}
}

func TestBuildViewCurrentWithNeighbors(t *testing.T) {
	v, err := BuildView(&Props{DataMode: ModeCurrent, ShowThumb: true}, stubContent{
		"article.prevPost": `{"title":"上一篇标题","url":"/articles/a","thumb":"/a.jpg"}`,
		"article.nextPost": `{"title":"下一篇标题","url":"/articles/b"}`,
	})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if !v.HasPrev || !v.HasNext || v.Prev.Href != "/articles/a" || v.Next.Title != "下一篇标题" {
		t.Fatalf("上下篇解析异常: %+v", v)
	}
}
