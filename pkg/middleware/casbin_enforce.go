package middleware

import (
	"errors"
	"strconv"

	"go_wp/pkg/casbin"
)

func EnforceForUser(userID int64, obj, act string) (bool, error) {
	enforcer := casbin.GetEnforcer()
	if enforcer == nil {
		return false, errors.New("权限系统未初始化")
	}
	return enforcer.Enforce(strconv.FormatInt(userID, 10), obj, act)
}

// casbinRouteCodes 返回某 (路径模式, 方法) 在数据库策略里匹配的权限码集合。
// 作为 OpenAPIAuthMiddleware 的 RoutePerms 实现：路由模板按 keyMatch4 与策略路径互配。
func casbinRouteCodes(path, method string) []string {
	return casbin.CodesForRoute(path, method)
}
