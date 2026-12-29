package analyticsservice

import (
	"context"
	"go_wp/pkg/pagination"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsenums "go_wp/internal/module/analytics/enums"
	analyticsmodel "go_wp/internal/module/analytics/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
)

const (
	defaultRangeDays = 30

	maxRangeDays = 366

	defaultPathLimit = 20
	maxPathLimit     = 200

	defaultRankLimit = 20
	maxRankLimit     = 200
)

const dateLayout = "2006-01-02"

const granularityHour = "hour"

const hourLayout = "2006-01-02T15:00"

func (s *Service) Summary(ctx context.Context, req *analyticsdto.SummaryReq) (res *analyticsdto.SummaryResp, err error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		return nil, ErrInvalidParam
	}
	// 形状也必须在进 SQL 之前判掉：project_id 是 uuid 列，非法串下发给 PG 会在类型解析处
	// 报错，被出口当成内部错误（500）。调用方传错了参数是 400，不是我们这边出错。
	// 与 collect 的 buildEntity 用同一判法（那边是 skip 语义，这里返回错误）。
	if _, perr := uuid.Parse(projectID); perr != nil {
		return nil, ErrInvalidParam
	}
	siteID := strings.TrimSpace(req.SiteID)
	if siteID != "" {
		if _, serr := uuid.Parse(siteID); serr != nil {
			return nil, ErrInvalidParam
		}
	}
	flushCtx, flushCancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	flushErr := s.FlushProject(flushCtx, projectID)
	flushCancel()
	if flushErr != nil {
		if req.VitalsOnly {
			return nil, flushErr
		}
		logger.Scene("analytics").With("project_id", projectID).With("err", flushErr).
			Warn("访问采集排空失败，流量统计使用已落库快照")
	}
	if req.VitalsOnly {
		return s.vitalsSummary(ctx, req, projectID, siteID)
	}
	from, to, rerr := s.normalizeWindow(req.From, req.To)
	if rerr != nil {
		return nil, rerr
	}
	page, limit := pagination.NormalizePageParams(req.PathPage, req.PathLimit, defaultPathLimit, maxPathLimit)
	rankLimit := normalizeRankLimit(req.RankLimit)

	return rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (*analyticsdto.SummaryResp, error) {
		return s.summaryInScope(tx.Statement.Context, req, projectID, siteID, from, to, page, limit, rankLimit)
	})
}

// summaryInScope 在调用方已开的工程作用域事务内完成总览查询：
// 内部 model 方法经 rls.InProjectScope → txctx.Active 复用同一个事务连接。
// siteID 为空时走工程级 page_views_daily（绝不把各站 UV 相加作为工程 UV）；
// siteID 非空时走站点级 site_page_views_daily 或带 site_id 过滤的明细查询。
func (s *Service) summaryInScope(ctx context.Context, req *analyticsdto.SummaryReq, projectID, siteID string, from, to time.Time, page, limit, rankLimit int) (res *analyticsdto.SummaryResp, err error) {
	var (
		views, visitors int64
		dayRows         []analyticsmodel.DayRow
		pathTotal       int64
		pathRows        []analyticsmodel.PathRow
		source          string
		visitorsMetric  = analyticsdto.VisitorsMetricUnique
	)

	windowDays := int(to.Sub(from) / (24 * time.Hour))
	var rolledDays int64
	if siteID != "" {
		rolledDays, err = s.m.CountSiteRolledDays(ctx, projectID, siteID, from, to)
	} else {
		rolledDays, err = s.m.CountRolledDays(ctx, projectID, from, to)
	}
	if err != nil {
		return nil, err
	}

	useHour := req.Granularity == granularityHour
	useSummary := !useHour && !to.After(dayStart(s.now())) && windowDays > 0 && int64(windowDays) == rolledDays
	if useSummary {
		source = analyticsdto.SourceSummary
		var expiredDays int64
		if siteID != "" {
			if views, visitors, expiredDays, err = s.m.RollupSiteTotals(ctx, projectID, siteID, from, to); err != nil {
				return nil, err
			}
			if dayRows, err = s.m.RollupSiteByDay(ctx, projectID, siteID, from, to); err != nil {
				return nil, err
			}
			if !req.SkipPaths {
				if pathTotal, err = s.m.RollupSitePathTotal(ctx, projectID, siteID, from, to); err != nil {
					return nil, err
				}
				if after := strings.TrimSpace(req.PathAfter); after != "" {
					pathRows, err = s.m.RollupSiteByPathKeyset(ctx, projectID, siteID, from, to, req.PathAfterViews, after, limit)
				} else {
					page = pagination.ClampPage(page, limit, pathTotal)
					pathRows, err = s.m.RollupSiteByPath(ctx, projectID, siteID, from, to, pagination.PageOffset(page, limit), limit)
				}
			}
		} else {
			if views, visitors, expiredDays, err = s.m.RollupTotals(ctx, projectID, from, to); err != nil {
				return nil, err
			}
			if dayRows, err = s.m.RollupByDay(ctx, projectID, from, to); err != nil {
				return nil, err
			}
			if !req.SkipPaths {
				if pathTotal, err = s.m.RollupPathTotal(ctx, projectID, from, to); err != nil {
					return nil, err
				}
				if after := strings.TrimSpace(req.PathAfter); after != "" {
					pathRows, err = s.m.RollupByPathKeyset(ctx, projectID, from, to, req.PathAfterViews, after, limit)
				} else {
					page = pagination.ClampPage(page, limit, pathTotal)
					pathRows, err = s.m.RollupByPath(ctx, projectID, from, to, pagination.PageOffset(page, limit), limit)
				}
			}
		}
		if err != nil {
			return nil, err
		}
		if windowDays > 1 {
			if expiredDays > 0 {
				visitorsMetric = analyticsdto.VisitorsMetricVisitorDays
			} else if len(pathRows) > 0 {
				reqPaths := extractPathList(pathRows)
				var exactRows []analyticsmodel.PathRow
				if siteID != "" {
					exactRows, err = s.m.CountSitePathViews(ctx, projectID, siteID, from, to, reqPaths)
				} else {
					exactRows, err = s.m.CountPathViews(ctx, projectID, from, to, reqPaths)
				}
				if err != nil {
					return nil, err
				}
				applyExactPathUV(pathRows, exactRows)
			}
		}
	} else {
		source = analyticsdto.SourceDetail
		if siteID != "" {
			if views, visitors, err = s.m.CountSiteRange(ctx, projectID, siteID, from, to); err != nil {
				return nil, err
			}
			if useHour {
				dayRows, err = s.m.CountSiteByHour(ctx, projectID, siteID, from, to)
			} else {
				dayRows, err = s.m.CountSiteByDay(ctx, projectID, siteID, from, to)
			}
			if err != nil {
				return nil, err
			}
			if !req.SkipPaths {
				if pathTotal, err = s.m.CountSitePathTotal(ctx, projectID, siteID, from, to); err != nil {
					return nil, err
				}
				if after := strings.TrimSpace(req.PathAfter); after != "" {
					if pathRows, err = s.m.CountSiteByPathKeyset(ctx, projectID, siteID, from, to, req.PathAfterViews, after, limit); err != nil {
						return nil, err
					}
				} else {
					page = pagination.ClampPage(page, limit, pathTotal)
					if pathRows, err = s.m.CountSiteByPath(ctx, projectID, siteID, from, to, pagination.PageOffset(page, limit), limit); err != nil {
						return nil, err
					}
				}
			}
		} else {
			if views, visitors, err = s.m.CountRange(ctx, projectID, from, to); err != nil {
				return nil, err
			}
			if useHour {
				dayRows, err = s.m.CountByHour(ctx, projectID, from, to)
			} else {
				dayRows, err = s.m.CountByDay(ctx, projectID, from, to)
			}
			if err != nil {
				return nil, err
			}
			if !req.SkipPaths {
				if pathTotal, err = s.m.CountPathTotal(ctx, projectID, from, to); err != nil {
					return nil, err
				}
				if after := strings.TrimSpace(req.PathAfter); after != "" {
					if pathRows, err = s.m.CountByPathKeyset(ctx, projectID, from, to, req.PathAfterViews, after, limit); err != nil {
						return nil, err
					}
				} else {
					page = pagination.ClampPage(page, limit, pathTotal)
					if pathRows, err = s.m.CountByPath(ctx, projectID, from, to, pagination.PageOffset(page, limit), limit); err != nil {
						return nil, err
					}
				}
			}
		}
	}

	breakdown := make(map[string][]analyticsmodel.DimensionRow, 3)
	if !req.SkipBreakdown {
		for _, dim := range []string{
			analyticsmodel.DimensionReferrer,
			analyticsmodel.DimensionUA,
			analyticsmodel.DimensionLang,
		} {
			var (
				rows []analyticsmodel.DimensionRow
				rerr error
			)
			if siteID != "" {
				rows, rerr = s.m.CountSiteByDimension(ctx, projectID, siteID, from, to, dim, rankLimit)
			} else {
				rows, rerr = s.m.CountByDimension(ctx, projectID, from, to, dim, rankLimit)
			}
			if rerr != nil {
				return nil, rerr
			}
			breakdown[dim] = rows
		}
	}

	daily := make([]analyticsdto.DailyCount, 0, len(dayRows))
	layout := dateLayout
	if useHour {
		layout = hourLayout
	}
	for _, row := range dayRows {
		daily = append(daily, analyticsdto.DailyCount{
			Day:      row.Day.UTC().Format(layout),
			Views:    row.Views,
			Visitors: row.Visitors,
		})
	}
	paths := make([]analyticsdto.PathCount, 0, len(pathRows))
	for _, row := range pathRows {
		paths = append(paths, analyticsdto.PathCount{Path: row.Path, Views: row.Views, Visitors: row.Visitors})
	}
	var maxPathViews int64
	if len(paths) > 0 {
		if source == analyticsdto.SourceSummary {
			if siteID != "" {
				maxPathViews, err = s.m.RollupSiteMaxPathViews(ctx, projectID, siteID, from, to)
			} else {
				maxPathViews, err = s.m.RollupMaxPathViews(ctx, projectID, from, to)
			}
		} else {
			if siteID != "" {
				maxPathViews, err = s.m.CountSiteMaxPathViews(ctx, projectID, siteID, from, to)
			} else {
				maxPathViews, err = s.m.CountMaxPathViews(ctx, projectID, from, to)
			}
		}
		if err != nil {
			return nil, err
		}
		for i := range paths {
			paths[i].SharePct = utils.ShareBarWidth(float64(paths[i].Views), float64(maxPathViews))
		}
	}

	var nextViews int64
	var nextPath string
	if n := len(paths); n > 0 {
		nextViews, nextPath = paths[n-1].Views, paths[n-1].Path
	}
	var trails []analyticsdto.SessionTrail
	if req.IncludeTrails {
		var rows []analyticsmodel.PageViewEntity
		if siteID != "" {
			rows, err = s.m.RecentSiteViews(ctx, projectID, siteID, from, to, 500)
		} else {
			rows, err = s.m.RecentViews(ctx, projectID, from, to, 500)
		}
		if err != nil {
			return nil, err
		}
		trails = recentTrails(rows)
	}
	return &analyticsdto.SummaryResp{
		Trails:    trails,
		ProjectID: projectID,
		SiteID:    siteID,
		From:      from.Format(dateLayout),

		To:        to.AddDate(0, 0, -1).Format(dateLayout),
		Total:     views,
		Visitors:  visitors,
		Daily:     daily,
		Paths:     paths,
		PathTotal: pathTotal,
		PathPage:  page,
		PathLimit: limit,

		Referrers: toRankCounts(breakdown[analyticsmodel.DimensionReferrer]),
		UAClasses: toRankCounts(breakdown[analyticsmodel.DimensionUA]),
		Langs:     toRankCounts(breakdown[analyticsmodel.DimensionLang]),
		RankLimit: rankLimit,

		BreakdownSource: analyticsdto.SourceDetail,

		Source:             source,
		VisitorsMetric:     visitorsMetric,
		PathNextAfterViews: nextViews,
		PathNextAfter:      nextPath,
	}, nil
}

// 明细按时间倒排。刷新计入 PV，但连续重复路径在轨迹只显示一次。
func recentTrails(rows []analyticsmodel.PageViewEntity) []analyticsdto.SessionTrail {
	var trails []analyticsdto.SessionTrail
	seen := make(map[[2]string]int)
	for _, r := range rows {
		key := [2]string{r.VisitorHash, r.SessionID}
		i, ok := seen[key]
		if !ok {
			if len(trails) >= 20 {
				continue
			}
			i = len(trails)
			seen[key] = i
			trails = append(trails, analyticsdto.SessionTrail{LastView: r.ViewedAt})
		}
		paths := trails[i].Paths
		if len(paths) < 8 && (len(paths) == 0 || paths[len(paths)-1] != r.Path) {
			trails[i].Paths = append(paths, r.Path)
		}
	}
	for _, trail := range trails {
		slices.Reverse(trail.Paths)
	}
	return trails
}

func (s *Service) normalizeWindow(rawFrom, rawTo string) (from, to time.Time, err error) {
	today := dayStart(s.now())
	to = today.AddDate(0, 0, 1)
	if t, ok := parseDay(rawTo); ok {
		to = t.AddDate(0, 0, 1)
		if to.After(today.AddDate(0, 0, 1)) {
			to = today.AddDate(0, 0, 1)
		}
	}
	from = to.AddDate(0, 0, -defaultRangeDays)
	if t, ok := parseDay(rawFrom); ok {
		from = t
	}
	if from.After(to.AddDate(0, 0, -1)) {
		return time.Time{}, time.Time{}, ErrInvalidRange
	}
	if to.Sub(from) > time.Duration(maxRangeDays)*24*time.Hour {
		return time.Time{}, time.Time{}, ErrInvalidRange
	}
	return from, to, nil
}

func parseDay(raw string) (t time.Time, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	parsed, err := time.ParseInLocation(dateLayout, raw, time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

func dayStart(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func toRankCounts(rows []analyticsmodel.DimensionRow) []analyticsdto.RankCount {
	out := make([]analyticsdto.RankCount, 0, len(rows))
	for _, r := range rows {
		out = append(out, analyticsdto.RankCount{Value: r.Value, Views: r.Views, Visitors: r.Visitors})
	}
	return out
}

func normalizeRankLimit(limit int) int {
	if limit < 1 {
		return defaultRankLimit
	}
	if limit > maxRankLimit {
		return maxRankLimit
	}
	return limit
}

const (
	rollupInterval = time.Hour

	rollupBackfillMaxDays = 400
)

func (s *Service) RollupRecent(ctx context.Context) (projects int, err error) {
	if s == nil || s.m == nil {
		return 0, nil
	}

	candidates, err := s.projectIDs(ctx)
	if err != nil {
		return 0, err
	}
	ids, err := s.m.ListProjectsWithViews(ctx, candidates)
	if err != nil {
		return 0, err
	}
	today := dayStart(s.now())
	yesterday := today.AddDate(0, 0, -1)

	var lastErr error
	for _, id := range ids {
		start, ok, gerr := s.rollupStart(ctx, id)
		if gerr != nil {
			logger.Scene("analytics").With("project_id", id).Error(gerr, "读取汇总水位失败")
			continue
		}
		days := 0
		backfillComplete := true
		for d := start; ok && !d.After(yesterday) && days < rollupBackfillMaxDays; d = d.AddDate(0, 0, 1) {
			if rerr := s.rollupOne(ctx, id, d, d, d.AddDate(0, 0, 1)); rerr != nil {
				lastErr = rerr
				backfillComplete = false
				break
			}
			days++
		}
		if ok && backfillComplete && days >= rollupBackfillMaxDays && !start.AddDate(0, 0, days).After(yesterday) {
			// 补齐未追平昨日时不继续汇总 yesterday/today，避免 MAX(day) 水位越过缺口永久跳过历史天。
			backfillComplete = false
			logger.Scene("analytics").With("project_id", id).With("days", days).
				Warn("访问统计补齐达到单次上限，剩余天数由下次任务继续")
		}
		if !backfillComplete {
			continue
		}
		if rerr := s.rollupOne(ctx, id, yesterday, yesterday, today); rerr != nil {
			lastErr = rerr
			continue
		}
		if rerr := s.rollupOne(ctx, id, today, today, today.AddDate(0, 0, 1)); rerr != nil {
			lastErr = rerr
		}
	}
	return len(ids), lastErr
}

func (s *Service) rollupStart(ctx context.Context, projectID string) (start time.Time, ok bool, err error) {
	last, has, err := s.m.LastRolledDay(ctx, projectID)
	if err != nil {
		return time.Time{}, false, err
	}
	if has {
		return last.AddDate(0, 0, 1), true, nil
	}
	earliest, hasEarliest, err := s.m.EarliestViewDay(ctx, projectID)
	if err != nil {
		return time.Time{}, false, err
	}
	if !hasEarliest {
		return time.Time{}, false, nil
	}
	return earliest, true, nil
}

func (s *Service) rollupOne(ctx context.Context, projectID string, day, from, to time.Time) error {
	if err := s.m.RollupDay(ctx, projectID, day, from, to); err != nil {
		logger.Scene("analytics").With("project_id", projectID).With("day", day.Format(dateLayout)).
			Error(err, "访问统计汇总失败")
		return err
	}
	var activeSiteIDs []string
	if s.sites != nil {
		siteList, serr := s.sites.ListSites(ctx, projectID)
		if serr != nil {
			logger.Scene("analytics").With("project_id", projectID).With("day", day.Format(dateLayout)).
				Error(serr, "站点级访问统计汇总获取活跃站点失败")
			return serr
		}
		activeSiteIDs = make([]string, 0, len(siteList))
		for i := range siteList {
			if id := strings.TrimSpace(siteList[i].ID); id != "" {
				activeSiteIDs = append(activeSiteIDs, id)
			}
		}
	}
	if err := s.m.RollupSiteDay(ctx, projectID, activeSiteIDs, day, from, to); err != nil {
		logger.Scene("analytics").With("project_id", projectID).With("day", day.Format(dateLayout)).
			Error(err, "站点级访问统计汇总失败")
		return err
	}
	return nil
}

func StartAnalyticsRollupScheduler(ctx context.Context, svc *Service) func() {
	if utils.IsTestProcess() || svc == nil {
		return func() {}
	}
	return lifecycle.PeriodicTask{
		Round: func(roundCtx context.Context) {
			if _, err := svc.RollupRecent(roundCtx); err != nil {
				logger.Scene("analytics").Error(err, "定时汇总最近访问统计失败")
			}
		},
		Interval: rollupInterval,
		Timeout:  5 * time.Minute,
	}.Start(ctx)
}

func (s *Service) PurgeExpiredViews(ctx context.Context) error {
	if s == nil || s.m == nil {
		return nil
	}
	policies, err := s.retentionPolicies(ctx)
	if err != nil {
		return err
	}
	today := dayStart(s.now())
	vitalsErr := s.purgeVitals(ctx, today)
	for _, p := range policies {
		if p.RetentionDays <= 0 {
			continue
		}
		// 仅按 UTC 自然日边界截断，且不得越过已完成日汇总的水位（避免清理未汇总或昨日半天明细）。
		cutoff := today.AddDate(0, 0, -p.RetentionDays)
		lastRolled, hasRolled, rerr := s.m.LastRolledDay(ctx, p.ProjectID)
		if rerr != nil {
			logger.Scene("analytics").With("project_id", p.ProjectID).Error(rerr, "读取汇总水位失败，跳过过期明细清理")
			continue
		}
		if !hasRolled {
			logger.Scene("analytics").With("project_id", p.ProjectID).Info("工程尚无日汇总记录，跳过过期明细清理")
			continue
		}
		rolledCutoff := lastRolled.AddDate(0, 0, 1)
		if rolledCutoff.Before(cutoff) {
			cutoff = rolledCutoff
		}
		n, derr := s.m.DeleteViewsBefore(ctx, p.ProjectID, cutoff)
		if derr != nil {
			logger.Scene("analytics").With("project_id", p.ProjectID).Error(derr, "清理过期访问明细失败")
			continue
		}
		if n > 0 {
			logger.Scene("analytics").With("project_id", p.ProjectID).With("deleted", n).Info("已清理过期访问明细")
		}
	}
	return vitalsErr
}

func (s *Service) retentionPolicies(ctx context.Context) ([]projectcontract.RetentionPolicyResp, error) {
	if s == nil || s.projects == nil {
		return nil, analyticsenums.Err(analyticsenums.ErrInvalidParam)
	}
	retention, ok := s.projects.(projectcontract.RetentionPolicyReader)
	if !ok || retention == nil {
		return nil, analyticsenums.Err(analyticsenums.ErrInvalidParam)
	}
	return retention.ListRetentionPolicies(ctx)
}

const analyticsRetentionInterval = 24 * time.Hour

func StartAnalyticsRetentionScheduler(ctx context.Context, svc *Service) func() {
	if utils.IsTestProcess() || svc == nil {
		return func() {}
	}
	return lifecycle.PeriodicTask{
		Round: func(roundCtx context.Context) {
			if err := svc.PurgeExpiredViews(roundCtx); err != nil {
				logger.Scene("analytics").Error(err, "定时清理过期访问明细失败")
			}
		},
		Interval: analyticsRetentionInterval,
		Timeout:  5 * time.Minute,
	}.Start(ctx)
}

// LoadSEOOverview 按可访问工程确定站点候选和该工程的热门路径，体检时再按所选站点核验归属。
func LoadSEOOverview(ctx context.Context, requested string, projects projectcontract.ProjectLister, traffic analyticscontract.TrafficReader) (*analyticsdto.SEOOverview, error) {
	all, err := projects.List(ctx)
	if err != nil {
		return nil, err
	}
	out := &analyticsdto.SEOOverview{Projects: all, SelectedProject: projectcontract.PickSelected(requested, all)}
	if out.SelectedProject == "" {
		return out, nil
	}
	if scopes, ok := projects.(projectcontract.FeatureScopes); ok {
		out.Sites, err = scopes.ListFeatureSites(ctx, out.SelectedProject, projectcontract.FeatureSEOAudit)
		if err != nil {
			return nil, err
		}
	}
	if traffic != nil {
		summary, err := traffic.Summary(ctx, &analyticsdto.SummaryReq{ProjectID: out.SelectedProject, PathPage: 1, PathLimit: 10})
		if err != nil {
			return nil, err
		}
		if summary != nil {
			out.Paths = summary.Paths
			out.HasPaths = len(out.Paths) > 0
		}
	}
	return out, nil
}
