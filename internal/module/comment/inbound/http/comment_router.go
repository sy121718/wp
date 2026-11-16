package commenthttp

import (
	commentcontract "go_wp/internal/module/comment/contract"
	commentmcp "go_wp/internal/module/comment/inbound/mcp"
	commentmodel "go_wp/internal/module/comment/model"
	commentservice "go_wp/internal/module/comment/service"
	contentcontract "go_wp/internal/module/content/contract"
	productcontract "go_wp/internal/module/product/contract"
	productenums "go_wp/internal/module/product/enums"
	projectcontract "go_wp/internal/module/project/contract"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/wiring"
)

func init() {
	wiring.Register[commentcontract.CommentService](commentcontract.CapCommentService, SetupCommentRoutes)
}

// SetupCommentRoutes 是评论模块唯一入口：取依赖、构造服务、挂路由与 MCP 工具、交出能力。
func SetupCommentRoutes(caps *wiring.Caps) commentcontract.CommentService {
	rg := wiring.AuthorizedAPI(caps)
	if rg == nil {
		return nil
	}
	projects := wiring.Must[projectcontract.ProjectService](caps, projectcontract.CapProjectService)

	var svc commentcontract.CommentService = commentservice.NewService(commentmodel.NewModel(wiring.DB(caps)), commentEntityTypes())
	handle := NewHandle(svc)

	g := rg.Group("/comment")

	g.GET("/list", handle.AdminList)

	g.POST("/review", pageview.HTMLFragment, handle.Review)

	SetupCommentPages(rg.Registry(), wiring.AdminPages(caps), svc, projects)

	if queryTools, err := commentmcp.QueryTools(svc); err != nil {
		panic(err)
	} else if err := wiring.Tools(caps).RegisterAll(queryTools...); err != nil {
		panic(err)
	}

	writer, ok := svc.(commentcontract.ReviewWriter)
	if !ok {
		panic("comment: 服务未实现 ReviewWriter（装配期接线错误）")
	}
	if writeTools, err := commentmcp.WriteTools(writer); err != nil {
		panic(err)
	} else if err := wiring.Tools(caps).RegisterAll(writeTools...); err != nil {
		panic(err)
	}

	// 商品评论的差异化规则（「买过才算」）由商品模块提供：原装配是缺失即降级
	// （所有提交一律进审核队列），因此按可选能力接线。
	wiring.Opt[commentcontract.EntityPolicy](caps, productcontract.CapProductService,
		"商品评论差异化规则（买过才算）", func(policy commentcontract.EntityPolicy) error {
			if setter, ok := svc.(interface {
				SetEntityPolicy(commentcontract.EntityPolicy)
			}); ok {
				setter.SetEntityPolicy(policy)
			}
			return nil
		})

	caps.Provide(commentcontract.CapCommentService, svc)
	return svc
}

// commentEntityTypes 声明评论可挂载的实体类型：文案 key 与兜底串在此固定，
// 由模板取词。内容与商品两个模块的实体类型常量是唯一事实源。
func commentEntityTypes() []commentcontract.EntityType {
	return []commentcontract.EntityType{
		{
			Type:  contentcontract.EntityTypeArticle,
			Label: commentcontract.LabelPair{Key: contentArticleLabelKey, Fallback: "文章"},
		},
		{
			Type:  productcontract.EntityTypeProduct,
			Label: commentcontract.LabelPair{Key: productenums.ProductTranslationsEntityTypeProduct, Fallback: "商品"},
		},
	}
}

const contentArticleLabelKey = "admin.article.list.heading"
