package builder

import (
	"path"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func TestUserFormsPublishModes(t *testing.T) {
	set := frontendComponentSet(t)
	for _, mode := range []string{"login", "register", "forgot", "reset", "account", "profile", "preference", "password", "sessions"} {
		t.Run(mode, func(t *testing.T) {
			page := frontendPage(t, `[{"id":"auth","type":"core.userForms","props":{"mode":"`+mode+`","title":"加入我们","showTitle":true,"next":"/account"}}]`)
			compiled, err := Compile(page, WithComponentSet(set), WithCompileMode(CompileModePublish))
			if err != nil {
				t.Fatal(err)
			}
			doc, err := RenderDocument(compiled)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{`data-user-form="` + mode + `"`, `data-component-instance="auth"`, `data-user-next="/account"`, `>加入我们<`, `data-site-read="/api/site/user/session"`, `data-site-view="userSession"`, `发送重置验证码`, `邮箱验证码`} {
				if !strings.Contains(doc, want) {
					t.Errorf("发布内容缺少 %s", want)
				}
			}
			for _, forbidden := range []string{`/_fragments/login`, `/_fragments/account`, `action="/user/`, `name="csrf_token"`, `hx-get=`} {
				if strings.Contains(doc, forbidden) {
					t.Errorf("不应发布旧入口或后台会话字段 %s", forbidden)
				}
			}
		})
	}
}

// 在同一发布页检查各实例的真实 DOM，包括尚未克隆的单设备表单。
func TestUserFormsPublishedPostContracts(t *testing.T) {
	page := frontendPage(t, `[
		{"id":"entry","type":"core.userForms","props":{"mode":"register","next":"/members"}},
		{"id":"member","type":"core.userForms","props":{"mode":"sessions"},"actions":{"authenticated":{"kind":"local","partKey":"account"}}}
	]`)
	compiled, err := Compile(page, WithComponentSet(frontendComponentSet(t)), WithCompileMode(CompileModePublish))
	if err != nil {
		t.Fatal(err)
	}
	assertFeatureCrosscheck(t, compiled)
	tree, err := html.Parse(strings.NewReader(compiled.HTML))
	if err != nil {
		t.Fatal(err)
	}
	// 只列当前表单能提交的字段，不将会话、业务响应或路由参数算作表单输入。
	fields := map[string]string{
		"login": "account password remember", "register": "username email nickname password", "activate": "key",
		"resend": "email", "forgot": "email", "reset": "email key password", "logout": "",
		"account/profile":    "nickname firstName lastName birthday phone website company country province city postcode gender address bio locale timezone",
		"account/preference": "theme locale pageSize timezone profileVisibility emailNotify smsNotify showOnline",
		"account/password":   "oldPassword newPassword", "sessions/revoke": "id", "sessions/revoke-others": "",
	}
	instances := map[string]string{"entry": "register", "member": "sessions"}
	for root := range tree.Descendants() {
		a := formFieldAttrs(root)
		mode, ok := a["data-user-form"]
		if !ok {
			continue
		}
		id := a["data-component-instance"]
		if instances[id] != mode || mode == "" {
			t.Fatalf("多实例发布丢失身份或初始模式：%s %s", id, mode)
		}
		delete(instances, id)
		seen := map[string]bool{}
		var actions int
		for n := range root.Descendants() {
			a := formFieldAttrs(n)
			if a["data-component-action"] == "authenticated" {
				actions++
				if id != "member" || n.DataAtom != atom.Template || a["data-action-instance"] != id || a["data-action-part"] != "account" || a["data-action-kind"] != "local" {
					t.Fatalf("登录后的局部动作没有留在作者声明的实例：%v", a)
				}
			}
			if n.DataAtom != atom.Form {
				continue
			}
			suffix, ui := strings.CutPrefix(a["action"], "/api/site/user/ui/")
			names, exists := fields[suffix]
			if !ui || !exists || seen[suffix] {
				t.Fatalf("实例 %s 含未知或重复的账号写端点：%s", id, a["action"])
			}
			seen[suffix] = true
			t.Run(id+"/"+suffix, func(t *testing.T) { assertUserPostForm(t, n, suffix, names) })
		}
		if len(seen) != len(fields) || (id == "member" && actions != 1) || (id == "entry" && (actions != 0 || a["data-user-next"] != "/members")) {
			t.Fatalf("实例 %s 的表单或作者导航不完整：%d 个端点，%d 个动作", id, len(seen), actions)
		}
	}
	if len(instances) != 0 {
		t.Fatalf("缺少账号实例：%v", instances)
	}
}

func assertUserPostForm(t *testing.T, form *html.Node, suffix, names string) {
	t.Helper()
	a := formFieldAttrs(form)
	for key, want := range map[string]string{
		"method": "post", "hx-post": a["action"], "data-write": "", "data-write-session": "visitor", "data-user-flow": path.Base(suffix),
		"hx-target": "find [data-user-result]", "hx-swap": "innerHTML", "hx-sync": "this:drop", "hx-disable": "findAll button:not(:disabled)",
	} {
		if got, present := a[key]; !present || got != want {
			t.Errorf("表单属性 %s 应为 %q，实际 %q（存在=%v）", key, want, got, present)
		}
	}
	for _, key := range []string{"data-write-handler", "data-write-url", "data-write-builder", "hx-ext"} {
		if _, present := a[key]; present {
			t.Errorf("原生表单不应声明 %s", key)
		}
	}
	if step := map[string]string{"register": "entry", "activate": "verify", "resend": "resend"}[suffix]; step != "" {
		_, declared := a["data-user-register-"+step]
		_, hidden := a["hidden"]
		if !declared || hidden != (step != "entry") {
			t.Errorf("注册步骤 %s 的声明或初始可见性错误", step)
		}
	}
	var deviceTemplate bool
	for parent := range form.Ancestors() {
		if parent.DataAtom == atom.Form {
			t.Fatal("账号表单不应嵌套")
		}
		if parent.DataAtom == atom.Template {
			_, deviceTemplate = formFieldAttrs(parent)["data-user-device"]
			break
		}
	}
	if deviceTemplate != (suffix == "sessions/revoke") {
		t.Fatal("仅单设备操作应随设备列表逐项克隆")
	}
	var controls []string
	var result, status, fieldset *html.Node
	for n := range form.Descendants() {
		a := formFieldAttrs(n)
		if _, ok := a["data-user-result"]; ok {
			if result != nil || n.Parent != form {
				t.Fatal("成功目标应是该表单唯一且不在 fieldset 内的结果区")
			}
			result = n
		}
		if _, ok := a["data-write-status"]; ok {
			if status != nil || n.Parent != form {
				t.Fatal("错误目标应是该表单唯一且不在 fieldset 内的状态区")
			}
			status = n
		}
		switch n.DataAtom {
		case atom.Fieldset:
			_, guarded := a["data-user-fields"]
			if _, disabled := a["disabled"]; fieldset != nil || !guarded || !disabled {
				t.Fatal("访客会话就绪前必须保持字段组禁用")
			}
			fieldset = n
		case atom.Input, atom.Select, atom.Textarea, atom.Button:
			if _, external := a["form"]; external || fieldset == nil || !slices.Contains(slices.Collect(n.Ancestors()), fieldset) {
				t.Fatal("账号控件脱离本表单的访客字段组")
			}
			if name := a["name"]; name != "" {
				controls = append(controls, name)
				if name == "key" && (a["type"] != "text" || a["autocomplete"] != "one-time-code" || a["minlength"] != "8" || a["maxlength"] != "8") {
					t.Fatal("验证码必须能手动填写八位，不能依赖隐藏链接")
				}
			}
		}
	}
	if result == nil || status == nil || result == status || fieldset == nil {
		t.Fatal("每个账号表单都需要独立成功区、错误区和受控字段组")
	}
	want := strings.Fields(names)
	slices.Sort(want)
	slices.Sort(controls)
	if !slices.Equal(controls, want) {
		t.Fatalf("表单字段与请求不符：%v，期望 %v", controls, want)
	}
}
