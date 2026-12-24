package projecthttp

import (
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

// newProjectUITestEngine 复刻生产接线：HTML 渲染、失败出口、成功出口与请求取词。
func newProjectUITestEngine(t *testing.T) *web.Router {
	t.Helper()
	router := web.New(nil)
	view.InstallOnRouter(router)
	router.SetRenderer(templates.NewJetHTMLRender("../../../../templates", true))
	router.Use(view.FailureMiddleware(view.RenderFailure))
	router.Use(view.UseSuccess(view.NewSuccessWriter()))
	router.Use(templates.FailedRenderMiddleware(func(c *web.Ctx, err error) { view.FailScene(c, "project", err) }))
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	return router
}
