package templates

import (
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

// 四张系统表单已迁入右抽屉：渲染的是片段（data-drawer-fragment 根表单），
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
			want: []string{`id="role-form"`, `hx-post="/admin/roles/create"`, `name="role_code"`, `name="role_name"`},
		},
		{
			name: "system/drawers/role_form.html", drawer: true,
			data: systemFormData(map[string]any{
				"CancelHref": "/admin/roles",
				"Role":       map[string]any{"ID": uint64(7), "RoleCode": "editor", "RoleName": "编辑者", "Status": 1, "SortOrder": 2, "Remark": "旧备注"},
			}),
			want: []string{`hx-post="/admin/roles/update"`, `name="id" value="7"`, `value="编辑者"`, `value="旧备注"`},
		},
		{
			name: "system/drawers/permission_form.html", drawer: true,
			data: systemFormData(map[string]any{"CancelHref": "/admin/permissions", "Perm": nil}),
			want: []string{`id="permission-form"`, `hx-post="/admin/permissions/create"`, `name="permission_code"`, `name="api_method"`},
		},
		{
			name: "system/drawers/permission_form.html", drawer: true,
			data: systemFormData(map[string]any{
				"CancelHref": "/admin/permissions",
				"Perm": map[string]any{
					"ID": uint64(9), "PermissionCode": "role:list", "PermissionName": "角色列表",
					"Module": "admin", "APIPath": "/api/role/list", "APIMethod": "GET", "Status": 1, "Remark": "",
				},
			}),
			want: []string{`hx-post="/admin/permissions/update"`, `name="id" value="9"`, `value="role:list"`, `value="角色列表"`, `value="GET" selected`},
		},
		{
			name: "system/drawers/menu_form.html", drawer: true,
			data: systemFormData(map[string]any{
				"CancelHref": "/admin/menus", "Parents": []any{}, "PermChoices": []any{}, "Menu": nil,
			}),
			want: []string{`id="menu-form"`, `hx-post="/admin/menus/create"`, `name="title"`, `name="parent_id"`},
		},
		{
			name: "system/drawers/menu_form.html", drawer: true,
			data: systemFormData(map[string]any{
				"CancelHref": "/admin/menus", "Parents": []any{}, "PermChoices": []any{},
				"Menu": map[string]any{
					"ID": uint64(3), "Title": "订单管理", "ParentID": uint64(0), "Type": 2,
					"Path": "/admin/orders", "Status": 1, "SortOrder": 4, "Remark": "", "Icon": "orders",
				},
			}),
			want: []string{`hx-post="/admin/menus/update"`, `name="id" value="3"`, `value="订单管理"`, `value="/admin/orders"`, `value="orders"`},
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
			want: []string{`id="datarule-form"`, `hx-post="/admin/datarules/create"`, `name="rule_name"`, `name="domain"`},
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
