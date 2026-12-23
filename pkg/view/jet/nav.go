package jet

import (
	"strings"
)

// NavItem 是导航的原始事实：菜单树本身 + 当前请求路径。
//
// 它不携带 Active / Open / FirstURL 这类展示派生 —— 那些由模板函数按当前路径算，
// 模板决定摆在侧边还是顶部、如何分组与显隐。
type NavItem struct {
	Placeholder bool
	ID          uint64
	Title       string
	TitleKey    string
	Path        string
	Icon        string
	Children    []NavItem
}

// navMatchKey 归一化路径：去掉查询串与末尾斜杠，保留大小写。
func navMatchKey(p string) string {
	p = strings.TrimSpace(p)
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return p
}

var navSubpageAliases = []struct {
	prefix string
	owner  string
}{
	{prefix: "/admin/mail/campaign", owner: "/admin/mail/campaigns"},
	{prefix: "/admin/mail-campaigns/assign-form", owner: "/admin/mail/campaigns"},
	{prefix: "/admin/theme", owner: "/admin/themes"},
	{prefix: "/admin/projects/new", owner: "/admin/settings"},
	{prefix: "/admin/page-translation-misses", owner: "/admin/pages"},
	{prefix: "/admin/publication/audit", owner: "/admin/pages"},
	{prefix: "/admin/product-taxonomy", owner: "/admin/product-categories"},
	{prefix: "/admin/inventory/adjust", owner: "/admin/inventory/skus"},
	{prefix: "/admin/inventory/stock", owner: "/admin/inventory/skus"},
	{prefix: "/admin/inventory/cost-reval", owner: "/admin/inventory/skus"},
	{prefix: "/admin/masterdata/changes", owner: "/admin/system/audit-logs"},
	{prefix: "/admin/payments/webhooks", owner: "/admin/system/audit-logs"},
	{prefix: "/admin/traffic/keywords", owner: "/admin/traffic/reports"},
	{prefix: "/admin/inventory/reasons", owner: "/admin/inventory/settings"},
}

func navTreeHasPath(roots []NavItem, target string) bool {
	for _, r := range roots {
		if navBranchContains(r, target) {
			return true
		}
	}
	return false
}

// navEffectiveCurrent 把未单独挂进菜单的非嵌套子页映射到所属父菜单，
// 但若菜单树自身已存在 alias.prefix 菜单，则保留原路径以免误抢既有菜单高亮。
func navEffectiveCurrent(roots []NavItem, currentPath string) string {
	current := navMatchKey(currentPath)
	if current == "" {
		return ""
	}
	for _, alias := range navSubpageAliases {
		if isSegmentPrefix(alias.prefix, current) && !navTreeHasPath(roots, alias.prefix) {
			return alias.owner
		}
	}
	return current
}

// NavActive 判断这一项本身是否是当前路径的归属菜单。
//
// 归属是**整棵树**里最长的段前缀匹配（不是只看本子树）：/admin/orders/overview
// 命中时，兄弟项 /admin/orders 不会被同时点亮。模板只需把根树传给 navOwner。
func NavActive(item NavItem, currentPath string) bool {
	return NavActiveIn(item, currentPath, nil)
}

// NavActiveIn 在给定根树范围内判断归属；roots 为空时只看本项子树。
func NavActiveIn(item NavItem, currentPath string, roots []NavItem) bool {
	scope := roots
	if len(scope) == 0 {
		scope = []NavItem{item}
	}
	current := navEffectiveCurrent(scope, currentPath)
	if current == "" {
		return false
	}
	self := navMatchKey(item.Path)
	if self == "" || !isSegmentPrefix(self, current) {
		return false
	}
	owner := ""
	for _, r := range scope {
		if p := navOwnerKey(r, current); len(p) > len(owner) {
			owner = p
		}
	}
	return owner == self
}

// NavOwner 返回整棵树里当前路径的归属菜单路径（供模板先算一次再比较）。
func NavOwner(roots []NavItem, currentPath string) string {
	current := navEffectiveCurrent(roots, currentPath)
	if current == "" {
		return ""
	}
	owner := ""
	for _, r := range roots {
		if p := navOwnerKey(r, current); len(p) > len(owner) {
			owner = p
		}
	}
	return owner
}

// NavIsOwner 判断该项路径是否就是给定 owner。
func NavIsOwner(item NavItem, owner string) bool {
	self := navMatchKey(item.Path)
	return self != "" && self == owner
}

// NavIsCurrent 判断这一项是否**就是当前页面**，用于 aria-current="page"。
//
// 与 NavIsOwner 的区别：owner 是整棵菜单树里最长的段前缀归属，所以「菜单里的
// /admin/orders」也会成为 /admin/orders/new 的 owner —— 这适合高亮父栏目，但不适合
// 宣称「当前页」。这里只做精确比较，并只归一化首尾空白与末尾斜杠：
// 菜单路径带着查询串（如 /admin/pages?trash=1）时，不把无查询串的当前路径判成同一页。
func NavIsCurrent(item NavItem, currentPath string) bool {
	current := trimTrailingSlash(strings.TrimSpace(currentPath))
	self := trimTrailingSlash(strings.TrimSpace(item.Path))
	return current != "" && self != "" && self == current
}

// trimTrailingSlash 去掉末尾斜杠，但保留根路径 "/"。
func trimTrailingSlash(p string) string {
	if len(p) > 1 {
		return strings.TrimRight(p, "/")
	}
	return p
}

// NavBranchActive 判断该项的子树里是否包含当前路径的归属（用于分组高亮）。
func NavBranchActive(item NavItem, owner string) bool {
	if owner == "" {
		return false
	}
	return navBranchContains(item, owner)
}

// NavOpen 判断目录节点是否应展开。
func NavOpen(item NavItem, currentPath string) bool {
	current := navEffectiveCurrent([]NavItem{item}, currentPath)
	if current == "" {
		return false
	}
	owner := navOwnerKey(item, current)
	if owner == "" {
		return false
	}
	for _, child := range item.Children {
		if navBranchContains(child, owner) {
			return true
		}
	}
	return navMatchKey(item.Path) == owner && len(item.Children) > 0
}

// NavHasSubnav 判断当前路径所属的一级分组是否有子菜单。
//
// 侧栏二级栏只在这个条件下渲染：仪表盘这类一级直接链接页没有二级内容，
// 渲染出来的空面板（只剩固定按钮）既无内容又可被固定，属于错误形态。
// 当前路径不在任何菜单分支里时同样返回 false。
func NavHasSubnav(roots []NavItem, currentPath string) bool {
	owner := NavOwner(roots, currentPath)
	if owner == "" {
		return false
	}
	for _, r := range roots {
		if navBranchContains(r, owner) {
			return len(r.Children) > 0
		}
	}
	return false
}

// NavExternal 只用于标记已经通过资源校验的外链展示方式。
func NavExternal(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}

// NavFirstURL 返回第一个可打开二级栏的站内页面。纯外链分组直接展开链接列表。
func NavFirstURL(item NavItem) string {
	for _, child := range item.Children {
		if p := strings.TrimSpace(child.Path); p != "" && !NavExternal(p) {
			return p
		}
		if p := NavFirstURL(child); p != "" {
			return p
		}
	}
	return ""
}

// navOwnerKey 返回当前路径在本分支里匹配到的最长菜单路径。
func navOwnerKey(item NavItem, current string) string {
	owner := ""
	var walk func(NavItem)
	walk = func(n NavItem) {
		if p := navMatchKey(n.Path); p != "" && isSegmentPrefix(p, current) && len(p) > len(owner) {
			owner = p
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(item)
	return owner
}

func navBranchContains(item NavItem, owner string) bool {
	if navMatchKey(item.Path) == owner {
		return true
	}
	for _, c := range item.Children {
		if navBranchContains(c, owner) {
			return true
		}
	}
	return false
}

func isSegmentPrefix(prefix, full string) bool {
	if prefix == "/admin" {
		return full == "/admin"
	}
	return full == prefix || strings.HasPrefix(full, prefix+"/")
}
