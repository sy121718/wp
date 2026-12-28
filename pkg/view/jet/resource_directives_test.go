package jet

import (
	"strings"
	"testing"

	"go_wp/pkg/view"
	engine "go_wp/pkg/view/engine"
	"go_wp/pkg/view/ui"
)

func TestElementAccessAndIteration(t *testing.T) {
	set := NewJetSetFromLoader(engine.NewInMemLoader())
	calls, urls, body := 0, 0, 0
	set.AddGlobal("canAccess", func(url, method string) bool { calls++; return url == "/edit" && method == "POST" })
	set.AddGlobal("endpoint", func(path string) string { urls++; return path })
	set.AddGlobal("detail", func() string { body++; return "编辑" })
	tpl, err := set.Parse("test.html", `<button x-for="path in .Rows" x-if='path != ""' x-can type="submit" formmethod="post" :formaction="endpoint(path)">{{detail()}}</button><section x-can="GET /denied">{{detail()}}</section>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, map[string]any{"Rows": []string{"/edit", "", "/denied"}}); err != nil {
		t.Fatal(err)
	}
	if out.String() != `<button type="submit" formmethod="post" formaction="/edit">编辑</button>` || calls != 3 || urls != 2 || body != 1 {
		t.Fatalf("%q 检查 %d 地址 %d 正文 %d", out.String(), calls, urls, body)
	}
}
func TestDrawerAccessUsesSingleURL(t *testing.T) {
	set := NewJetSetFromLoader(engine.NewInMemLoader())
	calls := 0
	set.AddGlobal("canAccess", func(url, method string) bool {
		return url == "/edit?x=1&y=2" && method == "GET"
	})
	set.AddGlobal("endpoint", func() string { calls++; return "/edit?x=1&y=2" })
	tpl, err := set.Parse("test.html", `<button x-can data-drawer-open :data-drawer-src="endpoint()">打开</button><button x-can data-drawer-open data-drawer-src="/denied">隐藏</button>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, nil); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || out.String() != `<button data-drawer-open data-drawer-src="/edit?x=1&amp;y=2">打开</button>` {
		t.Fatalf("抽屉地址计算 %d 次，输出 %q", calls, out.String())
	}
}

func TestReadAccessUsesBoundURL(t *testing.T) {
	set := NewJetSetFromLoader(engine.NewInMemLoader())
	calls := 0
	set.AddGlobal("canAccess", func(url, method string) bool {
		return url == "/list?q=1&sort=2" && method == "GET"
	})
	set.AddGlobal("readURL", func() string { calls++; return "/list?q=1&sort=2" })
	tpl, err := set.Parse("test.html", `<button x-can :data-read-src="readURL()" data-read-target="#list" data-read-swap="innerHTML">查询</button><button x-can data-read-src="/denied">隐藏</button>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, nil); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || out.String() != `<button data-read-src="/list?q=1&amp;sort=2" data-read-target="#list" data-read-swap="innerHTML">查询</button>` {
		t.Fatalf("读取地址计算 %d 次，输出 %q", calls, out.String())
	}
}

func TestRejectInvalidElementDirectives(t *testing.T) {
	for _, src := range []string{`<div x-for="a .Items"></div>`, `<section x-list-card x-for="a in "></section>`} {
		if _, err := ExpandAdminSugar("bad.html", src); err == nil || !strings.Contains(err.Error(), "x-for") {
			t.Errorf("应因 x-for 语法拒绝 %s，实际 %v", src, err)
		}
	}
	for _, src := range []string{`<a x-can></a>`, `<a x-can href="/a" hx-post="/b"></a>`, `<button x-can type="submit" formaction="/save"></button>`, `<button x-can type="submit" formaction="/save" formmethod="get"></button>`, `<button x-can type="submit" :formaction="path" :formmethod="verb"></button>`, `<a x-can formaction="/save"></a>`, `<button x-can formaction="/save" formmethod="post" type="button"></button>`, `<form x-can action="/a" method="bad"></form>`, `<a x-can href="{{url}}"></a>`, `<a x-can x-can href="/x"></a>`, `<a x-resource href="/a">重复</a>`} {
		if _, err := ExpandAdminSugar("bad.html", src); err == nil {
			t.Errorf("应拒绝 %s", src)
		}
	}
}

func TestResourceControlsRender(t *testing.T) {
	l := NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"})
	set := NewJetSetFromLoader(l)
	tpl, err := set.Parse("controls.html", `
 <button type="button" x-for="n in .Rows" class="tool" :data-key="n" aria-controls="list">{{n}}</button>
 <input class="form-input" type="search" id="filter" required :value=".Value" autocomplete="off">
 <a x-resource href="/items" data-item="open"></a>
 <a x-resource :href=".URL"></a>
 <a x-resource href="/hidden"></a>
 <button x-drawer-trigger type="button" src="/items/new" label="新建" size="wide"></button>
 <form x-action method="post" action="/items/delete" :params='map("id",7)' confirm="确认" reload></form>
 `)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(u, m string) *view.Resource {
		if u == "/hidden" {
			return nil
		}
		return &view.Resource{URL: u, Title: "仓库", TitleKey: "navWarehouses", Icon: "warehouse"}
	})
	vars.Set("t", func(k, f string) string { return "Warehouses" })
	vars.Set("csrf_token", "abc")
	var out strings.Builder
	if err = tpl.Execute(&out, vars, map[string]any{"Rows": []string{"a", "b"}, "URL": "/items?q=1&x=2", "Value": `"><script>`, "csrf_token": "abc"}); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	if strings.Count(html, `name="csrf_token"`) != 1 {
		t.Fatalf("操作表单应只带一个令牌 %s", html)
	}
	for _, s := range []string{`data-key="a"`, `data-key="b"`, `aria-controls="list"`, `autocomplete="off"`, "required", "Warehouses", "<svg", `href="/items?q=1&amp;x=2"`, `data-item="open"`, `data-drawer-src="/items/new"`, `action="/items/delete"`, `data-write-target="result"`, `name="id" value="7"`, `value="abc"`} {
		if !strings.Contains(html, s) {
			t.Errorf("缺少 %s: %.620s", s, html)
		}
	}
	if strings.Contains(html, "hx-") || strings.Contains(html, "/hidden") || strings.Contains(html, "<script>") {
		t.Fatal(html)
	}
}

func TestControlAttributeContracts(t *testing.T) {
	for _, s := range []string{`<input type="text" class="form-input" :data-key>`, `<form x-write method="post" id="f" action="/safe" data-hx-post="/unsafe"></form>`, `<button x-write method="post"></button>`, `<form x-write method="get" id="f" action="/"></form>`, `<form x-can method="post" action="/same" data-read-src="/same"></form>`} {
		if _, err := ExpandAdminSugar("bad.html", s); err == nil {
			t.Errorf("应拒绝 %s", s)
		}
	}
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), nil))
	tpl, err := set.Parse("test.html", `<form x-can method="post" action="/same" data-write data-write-target="result" data-write-swap="innerHTML"><input type="text" class="form-input" :readonly="false" :autofocus="true" :value="0" :data-id=".Key"></form>`)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	vars.Set("canAccess", func(s, m string) bool { return s == "/same" && m == "POST" })
	var out strings.Builder
	if err := tpl.Execute(&out, vars, map[string]string{"Key": `x"y`}); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if strings.Contains(s, "readonly") || !strings.Contains(s, " autofocus") || !strings.Contains(s, `value="0"`) || !strings.Contains(s, `data-id="x&#34;y"`) {
		t.Fatal(s)
	}
}

func TestSharedActionAndCallerScope(t *testing.T) {
	l := NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/form_shell.html", "admin/partials/csrf_field.html"})
	set := NewJetSetFromLoader(l)
	tpl, err := set.Parse("form.html", `{{id := "outer"}}<form x-write method="post" id="form" :action="endpoint()" save-label="提交" cancel-label="返回"><input type="text" class="form-input" id="inner" :value="id" :data-id="id"></form>`)
	if err != nil {
		t.Fatal(err)
	}
	for _, allow := range []bool{true, false} {
		calls := 0
		vars := engine.VarMap{}
		vars.Set("csrf_token", "token")
		vars.Set("endpoint", func() string { calls++; return "/save" })
		vars.Set("canAccess", func(u, m string) bool { return allow && u == "/save" && m == "POST" })
		var out strings.Builder
		if err := tpl.Execute(&out, vars, map[string]any{"csrf_token": "token"}); err != nil {
			t.Fatal(err)
		}
		s := out.String()
		if calls != 1 || strings.Contains(s, "提交") != allow || !strings.Contains(s, `value="outer" data-id="outer"`) {
			t.Fatalf("地址求值 %d 次，输出 %s", calls, s)
		}
	}
}

func TestSubmitAccessChecksSameBoundActionOnce(t *testing.T) {
	set := NewJetSetFromLoader(engine.NewInMemLoader())
	calls := 0
	set.AddGlobal("endpoint", func() string { calls++; return "/apply?x=1&y=2" })
	set.AddGlobal("canAccess", func(path, method string) bool { return path == "/apply?x=1&y=2" && method == "POST" })
	tpl, err := set.Parse("submit.html", `<button type="submit" formmethod="post" x-can :formaction="endpoint()">应用</button><button type="submit" formmethod="post" x-can formaction="/denied">无权</button>`)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err = tpl.Execute(&out, nil, nil); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || out.String() != `<button type="submit" formmethod="post" formaction="/apply?x=1&amp;y=2">应用</button>` {
		t.Fatalf("按钮地址求值 %d 次，输出 %s", calls, out.String())
	}
	expanded, err := ExpandAdminSugar("submit.html", `<button type="submit" formmethod="post" x-can :formaction=".Action">应用</button>`)
	if err != nil || !strings.Contains(expanded, "safeURL(") {
		t.Fatalf("动态提交地址缺少 URL 安全处理：%s %v", expanded, err)
	}
}

func TestWriteGuardUsesActualFormMethod(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/form_shell.html", "admin/partials/drawer_shell.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("guard.html", `<form x-write x-can id="create" action="/admin/create?a=1&amp;b=2" save-label="提交">创建</form><form x-can x-write id="update" :action="endpoint()" save-label="保存">编辑</form><form x-write x-can id="deny" action="/admin/deny">{{secret()}}</form><form x-can action="/search">查询</form>
 <form x-drawer x-can id="drawer" :action="endpoint()" :allowed="false" save-label="不可提交">抽屉内容</form>
 <form x-drawer method="post" x-can id="deny2" action="/admin/deny">{{secret()}}</form>`)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	calls := 0
	vars := engine.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	vars.Set("endpoint", func() string { calls++; return "/admin/update" })
	vars.Set("secret", func() string { t.Fatal("拒绝的表单不应执行正文"); return "" })
	vars.Set("canAccess", func(path, method string) bool { seen = append(seen, method+" "+path); return path != "/admin/deny" })
	vars.Set("csrf_token", "token")
	var out strings.Builder
	if err := tpl.Execute(&out, vars, map[string]any{"csrf_token": "token"}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || strings.Join(seen, ",") != "POST /admin/create?a=1&b=2,POST /admin/update,POST /admin/deny,GET /search,POST /admin/update,POST /admin/deny" {
		t.Fatalf("地址求值 %d 次，授权 %v", calls, seen)
	}
	for _, want := range []string{`method="post" action="/admin/create?a=1&amp;b=2"`, `method="post" action="/admin/update"`, "提交", "保存", "抽屉内容", `<form action="/search">查询</form>`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("缺少 %q：%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "/admin/deny") || strings.Contains(out.String(), "不可提交") || strings.Count(out.String(), "<form ") != 4 {
		t.Fatal(out.String())
	}
}

func TestGuardRejectsConflictingRequestAttributes(t *testing.T) {
	for _, src := range []string{
		`<form x-write x-can id="f" method="get" action="/save"></form>`,
		`<form x-write x-can id="f" :method="verb" action="/save"></form>`,
		`<form x-write x-can id="f" action="/save" :action="url"></form>`,
		`<form x-write x-can="GET /save" id="f" action="/save"></form>`,
		`<form x-write x-can="POST /save" id="f" :action="url"></form>`,
		`<form x-can action="/save" method="get" METHOD="post"></form>`,
		`<form x-can action="/save" t:method="verb|post"></form>`,
		`<form x-can action="/save" {{if .Post}}method="post"{{end}}></form>`,
		`<form x-can method="delete" action="/save"></form>`,
		`<a x-resource x-can href="/x"></a>`,
		`<a x-resource href="/x" t:href="link|/y"></a>`,
	} {
		if _, err := ExpandAdminSugar("bad.html", src); err == nil {
			t.Errorf("未拒绝 %s", src)
		}
	}
}

func TestWriteFeedbackUsesNativeFormTargets(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/form_field.html", "admin/partials/form_shell.html", "admin/partials/drawer_shell.html", "admin/partials/csrf_field.html"}))
	vars := engine.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	vars.Set("canAccess", func(path, method string) bool { return path == "/save" && method == "POST" })
	vars.Set("csrf_token", "token")
	for _, component := range []string{"x-write", "x-drawer"} {
		for _, mode := range []string{"toast", "inline", "silent"} {
			name := component + "-" + mode
			tpl, err := set.Parse(name+".html", `<form `+component+` x-can id="entry" action="/save" data-write-feedback="`+mode+`"><input x-field id="title" name="title" label="标题"></form>`)
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if err := tpl.Execute(&out, vars, map[string]any{"csrf_token": "token"}); err != nil {
				t.Fatal(err)
			}
			_, form, ok := strings.Cut(out.String(), "<form ")
			head, contents, end := strings.Cut(form, ">")
			if !ok || !end {
				t.Fatalf("%s 缺少原生表单：%s", name, out.String())
			}
			for _, attr := range []string{`data-write `, `method="post"`, `action="/save"`, `data-write-feedback="` + mode + `"`, `data-write-target="result"`, `data-write-swap="innerHTML"`} {
				if strings.Count(head, attr) != 1 {
					t.Fatalf("%s 表单应有唯一的 %s：%s", name, attr, head)
				}
			}
			for _, marker := range []string{"data-write-result", "data-write-status", `name="title"`, `id="title-error"`} {
				if !strings.Contains(contents, marker) {
					t.Fatalf("%s 缺少 %s：%s", name, marker, contents)
				}
			}
		}
	}
}

func TestNativeActionBooleanProps(t *testing.T) {
	for _, html := range []string{
		`<div x-form-actions %s></div>`,
		`<form x-write id="form" action="/save" %s></form>`,
		`<form x-drawer id="form" action="/save" %s></form>`,
	} {
		for _, a := range []string{`t:allowed="allowed|允许"`, `allowed="yes"`} {
			if _, err := ExpandAdminSugar("bad.html", strings.Replace(html, "%s", a, 1)); err == nil || !strings.Contains(err.Error(), "allowed") {
				t.Errorf("%s 属性 %s 应编译失败，得到 %v", html, a, err)
			}
		}
		if got, err := ExpandAdminSugar("ok.html", strings.Replace(html, "%s", `allowed="false"`, 1)); err != nil || !strings.Contains(got, "allowed=false") {
			t.Errorf("%s 静态 false 应保持布尔语义 %s %v", html, got, err)
		}
	}
	for _, tc := range []struct{ directive, key string }{
		{"x-write", "bare"}, {"x-write", "reload"}, {"x-drawer", "reload"}, {"x-drawer", "dirty-guard"},
	} {
		src := `<form ` + tc.directive + ` id="edit" action="/save" builder="article" ` + tc.key + `="false"></form>`
		if got, err := ExpandAdminSugar("ok.html", src); err != nil || !strings.Contains(got, strings.Replace(tc.key, "dirty-guard", "dirtyGuard", 1)+"=false") {
			t.Errorf("%s 布尔值失真 %s %v", src, got, err)
		}
		if _, err := ExpandAdminSugar("bad.html", strings.Replace(src, "false", "yes", 1)); err == nil {
			t.Errorf("%s 应拒绝 yes", tc.key)
		}
	}
	if _, err := ExpandAdminSugar("bad.html", `<input t:disabled="disabled|禁用">`); err == nil {
		t.Fatal("原生布尔属性不应接受翻译文本")
	}
}

func TestResourceNativeBodies(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("native.html", `
<form x-action x-for="row in .Rows" x-if='row != "skip"' method="post" :action="endpoint(row)" t:confirm="discDelAsk|确认删除" reload>
    <input type="hidden" name="id" :value="row">
    <button type="submit" class="danger" t="discDel">删除</button>
    <span>{{detail(row)}}</span>
</form>
<button x-drawer-trigger type="button" :src='endpoint("edit")' t:title="discEditTitle|编辑规则" class="btn" size="wide" data-key="k"><strong>{{detail("edit")}}</strong></button>
<button x-drawer-trigger type="button" src="/denied">{{detail("denied")}}</button>
<button x-drawer-trigger type="button" src="/new?x=1&amp;y=2" t="discNew" data-key="new">新建</button>`)
	if err != nil {
		t.Fatal(err)
	}
	var calls, urls, bodies []string
	vars := engine.VarMap{}
	vars.Set("resource", func(u, m string) *view.Resource {
		calls = append(calls, m+" "+u)
		if strings.HasPrefix(u, "/denied") {
			return nil
		}
		return &view.Resource{URL: u, Title: "默认"}
	})
	vars.Set("endpoint", func(key string) string { urls = append(urls, key); return "/" + key + "?a=1&b=2" })
	vars.Set("detail", func(key string) string { bodies = append(bodies, key); return "<" + key + ">" })
	vars.Set("t", func(key, fallback string) string { return fallback })
	vars.Set("csrf_token", "csrf")
	var out strings.Builder
	if err = tpl.Execute(&out, vars, map[string]any{"Rows": []string{"remove", "denied", "skip"}}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, "|") != "POST /remove?a=1&b=2|POST /denied?a=1&b=2|GET /edit?a=1&b=2|GET /denied|GET /new?x=1&y=2" || strings.Join(urls, "|") != "remove|denied|edit" || strings.Join(bodies, "|") != "remove|edit" {
		t.Fatalf("权限 %v 地址 %v 正文 %v", calls, urls, bodies)
	}
	got := out.String()
	for _, want := range []string{`action="/remove?a=1&amp;b=2"`, `data-confirm="确认删除"`, `data-write-reload`, `name="csrf_token" value="csrf"`, `name="id" value="remove"`, `<button type="submit" class="danger">删除</button>`, `&lt;remove&gt;`, `data-write-result`, `data-write-status`, `data-drawer-src="/edit?a=1&amp;b=2"`, `data-drawer-title="编辑规则"`, `data-key="k"`, `data-drawer-size="wide"`, `<strong>&lt;edit&gt;</strong>`, `data-key="new"`, `data-drawer-title="新建"`, `>新建</button>`} {
		if strings.Count(got, want) != 1 {
			t.Errorf("应当仅有一个 %q，结果 %s", want, got)
		}
	}
	if strings.Count(got, "<button ") != 3 || strings.Count(got, "<form ") != 1 || strings.Contains(got, "denied") {
		t.Error(got)
	}
}

func TestRejectConflictingResourceBody(t *testing.T) {
	for _, attr := range []string{`label="确认"`, `t:label="uiSave|保存"`, `icon-name="save"`, `:params=".Params"`, `class="x"`, `t:action="u|url"`} {
		if _, err := ExpandAdminSugar("bad.html", `<form x-action method="post" action="/save" `+attr+`><button>确认</button></form>`); err == nil {
			t.Errorf("未拒绝冲突 %s", attr)
		}
	}
	for _, attr := range []string{`label="确认"`, `icon-name="edit"`, `data-drawer-title="标题"`, `data-drawer-src="/other"`} {
		if _, err := ExpandAdminSugar("bad.html", `<button x-drawer-trigger type="button" src="/edit" `+attr+`>打开</button>`); err == nil {
			t.Errorf("未拒绝冲突 %s", attr)
		}
	}
}

func TestResourceNativeURL(t *testing.T) {
	for _, attr := range []string{`action`, `action=""`, `action="{{.Path}}"`, `t:action="discAct|/act"`} {
		if _, err := ExpandAdminSugar("bad.html", `<form x-action method="post" `+attr+`><button>保存</button></form>`); err == nil {
			t.Errorf("未拒绝非法地址 %s", attr)
		}
	}
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("unsafe.html", `<form x-action method="post" :action=".URL"><button>保存</button></form><button x-drawer-trigger type="button" :src=".URL">打开</button>`)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(url, method string) *view.Resource { return &view.Resource{URL: url, Title: "默认"} })
	var out strings.Builder
	if err = tpl.Execute(&out, vars, map[string]any{"URL": "javascript:alert(1)"}); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); strings.Contains(got, "javascript:") || !strings.Contains(got, `action="#"`) || !strings.Contains(got, `data-drawer-src="#"`) || !strings.Contains(got, `data-drawer-title="默认"`) {
		t.Error(got)
	}
}

func TestResourceActionFormAssociationAndSwap(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("rows.html", `
<button type="submit" form="edit-7">修改</button>
<form x-action method="post" :id='sprintf("edit-%s", .ID)' action="/edit" :target='sprintf("#row-%s", .ID)' swap="outerHTML">
    <input type="hidden" name="id" :value=".ID">
</form>
<form x-action method="post" id="remove" action="/remove" target="#row-7" swap="delete" confirm="删除？"></form>
<form x-action method="post" id="denied" action="/denied" target="this" swap="morph">{{hiddenBody()}}</form>`)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(url, method string) *view.Resource {
		if url == "/denied" || method != "POST" {
			return nil
		}
		return &view.Resource{URL: url, Title: "删除"}
	})
	vars.Set("csrf_token", "token")
	var out strings.Builder
	if err = tpl.Execute(&out, vars, map[string]any{"ID": "7", "csrf_token": "token"}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{`form="edit-7"`, `<form data-write method="post" action="/edit" id="edit-7" data-write-target="#row-7" data-write-swap="outerHTML"`, `name="id" value="7"`, `<form data-write method="post" action="/remove" id="remove" data-write-target="#row-7" data-write-swap="delete" data-confirm="删除？"`} {
		if !strings.Contains(got, want) {
			t.Errorf("未生成 %s：%s", want, got)
		}
	}
	for _, part := range []string{`name="csrf_token"`, "data-write-result", "data-write-status", "<form ", "<button "} {
		if strings.Count(got, part) != 2 || strings.Contains(got, "denied") {
			t.Fatalf("每个可用操作应各有一份 %s：%s", part, got)
		}
	}
}

func TestResourceActionRejectsInvalidSwap(t *testing.T) {
	for _, attrs := range []string{
		`swap="outerHTML"`, `swap="delete" target="result"`, `swap="replace" target="this"`,
		`:swap=".Swap" target="#row"`, `t:swap="key|innerHTML"`, `target="row"`, `target="#"`,
		`id=""`, `id="row {{.ID}}"`, `id="row" :id=".ID"`, `t:id="key|row"`,
	} {
		if _, err := ExpandAdminSugar("bad.html", `<form x-action method="post" action="/save" `+attrs+`></form>`); err == nil {
			t.Errorf("应拒绝 %s", attrs)
		}
	}
}

func TestResourceActionA0ScenariosAndDiagnostics(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("a0.html", `
<form x-action method="post" id="list-change" action="/batch" data-write-include="list:ids note:remark" hidden reload></form>
<form x-action method="post" action="/kb/del" confirm="确认删除？" reload><button type="submit">删除</button></form>
<button type="submit" form="bot-del-7">删机器人</button>
<form x-action method="post" id="bot-del-7" action="/bot/del" hidden reload><input type="hidden" name="id" value="7"></form>
<div data-write-host>
  <button type="submit" form="seg-del-9">删分群</button>
  <form x-action method="post" id="seg-del-9" action="/seg/del" target="#seg-res" host-status dirty-guard confirm="删除分群？" reload><input type="hidden" name="id" value="9"></form>
  <p id="seg-res" data-write-result data-write-status role="status" hidden></p>
</div>
<button type="submit" form="reason-del-3">删原因</button>
<form x-action method="post" id="reason-del-3" action="/reason/del" hidden confirm="删除原因？" danger reload><input type="hidden" name="id" value="3"></form>
<form x-action method="post" id="denied-3" action="/denied" hidden confirm="删？" danger><input type="hidden" name="id" value="3"></form>
<form x-action method="post" id="silent-1" action="/silent" feedback="silent"><button type="submit">静默</button></form>
`)
	if err != nil {
		t.Fatal(err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(url, method string) *view.Resource {
		if url == "/denied" || method != "POST" {
			return nil
		}
		return &view.Resource{URL: url, Title: url}
	})
	vars.Set("t", func(key, fallback string, _ ...any) string { return fallback })
	vars.Set("csrf_token", "tok-a0")
	var out strings.Builder
	if err = tpl.Execute(&out, vars, map[string]any{"csrf_token": "tok-a0"}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	// 批量条已有外置按钮，空正文的隐藏表单不再生成默认提交按钮。
	_, rest, ok := strings.Cut(got, `id="list-change"`)
	batch, _, closed := strings.Cut(rest, `</form>`)
	if !ok || !closed || !strings.Contains(batch, `data-write-include="list:ids note:remark"`) || !strings.Contains(batch, "data-write-reload") || strings.Contains(batch, "<button") || strings.Count(batch, `name="csrf_token"`) != 1 {
		t.Fatalf("外置操作表单字段关联或按钮错误 %s", batch)
	}
	// 无权表单零输出
	if strings.Contains(got, "denied-3") || strings.Contains(got, "/denied") {
		t.Fatalf("无权 x-action 不应输出表单或端点：%s", got)
	}
	// 普通内联：1 result + 1 status
	if !strings.Contains(got, `action="/kb/del"`) || !strings.Contains(got, `<span data-write-result></span><span data-write-status role="status" hidden></span>`) {
		t.Errorf("普通内联应生成单份可见结果区与状态区：%s", got)
	}
	// 外置隐藏：class="hidden-form" + hidden result + 无内部 status
	botStart := strings.Index(got, `id="bot-del-7"`)
	botEnd := strings.Index(got[botStart:], `</form>`)
	botForm := got[botStart : botStart+botEnd]
	if !strings.Contains(botForm, `class="hidden-form"`) || !strings.Contains(botForm, `<span data-write-result hidden></span>`) || strings.Contains(botForm, "data-write-status") {
		t.Errorf("外置隐藏 x-action 行为异常：%s", botForm)
	}
	// 外置共享宿主：无内部 result、无内部 status、保留 dirty-guard 与外部 target
	segStart := strings.Index(got, `id="seg-del-9"`)
	segEnd := strings.Index(got[segStart:], `</form>`)
	segForm := got[segStart : segStart+segEnd]
	if !strings.Contains(segForm, `data-write-target="#seg-res"`) || !strings.Contains(segForm, `data-dirty-guard`) || strings.Contains(segForm, "data-write-result") || strings.Contains(segForm, "data-write-status") {
		t.Errorf("共享宿主 x-action 不得生成内部结果或状态节点：%s", segForm)
	}
	// 危险确认：保留 data-confirm 与 data-confirm-danger
	rsStart := strings.Index(got, `id="reason-del-3"`)
	rsEnd := strings.Index(got[rsStart:], `</form>`)
	rsForm := got[rsStart : rsStart+rsEnd]
	if !strings.Contains(rsForm, `data-confirm="删除原因？"`) || !strings.Contains(rsForm, `data-confirm-danger`) || !strings.Contains(rsForm, `class="hidden-form"`) {
		t.Errorf("危险确认隐藏 x-action 缺少确认或隐藏属性：%s", rsForm)
	}
	// 静默成功
	if !strings.Contains(got, `data-write-feedback="silent"`) {
		t.Errorf("缺少 data-write-feedback=silent：%s", got)
	}
	// hidden + 外部 target 不生成内部 result/status；host-status + 默认 target 保留可见 result 但无 status；t:confirm + danger 合法
	extraTpl, err := set.Parse("a0_extra.html", `
<form x-action method="post" id="ext-h" action="/ext/h" target="#ext-out" hidden><input type="hidden" name="id" value="1"></form>
<form x-action method="post" id="res-hs" action="/res/hs" host-status><input type="hidden" name="id" value="2"><button type="submit">ok</button></form>
<form x-action method="post" id="t-dng" action="/t/dng" hidden t:confirm="kDel|确认删除？" danger><input type="hidden" name="id" value="3"></form>
`)
	if err != nil {
		t.Fatalf("合法扩展组合编译失败: %v", err)
	}
	var extraOut strings.Builder
	if err = extraTpl.Execute(&extraOut, vars, map[string]any{"csrf_token": "tok-a0"}); err != nil {
		t.Fatal(err)
	}
	extraGot := extraOut.String()
	extStart := strings.Index(extraGot, `id="ext-h"`)
	extForm := extraGot[extStart : extStart+strings.Index(extraGot[extStart:], `</form>`)]
	if strings.Contains(extForm, "data-write-result") || strings.Contains(extForm, "data-write-status") {
		t.Errorf("hidden + 外部 target 不应生成内部 result 或 status：%s", extForm)
	}
	hsStart := strings.Index(extraGot, `id="res-hs"`)
	hsForm := extraGot[hsStart : hsStart+strings.Index(extraGot[hsStart:], `</form>`)]
	if !strings.Contains(hsForm, `<span data-write-result></span>`) || strings.Contains(hsForm, "data-write-status") {
		t.Errorf("host-status + 默认 target 应保留可见 result 且省略 status：%s", hsForm)
	}
	tdStart := strings.Index(extraGot, `id="t-dng"`)
	tdForm := extraGot[tdStart : tdStart+strings.Index(extraGot[tdStart:], `</form>`)]
	if !strings.Contains(tdForm, `data-confirm="确认删除？"`) || !strings.Contains(tdForm, `data-confirm-danger`) {
		t.Errorf("t:confirm + danger 应输出 data-confirm 与 data-confirm-danger：%s", tdForm)
	}
	// X10 编译期诊断
	for _, bad := range []string{
		`<form x-action method="post" action="/x" danger></form>`,
		`<form x-action method="post" action="/x" danger confirm=""></form>`,
		`<form x-action method="post" action="/x" danger t:confirm="kDel|"></form>`,
		`<form x-action method="post" action="/x" hidden></form>`,
		`<form x-action method="post" action="/x" id="h" hidden feedback="inline"></form>`,
		`<form x-action method="post" action="/x" id="h" hidden label="删除"></form>`,
		`<form x-action method="post" action="/x" id="h" hidden icon-name="trash"></form>`,
		`<form x-action method="post" action="/x" :hidden=".Flag" id="h"></form>`,
		`<form x-action method="post" action="/x" :host-status=".Flag"></form>`,
		`<form x-action method="post" action="/x" feedback="invalid"></form>`,
		`<form x-action method="post" action="/x" :feedback=".F"></form>`,
		`<form x-action method="post" action="/x" data-confirm-danger></form>`,
		`<form x-action method="post" action="/x" data-write-target="#r"></form>`,
		`<form x-action method="post" action="/x" data-write-swap="outerHTML"></form>`,
		`<form x-action method="post" action="/x" data-write-reload></form>`,
		`<form x-action method="post" action="/x" data-write-feedback="silent"></form>`,
		`<form x-action method="post" action="/x" data-dirty-guard></form>`,
		`<form x-action method="post" action="/x" data-write-status></form>`,
		`<form x-action method="post" action="/x" data-write-result></form>`,
	} {
		if _, err := ExpandAdminSugar("bad_a0.html", bad); err == nil {
			t.Errorf("X10 应拒绝非法声明：%s", bad)
		}
	}
}

func TestResourceActionBodyDuplicateHooksDiagnostic(t *testing.T) {
	// 1) 正文直属或动态分支中的 data-write-result / data-write-status 必须编译报错并精确定位行号。
	badCases := []struct {
		name     string
		src      string
		wantAttr string
		wantLine string
	}{
		{
			name:     "direct-result",
			src:      "<form x-action method=\"post\" action=\"/save\">\n\t<span data-write-result></span>\n</form>",
			wantAttr: "data-write-result",
			wantLine: ":2:",
		},
		{
			name:     "direct-status",
			src:      "<form x-action method=\"post\" action=\"/save\">\n\t<button type=\"submit\">ok</button>\n\t<div data-write-status role=\"status\"></div>\n</form>",
			wantAttr: "data-write-status",
			wantLine: ":3:",
		},
		{
			name:     "branch-result",
			src:      "<form x-action method=\"post\" action=\"/save\">\n{{if .Show}}\n\t<span data-write-result></span>\n{{end}}\n</form>",
			wantAttr: "data-write-result",
			wantLine: ":3:",
		},
		{
			name:     "hidden-body-status",
			src:      "<form x-action method=\"post\" id=\"h1\" action=\"/save\" hidden>\n\t<span data-write-status></span>\n</form>",
			wantAttr: "data-write-status",
			wantLine: ":2:",
		},
	}
	for _, tc := range badCases {
		_, err := ExpandAdminSugar("dup_"+tc.name+".html", tc.src)
		if err == nil {
			t.Errorf("%s: 应拒绝正文内重复 %s，但编译通过", tc.name, tc.wantAttr)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, tc.wantAttr) || !strings.Contains(msg, tc.wantLine) {
			t.Errorf("%s: 诊断应含 %q 与行号 %q，实际: %s", tc.name, tc.wantAttr, tc.wantLine, msg)
		}
	}

	// 2) 合法写法必须保留：无正文、外部结果区、正文内独立 [data-write-host] 容器。
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("valid_hosts.html", `
<form x-action method="post" id="ext-f" action="/save" target="#ext-out" hidden></form>
<div id="ext-out" data-write-result></div>
<form x-action method="post" id="nested-f" action="/save">
	<button type="submit">主提交</button>
	<div data-write-host>
		<span data-write-status role="status" hidden></span>
	</div>
</form>
<form x-action method="post" id="leaf-f" action="/save" label="提交"></form>
`)
	if err != nil {
		t.Fatalf("合法外部结果区/独立嵌套宿主/叶子写法不应报错: %v", err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(u, m string) *view.Resource { return &view.Resource{URL: u, Title: u} })
	vars.Set("t", func(_, fb string, _ ...any) string { return fb })
	vars.Set("csrf_token", "tok")
	var out strings.Builder
	if err = tpl.Execute(&out, vars, map[string]any{"csrf_token": "tok"}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	nStart := strings.Index(got, `id="nested-f"`)
	nForm := got[nStart : nStart+strings.Index(got[nStart:], `</form>`)]
	if strings.Count(nForm, "data-write-result") != 1 {
		t.Errorf("嵌套宿主不应影响主表单生成 1 份 data-write-result：%s", nForm)
	}
	if strings.Count(nForm, "data-write-status") != 2 {
		t.Errorf("嵌套独立 [data-write-host] 的 status 与主表单 status 应各自保留一份：%s", nForm)
	}
}

func TestResourceActionDangerConfirmDynamicFallback(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	tpl, err := set.Parse("danger_dyn.html", `
<form x-action method="post" id="d-empty" action="/del" hidden :confirm=".Empty" danger><input type="hidden" name="id" value="1"></form>
<form x-action method="post" id="d-space" action="/del" hidden :confirm=".Space" danger><input type="hidden" name="id" value="2"></form>
<form x-action method="post" id="d-miss" action="/del" hidden :confirm=".Missing" danger><input type="hidden" name="id" value="3"></form>
<form x-action method="post" id="d-ok" action="/del" hidden :confirm=".Valid" danger><input type="hidden" name="id" value="4"></form>
`)
	if err != nil {
		t.Fatalf("动态 :confirm 搭配 danger 应允许编译（运行期兜底）: %v", err)
	}
	vars := engine.VarMap{}
	vars.Set("resource", func(u, m string) *view.Resource { return &view.Resource{URL: u, Title: u} })
	vars.Set("t", func(key, fb string, _ ...any) string {
		if key == "uiDangerAsk" {
			return "兜底危险确认"
		}
		return fb
	})
	vars.Set("csrf_token", "tok")
	var out strings.Builder
	if err = tpl.Execute(&out, vars, map[string]any{
		"Empty": "", "Space": "   \t\n ", "Missing": nil, "Valid": "确认删除订单 #4？", "csrf_token": "tok",
	}); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, id := range []string{"d-empty", "d-space", "d-miss"} {
		st := strings.Index(got, `id="`+id+`"`)
		seg := got[st : st+strings.Index(got[st:], `</form>`)]
		if !strings.Contains(seg, `data-confirm="兜底危险确认"`) || !strings.Contains(seg, `data-confirm-danger`) {
			t.Errorf("%s 动态空/空白/缺失确认文案必须输出兜底 data-confirm 与 data-confirm-danger：%s", id, seg)
		}
	}
	st := strings.Index(got, `id="d-ok"`)
	seg := got[st : st+strings.Index(got[st:], `</form>`)]
	if !strings.Contains(seg, `data-confirm="确认删除订单 #4？"`) {
		t.Errorf("d-ok 应保留有效动态确认文案：%s", seg)
	}
}

func TestResourceActionBodyBraceAndRawText(t *testing.T) {
	// 裸左花括号、textarea 内 JSON、CSS 文本、后接 Jet 分支均不得卡死扫描器，且后续非法钩子仍需准确定位行号。
	okCases := []string{
		`<form x-action method="post" action="/save"><p>示例 {普通}</p><button type="submit">ok</button></form>`,
		`<form x-action method="post" action="/save"><textarea name="cfg">{"a":1,"b":"<span data-write-status></span>"}</textarea><button type="submit">ok</button></form>`,
		`<form x-action method="post" action="/save"><style>.x{color:red}</style><button type="submit">ok</button></form>`,
		"<form x-action method=\"post\" action=\"/save\">\n<textarea name=\"cfg\">{\"k\":1}</textarea>\n{{if .Flag}}<span>{ok}</span>{{end}}\n<button type=\"submit\">ok</button>\n</form>",
	}
	for i, src := range okCases {
		if _, err := ExpandAdminSugar("brace_ok.html", src); err != nil {
			t.Errorf("case %d 合法普通花括号/原始文本不应报错: %v", i, err)
		}
	}
	bad := "<form x-action method=\"post\" action=\"/save\">\n<textarea name=\"cfg\">{\"k\":1}</textarea>\n<p>{plain}</p>\n{{if .Flag}}\n<span data-write-status></span>\n{{end}}\n</form>"
	_, err := ExpandAdminSugar("brace_bad.html", bad)
	if err == nil || !strings.Contains(err.Error(), "data-write-status") || !strings.Contains(err.Error(), ":5:") {
		t.Fatalf("普通花括号后的非法钩子应精准报第 5 行 data-write-status，实际: %v", err)
	}
}

func TestResourceActionBodyNestedHostBoundary(t *testing.T) {
	// 外层 data-write-host 内含普通同名 div 说明、多层嵌套、void 与多个兄弟宿主时，不得提前退出边界误判。
	valid := `
<form x-action method="post" action="/save">
	<button type="submit">主提交</button>
	<div data-write-host>
		<div>说明第一层<div>说明第二层</div><br></div>
		<p>段落</p>
		<span data-write-status role="status" hidden></span>
	</div>
	<section data-write-host>
		<div class="inner"><span>文本</span><hr></div>
		<div data-write-result></div>
		<div data-write-status role="status" hidden></div>
	</section>
</form>`
	if _, err := ExpandAdminSugar("nested_ok.html", valid); err != nil {
		t.Fatalf("合法独立宿主内的普通同名标签不应误判为直属重复钩子: %v", err)
	}
	// 边界结束后出现直属非法钩子仍必须编译报错并精确定位行号。
	badAfter := "<form x-action method=\"post\" action=\"/save\">\n" +
		"\t<div data-write-host>\n" +
		"\t\t<div>说明</div>\n" +
		"\t\t<span data-write-status></span>\n" +
		"\t</div>\n" +
		"\t<span data-write-status></span>\n" +
		"</form>"
	_, err := ExpandAdminSugar("nested_bad.html", badAfter)
	if err == nil || !strings.Contains(err.Error(), "data-write-status") || !strings.Contains(err.Error(), ":6:") {
		t.Fatalf("边界结束后的直属重复钩子应精准报第 6 行 data-write-status，实际: %v", err)
	}
}

func TestDrawerTriggerDefaults(t *testing.T) {
	set := NewJetSetFromLoader(NewFSLoader(ui.TemplatesFS(), []string{"admin/partials/resource.html", "admin/partials/csrf_field.html"}))
	for _, attrs := range []string{`type="button" class="btn btn-sm" t:title="act|提交"`, `type="button"`, ``} {
		tpl, err := set.Parse("probe.html", `<button x-drawer-trigger src="/edit" t="act" `+attrs+`>提交</button>`)
		if err != nil {
			t.Error(err)
			continue
		}
		vars := engine.VarMap{}
		vars.Set("resource", func(u, m string) *view.Resource { return &view.Resource{URL: u, Title: "编辑", Icon: "edit"} })
		vars.Set("t", func(k, f string) string { return f })
		vars.Set("icon", func(k string) string { return "ICON-" + k })
		var out strings.Builder
		if err = tpl.Execute(&out, vars, nil); err != nil {
			t.Error(err)
		}
		want := `<button type="button" class="btn btn-sm" data-drawer-open data-drawer-title="提交" data-drawer-src="/edit">ICON-edit提交</button>`
		if strings.TrimSpace(out.String()) != want {
			t.Errorf("额外属性 %q 渲染不符 %s", attrs, out.String())
		}
	}

	for _, attr := range []string{`type="submit"`, `type="reset"`, `:type=".Type"`, `type="button" type="button"`, `t:type="act|提交"`} {
		if _, err := ExpandAdminSugar("bad.html", `<button x-drawer-trigger src="/edit" `+attr+`></button>`); err == nil {
			t.Errorf("应拒绝 %s", attr)
		}
	}
}
