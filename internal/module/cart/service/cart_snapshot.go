package cartservice

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	cartdto "go_wp/internal/module/cart/dto"
	cartmodel "go_wp/internal/module/cart/model"
	json "go_wp/pkg/jsonx"
)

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
	if key == "" || projectID == "" {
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
	_ = s.snapshots.UpsertSnapshot(ctx, &cartmodel.SnapshotEntity{
		ID: uuid.NewString(), ProjectID: projectID, VisitorKey: key, Items: items,
		LineCount: snap.LineCount, ItemCount: snap.ItemCount, Total: snap.Total, Currency: snap.Currency,
		Status: status, LastActiveAt: now, CreateTime: now, UpdateTime: now,
	})
	if status == "active" && userID != nil && *userID > 0 && s.userEmail != nil {
		if em, uerr := s.userEmail(ctx, *userID); uerr == nil && strings.TrimSpace(em) != "" {
			s.rememberCartEmail(ctx, projectID, key, em)
		}
	}
}

// markCartSnapshot 把访客快照置为终态（completed / cleared）。
func (s *Service) markCartSnapshot(ctx context.Context, projectID, visitor, status string) {
	if s == nil || s.snapshots == nil {
		return
	}
	key := snapshotVisitorKey(visitor)
	if key == "" || projectID == "" {
		return
	}
	_ = s.snapshots.MarkStatus(ctx, projectID, key, status, time.Now().UTC())
}

// markCartCompleted 在下单成功后把访客快照置为 completed；
// 若此前该快照已进入「弃购」区间（active 且最后活跃早于判定阈值），同时回填 recovered_at。
func (s *Service) markCartCompleted(ctx context.Context, projectID, visitor string) {
	if s == nil || s.snapshots == nil {
		return
	}
	key := snapshotVisitorKey(visitor)
	if key == "" || projectID == "" {
		return
	}
	now := time.Now().UTC()
	var recoveredAt *time.Time
	if snap, err := s.snapshots.GetSnapshotByVisitor(ctx, projectID, key); err == nil && snap != nil && snap.Status == "active" {
		minutes := defaultAbandonAfterMinutes
		if st, serr := s.GetCartSettings(ctx, projectID); serr == nil && st != nil && st.AbandonAfterMinutes > 0 {
			minutes = st.AbandonAfterMinutes
		}
		if snap.LastActiveAt.Before(now.Add(-time.Duration(minutes) * time.Minute)) {
			t := now
			recoveredAt = &t
		}
	}
	_ = s.snapshots.MarkCompleted(ctx, projectID, key, now, recoveredAt)
}

// rememberCartEmail 在结算流程里尽力记下访客邮箱（供弃购召回邮件使用；未接线/缺访客键时静默跳过）。
func (s *Service) rememberCartEmail(ctx context.Context, projectID, visitor, email string) {
	if s == nil || s.snapshots == nil {
		return
	}
	key, em := snapshotVisitorKey(visitor), strings.TrimSpace(email)
	if key == "" || projectID == "" || em == "" || len(em) > 120 {
		return
	}
	_ = s.snapshots.SetEmail(ctx, projectID, key, em, time.Now().UTC())
}
