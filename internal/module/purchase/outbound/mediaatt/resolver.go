package mediaatt

import (
	"context"
	"errors"

	mediacontract "go_wp/internal/module/media/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
)

type Resolver struct {
	svc mediacontract.MediaService
}

var _ purchasecontract.AttachmentResolver = (*Resolver)(nil)

func New(svc mediacontract.MediaService) *Resolver { return &Resolver{svc: svc} }

func (r *Resolver) ResolveAttachment(ctx context.Context, projectID string, id int64) (*purchasecontract.AttachmentBrief, error) {
	if r == nil || r.svc == nil || id <= 0 {
		return nil, errors.New("attachment not found")
	}
	rows, err := r.ResolveAttachments(ctx, projectID, []int64{id})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0] == nil {
		return nil, errors.New("attachment not found")
	}
	return rows[0], nil
}

// ResolveAttachments 一次性批量查询采购凭证附件，消除循环逐条调 media.Detail。
func (r *Resolver) ResolveAttachments(ctx context.Context, _ string, ids []int64) ([]*purchasecontract.AttachmentBrief, error) {
	if r == nil || r.svc == nil || len(ids) == 0 {
		return nil, nil
	}
	uids := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			uids = append(uids, uint64(id))
		}
	}
	if len(uids) == 0 {
		return nil, nil
	}
	items, err := r.svc.ListByIDs(ctx, uids)
	if err != nil {
		return nil, err
	}
	out := make([]*purchasecontract.AttachmentBrief, 0, len(items))
	for _, got := range items {
		if got == nil || got.ID == 0 {
			continue
		}
		out = append(out, &purchasecontract.AttachmentBrief{
			ID: int64(got.ID), FileName: got.FileName, FileSize: got.FileSize,
			MimeType: got.MimeType, URL: got.URL,
		})
	}
	return out, nil
}
