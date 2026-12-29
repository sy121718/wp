package projecthttp

import (
	"net/http"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"

	"go_wp/pkg/web"
)

const globalPanelThemeSettingsJSON = `{"colors":{"primary":"#111111"},"typography":{"heading":{"fontWeight":"600"}},"button":{"paddingY":"12px"}}`

func newGlobalRouter(t *testing.T) *web.Router {
	t.Helper()
	router := web.New(nil)
	router.SetRenderer(templates.NewJetHTMLRender("../../../templates", true))
	view.InstallOnRouter(router)
	router.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })

	router.Group("").Fragment().POST("/workbench/global", WorkbenchGlobalPanel)
	if err := router.Group("/workbench").BindViews(); err != nil {
		t.Fatal(err)
	}
	return router
}

func TestGlobalPanelRendersFields(t *testing.T) {
	code, body := panelJSON(t, newGlobalRouter(t), "/workbench/global",
		`{"themeId":"theme-1","settings":`+globalPanelThemeSettingsJSON+`}`)
	if code != http.StatusOK {
		t.Fatalf("状态码 %d", code)
	}
	for _, want := range []string{
		`wb-palette-group">颜色<`,
		`wb-palette-group">按钮<`,
		`data-wb-theme-color="colors.primary" data-wb-theme-path="colors.primary"`,
		`name="typography.heading.weight"`,
		`<option value="600" selected>半粗</option>`,
		`<select name="button.py"`,
		`<option value="12px" selected>12px</option>`,

		`<select name="typography.heading.size"`,
		`<select name="typography.body.line"`,
		`<select name="surface.radius"`,
		`<select name="motion.duration"`,
		`<select name="button.borderStyle"`,

		`list="theme-dl-typography.heading.font"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("全局设置面板缺少 %q\n%s", want, body)
		}
	}
}

func TestGlobalPanelEmptyState(t *testing.T) {
	code, body := panelJSON(t, newGlobalRouter(t), "/workbench/global", `{"themeId":""}`)
	if code != http.StatusOK {
		t.Fatalf("状态码 %d", code)
	}
	if !strings.Contains(body, "复用内容按所在页面的主题显示") || strings.Contains(body, "wb-global-save") {
		t.Errorf("应输出空态提示，实际: %s", body)
	}
}
