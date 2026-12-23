package workbenchhttp

import (
	"net/http"
	"strings"

	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

// ArticleSearch 是检查器「指定文章」选择器的搜索端点。
//
// 编辑器发 JSON（editor-app/host.js 的 searchArticles），所以只读 body。
// 返回的是事实而不是成品界面串：id / 标题 / slug / 更新时间，顺序按最近更新在前；
// 选中顺序归选择器自己维护（顺序就是展示顺序）。
func (h *Handle) ArticleSearch(c *web.Ctx) {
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
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		pageview.FailParam(c, workbenchErrScene)
		return
	}
	items, err := h.svc.ArticleSearchItems(c.Request().Context(), projectID, req.Q, req.IDs, req.Limit)
	if err != nil {
		// 失败交统一出口：状态码由错误事实决定，不在这里自选。
		pageview.FailScene(c, workbenchErrScene, err)
		return
	}
	response.Success(c, items)
}
