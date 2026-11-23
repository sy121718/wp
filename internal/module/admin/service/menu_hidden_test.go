package adminservice

import (
	"testing"

	adminmodel "go_wp/internal/module/admin/model"
)

// TestBuildAuthorizedTreeExcludesHiddenSubtree 钉住导航树的隐藏语义：
// 隐藏目录自身与其后代都不进导航，可见目录不受影响。
func TestBuildAuthorizedTreeExcludesHiddenSubtree(t *testing.T) {
	all := []adminmodel.MenuEntity{
		{ID: 1, Title: "我的", Type: adminmodel.MenuTypeDirectory, Status: adminmodel.MenuStatusEnabled, IsHidden: 1},
		{ID: 2, Title: "我的资料", ParentID: 1, Type: adminmodel.MenuTypeMenu, Path: "/admin/my/profile", Status: adminmodel.MenuStatusEnabled, PermissionCodes: []string{"admin:my_profile"}},
		{ID: 3, Title: "内容", Type: adminmodel.MenuTypeDirectory, Status: adminmodel.MenuStatusEnabled},
		{ID: 4, Title: "页面管理", ParentID: 3, Type: adminmodel.MenuTypeMenu, Path: "/admin/pages", Status: adminmodel.MenuStatusEnabled, PermissionCodes: []string{"page:list"}},
	}

	tree := buildAuthorizedTree(all, []string{"admin:my_profile", "page:list"})
	if len(tree) != 1 || tree[0].ID != 3 {
		t.Fatalf("隐藏目录应整棵排除，实际根节点：%+v", tree)
	}
	if len(tree[0].Children) != 1 || tree[0].Children[0].ID != 4 {
		t.Fatalf("可见目录的子项应保留，实际：%+v", tree[0].Children)
	}
}
