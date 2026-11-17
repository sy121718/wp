package contenthttp

import (
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

type ContentPublicHandle struct {
	svc contentcontract.PublicSearchReader
}

func NewContentPublicHandle(svc contentcontract.PublicSearchReader) *ContentPublicHandle {
	return &ContentPublicHandle{svc: svc}
}
func (h *ContentPublicHandle) Search(c *gin.Context) {
	req, err := binding.ParseQuery[contentdto.PublicSearchReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	data, err := h.svc.PublicSearch(c.Request.Context(), req)
	if err != nil {
		pageview.FailScene(c, "content", err)
		return
	}
	response.Success(c, data)
}
