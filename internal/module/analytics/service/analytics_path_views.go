package analyticsservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsmodel "go_wp/internal/module/analytics/model"
	"go_wp/pkg/rls"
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
		return &analyticsdto.PathViewsResp{
			Paths:          map[string]analyticsdto.PathCount{},
			VisitorsMetric: analyticsdto.VisitorsMetricUnique,
		}, nil
	}
	flushCtx, flushCancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	_ = s.FlushProject(flushCtx, projectID)
	flushCancel()
	from, to, err := s.normalizeWindow(req.From, req.To)
	if err != nil {
		return nil, err
	}
	return rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (*analyticsdto.PathViewsResp, error) {
		scopedCtx := tx.Statement.Context
		var rows []analyticsmodel.PathRow
		windowDays := int(to.Sub(from) / (24 * time.Hour))
		useRollup := false
		if windowDays > 0 {
			rolled, cerr := s.m.CountRolledDays(scopedCtx, projectID, "", from, to)
			if cerr != nil {
				return nil, cerr
			}
			useRollup = int64(windowDays) == rolled && !to.After(dayStart(s.now()))
		}
		visitorsMetric := analyticsdto.VisitorsMetricUnique
		var qerr error
		if useRollup {
			rows, qerr = s.m.RollupPathViews(scopedCtx, projectID, from, to, paths)
			if qerr == nil && windowDays > 1 {
				expiredDays, eerr := s.m.CountExpiredDetailDays(scopedCtx, projectID, from, to)
				if eerr != nil {
					return nil, eerr
				}
				if expiredDays > 0 {
					visitorsMetric = analyticsdto.VisitorsMetricVisitorDays
				} else if len(rows) > 0 {
					exactRows, xerr := s.m.CountPathViews(scopedCtx, projectID, from, to, extractPathList(rows))
					if xerr != nil {
						return nil, xerr
					}
					applyExactPathUV(rows, exactRows)
				}
			}
		} else {
			rows, qerr = s.m.CountPathViews(scopedCtx, projectID, from, to, paths)
		}
		if qerr != nil {
			return nil, qerr
		}
		out := &analyticsdto.PathViewsResp{
			From:           from.Format(dateLayout),
			To:             to.AddDate(0, 0, -1).Format(dateLayout),
			Paths:          make(map[string]analyticsdto.PathCount, len(rows)),
			VisitorsMetric: visitorsMetric,
		}
		for _, r := range rows {
			out.Paths[r.Path] = analyticsdto.PathCount{Path: r.Path, Views: r.Views, Visitors: r.Visitors}
		}
		return out, nil
	})
}

func extractPathList(rows []analyticsmodel.PathRow) []string {
	paths := make([]string, len(rows))
	for i, r := range rows {
		paths[i] = r.Path
	}
	return paths
}

func applyExactPathUV(pathRows []analyticsmodel.PathRow, exactRows []analyticsmodel.PathRow) {
	exactUV := make(map[string]int64, len(exactRows))
	for _, er := range exactRows {
		exactUV[er.Path] = er.Visitors
	}
	for i := range pathRows {
		if uv, ok := exactUV[pathRows[i].Path]; ok {
			pathRows[i].Visitors = uv
		}
	}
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
