package middleware

import "slices"

// RouteSpec 是一条「权限码 → 鉴权对象」的事实，来源于数据库权限目录，
// 不再由路由注册产生。
type RouteSpec struct {
	Perm       string
	Path       string
	Method     string
	AuthObject string
	AuthMethod string
}

// PermIndex 是一次装配建立的不可变权限查询：按权限码列出该码绑定的鉴权对象。
//
// 数据来自 sys_permission（code, api_path, api_method），不再读路由登记。
type PermIndex struct {
	byPerm map[string][]RouteSpec
}

func BuildPermIndex(specs []RouteSpec) *PermIndex {
	byPerm := make(map[string][]RouteSpec, len(specs))
	for _, spec := range specs {
		if spec.Perm == "" {
			continue
		}
		byPerm[spec.Perm] = append(byPerm[spec.Perm], spec)
	}
	return &PermIndex{byPerm: byPerm}
}

func (i *PermIndex) Of(perm string) []RouteSpec {
	if i == nil {
		return nil
	}
	routes := i.byPerm[perm]
	if len(routes) == 0 {
		return nil
	}
	out := make([]RouteSpec, len(routes))
	copy(out, routes)
	return out
}

func (i *PermIndex) Has(perm string) bool {
	if i == nil {
		return false
	}
	_, ok := i.byPerm[perm]
	return ok
}

func (i *PermIndex) Perms() []string {
	if i == nil {
		return nil
	}
	out := make([]string, 0, len(i.byPerm))
	for k := range i.byPerm {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
