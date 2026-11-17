package navigationhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	blockcontract "go_wp/internal/module/block/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

const NavigationEditFormTemplate = "admin/navigation/navigation_edit_form"

const NavigationPanelCreatedTemplate = "admin/navigation/panel_created"

const NavigationsPageTemplate = "admin/navigation/navigations"

const NavigationTranslationsTemplate = "admin/navigation/navigation_translations.html"

// SetupNavigationPages 挂导航后台页面组：导航服务、工程与面板块端口都由启动层构造后传入。
func SetupNavigationPages(reg *mw.Registry, adminPages *gin.RouterGroup,
	navigations navigationcontract.NavigationService,
	projects projectcontract.ProjectService,
	blocks blockcontract.BlockService) {
	if adminPages == nil {
		return
	}
	h := NewNavigationPageHandle(navigations, projects, blocks)
	adminPages.GET("/navigations",
		mw.PageAuthz("/api/navigation/list"),
		pageview.Slot(NavigationsPageTemplate, pageview.RenderPage),
		h.NavigationsPage)

	adminPages.GET("/navigations/edit",
		builtin.CasbinMiddlewareForPathAs("/api/navigation/update", http.MethodPost),
		pageview.Slot(NavigationEditFormTemplate, pageview.RenderBare),
		h.NavigationEditFragment)

	// 这三个是抽屉内的局部写：失败只进宿主声明的错误区（HTML 片段），
	// 不整页跳转、不返回 JSON，状态码保留真实语义。
	adminPages.POST("/navigations/panel",
		builtin.CasbinMiddlewareForPath("/api/navigation/update"), pageview.HTMLFragment, h.PanelSet)

	adminPages.POST("/navigations/panel/create",
		builtin.CasbinMiddlewareForPath("/api/block/create"), pageview.HTMLFragment, h.PanelCreate)

	adminPages.POST("/navigations/update",
		builtin.CasbinMiddlewareForPath("/api/navigation/update"), pageview.HTMLFragment, h.NavigationUpdate)

	writer, _ := i18n.NewContentWriterDefault()
	translations := NewNavigationTranslationHandle(navigations, projects, writer)

	adminPages.GET("/navigations/translations",
		mw.PageAuthz("/api/navigation/list"),
		pageview.Slot(NavigationTranslationsTemplate, pageview.RenderPage),
		translations.NavigationTranslations)

}
