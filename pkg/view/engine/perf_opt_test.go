package engine

import (
	"bytes"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
)

// TestGlobalsSnapshotConcurrentReadWrite 验证无锁 globals 快照在并发读写下无数据竞争。
func TestGlobalsSnapshotConcurrentReadWrite(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("t.jet", `{{ greet("world") }}`)
	set := NewSet(loader)
	set.AddGlobalFunc("greet", func(a Arguments) reflect.Value {
		return reflect.ValueOf("hi " + a.Get(0).String())
	})
	tpl, err := set.GetTemplate("t.jet")
	if err != nil {
		t.Fatalf("加载模板失败: %v", err)
	}

	var wg sync.WaitGroup
	// 写协程反复 AddGlobal 触发 copy-on-write 快照替换
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 64; i++ {
			set.AddGlobal("extra", i)
		}
	}()
	// 并发读协程持续执行模板、查全局符号表
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var buf bytes.Buffer
			for i := 0; i < 64; i++ {
				buf.Reset()
				if err := tpl.Execute(&buf, nil, nil); err != nil {
					t.Errorf("并发渲染失败: %v", err)
					return
				}
				if buf.String() != "hi world" {
					t.Errorf("输出异常: %q", buf.String())
					return
				}
			}
		}()
	}
	wg.Wait()
}

// TestRootScopeReusePreservesErrorScopeKeys 验证 Runtime 内嵌 rootScope 复用后，
// 出错时仍能收集根作用域变量名，且归还池后不把旧变量串给下一次渲染。
func TestRootScopeReusePreservesErrorScopeKeys(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("bad.jet", `{{ missingVar }}`)
	loader.Set("ok.jet", `{{ if isset(leakedKey) }}LEAKED{{ else }}CLEAN{{ end }}`)
	set := NewSet(loader)

	badTpl, err := set.GetTemplate("bad.jet")
	if err != nil {
		t.Fatalf("加载 bad.jet 失败: %v", err)
	}
	okTpl, err := set.GetTemplate("ok.jet")
	if err != nil {
		t.Fatalf("加载 ok.jet 失败: %v", err)
	}

	vars := make(VarMap)
	vars.Set("leakedKey", "secret")
	vars.Set("alpha", 1)

	var buf bytes.Buffer
	err = badTpl.Execute(&buf, vars, nil)
	if err == nil {
		t.Fatal("期望缺失变量报错")
	}
	var te *TemplateError
	if !errors.As(err, &te) {
		t.Fatalf("期望 *TemplateError，实际 %T: %v", err, err)
	}
	if !slices.Contains(te.ScopeKeys, "alpha") || !slices.Contains(te.ScopeKeys, "leakedKey") {
		t.Fatalf("出错时应保留根作用域键名，实际 ScopeKeys=%v", te.ScopeKeys)
	}

	// 下一轮从池里复用的 Runtime 不得看到上一轮的 leakedKey。
	for i := 0; i < 16; i++ {
		buf.Reset()
		if err := okTpl.Execute(&buf, nil, nil); err != nil {
			t.Fatalf("正常模板执行失败: %v", err)
		}
		if buf.String() != "CLEAN" {
			t.Fatalf("rootScope 复用串味: got=%q", buf.String())
		}
	}
}

// BenchmarkJetFuncParallel 验证无锁 globals 快照在多核并发渲染下的吞吐。
func BenchmarkJetFuncParallel(b *testing.B) {
	set := NewSet(NewInMemLoader())
	set.AddGlobalFunc("bar", func(a Arguments) reflect.Value {
		return reflect.ValueOf("bar")
	})
	tpl, err := set.Parse("bench_parallel", `{{ bar() }}`)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var buf bytes.Buffer
		for pb.Next() {
			buf.Reset()
			_ = tpl.Execute(&buf, nil, nil)
		}
	})
}
