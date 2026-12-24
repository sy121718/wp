package mailservice

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"strings"
	"time"

	"gorm.io/gorm"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
)

// SaveSegment 新建或编辑分群：条件树必须先编译通过才落库。
func (s *Service) SaveSegment(ctx context.Context, req *maildto.SaveSegmentReq) (*maildto.SegmentItem, error) {
	if req == nil || strings.TrimSpace(req.Name) == "" {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	cond, err := CompileSegmentCondition(req.ConditionJSON)
	if err != nil {
		return nil, err
	}
	_ = cond
	var conditionJSON mailmodel.JSONMap
	if len(req.ConditionJSON) > 0 {
		var m map[string]any
		if uerr := json.Unmarshal(req.ConditionJSON, &m); uerr != nil {
			return nil, conditionInvalid("条件树不是合法 JSON")
		}
		conditionJSON = mailmodel.JSONMap(m)
	} else {
		conditionJSON = mailmodel.JSONMap{}
	}
	now := time.Now()
	if req.ID > 0 {
		if _, gerr := s.m.GetSegment(ctx, req.ID); gerr != nil {
			return nil, mailenums.Err(mailenums.ErrSegmentNotFound)
		}
		if uerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			return s.m.UpdateSegmentFieldsTx(ctx, tx, req.ID, map[string]any{
				"name": strings.TrimSpace(req.Name), "condition_json": conditionJSON, "update_time": now,
			})
		}); uerr != nil {
			return nil, uerr
		}
	} else {
		e := &mailmodel.MailSegmentEntity{
			Name: strings.TrimSpace(req.Name), ConditionJSON: conditionJSON, Status: "active",
		}
		if cerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
			return s.m.CreateSegmentTx(ctx, tx, e)
		}); cerr != nil {
			return nil, cerr
		}
		req.ID = e.ID
	}
	row, err := s.m.GetSegment(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return segmentItemOf(row), nil
}

// ListSegments 列分群。
func (s *Service) ListSegments(ctx context.Context, status string) ([]*maildto.SegmentItem, error) {
	list, _, err := s.m.ListSegments(ctx, status, 0, 200)
	if err != nil {
		return nil, err
	}
	out := make([]*maildto.SegmentItem, 0, len(list))
	for _, e := range list {
		out = append(out, segmentItemOf(e))
	}
	return out, nil
}

// ListSegmentsPage 分页列分群。
func (s *Service) ListSegmentsPage(ctx context.Context, status string, page, size int) (*maildto.SegmentListResp, error) {
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 20
	}
	list, total, err := s.m.ListSegments(ctx, status, pagination.PageOffset(page, size), size)
	if err != nil {
		return nil, err
	}
	pg := pagination.NewPage(total, page, size)
	if pg.Page != page && total > 0 {
		list, _, err = s.m.ListSegments(ctx, status, pagination.PageOffset(pg.Page, size), size)
		if err != nil {
			return nil, err
		}
	}
	res := &maildto.SegmentListResp{Pagination: pg, Items: make([]maildto.SegmentItem, 0, len(list)), Total: total, Page: pg.Page, PageSize: size}
	for _, e := range list {
		res.Items = append(res.Items, *segmentItemOf(e))
	}
	return res, nil
}

// GetSegment 读分群。
func (s *Service) GetSegment(ctx context.Context, id uint64) (*maildto.SegmentItem, error) {
	e, err := s.m.GetSegment(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, mailenums.Err(mailenums.ErrSegmentNotFound)
		}
		return nil, err
	}
	return segmentItemOf(e), nil
}

// DeleteSegment 删分群；引用了它的活动不级联删除（发送时找不到分群会明确报错）。
func (s *Service) DeleteSegment(ctx context.Context, id uint64) error {
	_, err := s.DeleteSegments(ctx, &maildto.DeleteIDsReq{IDs: []uint64{id}})
	return err
}

// DeleteSegments 整批原子删除分群；任一条不存在则整批拒绝。
func (s *Service) DeleteSegments(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error) {
	if req == nil || len(req.IDs) == 0 {
		return 0, mailenums.Err(mailenums.ErrInvalidParam)
	}
	ids, ok := dedupIDs(req.IDs)
	if !ok || len(ids) == 0 {
		return 0, mailenums.Err(mailenums.ErrInvalidParam)
	}
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		rows, lerr := s.m.SegmentsByIDsTx(ctx, tx, ids)
		if lerr != nil {
			return lerr
		}
		if missing := missingIDs(ids, rows, func(sg *mailmodel.MailSegmentEntity) uint64 { return sg.ID }); len(missing) > 0 {
			return rejectBatch(len(ids), blockedIDs(missing, mailenums.ErrSegmentNotFound))
		}
		var derr error
		deleted, derr = s.m.DeleteSegmentsByIDsTx(ctx, tx, ids)
		if derr != nil {
			return derr
		}
		if deleted != int64(len(ids)) {
			return rejectBatch(len(ids), blockedIDs(ids, mailenums.ErrSegmentNotFound))
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}

// PreviewSegment 编译条件并统计人数；可传已保存的分群 id 或临时条件树。
func (s *Service) PreviewSegment(ctx context.Context, req *maildto.SegmentPreviewReq) (*maildto.SegmentPreviewResp, error) {
	raw := req.ConditionJSON
	if len(raw) == 0 && req.ID > 0 {
		seg, err := s.m.GetSegment(ctx, req.ID)
		if err != nil {
			return nil, mailenums.Err(mailenums.ErrSegmentNotFound)
		}
		b, merr := json.Marshal(seg.ConditionJSON)
		if merr != nil {
			return nil, merr
		}
		raw = b
	}
	cond, err := CompileSegmentCondition(raw)
	if err != nil {
		return nil, err
	}
	total, cerr := s.m.CountContactsByCondition(ctx, cond.SQL, cond.Args, true)
	if cerr != nil {
		return nil, cerr
	}
	return &maildto.SegmentPreviewResp{Total: total}, nil
}

func segmentItemOf(e *mailmodel.MailSegmentEntity) *maildto.SegmentItem {
	item := &maildto.SegmentItem{
		ID: e.ID, Name: e.Name, Status: e.Status, MemberCount: e.MemberCount,
	}
	if len(e.ConditionJSON) > 0 {
		if b, err := json.Marshal(e.ConditionJSON); err == nil {
			item.ConditionJSON = b
		}
	}
	if e.CountedAt != nil {
		item.CountedAt = e.CountedAt.Format(time.RFC3339)
	}
	return item
}
