package producthttp

import (
	"github.com/gin-gonic/gin"

	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

const (
	ProductPublishRecordPageTemplate = "admin/product/product_publish_records.html"
	publishAttemptRowsTemplate       = "admin/product/components/publish_attempt_rows.html"
)

// ProductPublishRecordPage 渲染商品发布记录页。
func (h *ProductPageHandle) ProductPublishRecordPage(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.ProductPublishRecordPageReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	scope, err := h.products.ResolveCatalogScope(c.Request.Context(), req.ProjectID)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	req.ProjectID = scope.ProjectID
	result, err := h.reader.QueryPublishRecords(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	pageview.RenderPage(c, ProductPublishRecordPageTemplate, pageview.Objects(pageview.Object("Scope", scope), pageview.Object("Query", req), pageview.Object("Records", result)))
}

// publishAttemptHandle 是发布历史片段控制器。
type publishAttemptHandle struct {
	reader productcontract.ProductPageReader
}

// ProductPublishAttempts 渲染发布历史片段。
func (h *publishAttemptHandle) ProductPublishAttempts(c *gin.Context) {
	req, err := binding.ParseQuery[productdto.PublishAttemptListReq](c)
	if err != nil {
		pageview.FailParam(c, "product")
		return
	}
	res, err := h.reader.ProductPublishAttempts(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, productErrScene, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	pageview.RenderFragment(c, publishAttemptRowsTemplate, pageview.Objects(pageview.Object("Attempts", res), pageview.Object("ProjectID", req.ProjectID), pageview.Object("ProductID", req.ProductID), pageview.Object("NextPage", req.Page+1)))
}
