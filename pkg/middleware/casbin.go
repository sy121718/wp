package middleware

import (
	"net/http"
	"strconv"

	"go_wp/pkg/casbin"
	"go_wp/pkg/enums"
	"go_wp/pkg/logger"
	"go_wp/pkg/view"

	"go_wp/pkg/web"
)

func CasbinMiddleware() web.Middleware {
	return casbinMiddleware("", "", "middleware")
}

func CasbinMiddlewareForPath(obj string) web.RouteMiddleware {
	return guarded(casbinMiddleware(obj, "", "middleware"), obj, "")
}

func CasbinMiddlewareForPathAs(obj, act string) web.RouteMiddleware {
	if act != "" && !validHTTPMethod(act) {
		panic("CasbinMiddlewareForPathAs 收到非法 HTTP 方法：" + act + "（期望 GET/POST/PUT/DELETE/PATCH/HEAD/OPTIONS）")
	}
	return guarded(casbinMiddleware(obj, act, "middleware"), obj, act)
}

func validHTTPMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete,
		http.MethodPatch, http.MethodHead, http.MethodOptions:
		return true
	}
	return false
}

func casbinMiddleware(forcedObj, forcedAct, scene string) web.Middleware {
	return func(c *web.Ctx) {
		if err := CasbinDecide(c, forcedObj, forcedAct); err != nil {
			view.FailScene(c, scene, err)
			c.Abort()
			return
		}
		c.Next()
	}
}

func CasbinDecide(c *web.Ctx, obj, act string) error {
	userID := GetUserID(c)
	if userID <= 0 {
		return enums.AuthError(enums.ErrUserInfoMissing)
	}
	routeGuard := obj == "" && act == ""
	if obj == "" {
		// 优先用命中的路由模式（`/api/v1/products/{id}`）：策略行按模式登记，
		// 路径参数由路由器在注册模式上绑定；非路由上下文（单测直调）回退原始路径。
		obj = c.FullPath()
		if obj == "" {
			obj = c.Request().URL.Path
		}
	}
	if act == "" {
		act = c.Request().Method
	}
	sub := strconv.FormatInt(userID, 10)

	enforcer := casbin.GetEnforcer()
	if enforcer == nil {
		return enums.AuthError(enums.ErrAuthzNotReady)
	}

	var ok bool
	var err error
	if id := OpenAPIIdentityOf(c); routeGuard && id != nil {
		if id.UserID != userID {
			return enums.AuthError(enums.ErrPermissionDenied)
		}
		meta, _ := web.APIMetaOf(c)
		ok, err = enforceOpenAPIRoute(id, web.APIRoute{Method: act, Pattern: obj, Meta: meta})
	} else {
		ok, err = enforcer.Enforce(sub, obj, act)
	}
	if err != nil {
		logger.Scene("middleware").With("sub", sub).With("obj", obj).With("act", act).Error(err, "鉴权失败")
		return enums.AuthError(enums.ErrAuthzFailed)
	}
	if !ok {
		logger.Scene("middleware").With("sub", sub).With("obj", obj).With("act", act).Warn("鉴权失败")
		return enums.AuthError(enums.ErrPermissionDenied)
	}
	return nil
}

func GetUserID(c *web.Ctx) int64 {
	v, exists := c.Get("user_id")
	if !exists {
		return 0
	}
	id, ok := v.(int64)
	if !ok {
		return 0
	}
	return id
}

func GetUsername(c *web.Ctx) string {
	v, exists := c.Get("username")
	if !exists {
		return ""
	}
	name, ok := v.(string)
	if !ok {
		return ""
	}
	return name
}
