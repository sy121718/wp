package commenthttp

import (
	"time"

	commentcontract "go_wp/internal/module/comment/contract"
	commentmcp "go_wp/internal/module/comment/inbound/mcp"
	commentservice "go_wp/internal/module/comment/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
)

// setupCommentRoutes 建 Handle 并注册路由：服务由启动层构造后传入。
//
// 实体类型表、商品侧差异化规则、MCP 工具都由启动层显式交给 service / 工具注册处。
// 它只由 CommentModule.Setup 调用。
func setupCommentRoutes(api *web.Router, adminPages *web.Router,
	svc commentcontract.CommentService, projects commentProjectLister,
	lookup commentcontract.EntityLookup) {
	if api == nil {
		return
	}
	handle := NewHandle(svc, projects, lookup)

	g := api.Group("/comment")

	g.GET("/list", handle.AdminList)

	g.Fragment().POST("/review", handle.Review)

	if adminPages != nil {
		adminPages.GET("/comments",
			mw.PageAuthz("/api/comment/list"),
			handle.CommentsPage).Name("admin.comment.comments")
	}
}

// CommentDeps 是 comment 模块构造与挂载所需的依赖。
type CommentDeps struct {
	Projects projectcontract.ProjectReader
	Platform *platform.Platform

	EntityTypes      []commentcontract.EntityType
	Policy           commentcontract.EntityPolicy
	PublicMiddleware []web.Middleware

	// EntityLookup 把评论对象关键词解析成实体 id；组合根用内容 / 商品的只读检索接。
	EntityLookup commentcontract.EntityLookup

	// Pepper 是评论来源 IP 哈希盐（app.secret，与站点表单/analytics 同口径）。
	Pepper string
}

// CommentModule 是 comment 模块的装配结果。
type CommentModule struct {
	Service *commentservice.Service

	platform         *platform.Platform
	projects         projectcontract.ProjectReader
	publicMiddleware []web.Middleware
	lookup           commentcontract.EntityLookup
	pepper           string
}

// NewCommentModule 构造 comment 服务。
func NewCommentModule(d CommentDeps) *CommentModule {
	return &CommentModule{
		Service:  commentservice.NewService(d.Platform.DB, d.EntityTypes, d.Policy),
		platform: d.Platform, projects: d.Projects,
		publicMiddleware: d.PublicMiddleware,
		lookup:           d.EntityLookup,
		pepper:           d.Pepper,
	}
}

// Setup 挂载 comment 的 API 与后台页面。
func (m *CommentModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	p := m.platform
	setupCommentRoutes(p.API, p.AdminPages, m.Service, m.projects, m.lookup)
	if p.Router != nil {
		handle := NewHandle(m.Service, m.projects, m.lookup)
		handle.pepper = m.pepper
		pubRead := p.Router.Group("/api/site/comments")
		pubRead.GET("", handle.PublicList)
		pubWrite := p.Router.Group("/api/site/comments", m.publicMiddleware...)
		pubWrite.POST("", mw.RequestRateLimitMiddleware(10, time.Minute), handle.PublicSubmit)
	}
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
