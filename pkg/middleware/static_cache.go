package middleware

import "go_wp/pkg/web"

func StaticCacheMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		c.SetHeader("Cache-Control", "no-cache, must-revalidate")
		c.Next()
	}
}
