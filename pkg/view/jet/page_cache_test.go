package jet

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"go_wp/pkg/view/engine"
)

func TestPageCacheBoundsEntriesAndReusesDependencies(t *testing.T) {
	l := engine.NewInMemLoader()
	l.Set("base.html", `<{{block body()}}default{{end}}>`)
	l.Set("lib.html", `{{block label()}}ok{{end}}`)
	const page = `{{extends "base.html"}}{{import "lib.html"}}{{block body()}}{{yield label()}}{{end}}`
	l.Set("hot.html", page)
	l.Set("cold.html", page)
	set := NewJetHTMLRenderWithSource(Source{ReleaseLoader: l}, false).set
	load := func(name string) *engine.Template {
		t.Helper()
		tpl, err := set.GetTemplate(name)
		if err != nil {
			t.Fatal(err)
		}
		return tpl
	}
	cold := load("cold.html")
	hot := load("hot.html")
	base, lib := load("base.html"), load("lib.html")
	for i := range 3 * pageEntryCapacity {
		name := fmt.Sprintf("page-%d.html", i)
		l.Set(name, page)
		load(name)
		if load("hot") != hot {
			t.Fatal("扫描低频页面时丢失了高频入口")
		}
	}
	if load("base.html") != base || load("lib.html") != lib {
		t.Fatal("低频入口挤出了继承或导入依赖")
	}
	// 淘汰后的并发请求只编译一份，不影响仍由在途渲染持有的旧模板。
	var wg sync.WaitGroup
	var pages [12]*engine.Template
	start := make(chan struct{})
	for i := range pages {
		wg.Go(func() {
			<-start
			tpl, err := set.GetTemplate("cold.html")
			if err != nil {
				t.Error(err)
			}
			pages[i] = tpl
		})
	}
	close(start)
	wg.Wait()
	for _, tpl := range pages {
		if tpl == nil || tpl == cold || tpl != pages[0] {
			t.Fatal("低频入口未淘汰，或并发重载没有合并")
		}
	}
	for _, tpl := range []*engine.Template{cold, pages[0]} {
		var out strings.Builder
		if err := tpl.Execute(&out, nil, nil); err != nil || out.String() != "<ok>" {
			t.Fatalf("输出 %q，错误 %v", out.String(), err)
		}
	}
}
