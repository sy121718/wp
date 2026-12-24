package templates

import (
	"strings"
	"testing"

	"go_wp/pkg/assignment"
)

func TestAssignmentDrawerSubmission(t *testing.T) {
	set := newAdminTestSet()
	for _, tc := range []struct {
		module, name, path string
		dirty              bool
	}{
		{"contenttemplate", "content_template", "content-templates", false},
		{"mail", "mail_campaign", "mail-campaigns", true},
		{"order", "coupon", "coupons", true},
		{"order", "order", "orders", true},
		{"product", "product", "products", true},
		{"purchase", "purchase", "inventory/purchases", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tpl, err := set.GetTemplate("admin/" + tc.module + "/drawers/" + tc.name + "_assign_form.html")
			if err != nil {
				t.Fatal(err)
			}
			action := "/admin/" + tc.path + "/assign"
			data := &assignment.FormView{
				ProjectID: "p1", RecordID: "42",
				Admins: []assignment.Option{{Key: "7", Label: "<名字>", Checked: true}},
				Roles:  []assignment.Option{{Key: "editor", Label: "编辑"}},
			}
			for _, allow := range []bool{false, true} {
				vars := groupDRenderScope().VarMap()
				vars.Set("csrf_token", "token")
				vars.Set("canAccess", func(path, method string) bool { return allow && path == action && method == "POST" })
				var b strings.Builder
				if err := tpl.Execute(&b, vars, data); err != nil {
					t.Fatal(err)
				}
				body := b.String()
				for _, want := range []string{
					`data-drawer-fragment`, `method="post"`, `action="` + action + `"`,
					`name="csrf_token" value="token"`, `name="recordId" value="42"`,
					`name="adminIds" value="7" checked`, `&lt;名字&gt;`, `name="roleCodes" value="editor"`,
					`data-drawer-close`,
				} {
					if strings.Count(body, want) != 1 {
						t.Fatalf("期望 %q 出现一次，收到 %s", want, body)
					}
				}
				for marker, want := range map[string]bool{
					`name="projectId"`:            tc.module != "mail",
					`name="projectId" value="p1"`: tc.module != "mail",
					"data-dirty-guard":            tc.dirty,
					`type="submit"`:               allow,
					`value="editor" checked`:      false,
				} {
					if strings.Contains(body, marker) != want {
						t.Errorf("允许保存=%t，期望 %q 存在=%t，收到 %s", allow, marker, want, body)
					}
				}
			}
		})
	}
}
