package cartservice

import (
	"context"
	"strings"
	"time"

	cartcontract "go_wp/internal/module/cart/contract"
	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	cartmodel "go_wp/internal/module/cart/model"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

var _ cartcontract.AbandonedCartMonitorReader = (*Service)(nil)

func parseMonitorDayWindow(rawFrom, rawTo string) (from, to *time.Time, err error) {
	if s := strings.TrimSpace(rawFrom); s != "" {
		d, perr := time.ParseInLocation(utils.LayoutDay, s, time.UTC)
		if perr != nil {
			return nil, nil, cartenums.Err(cartenums.ErrInvalidParam)
		}
		from = &d
	}
	if s := strings.TrimSpace(rawTo); s != "" {
		d, perr := time.ParseInLocation(utils.LayoutDay, s, time.UTC)
		if perr != nil {
			return nil, nil, cartenums.Err(cartenums.ErrInvalidParam)
		}
		end := d.AddDate(0, 0, 1)
		to = &end
	}
	if from != nil && to != nil && !from.Before(*to) {
		return nil, nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	return from, to, nil
}

func normalizeAbandonedStatus(raw string) string {
	switch strings.TrimSpace(raw) {
	case "active", "abandoned", "completed":
		return strings.TrimSpace(raw)
	default:
		return ""
	}
}

func monitorItemFromSnapshot(r *cartmodel.SnapshotEntity, settings *cartdto.CartSettingsResp, cutoff time.Time, logCount int64) *cartdto.AbandonedMonitorItem {
	row := buildAbandonedCartRow(r, settings, cutoff, logCount)
	return &cartdto.AbandonedMonitorItem{
		ID:                   row.ID,
		SiteID:               r.SiteID,
		VisitorKey:           row.VisitorKey,
		Email:                row.Email,
		UserID:               row.UserID,
		LastOrderID:          row.LastOrderID,
		HasCustomer:          row.UserID != nil && *row.UserID > 0,
		LineCount:            row.LineCount,
		ItemCount:            row.ItemCount,
		Total:                row.Total,
		Currency:             row.Currency,
		Status:               row.Status,
		LastActiveAt:         row.LastActiveAt,
		RecoveryCouponCode:   row.RecoveryCouponCode,
		RecoveryEmailSentAt:  row.RecoveryEmailSentAt,
		RecoveredAt:          row.RecoveredAt,
		RecoveryAttempts:     row.RecoveryAttempts,
		RecoveryLogCount:     row.RecoveryLogCount,
		CanCreateCoupon:      row.CanCreateCoupon,
		EmailRecoveryEnabled: row.EmailRecoveryEnabled,
		CanSendEmail:         row.CanSendEmail,
	}
}

// MonitorAbandonedCarts 按工程、日期、状态与关键词返回弃购监控分页列表及挽回计数。
func (s *Service) MonitorAbandonedCarts(ctx context.Context, req *cartdto.AbandonedMonitorReq) (*cartdto.AbandonedMonitorResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, cartenums.Err(cartenums.ErrProjectRequired)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	status := normalizeAbandonedStatus(req.Status)
	from, to, err := parseMonitorDayWindow(req.From, req.To)
	if err != nil {
		return nil, err
	}
	page, limit := pagination.NormalizePageParams(req.Page, req.Limit, defaultAbandonedPageSize, maxAbandonedPageSize)
	out := &cartdto.AbandonedMonitorResp{
		ProjectID:  projectID,
		Rows:       []*cartdto.AbandonedMonitorItem{},
		Page:       1,
		Limit:      limit,
		Pagination: pagination.NewPage(0, 1, limit),
		Stats:      map[string]int64{"active": 0, "abandoned": 0, "completed": 0, "recovered": 0},
	}
	if s == nil || s.snapshots == nil {
		return out, nil
	}
	sites := s.recoverySites(projectID)
	if len(sites) == 0 {
		return out, nil
	}
	settings, serr := s.GetCartSettings(ctx, projectID)
	if serr != nil || settings == nil {
		settings = &cartdto.CartSettingsResp{TrackingEnabled: true, AbandonAfterMinutes: defaultAbandonAfterMinutes}
	}
	cutoff := time.Now().UTC().Add(-time.Duration(settings.AbandonAfterMinutes) * time.Minute)
	rows, total, err := s.snapshots.ListSnapshotsFiltered(ctx, cartmodel.SnapshotFilter{Sites: sites,
		ProjectID: projectID,
		Status:    status,
		Keyword:   strings.TrimSpace(req.Keyword),
		From:      from,
		To:        to,
		Cutoff:    cutoff,
	}, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	page = pagination.ClampPage(page, limit, total)
	snapIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if r != nil && r.ID != "" {
			snapIDs = append(snapIDs, r.ID)
		}
	}
	logCounts, _ := s.snapshots.CountRecoveryLogsBySnapshots(ctx, projectID, snapIDs)
	out.Rows = make([]*cartdto.AbandonedMonitorItem, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		out.Rows = append(out.Rows, monitorItemFromSnapshot(r, settings, cutoff, logCounts[r.ID]))
	}
	out.Total = total
	out.Page = page
	out.Limit = limit
	out.Pagination = pagination.NewPage(total, page, limit)
	if stats, cerr := s.snapshots.CountSnapshotsFiltered(ctx, projectID, sites, cutoff, from, to, strings.TrimSpace(req.Keyword)); cerr == nil && stats != nil {
		out.Stats = stats
	}
	return out, nil
}

// CustomerAbandonedCarts 按客户 ID 或邮箱查询其关联的弃购/购物车快照记录。
func (s *Service) CustomerAbandonedCarts(ctx context.Context, req *cartdto.CustomerAbandonedCartsReq) (*cartdto.CustomerAbandonedCartsResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, cartenums.Err(cartenums.ErrProjectRequired)
	}
	out := &cartdto.CustomerAbandonedCartsResp{Rows: []*cartdto.AbandonedMonitorItem{}}
	if s == nil || s.snapshots == nil || (req.UserID == 0 && strings.TrimSpace(req.Email) == "") {
		return out, nil
	}
	projectID := strings.TrimSpace(req.ProjectID)
	sites := s.recoverySites(projectID)
	if len(sites) == 0 {
		return out, nil
	}
	settings, serr := s.GetCartSettings(ctx, projectID)
	if serr != nil || settings == nil {
		settings = &cartdto.CartSettingsResp{TrackingEnabled: true, AbandonAfterMinutes: defaultAbandonAfterMinutes}
	}
	cutoff := time.Now().UTC().Add(-time.Duration(settings.AbandonAfterMinutes) * time.Minute)
	rows, err := s.snapshots.ListSnapshotsByCustomer(ctx, projectID, sites, req.UserID, req.Email, req.Limit)
	if err != nil {
		return nil, err
	}
	snapIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if r != nil && r.ID != "" {
			snapIDs = append(snapIDs, r.ID)
		}
	}
	logCounts, _ := s.snapshots.CountRecoveryLogsBySnapshots(ctx, projectID, snapIDs)
	out.Rows = make([]*cartdto.AbandonedMonitorItem, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		out.Rows = append(out.Rows, monitorItemFromSnapshot(r, settings, cutoff, logCounts[r.ID]))
	}
	return out, nil
}
