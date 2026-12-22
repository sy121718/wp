package analyticsservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsmodel "go_wp/internal/module/analytics/model"
)

const maxPathViewBatch = 200

// PathViews 按路径集合交 PV/UV；时间窗口口径与 Summary 相同（默认最近 30 天）。
func (s *Service) PathViews(ctx context.Context, req *analyticsdto.PathViewsReq) (*analyticsdto.PathViewsResp, error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if _, perr := uuid.Parse(projectID); perr != nil {
		return nil, ErrInvalidParam
	}
	paths := normalizePathViewList(req.Paths)
	if len(paths) == 0 {
		return &analyticsdto.PathViewsResp{Paths: map[string]analyticsdto.PathCount{}}, nil
	}
	flushCtx, flushCancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	_ = s.Flush(flushCtx)
	flushCancel()
	from, to, err := s.normalizeWindow(req.From, req.To)
	if err != nil {
		return nil, err
	}
	var rows []analyticsmodel.PathRow
	useRollup := false
	if windowDays := int(to.Sub(from) / (24 * time.Hour)); windowDays > 0 {
		if rolled, cerr := s.m.CountRolledDays(ctx, projectID, from, to); cerr == nil &&
			int64(windowDays) == rolled && !to.After(dayStart(s.now())) {
			useRollup = true
		}
	}
	if useRollup {
		rows, err = s.m.RollupPathViews(ctx, projectID, from, to, paths)
	} else {
		rows, err = s.m.CountPathViews(ctx, projectID, from, to, paths)
	}
	if err != nil {
		return nil, err
	}
	out := &analyticsdto.PathViewsResp{
		From:  from.Format(dateLayout),
		To:    to.AddDate(0, 0, -1).Format(dateLayout),
		Paths: make(map[string]analyticsdto.PathCount, len(rows)),
	}
	for _, r := range rows {
		out.Paths[r.Path] = analyticsdto.PathCount{Path: r.Path, Views: r.Views, Visitors: r.Visitors}
	}
	return out, nil
}

func normalizePathViewList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, p := range in {
		p = strings.TrimSpace(p)
		if p == "" || !strings.HasPrefix(p, "/") || len(p) > maxPathLen || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
		if len(out) >= maxPathViewBatch {
			break
		}
	}
	return out
}
