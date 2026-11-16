package membershiphttp

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipmodel "go_wp/internal/module/membership/model"
	membershipservice "go_wp/internal/module/membership/service"
	projectcontract "go_wp/internal/module/project/contract"
	mw "go_wp/pkg/middleware"
	pageview "go_wp/pkg/view"
)

func SetupMembershipRoutes(rg *mw.RouteGroup, pages *gin.RouterGroup, db *gorm.DB,
	projects projectcontract.ProjectService) membershipcontract.MembershipService {
	svc := membershipservice.NewService(membershipmodel.NewModel(db), projects)
	handle := NewHandle(svc)

	g := rg.Group("/membership")

	g.GET("/tier/list", handle.ListTiers)
	g.GET("/tier/get", handle.GetTier)
	g.POST("/tier/create", pageview.HTMLFragment, handle.CreateTier)
	g.POST("/tier/update", pageview.HTMLFragment, handle.UpdateTier)
	g.POST("/tier/delete", pageview.HTMLFragment, handle.DeleteTier)
	g.POST("/entitlement/save", pageview.HTMLFragment, handle.SaveEntitlements)

	g.GET("/assign/list", handle.ListAssignments)
	g.POST("/assign/set", pageview.HTMLFragment, handle.AssignSet)
	g.POST("/assign/unlock", pageview.HTMLFragment, handle.AssignUnlock)

	g.GET("/resolve", handle.Resolve)

	g.POST("/recalc", pageview.HTMLFragment, handle.Recalc)

	SetupMembershipPages(rg.Registry(), pages, svc, projects)

	return svc
}
