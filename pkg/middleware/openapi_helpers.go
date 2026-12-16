package middleware

import "go_wp/pkg/web"

// OpenAPICasbinRoutePerms 返回某 (路径模式, 方法) 在数据库语策略里匹配的权限码。
// 供 OpenAPI 令牌校验器实现 OpenAPITokenVerifier.RoutePerms。
func OpenAPICasbinRoutePerms(path, method string) []string {
	return casbinRouteCodes(path, method)
}

// OpenAPIProjectAllowed 判断令牌绑定的工程范围是否允许访问某工程数据。
//
// 令牌未绑定工程（project_id 为空）表示按用户实时权限跨工程访问；
// 绑定了工程时只允许同工程。工程号为空的数据（如媒体库）不受限制。
func OpenAPIProjectAllowed(c *web.Ctx, projectID string) bool {
	scope := OpenAPIProjectScope(c)
	if scope == "" || projectID == "" {
		return true
	}
	return scope == projectID
}
