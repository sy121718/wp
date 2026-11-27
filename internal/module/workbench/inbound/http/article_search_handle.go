package workbenchhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
)

// ArticleSearch 是检查器「指定文章」选择器的搜索端点。
//
// 编辑器发 JSON（editor-app/host.js 的 searchArticles），所以只读 body。
// 返回的是事实而不是成品界面串：id / 标题 / slug / 更新时间，顺序按最近更新在前；
// 选中顺序归选择器自己维护（顺序就是展示顺序）。
func (h *Handle) ArticleSearch(c *gin.Context) {
	if h == nil || h.svc == nil || !h.svc.ArticlesReady() {
		// 读口没接上属于装配缺失：明确 503，不回空列表让作者以为库里没文章。
		pageview.FailStatus(c, http.StatusServiceUnavailable, workbenchErrScene, facing.New(response.InternalKey))
		return
	}
	req, err := binding.ParseJSON[workbenchdto.ArticleSearchReq](c)
	if err != nil {
		pageview.FailParam(c, workbenchErrScene)
		return
	}
	options, err := h.svc.ArticleOptions(c.Request.Context(), req.Q, req.IDs, req.Limit)
	if err != nil {
		logger.Scene(workbenchErrScene).With("user_id", builtin.CurrentUserID(c)).
			Error(err, "检查器文章搜索失败")
		// 失败交统一出口：状态码由错误事实决定，不在这里自选。
		pageview.FailScene(c, workbenchErrScene, err)
		return
	}
	items := make([]workbenchdto.ArticleSearchItem, 0, len(options))
	for _, option := range options {
		if option == nil {
			continue
		}
		items = append(items, workbenchdto.ArticleSearchItem{
			ID: option.ID, Title: option.Title, Slug: option.Slug,
			UpdatedAt: utils.NewJSONTime(option.UpdatedAt),
		})
	}
	response.Success(c, items)
}
