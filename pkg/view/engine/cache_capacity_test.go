package engine

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestDefaultCacheCapacity(t *testing.T) {
	set := NewSet(NewInMemLoader())
	c := set.cache
	for i := range 2048 {
		name := strconv.Itoa(i)
		c.Put(name, &Template{Name: name})
	}
	replacement := &Template{Name: "updated"}
	for range 2048 {
		c.Put("0", replacement)
	}
	if c.Get("0") != replacement || c.Get("1") == nil {
		t.Fatal("重名写入应原地更新")
	}
	c.Put("next", &Template{})
	if c.Get("0") != nil || c.Get("1") == nil || c.Get("next") == nil {
		t.Fatal("满容量后应仅淘汰最早加入的名称")
	}
	c.Put("0", replacement)
	if c.Get("0") != replacement || c.Get("1") != nil {
		t.Fatal("已淘汰名称应可重新进入")
	}
}

func TestDefaultCacheEvictedReferences(t *testing.T) {
	l := NewInMemLoader()
	l.Set("base.jet", `<{{block body()}}default{{end}}>`)
	l.Set("lib.jet", `{{block label()}}old{{end}}`)
	l.Set("pages/page.jet", `{{extends "../base.jet"}}{{import "/lib.jet"}}{{block body()}}{{yield label()}}:{{include "./part.jet"}}{{end}}`)
	l.Set("pages/part.jet", "part")
	l.Set("invalid.jet", `{{if}}`)
	s := NewSet(l)
	load := func(name string) *Template {
		t.Helper()
		tpl, err := s.GetTemplate(name)
		if err != nil {
			t.Fatal(err)
		}
		return tpl
	}
	check := func(tpl *Template, want string) {
		t.Helper()
		var out strings.Builder
		if err := tpl.Execute(&out, nil, nil); err != nil || out.String() != want {
			t.Fatalf("输出 %q，期望 %q，错误 %v", out.String(), want, err)
		}
	}
	old := load("pages/page.jet")
	check(old, "<old:part>")
	if load("pages/page") != old {
		t.Fatal("扩展名别名未命中")
	}
	// 父模板、导入模板、子模板、运行时 include 共四个成功名称。
	for i := range 2044 {
		name := fmt.Sprintf("file-%d.jet", i)
		l.Set(name, "file")
		load(name)
	}
	for _, name := range []string{"absent.jet", "invalid.jet"} {
		if _, err := s.GetTemplate(name); err == nil {
			t.Fatalf("错误模板 %s 未失败", name)
		}
	}
	if s.cache.Get("/base.jet") == nil {
		t.Fatal("失败或命中占用了额外名额")
	}
	for i := range 4 {
		name := fmt.Sprintf("extra-%d.jet", i)
		l.Set(name, "extra")
		load(name)
	}
	for _, name := range []string{"/base.jet", "/lib.jet", "/pages/page.jet", "/pages/part.jet"} {
		if s.cache.Get(name) != nil {
			t.Fatalf("%s 仍在默认缓存中", name)
		}
	}
	l.Set("lib.jet", `{{block label()}}new{{end}}`)
	l.Set("pages/part.jet", "updated")
	// 已编译的 extends/import 仍持有原引用，动态 include 按当前加载器重新解析。
	check(old, "<old:updated>")
	fresh := load("pages/page.jet")
	if fresh == old {
		t.Fatal("已淘汰的模板未重新加载")
	}
	check(fresh, "<new:updated>")
}

func TestDefaultCacheConcurrentCapacity(t *testing.T) {
	c := NewSet(NewInMemLoader()).cache
	var wg sync.WaitGroup
	for worker := range 6 {
		wg.Go(func() {
			for i := range 4096 {
				key := strconv.Itoa((worker*257 + i) % 4096)
				c.Put(key, &Template{Name: key})
				if got := c.Get(key); got != nil && got.Name != key {
					t.Errorf("并发读取 %s 得到 %q", key, got.Name)
					return
				}
			}
		})
	}
	wg.Wait()
	count := 0
	for i := range 4096 {
		if c.Get(strconv.Itoa(i)) != nil {
			count++
		}
	}
	if count != 2048 {
		t.Fatalf("并发写入后保留 %d 个名称", count)
	}
}
