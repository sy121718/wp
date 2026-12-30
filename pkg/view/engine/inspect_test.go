package engine

import (
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestInspectTemplateRetainsOnlySharedDependencies(t *testing.T) {
	l := NewInMemLoader()
	l.Set("base.jet", `<{{block body()}}default{{end}}>`)
	l.Set("lib.jet", `{{block label()}}ok{{end}}`)
	l.Set("page.jet", `{{extends "base.jet"}}{{import "lib.jet"}}{{block body()}}{{yield label()}}{{end}}`)
	s := NewSet(l)
	checked, err := s.InspectTemplate("page.jet")
	if err != nil || !checked.HasBlock("body") || !checked.HasBlock("label") {
		t.Fatalf("校验时没有完整解析继承和导入: %v", err)
	}
	if s.cache.Get("/page.jet") != nil || s.cache.Get("/base.jet") == nil || s.cache.Get("/lib.jet") == nil {
		t.Fatal("校验应只缓存共享依赖")
	}
	page, err := s.GetTemplate("page.jet")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := page.Execute(&out, nil, nil); err != nil || out.String() != "<ok>" {
		t.Fatalf("渲染结果 %q，错误 %v", out.String(), err)
	}
	if got, err := s.InspectTemplate("page"); err != nil || got != page {
		t.Fatalf("已编译的页面应直接复用: %v", err)
	}
	for _, body := range []string{`{{extends "missing.jet"}}`, `{{if}}`} {
		l.Set("bad.jet", body)
		if _, err := s.InspectTemplate("bad.jet"); err == nil {
			t.Fatal("校验时漏过损坏的模板")
		}
	}
}

type countedTemplateLoader struct {
	*InMemLoader
	opens atomic.Int32
}

func (l *countedTemplateLoader) Open(name string) (io.ReadCloser, error) {
	l.opens.Add(1)
	return l.InMemLoader.Open(name)
}

func TestConcurrentColdTemplateLoadsOnceAndRetries(t *testing.T) {
	l := &countedTemplateLoader{InMemLoader: NewInMemLoader()}
	l.Set("page.jet", `{{if}}`)
	s := NewSet(l)
	if _, err := s.GetTemplate("page.jet"); err == nil {
		t.Fatal("首次加载应报告语法错误")
	}
	l.Set("page.jet", strings.Repeat("{{.}}", 128))
	const n = 12
	start := make(chan struct{})
	var group sync.WaitGroup
	var pages [n]*Template
	for i := range n {
		group.Go(func() {
			<-start
			page, err := s.GetTemplate("page.jet")
			if err != nil {
				t.Error(err)
				return
			}
			pages[i] = page
		})
	}
	close(start)
	group.Wait()
	for _, page := range pages {
		if page == nil || page != pages[0] {
			t.Fatal("并发首访应复用相同模板")
		}
	}
	if got, err := s.GetTemplate("page.jet"); err != nil || got != pages[0] || l.opens.Load() != 2 {
		t.Fatalf("修复后应只重试一次，实际打开 %d 次: %v", l.opens.Load(), err)
	}
}
