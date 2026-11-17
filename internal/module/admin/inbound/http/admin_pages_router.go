package adminhttp

import (
	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	pagecontract "go_wp/internal/module/page/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

const (
	AdministratorsPageTemplate = "admin/system/administrators"
	DepartmentsPageTemplate    = "admin/system/departments"
	DatarulesPageTemplate      = "admin/system/datarules"
	DataruleEditPageTemplate   = "admin/system/datarule_edit"
	MenusPageTemplate          = "admin/system/menus"
	RolesPageTemplate          = "admin/system/roles"
	PermissionsPageTemplate    = "admin/system/permissions"
	I18nPageTemplate           = "admin/system/i18n"
	LoginPageTemplate          = "admin/login"
)

// SetupAdminPages 把后台管理页挂到启动层交来的后台页面组上。
func SetupAdminPages(adminPages *gin.RouterGroup,
	admins admincontract.AdminService, roles admincontract.RoleService,
	perms admincontract.PermService, menus admincontract.MenuService,
	depts admincontract.DeptService, rules admincontract.RuleService,
	pages pagecontract.PageService, dict sysconfigcontract.DictReader) {
	if adminPages == nil {
		return
	}
	handle := NewAdminPagesHandle(admins, roles, perms, menus, depts, rules)

	adminPages.GET("/administrators",
		mw.PageAuthz("/api/admin/list"),
		view.Slot(AdministratorsPageTemplate, view.RenderPage),
		handle.AdministratorsPage)

	adminPages.POST("/administrators/create", builtin.CasbinMiddlewareForPath("/api/admin/create"), handle.AdministratorsCreate)

	adminPages.POST("/administrators/update", builtin.CasbinMiddlewareForPath("/api/admin/edit"), handle.AdministratorsUpdate)

	adminPages.POST("/administrators/delete", builtin.CasbinMiddlewareForPath("/api/admin/delete"), handle.AdministratorsDelete)

	adminPages.POST("/administrators/bulk-delete", builtin.CasbinMiddlewareForPath("/api/admin/delete"), handle.AdministratorsBulkDelete)

	adminPages.GET("/administrators/roles/drawer", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/admin/role/list"),
		handle.AdministratorRolesDrawer)

	adminPages.GET("/administrators/menus/drawer", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/admin/menu/list"),
		handle.AdministratorMenusDrawer)

	adminPages.GET("/roles",
		mw.PageAuthz("/api/role/list"),
		view.Slot(RolesPageTemplate, view.RenderPage),
		handle.RolesPage)

	adminPages.POST("/roles/create", builtin.CasbinMiddlewareForPath("/api/role/create"), handle.RolesCreate)

	adminPages.POST("/roles/update", builtin.CasbinMiddlewareForPath("/api/role/update"), handle.RolesUpdate)

	adminPages.POST("/roles/delete", builtin.CasbinMiddlewareForPath("/api/role/delete"), handle.RolesDelete)

	adminPages.POST("/roles/bulk-delete", builtin.CasbinMiddlewareForPath("/api/role/delete"), handle.RolesBulkDelete)

	adminPages.GET("/roles/permissions/drawer", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/role/menu/list"),
		handle.RolePermissionsDrawer)

	adminPages.GET("/menus",
		mw.PageAuthz("/api/menu/tree"),
		view.Slot(MenusPageTemplate, view.RenderPage),
		handle.MenusPage)

	adminPages.GET("/menus/edit", view.HTMLFragment, builtin.CasbinMiddlewareForPathAs("/api/menu/update", "POST"),
		handle.MenusEditFragment)

	adminPages.POST("/menus/create", builtin.CasbinMiddlewareForPath("/api/menu/create"), handle.MenusCreate)

	adminPages.POST("/menus/update", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/menu/update"), handle.MenusUpdate)

	adminPages.POST("/menus/delete", builtin.CasbinMiddlewareForPath("/api/menu/delete"), handle.MenusDelete)

	adminPages.POST("/menus/bulk-delete", builtin.CasbinMiddlewareForPath("/api/menu/delete"), handle.MenusBulkDelete)

	adminPages.GET("/permissions", mw.PageAuthz("/api/permission/list"),
		view.Slot(PermissionsPageTemplate, view.RenderPage), handle.PermissionsPage)

	adminPages.GET("/permissions/edit", view.HTMLFragment, builtin.CasbinMiddlewareForPathAs("/api/permission/update", "POST"),
		handle.PermissionsEditFragment)

	adminPages.POST("/permissions/create", builtin.CasbinMiddlewareForPath("/api/permission/create"), handle.PermissionsCreate)

	adminPages.POST("/permissions/update", view.HTMLFragment, builtin.CasbinMiddlewareForPath("/api/permission/update"), handle.PermissionsUpdate)

	adminPages.POST("/permissions/delete", builtin.CasbinMiddlewareForPath("/api/permission/delete"), handle.PermissionsDelete)

	adminPages.POST("/permissions/bulk-delete", builtin.CasbinMiddlewareForPath("/api/permission/delete"), handle.PermissionsBulkDelete)

	adminPages.GET("/departments",
		mw.PageAuthz("/api/dept/tree"),
		view.Slot(DepartmentsPageTemplate, view.RenderPage),
		handle.DepartmentsPage)

	adminPages.POST("/departments/create", builtin.CasbinMiddlewareForPath("/api/dept/create"), handle.DepartmentsCreate)

	adminPages.POST("/departments/update", builtin.CasbinMiddlewareForPath("/api/dept/update"), handle.DepartmentsUpdate)

	adminPages.POST("/departments/delete", builtin.CasbinMiddlewareForPath("/api/dept/delete"), handle.DepartmentsDelete)

	adminPages.POST("/departments/bulk-delete", builtin.CasbinMiddlewareForPath("/api/dept/delete"), handle.DepartmentsBulkDelete)

	adminPages.GET("/datarules",
		mw.PageAuthz("/api/datarule/list"),
		view.Slot(DatarulesPageTemplate, view.RenderPage),
		handle.DatarulesPage)

	adminPages.GET("/datarules/edit", mw.PageAuthz("/api/datarule/detail"),
		view.Slot(DataruleEditPageTemplate, view.RenderPage), handle.DatarulesEditPage)

	adminPages.POST("/datarules/create", builtin.CasbinMiddlewareForPath("/api/datarule/create"), handle.DatarulesCreate)

	adminPages.POST("/datarules/update", builtin.CasbinMiddlewareForPath("/api/datarule/update"), handle.DatarulesUpdate)

	adminPages.POST("/datarules/delete", builtin.CasbinMiddlewareForPath("/api/datarule/delete"), handle.DatarulesDelete)

	adminPages.POST("/datarules/bulk-delete", builtin.CasbinMiddlewareForPath("/api/datarule/delete"), handle.DatarulesBulkDelete)

	i18nPages := adminI18nHandle()

	if dict != nil {
		i18nPages.SetDictReader(dict)
	}

	i18nPages.SetPageMarker(pages)

	adminPages.GET("/i18n", view.HTMLPage, mw.PageAuthz("/api/i18n/list"),
		view.Slot(I18nPageTemplate, view.RenderPage), i18nPages.I18nEntriesPage)

	adminPages.GET("/i18n/edit", view.HTMLFragment, builtin.CasbinMiddlewareForPathAs("/api/i18n/save", "POST"),
		i18nPages.I18nEntryEditFragment)

	// 语言切换只改语言 cookie 并回到原页：它不读业务数据，但仍是后台入口，
	// 鉴权对象取后台管理员的列表操作（浏览器只需已登录后台）。
	adminPages.GET("/lang", mw.PageAuthz("/api/admin/list"), AdminLangSwitch)

}

func SetupAdminShellPages(router *gin.Engine) {
	if router == nil {
		return
	}
	router.GET("/admin/login", view.Slot(LoginPageTemplate, view.RenderPage), AdminLoginPage)
}
