package jet

import (
	"context"
	"go_wp/pkg/web/webtest"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"go_wp/pkg/i18n"
	engine "go_wp/pkg/view/engine"

	"go_wp/pkg/web"
)

// 请求 context 必须真正进入引擎：模板函数经 Runtime.RequestContext() 能取到
// 请求级 Translator（T57-B 的 ctx 直通），而不是靠每层各自解析语言。
func TestJetInstanceRenderPassesRequestContext(t *testing.T) {
	i18n.InjectForTest(map[string]map[string]string{
		"navHome": {"zh-CN": "首页", "en-US": "Home"},
	}, map[string]int{})
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })

	loader := engine.NewInMemLoader()
	loader.Set("ctx.jet", "{{probe()}}")
	set := engine.NewSet(loader, engine.WithSafeWriter(nil))
	set.AddGlobal("probe", engine.Func(func(a engine.Arguments) reflect.Value {
		tr, ok := i18n.TranslatorFromContext(a.Runtime().RequestContext())
		if !ok {
			return reflect.ValueOf("no-translator")
		}
		return reflect.ValueOf(tr.T("navHome", ""))
	}))

	inst := &jetInstance{set: set, name: "ctx.jet"}
	ctx := i18n.WithTranslator(context.Background(), i18n.TranslatorFor("en-US"))
	rec := httptest.NewRecorder()
	gc := webtest.Context(nil, rec)
	writer := &ScopeWriter{ResponseWriter: gc.Writer(), reqCtx: ctx}

	if err := inst.Render(writer); err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "Home" {
		t.Fatalf("模板函数应经请求 ctx 取到 en-US 译文，得到 %q", got)
	}
}

// 没有请求 context 时模板函数仍能工作（RequestContext 回落 Background）。
func TestJetInstanceRenderWithoutRequestContext(t *testing.T) {
	loader := engine.NewInMemLoader()
	loader.Set("noctx.jet", "{{probe()}}")
	set := engine.NewSet(loader, engine.WithSafeWriter(nil))
	set.AddGlobal("probe", engine.Func(func(a engine.Arguments) reflect.Value {
		if a.Runtime().RequestContext() == nil {
			return reflect.ValueOf("nil-ctx")
		}
		return reflect.ValueOf("ok")
	}))

	inst := &jetInstance{set: set, name: "noctx.jet"}
	rec := httptest.NewRecorder()
	gc := webtest.Context(nil, rec)
	if err := inst.Render(&ScopeWriter{ResponseWriter: gc.Writer()}); err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "ok" {
		t.Fatalf("未挂载请求 ctx 时应回落 Background，得到 %q", got)
	}
}
