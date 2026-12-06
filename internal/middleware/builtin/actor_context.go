package builtin

import (
	"go_wp/pkg/web/actor"
	"go_wp/pkg/web"
)

func ActorContextMiddleware() web.Middleware {
	return func(c *web.Ctx) {
		if c.Request() != nil {
			a := actor.Actor{
				ID:   int64(CurrentUserID(c)),
				Name: OperatorName(c),
			}
			c.SetRequest(c.Request().WithContext(actor.WithActor(c.Request().Context(), a)))
		}
		c.Next()
	}
}
