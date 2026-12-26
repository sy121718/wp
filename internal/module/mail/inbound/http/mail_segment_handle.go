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
	// mailSegmentsPageSize 是分群列表每页条数。
	mailSegmentsPageSize = 50
)

// MailSegmentsPage 渲染分群管理页（列表 + 条件构建器入口）。
func (h *Handle) MailSegmentsPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.PageQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListSegmentsPage(c.Context(), "", mailservice.ListPageNumber(query.Page), mailSegmentsPageSize)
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
	seg, err := h.svc.GetSegment(c.Context(), query.ID)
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
	form, err := binding.Form[maildto.SegmentSaveForm](c)
	if err != nil {
		return err
	}

	_, serr := h.svc.SaveSegment(c.Context(), &maildto.SaveSegmentReq{
		ID:            mailIDOfText(form.ID),
		Name:          form.Name,
		ConditionJSON: []byte(strings.TrimSpace(form.ConditionJSON)),
	})
	return serr
}

// MailSegmentPreview 预览分群人数。
func (h *Handle) MailSegmentPreview(c *web.Ctx) (any, error) {
	form, err := binding.Form[maildto.SegmentPreviewForm](c)
	if err != nil {
		return nil, err
	}
	return h.svc.PreviewSegment(c.Context(), &maildto.SegmentPreviewReq{
		ConditionJSON: []byte(strings.TrimSpace(form.ConditionJSON)),
	})
}

// MailSegmentDelete 删除分群。
func (h *Handle) MailSegmentDelete(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDForm](c)
	if err != nil {
		return err
	}

	return h.svc.DeleteSegment(c.Context(), mailIDOfText(form.ID))
}

// MailSegmentsBulkDelete 批量删除分群。
func (h *Handle) MailSegmentsBulkDelete(c *web.Ctx) error {
	form, err := binding.Form[maildto.MailIDsForm](c)
	if err != nil {
		return err
	}

	ids, err := mailservice.NormalizeBatchIDs(form.IDs)
	if err != nil {
		return err
	}

	_, err = h.svc.DeleteSegments(c.Context(), &maildto.DeleteIDsReq{IDs: ids})
	return err
}
