package cartservice

import (
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	"strings"
	"time"

	"github.com/google/uuid"

	cartdto "go_wp/internal/module/cart/dto"
	cartmodel "go_wp/internal/module/cart/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
)

func (s *Service) recoveryEnabled(project, site string) bool {
	return s != nil && s.features != nil && s.features.Features(project, site).Has(projectcontract.FeatureRecovery)
}
func (s *Service) recoverySites(project string) []string {
	if !s.recoveryEnabled(project, "") {
		return nil
	}
	return s.features.FeatureSites(project, projectcontract.FeatureRecovery)
}
func snapshotVisitorKey(raw string) string {
	key := strings.TrimSpace(raw)
	if len(key) > 128 {
		key = key[:128]
	}
	return key
}

// recordCartSnapshot 记录购物车快照：空车记 cleared，非空记 active；已登录访客顺手同步邮箱供弃购召回。
// 未接线、缺访客标识或写失败都不影响购物车主链。
func (s *Service) recordCartSnapshot(ctx context.Context, projectID, visitor string, userID *uint64, snap *cartdto.CartSnapshot) {
	if s == nil || s.snapshots == nil || snap == nil {
		return
	}
	key := snapshotVisitorKey(visitor)
	siteID := SiteScopeFromContext(ctx).SiteID
	if key == "" || projectID == "" || siteID == "" || !s.recoveryEnabled(projectID, siteID) {
		return
	}
	if st, serr := s.GetCartSettings(ctx, projectID); serr == nil && st != nil && !st.TrackingEnabled {
		return
	}
	items, err := json.Marshal(snap.Items)
	if err != nil {
		return
	}
	status := "active"
	if snap.Empty || len(snap.Items) == 0 {
		status = "cleared"
	}
	now := time.Now().UTC()
	var uid *uint64
	if userID != nil && *userID > 0 {
		v := *userID
		uid = &v
	}
	if err := s.snapshots.UpsertSnapshot(ctx, &cartmodel.SnapshotEntity{
		ID: uuid.NewString(), ProjectID: projectID, SiteID: siteID, VisitorKey: key, Items: items,
		LineCount: snap.LineCount, ItemCount: snap.ItemCount, Total: snap.Total, Currency: snap.Currency,
		Status: status, LastActiveAt: now, UserID: uid, CreateTime: now, UpdateTime: now,
	}); err != nil {
		logger.Scene("cart").With("project_id", projectID).With("site_id", siteID).Error(err, "写入购物车快照失败")
	}
	if status == "active" && uid != nil && s.userEmail != nil {
		if em, uerr := s.userEmail(ctx, *uid); uerr == nil && strings.TrimSpace(em) != "" {
			s.rememberCartEmail(ctx, projectID, key, em, uid)
		}
	}
}

// markCartCompleted 在下单成功后把访客快照置为 completed，并回填 user_id 与 last_order_id；
// 若此前该快照已进入「弃购」区间（active 且最后活跃早于判定阈值），同时回填 recovered_at。
func (s *Service) markCartCompleted(ctx context.Context, projectID, visitor string, userID *uint64, orderID uint64) {
	if s == nil || s.snapshots == nil {
		return
	}
	key := snapshotVisitorKey(visitor)
	siteID := SiteScopeFromContext(ctx).SiteID
	if key == "" || projectID == "" || siteID == "" || !s.recoveryEnabled(projectID, siteID) {
		return
	}
	now := time.Now().UTC()
	var recoveredAt *time.Time
	if snap, err := s.snapshots.GetSnapshotByVisitor(ctx, projectID, siteID, key); err == nil && snap != nil && snap.Status == "active" {
		minutes := defaultAbandonAfterMinutes
		if st, serr := s.GetCartSettings(ctx, projectID); serr == nil && st != nil && st.AbandonAfterMinutes > 0 {
			minutes = st.AbandonAfterMinutes
		}
		if snap.LastActiveAt.Before(now.Add(-time.Duration(minutes) * time.Minute)) {
			t := now
			recoveredAt = &t
		}
	}
	var oid *uint64
	if orderID > 0 {
		v := orderID
		oid = &v
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.snapshots.MarkCompleted(cleanupCtx, projectID, siteID, key, now, recoveredAt, userID, oid); err != nil {
		logger.Scene("cart").With("project_id", projectID).With("site_id", siteID).Error(err, "标记购物车快照已完成失败")
	}
}

// rememberCartEmail 在结算流程里尽力记下访客邮箱与已登录客户 ID（供弃购召回与客户归档使用）。
func (s *Service) rememberCartEmail(ctx context.Context, projectID, visitor, email string, userID *uint64) {
	if s == nil || s.snapshots == nil {
		return
	}
	key, em := snapshotVisitorKey(visitor), strings.TrimSpace(email)
	siteID := SiteScopeFromContext(ctx).SiteID
	if key == "" || projectID == "" || siteID == "" || !s.recoveryEnabled(projectID, siteID) || em == "" || len(em) > 120 {
		return
	}
	if err := s.snapshots.SetEmail(ctx, projectID, siteID, key, em, userID, time.Now().UTC()); err != nil {
		logger.Scene("cart").With("project_id", projectID).With("site_id", siteID).Warn("更新购物车快照邮箱失败: " + err.Error())
	}
}
