package workbenchhttp

import (
	"net/http"

	"github.com/gin-gonic/gin"

	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// ProductSearch 是检查器「指定商品」绑定与模板预览切换器的商品搜索端点。
func (h *Handle) ProductSearch(c *gin.Context) {
	if h == nil || h.svc == nil || !h.svc.ProductsReady() {
		pageview.FailStatus(c, http.StatusServiceUnavailable, workbenchErrScene, facing.New(response.InternalKey))
		return
	}
	req, err := binding.ParseJSON[workbenchdto.ProductSearchReq](c)
	if err != nil {
		pageview.FailParam(c, workbenchErrScene)
		return
	}
	items, err := h.svc.ProductSearchItems(c.Request.Context(), req.ProjectID, req.Q, req.IDs, req.Limit)
	if err != nil {
		pageview.FailScene(c, workbenchErrScene, err)
		return
	}
	response.Success(c, items)
}
