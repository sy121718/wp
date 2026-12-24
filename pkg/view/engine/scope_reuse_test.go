package engine

import (
	"bytes"
	"fmt"
	"reflect"
	"sync"
	"testing"
)

// 失败块使用的参数、点上下文和内容闭包不能成为 catch 的调用环境。
func TestTryRestoresYieldCaller(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("defs.jet", `{{block broken(label)}}{{range .}}{{missingValue}}{{end}}{{end}}`+
		`{{block outer(label)}}{{try}}{{yield broken(label="bad") content}}STALE{{end}}{{catch err}}{{label}}/{{.Title}}/{{yield content}}{{end}}{{end}}`)
	loader.Set("page.jet", `{{import "defs.jet"}}{{yield outer(label="ok") content}}BODY{{end}}`)
	tpl, err := NewSet(loader).GetTemplate("page.jet")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, nil, map[string]string{"Title": "title"}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "ok/title/BODY" {
		t.Fatalf("异常后的调用环境 %q", buf.String())
	}
}

// 并发复用同一模板；调用者的变量表和仍在使用的父块都不能串值。
func TestLocalScopeConcurrentYield(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("defs.jet", `{{block wrap(label)}}[{{label}}:{{yield content}}:{{label}}]{{end}}`)
	loader.Set("page.jet", `{{import "defs.jet"}}{{range _, row := rows}}{{local := row}}{{yield wrap(label=owner) content}}{{yield wrap(label=local) content}}{{owner}}{{end}}{{end}}{{end}}`)
	tpl, err := NewSet(loader).GetTemplate("page.jet")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(owner string) {
			defer wg.Done()
			vars := make(VarMap).Set("owner", owner).Set("rows", []string{"a", "b"})
			want := fmt.Sprintf("[%[1]s:[a:%[1]s:a]:%[1]s][%[1]s:[b:%[1]s:b]:%[1]s]", owner)
			for j := 0; j < 60; j++ {
				var buf bytes.Buffer
				if err := tpl.Execute(&buf, vars, nil); err != nil || buf.String() != want || len(vars) != 2 || vars["owner"].String() != owner {
					t.Errorf("调用者=%s，输出=%q，外部参数=%v，错误=%v", owner, buf.String(), vars, err)
					return
				}
			}
		}(fmt.Sprintf("owner%d", i))
	}
	wg.Wait()
}

func TestLocalScopesBoundedAndCleared(t *testing.T) {
	st := &Runtime{escapeeWriter: &escapeeWriter{Writer: &bytes.Buffer{}, set: NewSet(NewInMemLoader())}, requestCtx: t.Context(), includeDepth: 2, extra: &runtimeExtra{}, context: reflect.ValueOf("old")}
	st.scope = &st.rootScope
	caller := make(VarMap).Set("keep", "outside")
	st.variables = caller
	st.blocks = map[string]*BlockNode{"key": {}}
	st.content = func(*Runtime, Expression) { t.Fatal("不应执行旧的内容闭包") }
	for i := 0; i < 32; i++ {
		st.newScope()
		st.Let("temp", "old")
	}
	for st.scope != &st.rootScope {
		st.releaseScope(st.scope)
	}
	if st.spareCount != len(st.spareScopes) {
		t.Fatalf("作用域缓存未限制数量：%d", st.spareCount)
	}
	for _, local := range st.spareScopes {
		if local.parent != nil || local.blocks != nil || len(local.variables) != 0 {
			t.Fatal("退出的作用域持有渲染数据")
		}
	}
	st.newScope()
	large := st.scope
	for i := 0; i < 64; i++ {
		st.Let(fmt.Sprintf("v%d", i), i)
	}
	st.releaseScope(large)
	st.newScope()
	if st.scope == large {
		t.Fatal("大变量表不应进入缓存")
	}
	st.Let("interrupt", "abandoned")
	st.reset()
	if st.scope != &st.rootScope || st.variables != nil || st.blocks != nil || st.content != nil || st.context.IsValid() || st.requestCtx != nil || st.extra != nil || st.Writer != nil || st.set != nil || st.includeDepth != 0 {
		t.Fatal("Runtime 归还前仍持有渲染环境")
	}
	if len(caller) != 1 || caller["keep"].String() != "outside" {
		t.Fatal("外部变量表被修改")
	}
}

func TestIssetRecoversNestedScope(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("bad.jet", `{{range .}}{{missingValue}}{{end}}`)
	loader.Set("page.jet", `{{if isset(exec("bad.jet").Missing)}}BAD{{end}}{{.Title}}`)
	tpl, err := NewSet(loader).GetTemplate("page.jet")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, nil, map[string]string{"Title": "ok"}); err != nil || buf.String() != "ok" {
		t.Fatalf("isset 后上下文错误 %q %v", buf.String(), err)
	}
}
