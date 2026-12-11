package mailhttp

import (
	"net/http"
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	// SegmentsPageTemplate 是分群管理页。
	SegmentsPageTemplate = "admin/mail/mail_segments.html"
	// mailSegmentsPageSize 是分群列表每页条数。
	mailSegmentsPageSize = 50
	// SegmentFormDrawerTemplate 是分群新建 / 编辑抽屉片段。
	SegmentFormDrawerTemplate = "admin/mail/drawers/mail_segment_form.html"
)

// MailSegmentsPage 渲染分群管理页（列表 + 条件构建器入口）。
func (h *Handle) MailSegmentsPage(c *web.Ctx) {
	lq, err := binding.ParseQuery[maildto.PageQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	res, serr := h.svc.ListSegmentsPage(c.Request().Context(), "", mailPageNumber(lq.Page), mailSegmentsPageSize)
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

// MailSegmentNewDrawer 渲染新建分群抽屉。
func (h *Handle) MailSegmentNewDrawer(c *web.Ctx) {
	pageview.RenderFragment(c, SegmentFormDrawerTemplate, &maildto.SegmentFormDrawerResp{})
}

// MailSegmentEditDrawer 渲染编辑分群抽屉（条件 JSON 原样回填到构建器与文本域）。
func (h *Handle) MailSegmentEditDrawer(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	view, serr := h.segmentDrawerView(c)
	if serr != nil {
		pageview.FailScene(c, mailErrScene, serr)
		return
	}
	pageview.RenderFragment(c, SegmentFormDrawerTemplate, view)
}

// segmentDrawerView 取编辑抽屉的数据：抽屉由 hx-get 打开，id 在查询串里
// （MailIDForm 只有 form tag，这里直接读查询参数）。
func (h *Handle) segmentDrawerView(c *web.Ctx) (*maildto.SegmentFormDrawerResp, error) {
	id := mailIDOfText(c.QueryValue("id"))
	if id == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	seg, err := h.svc.GetSegment(c.Request().Context(), id)
	if err != nil {
		return nil, err
	}
	if seg == nil {
		return nil, mailenums.Err(mailenums.ErrSegmentNotFound)
	}
	return &maildto.SegmentFormDrawerResp{Segment: seg, ConditionText: string(seg.ConditionJSON)}, nil
}

// MailSegmentSave 保存分群（HTML 片段出口）。
func (h *Handle) MailSegmentSave(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.SegmentSaveForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if _, serr := h.svc.SaveSegment(c.Request().Context(), &maildto.SaveSegmentReq{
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
func (h *Handle) MailSegmentPreview(c *web.Ctx) {
	form, err := binding.ParseForm[maildto.SegmentPreviewForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	res, serr := h.svc.PreviewSegment(c.Request().Context(), &maildto.SegmentPreviewReq{
		ConditionJSON: []byte(strings.TrimSpace(form.ConditionJSON)),
	})
	if serr != nil {
		pageview.FailScene(c, mailErrScene, serr)
		return
	}
	pageview.RenderFragment(c, "admin/mail/components/mail_segment_preview.html", map[string]any{"Total": res.Total})
}

// MailSegmentDelete 删除分群（HTML 片段出口）。
func (h *Handle) MailSegmentDelete(c *web.Ctx) {
	form, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if derr := h.svc.DeleteSegment(c.Request().Context(), mailIDOfText(form.ID)); derr != nil {
		pageview.FailScene(c, mailErrScene, derr)
		return
	}
	pageview.Success(c)
}

// MailSegmentsBulkDelete 批量删除分群（HTML 片段出口）。
func (h *Handle) MailSegmentsBulkDelete(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[maildto.MailIDsForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	ids, ok := mailBatchIDsOrFail(c, form.IDs)
	if !ok {
		return
	}
	if _, err := h.svc.DeleteSegments(c.Request().Context(), &maildto.DeleteIDsReq{IDs: ids}); err != nil {
		pageview.FailScene(c, mailErrScene, err)
		return
	}
	pageview.Success(c)
}
