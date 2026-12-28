package templates

import (
	"strings"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	adminservice "go_wp/internal/module/admin/service"
	"golang.org/x/net/html"
)

func TestAdminGrantGroups(t *testing.T) {
	tree := []admindto.MenuTreeNode{{ID: 1, Title: "分组", Children: []admindto.MenuTreeNode{{ID: 2, ParentID: 1, Grantable: true}, {ID: 3, ParentID: 1, Grantable: true}}}, {ID: 4, Grantable: true}}
	set := groupDSet(t)
	for _, name := range []string{"administrator_menus_drawer", "role_permissions_drawer"} {
		for _, allowed := range []bool{true, false} {
			var effective []uint64
			if name == "administrator_menus_drawer" {
				effective = []uint64{2, 3}
			}
			groups := adminservice.MenuGrantGroups(tree, []uint64{3, 3}, effective)
			data := groupDData(map[string]any{"Groups": groups, "Account": map[string]any{"ID": 42}, "Role": map[string]any{"RoleID": 43}})
			data["canAccess"] = func(string, ...string) bool { return allowed }
			out, err := render(t, set, "admin/system/drawers/"+name+".html", data, groupDRenderScope())
			if err != nil {
				t.Fatal(err)
			}
			doc, err := html.Parse(strings.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			boxes := peAll(doc, func(n *html.Node) bool { return peAttr(n, "name") == "menu_ids" })
			if len(boxes) != 3 || strings.Count(out, "data-perm-group=") != 2 || strings.Contains(out, "<form ") != allowed || strings.Contains(out, "/menu/save") != allowed {
				t.Fatalf("%s 授权分组或表单重复 %s", name, out)
			}
			for i, n := range boxes {
				has := func(key string) bool {
					for _, a := range n.Attr {
						if a.Key == key {
							return true
						}
					}
					return false
				}
				inherited := i == 0 && effective != nil
				if peAttr(n, "value") != []string{"2", "3", "4"}[i] || has("checked") != (i == 1 || inherited) || has("disabled") != (inherited || !allowed) {
					t.Fatalf("%s 授权项错误 %v", name, n.Attr)
				}
			}
			if strings.Contains(out, "data-drawer-readonly") == allowed || strings.Contains(out, `type="submit"`) != allowed {
				t.Fatalf("%s 保存权限不符 %v", name, allowed)
			}
		}
	}
}
