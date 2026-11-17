package aihttp

import (
	"go_wp/pkg/casbin"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
)

// PermIndexFromPolicy 把数据库里的 casbin 策略投影成权限查询表。
//
// 策略形状是 (sub, obj, act, code)：同一个权限码可能在多条策略下出现（多角色共享
// 同一入口），按 (code, obj, act) 去重。代码里不声明权限码，索引只认数据库。
// 读策略失败返回空索引（等于「没有任何操作可授权」），调用方按拒绝处理。
func PermIndexFromPolicy() *mw.PermIndex {
	enf := casbin.GetEnforcer()
	if enf == nil {
		return mw.BuildPermIndex(nil)
	}
	policy, err := enf.GetPolicy()
	if err != nil {
		logger.Scene("init").Warn("读取 casbin 策略失败，权限索引为空: " + err.Error())
		return mw.BuildPermIndex(nil)
	}
	seen := make(map[string]struct{})
	var specs []mw.RouteSpec
	for _, p := range policy {
		if len(p) < 4 {
			continue
		}
		obj, act, code := p[1], p[2], p[3]
		if code == "" || obj == "" {
			continue
		}
		key := code + "\x00" + obj + "\x00" + act
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		specs = append(specs, mw.RouteSpec{Perm: code, Path: obj, Method: act, AuthObject: obj, AuthMethod: act})
	}
	return mw.BuildPermIndex(specs)
}
