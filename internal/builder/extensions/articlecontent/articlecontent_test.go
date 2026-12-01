package articlecontent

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

func TestBuildViewSanitizesRichBody(t *testing.T) {
	if _, err := BuildView(&Props{DataMode: ModeCurrent}, nil); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("缺上下文应报错，实际 %v", err)
	}
	v, err := BuildView(&Props{DataMode: ModeCurrent, ShowReadingBar: true}, stubContent{
		"article.body": `<h2 id="a1">标题</h2><p onclick="evil()">正文</p>`,
	})
	if err != nil {
		t.Fatalf("BuildView(current): %v", err)
	}
	if strings.Contains(v.BodyHTML, "onclick") || !strings.Contains(v.BodyHTML, `id="sec-1"`) {
		t.Fatalf("正文清洗或 sec 锚点回填异常: %s", v.BodyHTML)
	}
}
