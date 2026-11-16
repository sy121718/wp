package adminhttp

import (
	"time"

	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	admincontract "go_wp/internal/module/admin/contract"
	adminservice "go_wp/internal/module/admin/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"
)

const (
	loginRateLimit  = 10
	loginRateWindow = time.Minute
)

func SetupAdminRoutes(rg *mw.RouteGroup, db *gorm.DB) admincontract.AuthzContextService {
	if rg == nil {
		return nil
	}

	svc := adminservice.NewService(db)
	handle := NewHandle(svc)

	bootstrapDataRule(svc, db)

	admin := rg.Group("/admin")

	admin.POST("/login",
		builtin.RequestRateLimitMiddleware(loginRateLimit, loginRateWindow),
		handle.AdminLogin)

	auth := admin.Group("").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.DataRuleContextMiddleware(),
	)
	{
		auth.POST("/logout", handle.AdminLogout)
		auth.GET("/profile", handle.AdminProfile)
	}

	authorized := admin.Group("").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
		builtin.DataRuleContextMiddleware(),
	)
	{
		authorized.GET("/list", handle.AdminList)
		authorized.GET("/detail", handle.AdminDetail)
		authorized.POST("/create", handle.AdminCreate)
		authorized.POST("/edit", handle.AdminEdit)
		authorized.POST("/delete", handle.AdminDelete)
		authorized.GET("/role/list", handle.AdminRoleList)
		authorized.POST("/role/save", view.HTMLFragment, handle.AdminRoleSave)
		authorized.GET("/menu/list", handle.AdminMenuList)
		authorized.POST("/menu/save", view.HTMLFragment, handle.AdminMenuSave)
	}

	role := rg.Group("/role").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		role.GET("/list", handle.RoleList)
		role.GET("/detail", handle.RoleDetail)
		role.POST("/create", handle.RoleCreate)
		role.POST("/update", handle.RoleUpdate)
		role.POST("/delete", handle.RoleDelete)
		role.GET("/menu/list", handle.RoleMenuList)
		role.POST("/menu/save", view.HTMLFragment, handle.RoleMenuSave)
		role.GET("/user/list", handle.RoleUserList)
		role.POST("/user/save", handle.RoleUserSave)
	}

	perm := rg.Group("/permission").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		perm.GET("/list", handle.PermList)
		perm.GET("/detail", handle.PermDetail)
		perm.GET("/options", handle.PermOptions)
		perm.POST("/create", handle.PermCreate)
		perm.POST("/update", handle.PermUpdate)
		perm.POST("/delete", handle.PermDelete)
	}

	menu := rg.Group("/menu").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		menu.GET("/tree", handle.MenuTree)
		menu.GET("/detail", handle.MenuDetail)
		menu.POST("/create", handle.MenuCreate)
		menu.POST("/update", handle.MenuUpdate)
		menu.POST("/delete", handle.MenuDelete)
	}

	dept := rg.Group("/dept").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		dept.GET("/tree", handle.DeptTree)
		dept.GET("/detail", handle.DeptDetail)
		dept.POST("/create", handle.DeptCreate)
		dept.POST("/update", handle.DeptUpdate)
		dept.POST("/delete", handle.DeptDelete)
		dept.GET("/user/list", handle.DeptUserList)
		dept.POST("/user/save", handle.DeptUserSave)
	}

	datarule := rg.Group("/datarule").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		datarule.GET("/list", handle.RuleList)
		datarule.GET("/detail", handle.RuleDetail)
		datarule.POST("/create", handle.RuleCreate)
		datarule.POST("/update", handle.RuleUpdate)
		datarule.POST("/delete", handle.RuleDelete)
		datarule.GET("/schema/list", handle.RuleSchemaList)
		datarule.GET("/schema/detail", handle.RuleSchemaDetail)
		datarule.GET("/assignment/list", handle.RuleAssignmentList)
		datarule.POST("/assignment/save", handle.RuleAssignmentSave)
	}

	i18nAPI := rg.Group("/i18n").Use(
		builtin.SessionAuthMiddleware(),
		builtin.CSRFMiddleware(),
		builtin.CasbinMiddleware(),
	)
	{
		i18nAPI.POST("/save", view.HTMLFragment, adminI18nHandle().I18nEntryWrite)
	}

	return svc
}
