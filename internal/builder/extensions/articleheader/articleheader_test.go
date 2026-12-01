package articleheader

import (
	"errors"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	if v, ok := s[field]; ok {
		return v, nil
	}
	return "", errors.New("missing")
}

func TestBuildViewCurrentArticle(t *testing.T) {
	if _, err := BuildView(&Props{DataMode: ModeCurrent}, nil); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("缺文章上下文应返回 ErrIncompleteNode，实际 %v", err)
	}
	v, err := BuildView(&Props{
		DataMode:     ModeCurrent,
		ShowCategory: true,
		ShowExcerpt:  true,
		ShowAuthor:   true,
		ShowDate:     true,
		ShowReadTime: true,
		ShowImage:    true,
	}, stubContent{
		"article.title":          "架构演进实录",
		"article.excerpt":        "简洁摘要",
		"article.categoryName":   "工程专栏",
		"article.authorName":     "林深",
		"article.publishedAt":    "2026-12-01",
		"article.readingMinutes": "8",
		"article.featuredImage":  "/img/hero.jpg",
	})
	if err != nil {
		t.Fatalf("BuildView(current): %v", err)
	}
	if v.Title != "架构演进实录" || v.ReadMins != "8" || v.ImageURL != "/img/hero.jpg" {
		t.Fatalf("当前文章字段映射异常: %+v", v)
	}
}

func TestCompileCSSSplit(t *testing.T) {
	var b core.CSSBuckets
	CompileCSS("ah1", &Props{Layout: LayoutSplit, BadgeBg: "#0f172a"}, &b)
	css := b.String()
	if !strings.Contains(css, ".is-split") || !strings.Contains(css, "#0f172a") {
		t.Fatalf("样式未输出分栏或徽标色: %s", css)
	}
}
