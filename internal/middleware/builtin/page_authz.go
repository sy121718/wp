package builtin

import (
	"net/http"

	"go_wp/pkg/web"
)

type PageRejectFunc func(c *web.Ctx, status int, key string)

func PageCasbinMiddleware(obj string, reject PageRejectFunc) web.Middleware {
	return PageCasbinMiddlewareAs(obj, http.MethodGet, reject)
}

func PageCasbinMiddlewareAs(obj, act string, reject PageRejectFunc) web.Middleware {
	return func(c *web.Ctx) {
		status, key := CasbinDecide(c, obj, act)
		if status == 0 {
			c.Next()
			return
		}
		reject(c, status, key)
		c.Abort()
	}
}
