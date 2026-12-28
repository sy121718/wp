package templates

import (
	"strconv"
	"strings"
	"testing"

	pageview "go_wp/pkg/view"
)

func TestSystemBulkDeletePermissionOwnsWholeForm(t *testing.T) {
	for _, tc := range []struct{ page, guard string }{
		{"roles", "/admin/roles/delete"},
		{"administrators", "/admin/administrators/delete"},
		{"datarules", "/admin/datarules/delete"},
	} {
		t.Run(tc.page, func(t *testing.T) {
			path := "/admin/" + tc.page
			row := map[string]any{"ID": 7, "Status": 1, "Username": "target7", "Name": "target7", "Email": "", "Phone": "", "RoleCode": "target7", "RoleName": "target7", "IsSystem": 0, "SortOrder": 1, "Remark": "", "RuleName": "target7", "Domain": "product", "Assigned": 1, "CreateTime": nil, "UpdateTime": nil}
			for _, allowed := range []bool{false, true} {
				can := func(path string, methods ...string) bool {
					return allowed && path == tc.guard && len(methods) == 1 && methods[0] == "POST"
				}
				out := renderWithRoutes(t, path, "admin/system/"+tc.page+".html", map[string]string{"admin.system." + tc.page: path}, map[string]any{"Rows": []map[string]any{row}, "Pagination": nil}, can, func(path, method string) *pageview.Resource { return &pageview.Resource{URL: path, Title: path} })
				if !strings.Contains(out, "<table") || !strings.Contains(out, "target7") {
					t.Fatal("列表行应可见")
				}
				for _, action := range []string{"/bulk-delete", "/delete"} {
					if strings.Contains(out, `action="`+path+action+`"`) != allowed {
						t.Fatalf("权限 %t 与 %s 表单不符", allowed, action)
					}
				}
				if allowed {
					attrs, body := findFormByAction(t, out, path+"/bulk-delete")
					id := tc.page + "-bulk-form"
					if strings.Contains(body, "<table") || !strings.Contains(attrs, `id="`+id+`"`) || !strings.Contains(out, `name="ids" value="7" form="`+id+`"`) || !strings.Contains(out, `data-check-all form="`+id+`"`) {
						t.Fatal("表头全选与行勾选必须关联表外批量表单")
					}
				}
			}
		})
	}
}

func TestReasonAndSkillFormsUseServiceTargets(t *testing.T) {
	resource := func(path, method string) *pageview.Resource { return &pageview.Resource{URL: path, Title: path} }
	for _, target := range []bool{false, true} {
		can := func(path string, methods ...string) bool { return path == "/admin/ai/skills/toggle" }
		html := renderWithRoutes(t, "/admin/ai/skills", "admin/ai/skills.html", nil, map[string]any{
			"Projects": []any{}, "Selected": "p1", "Skills": []map[string]any{{"Key": "demo", "Name": "Demo", "Description": "demo", "Version": "1", "Enabled": !target, "NextEnabled": target}}, "Runs": []any{},
		}, can, resource)
		_, form := findFormByAction(t, html, "/admin/ai/skills/toggle")
		if !strings.Contains(form, `name="enabled" value="`+strconv.FormatBool(target)+`"`) {
			t.Fatalf("技能目标错误：%s", form)
		}
	}
	onlyDelete := func(path string, methods ...string) bool { return path == "/admin/inventory/reason/delete" }
	html := renderWithRoutes(t, "/admin/inventory/reasons", "admin/inventory/inventory_reasons.html", map[string]string{"admin.inventory.reasons": "/admin/inventory/reasons"}, map[string]any{
		"SelectedProject": "p1", "Projects": []any{}, "ListQuery": "project=p1", "Reasons": []map[string]any{
			{"ID": "7", "Code": "reason", "Name": "自定义", "Sort": 3, "Direction": "in", "Status": "active", "CanEdit": true, "NextStatus": "disabled", "IsBuiltin": false},
		},
	}, onlyDelete, resource)
	_, form := findFormByID(t, html, "reasons-bulk-form")
	attrs, _ := findFormByID(t, html, "reasons-bulk-del")
	if strings.Contains(html, "reasons/bulk-status") || strings.Contains(html, "reason-status-") || !strings.Contains(attrs, "reasons/bulk-delete") || !strings.Contains(form, `form="reasons-bulk-del"`) || !strings.Contains(attrs, `data-write-include="reasons-bulk-form"`) || !strings.Contains(html, `name="ids" value="7" form="reasons-bulk-form"`) {
		t.Fatalf("仅删除权限的批量表单或按钮错误：%s %s", attrs, form)
	}
}
