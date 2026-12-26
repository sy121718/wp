package middleware

import (
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"net/http"
	"strings"

	"go_wp/pkg/web"
)

// OpenAPICasbinRoutePerms 返回某 (路径模式, 方法) 在数据库语策略里匹配的权限码。
// 供 OpenAPI 令牌校验器实现 OpenAPITokenVerifier.RoutePerms。
func OpenAPICasbinRoutePerms(path, method string) []string {
	return casbinRouteCodes(path, method)
}

// OpenAPIProjectAllowed 判断令牌绑定的工程范围是否允许访问指定工程。
//
// 令牌未绑定工程（project_id 为空）表示按用户实时权限跨工程访问；
// 绑定了工程时必须严格匹配该工程（空 projectID 不再放行，防止省略参数绕过隔离）。
func OpenAPIProjectAllowed(c *web.Ctx, projectID string) bool {
	scope := OpenAPIProjectScope(c)
	if scope == "" {
		return true
	}
	return strings.TrimSpace(projectID) == scope
}

// OpenAPIResolveProject 合并校验请求工程号与令牌工程范围：
// 令牌未绑定工程时原样返回 requested；已绑定工程且 requested 为空时收窄为 scope；
// 已绑定工程且 requested 指向其他工程时返回 false。
func OpenAPIResolveProject(c *web.Ctx, requested string) (string, bool) {
	scope := OpenAPIProjectScope(c)
	req := strings.TrimSpace(requested)
	if scope == "" {
		return req, true
	}
	if req == "" {
		return scope, true
	}
	if req != scope {
		return "", false
	}
	return scope, true
}

// OpenAPIApplyProject 原地收窄或校验请求 DTO 的 projectID 字段。
func OpenAPIApplyProject(c *web.Ctx, projectID *string) bool {
	if projectID == nil {
		return OpenAPIProjectScope(c) == ""
	}
	resolved, ok := OpenAPIResolveProject(c, *projectID)
	if !ok {
		return false
	}
	*projectID = resolved
	return true
}

// RequireDelegateScope 仅用于必须按指定范围代调的入口。全局业务传空工程，
// 工程业务在 DTO 里强制要求非空工程，禁止令牌未绑定时自由选择。
func RequireDelegateScope(c *web.Ctx, projectID string) error {
	id := OpenAPIIdentityOf(c)
	if id == nil || id.Kind != "acting_as" || id.ProjectID != projectID {
		return facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}
	return nil
}
