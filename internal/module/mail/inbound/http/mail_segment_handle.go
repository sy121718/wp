package mailhttp

import (
	mailservice "go_wp/internal/module/mail/service"
	"net/http"
	"strings"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"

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
func (h *Handle) MailSegmentsPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.PageQuery](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ListSegmentsPage(c.Request().Context(), "", mailservice.ListPageNumber(query.Page), mailSegmentsPageSize)
	if err != nil {
		return nil, err
	}
	return c.View(SegmentsPageTemplate, res), nil
}

// MailSegmentNewDrawer 渲染新建分群抽屉。
func (h *Handle) MailSegmentNewDrawer(c *web.Ctx) (web.Result, error) {
	return c.Fragment(SegmentFormDrawerTemplate, &maildto.SegmentFormDrawerResp{}), nil
}

// MailSegmentEditDrawer 渲染编辑分群抽屉，保留条件原文。
func (h *Handle) MailSegmentEditDrawer(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	query, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	seg, err := h.svc.GetSegment(c.Request().Context(), query.ID)
	if err != nil {
		return nil, err
	}
	if seg == nil {
		return nil, mailenums.Err(mailenums.ErrSegmentNotFound)
	}
	return c.Fragment(SegmentFormDrawerTemplate, &maildto.SegmentFormDrawerResp{
		Segment: seg, ConditionText: string(seg.ConditionJSON),
	}), nil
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

// MailSegmentPreview 预览分群人数。
func (h *Handle) MailSegmentPreview(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[maildto.SegmentPreviewForm](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	res, err := h.svc.PreviewSegment(c.Request().Context(), &maildto.SegmentPreviewReq{
		ConditionJSON: []byte(strings.TrimSpace(form.ConditionJSON)),
	})
	if err != nil {
		return nil, err
	}
	return c.Fragment("admin/mail/components/mail_segment_preview.html", res), nil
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
