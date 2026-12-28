package templates

import (
	"golang.org/x/net/html"
	"os"
	"strings"
	"testing"
)

func systemFormData(extra map[string]any) map[string]any {
	data := adminShellData()
	data["Buttons"] = map[string]any{}
	for k, v := range extra {
		data[k] = v
	}
	return data
}

// 系统表单已迁入右抽屉：渲染的是片段（data-drawer-fragment 根表单），
// 因此断言字段与提交地址，但**不再**断言整页骨架 </html>。
func TestSystemFormDrawersRender(t *testing.T) {
	cases := []struct {
		name string
		data map[string]any
		want []string
		// drawer 为真表示这条是右抽屉片段（无整页骨架）；i18n 表单仍是整页。
		drawer bool
	}{
		{
			name: "system/drawers/role_form.html", drawer: true,
			data: systemFormData(map[string]any{"CancelHref": "/admin/roles", "Role": nil}),
			want: []string{`id="role-form"`, `action="/admin/roles/create"`, `name="role_code"`, `name="role_name"`},
		},
		{
			name: "system/drawers/role_form.html", drawer: true,
			data: systemFormData(map[string]any{
				"CancelHref": "/admin/roles",
				"Role":       map[string]any{"ID": uint64(7), "RoleCode": "editor", "RoleName": "编辑者", "Status": 1, "SortOrder": 2, "Remark": "旧备注"},
			}),
			want: []string{`action="/admin/roles/update"`, `name="id" value="7"`, `value="编辑者"`, `value="旧备注"`},
		},
		{
			name: "system/drawers/menu_form.html", drawer: true,
			data: systemFormData(map[string]any{
				"RouteMissing": false, "CancelHref": "/admin/menus", "Parents": []any{}, "Routes": []any{}, "Detail": nil,
			}),
			want: []string{`id="menu-form"`, `action="/admin/menus/create"`, `name="title"`, `name="parent_id"`, `name="route"`, `name="external_url"`, `name="is_hidden"`},
		},
		{
			name: "system/drawers/menu_form.html", drawer: true,
			data: systemFormData(map[string]any{
				"RouteMissing": false, "CancelHref": "/admin/menus", "Parents": []any{}, "Routes": []any{map[string]any{"Path": "/admin/orders", "Method": "GET", "Navigable": true}},
				"Detail": map[string]any{
					"ID": uint64(3), "Title": "订单管理", "ParentID": uint64(0), "Type": 2,
					"Path": "/admin/orders", "Method": "GET", "ExternalURL": "", "IsHidden": 0, "Status": 1, "SortOrder": 4, "Remark": "", "Icon": "orders",
				},
			}),
			want: []string{`action="/admin/menus/update"`, `name="id" value="3"`, `value="订单管理"`, `value="GET /admin/orders" selected`, `value="orders"`},
		},
		{
			name: "system/i18n_form.html",
			data: systemFormData(map[string]any{"CancelHref": "/admin/i18n", "LangOptions": []any{}, "Entry": nil}),
			want: []string{`id="i18n-form"`, `name="action" value="create"`, `name="key"`, `name="value"`, "文案词条"},
		},
		{
			name: "system/i18n_form.html",
			data: systemFormData(map[string]any{
				"CancelHref": "/admin/i18n", "LangOptions": []any{},
				"Entry": map[string]any{"Key": "admin.roles.title", "Lang": "zh-CN", "Value": "角色", "Category": "admin", "Remark": "来源"},
			}),
			want: []string{`name="action" value="update"`, `name="key" value="admin.roles.title" readonly`, `name="lang" value="zh-CN" readonly`, `>角色</textarea>`},
		},
		{
			name: "system/drawers/datarule_form.html", drawer: true,
			data: systemFormData(map[string]any{
				"Detail":  map[string]any{"ID": uint64(0), "RuleName": "", "Domain": "user", "Status": 1, "Remark": ""},
				"Domains": []any{map[string]any{"Domain": "user", "DomainLabel": "用户"}},
			}),
			want: []string{`id="datarule-form"`, `action="/admin/datarules/create"`, `name="rule_name"`, `name="domain"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/"+strings.Join(tc.want[:1], ""), func(t *testing.T) {
			out := renderAdminPage(t, tc.name, tc.data)
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("%s 缺少 %q", tc.name, want)
				}
			}
			if tc.drawer {
				if !strings.Contains(out, "data-drawer-fragment") {
					t.Errorf("%s 缺抽屉根标记（片段协议靠它识别）", tc.name)
				}
				if strings.Contains(out, "</html>") {
					t.Errorf("%s 是抽屉片段，不该带整页骨架", tc.name)
				}
				return
			}
			if !strings.Contains(out, "</html>") {
				t.Errorf("%s 未渲染到布局尾部", tc.name)
			}
		})
	}
}

// 「测试连通性」原先是裸 <button type="button" hx-post>：既不在表单里，也没有 CSRF
// 载荷，写基座拿不到令牌 → 服务端 CSRF 直接 403。这里锁定真实形态：写表单独占
// CSRF 载荷与失败区，按钮是 submit，端点只出现一次（列在表单上）。
func TestSeoConnTestIsWriteForm(t *testing.T) {
	cases := []struct {
		tpl    string
		data   map[string]any
		action string
		target string
	}{
		{
			tpl: "admin/system/dataforseo",
			data: systemFormData(map[string]any{
				"Login": "", "HasSecret": false, "Configured": false, "Status": "",
				"canAccess": func(path string, method ...string) bool {
					return len(method) > 0 && method[0] == "POST" && path == "/api/sysconfig/system/save"
				},
			}),
			action: "/admin/system/dataforseo/test", target: "#seo-dfs-test-result",
		},
		{
			tpl: "admin/system/google",
			data: systemFormData(map[string]any{
				"Projects": []any{map[string]any{"ID": "pr1", "Name": "官网"}},
				"Selected": "",
				"Bindings": map[string]any{},
				"ClientID": "", "CallbackURI": "https://example.test/cb",
				"HasSecret": false, "Configured": false, "Connected": false, "Status": "",
				"canAccess": func(path string, method ...string) bool {
					return len(method) > 0 && method[0] == "POST" && path == "/api/sysconfig/system/save"
				},
			}),
			action: "/admin/system/google/test", target: "#seo-google-test-result",
		},
	}

	for _, tc := range cases {
		t.Run(tc.tpl, func(t *testing.T) {
			tc.data["resource"] = postResources(tc.action)
			root := defectDOM(t, tc.tpl, tc.data)
			forms := formsByPostAction(root, tc.action)
			if len(forms) != 1 || !peHasAttr(forms[0], "data-write") || peAttr(forms[0], "data-write-target") != tc.target {
				t.Fatal("连通性测试必须使用唯一的 POST 写表单，并指向本服务的结果区")
			}
			csrf := peAll(forms[0], func(n *html.Node) bool { return peEl(n, "input") && peAttr(n, "name") == "csrf_token" })
			buttons := peAll(forms[0], func(n *html.Node) bool { return peEl(n, "button") && peAttr(n, "type") == "submit" })
			if len(csrf) != 1 || peAttr(csrf[0], "value") != "tok" || len(buttons) != 1 || peHasAttr(buttons[0], "formaction") {
				t.Fatal("测试表单本身必须携带请求令牌和原生提交按钮")
			}
			tc.data["resource"] = postResources()
			if strings.Contains(renderAdminEmptyProbe(t, tc.tpl, tc.data), tc.action) {
				t.Fatal("缺少测试路由权限时不得输出连通性测试入口")
			}
		})
	}
}

// 没有可选角色时，角色区块曾经整块消失：用户会读成「这个系统不分角色」，
// 而不是「还没建角色」。现在区块常驻、给一句可执行提示，账号照样能建。
func TestAdministratorNewKeepsRoleBlockWithoutRoles(t *testing.T) {
	data := systemFormData(map[string]any{
		"Roles":   []any{},
		"Buttons": map[string]any{"admin.create": true},
	})
	out := renderAdminEmptyProbe(t, "admin/system/drawers/administrator_new.html", data)

	if !strings.Contains(out, "<fieldset") || !strings.Contains(out, `legend class="form-label">角色`) {
		t.Error("无角色时角色区块整块消失了（应常驻，且标签仍是「角色」）")
	}
	if !strings.Contains(out, "还没有可分配的角色") {
		t.Error("无角色时缺少提示句（用户不知道是「没建角色」还是「不分角色」）")
	}
	if strings.Contains(out, `name="role_codes"`) || strings.Contains(out, `checkbox-grid`) {
		t.Error("无角色时不该渲染勾选清单")
	}
	if !strings.Contains(out, `name="username"`) {
		t.Error("无角色时账号字段仍应可填（先建账号后补角色）")
	}

	langs := seedLangPairs(t)
	pair := langs["adminNoRoleHint"]
	if pair == nil || !pair["zh-CN"] || !pair["en-US"] {
		t.Fatalf("词条 adminNoRoleHint 中英不成对：%v", pair)
	}
}

// 连通性自检失败时片段只拿「错误 key」，由模板自己 t() 取词：把裸 key（seoConnBad）
// 印在页面上等于把内部标识交给管理员。这条锁两件事：结构上必须走 t(.ErrKey, …)，
// 行为上渲染结果里不出现裸 key；非业务错误（没有 key）落到归口文案。
func TestSeoConnTestResultTranslatesErrorKey(t *testing.T) {
	source, err := os.ReadFile("../templates/admin/system/components/conn_test_result.html")
	if err != nil {
		t.Fatalf("读取结果片段失败: %v", err)
	}
	if !strings.Contains(string(source), "t(.ErrKey") {
		t.Error("conn_test_result.html 必须对错误 key 取词（t(.ErrKey, …)），不能直接输出 .Err")
	}
	if strings.Contains(string(source), "{{ .Err }}") || strings.Contains(string(source), "{{.Err}}") {
		t.Error("conn_test_result.html 仍在直接输出错误事实")
	}

	cases := []struct {
		name string
		data map[string]any
		want string
	}{
		{
			name: "业务错误 key 不泄漏",
			data: map[string]any{"Result": nil, "Failed": true, "ErrKey": "seoConnBad"},
			want: "连接失败",
		},
		{
			name: "无 key 落到归口文案",
			data: map[string]any{"Result": nil, "Failed": true, "ErrKey": ""},
			want: "没有连上上游服务",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := render(t, groupDSet(t), "admin/system/components/conn_test_result", tc.data, groupDRenderScope())
			if err != nil {
				t.Fatalf("渲染结果片段失败: %v", err)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("结果片段缺少 %q，实际输出：%s", tc.want, out)
			}
			if strings.Contains(out, "seoConnBad") {
				t.Errorf("结果片段泄漏了裸错误 key：%s", out)
			}
		})
	}
}
