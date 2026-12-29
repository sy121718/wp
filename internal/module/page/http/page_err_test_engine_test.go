package pagehttp

import (
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// newPageErrEngine 复刻生产接线：HTML 渲染、失败出口、成功出口与请求取词都在场。
func newPageErrEngine(t *testing.T) *web.Router {
	t.Helper()
	engine := web.New(nil)
	view.InstallOnRouter(engine)
	engine.SetRenderer(newPageErrTestRender(t))
	engine.Use(view.FailureMiddleware(view.RenderFailure))
	engine.Use(view.UseSuccess(view.NewSuccessWriter()))
	engine.Use(templates.FailedRenderMiddleware(func(c *web.Ctx, err error) { view.FailScene(c, "page", err) }))
	engine.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	return engine
}
