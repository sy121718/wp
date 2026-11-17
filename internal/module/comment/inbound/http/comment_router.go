package commenthttp

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	commentcontract "go_wp/internal/module/comment/contract"
	commentmcp "go_wp/internal/module/comment/inbound/mcp"
	commentservice "go_wp/internal/module/comment/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	pageview "go_wp/pkg/view"
)

// setupCommentRoutes 建 Handle 并注册路由：服务由启动层构造后传入。
//
// 实体类型表、商品侧差异化规则、MCP 工具都由启动层显式交给 service / 工具注册处。
// 它只由 CommentModule.Setup 调用。
func setupCommentRoutes(api *mw.RouteGroup, adminPages *gin.RouterGroup,
	svc commentcontract.CommentService, projects commentProjectLister) {
	if api == nil {
		return
	}
	handle := NewHandle(svc)

	g := api.Group("/comment")

	g.GET("/list", handle.AdminList)

	g.POST("/review", pageview.HTMLFragment, handle.Review)

	if adminPages != nil {
		pageHandle := NewCommentPageHandle(svc, projects)
		adminPages.GET("/comments",
			mw.PageAuthz("/api/comment/list"),
			pageHandle.CommentsPage)
	}
}

// CommentConfig 是 comment 模块构造自身所需的依赖。
type CommentConfig struct {
	DB *gorm.DB

	EntityTypes []commentcontract.EntityType
	Policy      commentcontract.EntityPolicy
}

// CommentModule 是 comment 模块的装配结果。
type CommentModule struct {
	Service *commentservice.Service
}

// NewCommentModule 构造 comment 服务。
func NewCommentModule(c CommentConfig) *CommentModule {
	return &CommentModule{Service: commentservice.NewService(c.DB, c.EntityTypes, c.Policy)}
}

// Setup 挂载 comment 的 API 与后台页面。
func (m *CommentModule) Setup(p *platform.Platform, projects projectcontract.ProjectService) {
	setupCommentRoutes(p.API, p.AdminPages, m.Service, projects)
	if p.Tools != nil {
		if err := m.RegisterTools(p.Tools); err != nil {
			panic("comment 工具注册失败: " + err.Error())
		}
	}
}

// RegisterTools 把 comment 的 MCP 工具注册到应用工具表。
func (m *CommentModule) RegisterTools(reg *mcp.Registry) error {
	return commentmcp.RegisterCommentTools(reg, m.Service)
}
