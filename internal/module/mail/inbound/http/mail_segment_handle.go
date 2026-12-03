package mailhttp

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
)

const (
	// SegmentsPageTemplate 是分群管理页。
	SegmentsPageTemplate = "admin/mail/mail_segments.html"
	// mailSegmentsPageSize 是分群列表每页条数。
	mailSegmentsPageSize = 50
)

// MailSegmentsPage 渲染分群管理页（列表 + 条件构建器入口）。
func (h *mailPageHandle) MailSegmentsPage(c *gin.Context) {
	lq, err := binding.ParseQuery[maildto.PageQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	res, serr := h.mail.ListSegmentsPage(c.Request.Context(), "", mailPageNumber(lq.Page), mailSegmentsPageSize)
	if serr != nil {
		pageview.RenderPage(c, SegmentsPageTemplate, &maildto.SegmentsPageResp{Err: mailErrMsg(c, serr), Segments: []any{}})
		return
	}
	pageview.RenderPage(c, SegmentsPageTemplate, segmentsPageView(res))
}

// segmentsPageView 装配分群列表页数据（行 + 分页事实）。
func segmentsPageView(res *maildto.SegmentListResp) *maildto.SegmentsPageResp {
	view := &maildto.SegmentsPageResp{Segments: utils.AnySlice(res.Items), Page: res.Page}
	view.Pagination = pagination.Page{
		Total: res.Total, Page: res.Page, Limit: mailSegmentsPageSize, Base: "/admin/mail/segments",
	}
	return view
}

// MailSegmentSave 保存分群（HTML 片段出口）。
func (h *mailPageHandle) MailSegmentSave(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.SegmentSaveForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if _, serr := h.mail.SaveSegment(c.Request.Context(), &maildto.SaveSegmentReq{
		ID:            mailIDOfText(form.ID),
		Name:          form.Name,
		ConditionJSON: []byte(strings.TrimSpace(form.ConditionJSON)),
	}); serr != nil {
		pageview.FailScene(c, mailErrScene, serr)
		return
	}
	pageview.Success(c)
}

// MailSegmentPreview 预览分群人数（HTMX 局部请求）。
func (h *mailPageHandle) MailSegmentPreview(c *gin.Context) {
	form, err := binding.ParseForm[maildto.SegmentPreviewForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	res, serr := h.mail.PreviewSegment(c.Request.Context(), &maildto.SegmentPreviewReq{
		ConditionJSON: []byte(strings.TrimSpace(form.ConditionJSON)),
	})
	if serr != nil {
		pageview.FailScene(c, mailErrScene, serr)
		return
	}
	pageview.RenderFragment(c, "admin/mail/components/mail_segment_preview.html", map[string]any{"Total": res.Total})
}

// MailSegmentDelete 删除分群（HTML 片段出口）。
func (h *mailPageHandle) MailSegmentDelete(c *gin.Context) {
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if derr := h.mail.DeleteSegment(c.Request.Context(), mailIDOfText(form.ID)); derr != nil {
		pageview.FailScene(c, mailErrScene, derr)
		return
	}
	pageview.Success(c)
}
