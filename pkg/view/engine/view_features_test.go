package engine

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type themeCtxKey struct{}

// TestRenderLifecycleDynamicSwitchAndHooks 验证完整渲染生命周期：
// ThemeFallbackResolver 动态切模板、单文件块直出切换、BeforeRender 注入不污染原 map、AfterRender 观测。
func TestRenderLifecycleDynamicSwitchAndHooks(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("card.html", `[default:{{ siteName }}:{{ block body() }}{{ .Title }}{{ end }}]`)
	loader.Set("themes/dark/card.html", `[dark:{{ siteName }}:{{ block body() }}*{{ .Title }}*{{ end }}]`)

	var (
		afterName string
		afterDur  time.Duration
		afterErr  error
	)
	var set *Set
	set = NewSet(loader)
	// 动态组装主题覆盖 + 局部块切换链
	type partialKey struct{}
	resolve := ChainResolvers(
		set.ThemeFallbackResolver("themes", func(ctx context.Context) string {
			v, _ := ctx.Value(themeCtxKey{}).(string)
			return v
		}),
		func(ctx context.Context, name string) (RenderTarget, error) {
			if blk, _ := ctx.Value(partialKey{}).(string); blk != "" {
				return RenderTarget{TemplateName: name, BlockName: blk}, nil
			}
			return RenderTarget{TemplateName: name}, nil
		},
	)
	WithRenderHooks(RenderHooks{
		Resolve: resolve,
		BeforeRender: func(_ context.Context, _ string, vars VarMap, _ any) error {
			vars.Set("siteName", "GoWP")
			return nil
		},
		AfterRender: func(_ context.Context, tplName string, dur time.Duration, err error) {
			afterName, afterDur, afterErr = tplName, dur, err
		},
	})(set)

	origVars := make(VarMap)
	origVars.Set("keep", "yes")
	data := map[string]string{"Title": "Hello"}

	// 1. 命中 dark 主题覆盖
	var buf bytes.Buffer
	darkCtx := context.WithValue(context.Background(), themeCtxKey{}, "dark")
	if err := set.RenderContext(darkCtx, &buf, "card.html", origVars, data); err != nil {
		t.Fatalf("dark 主题渲染失败: %v", err)
	}
	if buf.String() != "[dark:GoWP:*Hello*]" {
		t.Fatalf("dark 主题输出不符: got=%q", buf.String())
	}
	if afterName != "themes/dark/card.html" || afterErr != nil || afterDur < 0 {
		t.Fatalf("AfterRender 事实异常: name=%q dur=%v err=%v", afterName, afterDur, afterErr)
	}
	// BeforeRender 不得污染调用方传入的 origVars
	if _, leaked := origVars["siteName"]; leaked {
		t.Fatal("BeforeRender 污染了调用方原 VarMap")
	}

	// 2. 未知主题自动回退默认模板
	buf.Reset()
	lightCtx := context.WithValue(context.Background(), themeCtxKey{}, "light")
	if err := set.RenderContext(lightCtx, &buf, "card.html", origVars, data); err != nil {
		t.Fatalf("回退默认模板失败: %v", err)
	}
	if buf.String() != "[default:GoWP:Hello]" {
		t.Fatalf("回退输出不符: got=%q", buf.String())
	}

	// 3. 同一份模板按上下文动态切换为局部 block 直出
	buf.Reset()
	fragCtx := context.WithValue(darkCtx, partialKey{}, "body")
	if err := set.RenderContext(fragCtx, &buf, "card.html", origVars, data); err != nil {
		t.Fatalf("局部 block 直出失败: %v", err)
	}
	if buf.String() != "*Hello*" {
		t.Fatalf("局部 block 输出不符: got=%q", buf.String())
	}

	// 4. Resolve 返回错误时中止并触发 AfterRender 记录错误
	boom := errors.New("forbidden theme")
	errSet := NewSet(loader, WithRenderHooks(RenderHooks{
		Resolve: func(context.Context, string) (RenderTarget, error) { return RenderTarget{}, boom },
		AfterRender: func(_ context.Context, _ string, _ time.Duration, err error) {
			afterErr = err
		},
	}))
	if err := errSet.RenderContext(context.Background(), &buf, "card.html", nil, data); !errors.Is(err, boom) {
		t.Fatalf("期望返回 Resolve 错误，实际 %v", err)
	}
	if !errors.Is(afterErr, boom) {
		t.Fatalf("AfterRender 应收到同一错误，实际 %v", afterErr)
	}
}

// TestIncludeFirstPriorityAndFallback 验证 includeFirst 按候选顺序命中与兜底。
func TestIncludeFirstPriorityAndFallback(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("default/item.html", `DEFAULT:{{ .Name }}`)
	loader.Set("themes/vip/item.html", `VIP:{{ .Name }}`)
	loader.Set("page.html",
		`{{ includeFirst(slice("themes/missing/item.html", "themes/vip/item.html", "default/item.html"), .) }}|`+
			`{{ includeFirst(slice("themes/missing/item.html", "default/item.html"), .) }}|`+
			`{{ if !includeFirst("none1.html", "none2.html") }}FALLBACK{{ end }}`)

	set := NewSet(loader)
	tpl, err := set.GetTemplate("page.html")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, nil, map[string]string{"Name": "Book"}); err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	want := "VIP:Book|DEFAULT:Book|FALLBACK"
	if buf.String() != want {
		t.Fatalf("got=%q want=%q", buf.String(), want)
	}
}

// TestNamedSlotsNestedAndRecursiveIsolation 验证多具名插槽：
// 默认转义防 XSS、slotRaw 透传、hasSlot/兜底、以及多层嵌套与递归组件绝不串槽。
func TestNamedSlotsNestedAndRecursiveIsolation(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("comps.html",
		`{{ block card() }}<card><h>{{ yieldSlot("header", "DEF") }}</h><b>{{ yield content }}</b>{{ if hasSlot("footer") }}<f>{{ yieldSlot("footer") }}</f>{{ end }}</card>{{ end }}`+
			`{{ block tree(n) }}{{ slot("header", n.Title) }}{{ yield card() content }}{{ range _, c := n.Children }}{{ yield tree(n=c) }}{{ end }}{{ end }}{{ end }}`)
	loader.Set("slots.html", `{{ import "comps.html" }}`+
		`{{ slot("header", "<script>x</script>") }}{{ slotRaw("footer", "<btn>OK</btn>") }}{{ yield card() content }}{{ slot("header", "INNER") }}{{ yield card() content }}BODY{{ end }}{{ end }}|{{ yield tree(n=.Root) }}`)

	set := NewSet(loader)
	tpl, err := set.GetTemplate("slots.html")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	type node struct {
		Title    string
		Children []node
	}
	data := map[string]any{
		"Root": node{
			Title: "R",
			Children: []node{
				{Title: "C1"},
				{Title: "C2"},
			},
		},
	}

	var buf bytes.Buffer
	if err := tpl.Execute(&buf, nil, data); err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	got := strings.TrimSpace(buf.String())
	// 1. 外层 header 自动转义防 XSS，外层 footer 不被内层无 footer 的 card 覆盖也不泄漏给内层
	wantOuter := `<card><h>&lt;script&gt;x&lt;/script&gt;</h><b><card><h>INNER</h><b>BODY</b></card></b><f><btn>OK</btn></f></card>`
	// 2. 递归树每一层 header 严格隔离
	wantTree := `<card><h>R</h><b><card><h>C1</h><b></b></card><card><h>C2</h><b></b></card></b></card>`
	if got != wantOuter+"|"+wantTree {
		t.Fatalf("具名插槽输出不符:\ngot =%s\nwant=%s", got, wantOuter+"|"+wantTree)
	}
}

// TestClassListAndIsLast 验证 classList 条件拼接去重与 isLast 迭代尾项判定。
func TestClassListAndIsLast(t *testing.T) {
	loader := NewInMemLoader()
	loader.Set("ui.html",
		`{{ classList("btn px-4", "btn-primary", .Active, "is-disabled", .Disabled, "px-4", map("ring", .Active, "hidden", false)) }}|`+
			`{{ range i, item := .Crumbs }}{{ item }}{{ if !isLast(i, .Crumbs) }}/{{ end }}{{ end }}`)

	set := NewSet(loader)
	tpl, err := set.GetTemplate("ui.html")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	var buf bytes.Buffer
	err = tpl.Execute(&buf, nil, map[string]any{
		"Active":   true,
		"Disabled": false,
		"Crumbs":   []string{"Home", "Shop", "Item"},
	})
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	want := "btn px-4 btn-primary ring|Home/Shop/Item"
	if buf.String() != want {
		t.Fatalf("got=%q want=%q", buf.String(), want)
	}
}
