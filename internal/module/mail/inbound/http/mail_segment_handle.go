package mailhttp

import (
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
	"strings"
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
func (h *Handle) MailSegmentsPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.PageQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	res, err := h.svc.ListSegmentsPage(ctx, "", mailservice.ListPageNumber(query.Page), mailSegmentsPageSize)
	if err != nil {
		return nil, err
	}
	return res, nil
}

// MailSegmentNewDrawer 渲染新建分群抽屉。
func (h *Handle) MailSegmentNewDrawer(c *web.Ctx) (any, error) {
	return &maildto.SegmentFormDrawerResp{}, nil
}

// MailSegmentEditDrawer 渲染编辑分群抽屉，保留条件原文。
func (h *Handle) MailSegmentEditDrawer(c *web.Ctx) (any, error) {
	c.SetHeader("Cache-Control", "no-store")
	query, err := binding.Query[maildto.RequiredIDQuery](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	seg, err := h.svc.GetSegment(ctx, query.ID)
	if err != nil {
		return nil, err
	}
	if seg == nil {
		return nil, mailenums.Err(mailenums.ErrSegmentNotFound)
	}
	return &maildto.SegmentFormDrawerResp{
		Segment: seg, ConditionText: string(seg.ConditionJSON),
	}, nil
}

// MailSegmentSave 保存分群。
func (h *Handle) MailSegmentSave(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.SegmentSaveForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	_, serr := h.svc.SaveSegment(ctx, &maildto.SaveSegmentReq{
		ID:            mailIDOfText(form.ID),
		Name:          form.Name,
		ConditionJSON: []byte(strings.TrimSpace(form.ConditionJSON)),
	})
	if serr != nil {
		return serr
	}

	return nil
}

// MailSegmentPreview 预览分群人数。
func (h *Handle) MailSegmentPreview(c *web.Ctx) (any, error) {
	form, err := binding.Form[maildto.SegmentPreviewForm](c)
	if err != nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	ctx := c.Request().Context()
	res, err := h.svc.PreviewSegment(ctx, &maildto.SegmentPreviewReq{
		ConditionJSON: []byte(strings.TrimSpace(form.ConditionJSON)),
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// MailSegmentDelete 删除分群。
func (h *Handle) MailSegmentDelete(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ctx := c.Request().Context()
	derr := h.svc.DeleteSegment(ctx, mailIDOfText(form.ID))
	if derr != nil {
		return derr
	}

	return nil
}

// MailSegmentsBulkDelete 批量删除分群。
func (h *Handle) MailSegmentsBulkDelete(c *web.Ctx) error {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[maildto.MailIDsForm](c)
	if err != nil {
		return mailInvalidParamErr()
	}

	ids, err := mailBatchIDs(form.IDs)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	_, err = h.svc.DeleteSegments(ctx, &maildto.DeleteIDsReq{IDs: ids})
	if err != nil {
		return err
	}

	return nil
}
