package commenthttp

import (
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"

	commentcontract "go_wp/internal/module/comment/contract"
	mw "go_wp/pkg/middleware"
)

const CommentsPageTemplate = "admin/comment/comments.html"

func SetupCommentPages(pages *gin.RouterGroup, svc commentcontract.CommentService,
	projects commentProjectLister) {
	if pages == nil {
		return
	}
	pageHandle := NewCommentPageHandle(svc, projects)
	pages.GET("/comments",
		mw.PageAuthz("/api/comment/list"),
		pageview.Slot(CommentsPageTemplate, pageview.RenderPage),
		pageHandle.CommentsPage)

}
