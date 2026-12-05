package response

import (
	"context"
	"runtime/debug"

	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)

func logInternalError(c *web.Ctx, scene, msg string, err error) {
	if scene == "" {
		scene = "http"
	}
	entry := logger.SceneCtx(scene, requestContext(c))
	if c != nil && c.Request() != nil {
		entry = entry.With("path", c.Request().URL.Path)
	}
	entry.With("stack", string(debug.Stack())).Error(err, msg)
}

func requestContext(c *web.Ctx) context.Context {
	if c == nil || c.Request() == nil {
		return context.Background()
	}
	return c.Request().Context()
}

func LogInternalErrorf(c *web.Ctx, scene, msg string, err error) {
	logInternalError(c, scene, msg, err)
}
