package middleware

import (
	"net/http"
	"strings"

	"go_wp/pkg/enums"

	"go_wp/pkg/web"
)

// OpenAPICasbinRoutePerms 返回某 (路径模式, 方法) 在数据库语策略里匹配的权限码。
// 供 OpenAPI 令牌校验器实现 OpenAPITokenVerifier.RoutePerms。
func OpenAPICasbinRoutePerms(path, method string) []string {
	return casbinRouteCodes(path, method)
}

// RequireOpenAPIProject 核验实际归属。绑定工程的令牌不能访问归属缺失的实体。
func RequireOpenAPIProject(scope, actual string) error {
	if scope != "" && strings.TrimSpace(actual) != scope {
		return enums.AuthError(enums.ErrPermissionDenied)
	}
	return nil
}

// OpenAPIResolveProject 合并请求条件与已认证令牌的工程范围。只有请求条件可以省略工程号。
func OpenAPIResolveProject(scope, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return scope, nil
	}
	if err := RequireOpenAPIProject(scope, requested); err != nil {
		return "", err
	}
	return requested, nil
}

// OpenAPIApplyProject 在查询前收窄请求 DTO 的工程条件，拒绝时不改动原值。
func OpenAPIApplyProject(c *web.Ctx, projectID *string) error {
	scope := OpenAPIProjectScope(c)
	if projectID == nil {
		return RequireOpenAPIProject(scope, "")
	}
	resolved, err := OpenAPIResolveProject(scope, *projectID)
	if err != nil {
		return err
	}
	*projectID = resolved
	return nil
}

// RequireGlobalToken 拦截工程令牌对全局资源的读写。
func RequireGlobalToken(c *web.Ctx) {
	if OpenAPIProjectScope(c) != "" {
		openAPIAuthFail(c, http.StatusForbidden, enums.ErrPermissionDenied)
		return
	}
	c.Next()
}

// RequireDelegateScope 仅用于必须按指定范围代调的入口。全局业务传空工程，
// 工程业务在 DTO 里强制要求非空工程，禁止令牌未绑定时自由选择。
func RequireDelegateScope(c *web.Ctx, projectID string) error {
	id := OpenAPIIdentityOf(c)
	if id == nil || id.Kind != "acting_as" || id.ProjectID != projectID {
		return enums.AuthError(enums.ErrPermissionDenied)
	}
	return nil
}
