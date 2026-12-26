package middleware

import (
	"context"
	"net/http"
	"strings"

	"go_wp/pkg/enums"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
	"go_wp/pkg/web/actor"
)

// OpenAPITokenVerifier 是 OpenAPIAuthMiddleware 的令牌校验端口。
//
// 由应用启动层注入（令牌表在 ai 模块，横切中间件只认这个最小接口）。
type OpenAPITokenVerifier interface {
	// VerifyToken 校验 Bearer 明文；返回身份事实与错误。
	VerifyToken(ctx context.Context, plain string) (*OpenAPIIdentity, error)
	// RoutePerms 返回该 (路径, 方法) 在数据库语策略里的权限码集合。
	RoutePerms(path, method string) []string
}

// OpenAPIIdentity 是令牌校验通过后注入请求上下文的身份事实。
type OpenAPIIdentity struct {
	TokenID   int64
	UserID    int64
	Kind      string
	ProjectID string
	SessionID int64
	Scopes    []string
	// Delegate 是签发系统指定的代调入口，独立于具体业务授权。
	Delegate AuthzTarget
}

// HasScope 判断令牌声明了某权限码；通配 "*" 视为放行到 Casbin 层再做账号权限判定。
func (i *OpenAPIIdentity) HasScope(perm string) bool {
	if i == nil || perm == "" {
		return false
	}
	for _, s := range i.Scopes {
		if s == perm || s == "*" {
			return true
		}
	}
	return false
}

// AllowsRoute 判断令牌 scope 是否覆盖路由所需权限码中的任意一个。
//
// 无策略行（perms 为空）交给后续 Casbin 判 403，不在这里凭 scope 放行或误拒。
func (i *OpenAPIIdentity) AllowsRoute(perms []string) bool {
	if i == nil {
		return false
	}
	if len(perms) == 0 {
		return true
	}
	for _, p := range perms {
		if i.HasScope(p) {
			return true
		}
	}
	return false
}

// CtxKeyOpenAPIIdentity 是 OpenAPI 身份在 web.Ctx 里的键。
const CtxKeyOpenAPIIdentity = "openapi_identity"

// OpenAPIAuthMiddleware 校验 Open API v1 的 Bearer 令牌，并建立与后台用户一致的权限主体。
//
// 链：Bearer Token（SHA-256 查表、未撤销、未过期、账号启用）
// → 注入 user_id 与 actor → scope 覆盖该路由策略权限码 → 后续 CasbinMiddleware 校验账号实时权限。
func OpenAPIAuthMiddleware(verifier OpenAPITokenVerifier) web.Middleware {
	return func(c *web.Ctx) {
		if verifier == nil {
			openAPIAuthFail(c, http.StatusServiceUnavailable, enums.ErrAuthUnavailable)
			return
		}
		raw := strings.TrimSpace(c.GetHeader("Authorization"))
		const scheme = "bearer "
		if len(raw) < len(scheme) || !strings.EqualFold(raw[:len(scheme)], scheme) {
			c.SetHeader("WWW-Authenticate", "Bearer")
			openAPIAuthFail(c, http.StatusUnauthorized, enums.ErrInvalidToken)
			return
		}
		plain := strings.TrimSpace(raw[len(scheme):])
		identity, err := verifier.VerifyToken(c.Request().Context(), plain)
		if err != nil || identity == nil || identity.UserID <= 0 {
			c.SetHeader("WWW-Authenticate", "Bearer")
			openAPIAuthFail(c, http.StatusUnauthorized, enums.ErrInvalidToken)
			return
		}

		if identity.Kind == "acting_as" {
			d := identity.Delegate
			if d.Obj == "" || !validHTTPMethod(d.Act) {
				openAPIAuthFail(c, http.StatusForbidden, enums.ErrPermissionDenied)
				return
			}
			allowed, err := EnforceForUser(identity.UserID, d.Obj, d.Act)
			if err != nil {
				openAPIAuthFail(c, http.StatusServiceUnavailable, enums.ErrAuthUnavailable)
				return
			}
			if !allowed {
				openAPIAuthFail(c, http.StatusForbidden, enums.ErrPermissionDenied)
				return
			}
		}

		routeKey := c.FullPath()
		if routeKey == "" {
			routeKey = c.Request().URL.Path
		}
		perms := verifier.RoutePerms(routeKey, c.Request().Method)
		if !identity.AllowsRoute(perms) {
			openAPIAuthFail(c, http.StatusForbidden, enums.ErrPermissionDenied)
			return
		}

		c.Set("user_id", identity.UserID)
		c.Set(CtxKeyOpenAPIIdentity, identity)
		req := c.Request().WithContext(actor.WithActor(c.Request().Context(), actor.Actor{
			ID:   identity.UserID,
			Name: "openapi",
		}))
		if identity.ProjectID != "" {
			req = req.WithContext(context.WithValue(req.Context(), openAPIProjectKey{}, identity.ProjectID))
		}
		if identity.SessionID > 0 {
			req = req.WithContext(context.WithValue(req.Context(), openAPISessionKey{}, identity.SessionID))
		}
		c.SetRequest(req)
		c.Next()
	}
}

type openAPIProjectKey struct{}

type openAPISessionKey struct{}

// OpenAPIIdentityOf 返回当前请求的 OpenAPI 身份（非 OpenAPI 路由返回 nil）。
func OpenAPIIdentityOf(c *web.Ctx) *OpenAPIIdentity {
	if c == nil {
		return nil
	}
	v, ok := c.Get(CtxKeyOpenAPIIdentity)
	if !ok {
		return nil
	}
	id, _ := v.(*OpenAPIIdentity)
	return id
}

// OpenAPIProjectScope 返回当前令牌绑定的工程范围（为空表示不限定）。
func OpenAPIProjectScope(c *web.Ctx) string {
	if c == nil || c.Request() == nil {
		return ""
	}
	v, _ := c.Request().Context().Value(openAPIProjectKey{}).(string)
	return v
}

// OpenAPISessionID 返回 acting_as 令牌关联的会话 id。
func OpenAPISessionID(c *web.Ctx) int64 {
	if c == nil || c.Request() == nil {
		return 0
	}
	v, _ := c.Request().Context().Value(openAPISessionKey{}).(int64)
	return v
}

func openAPIAuthFail(c *web.Ctx, status int, key string) {
	if status >= http.StatusInternalServerError {
		logger.Scene("openapi").Warn("OpenAPI 鉴权依赖不可用")
	}
	c.SetHeader("Cache-Control", "no-store")
	response.OpenAPIError(c, status, key, "", nil)
	c.Abort()
}
