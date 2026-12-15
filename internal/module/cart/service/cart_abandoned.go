package cartservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	mailcontract "go_wp/internal/module/mail/contract"
	ordercontract "go_wp/internal/module/order/contract"
	cartmodel "go_wp/internal/module/cart/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
)

const (
	defaultAbandonAfterMinutes = 60
	minAbandonAfterMinutes     = 5
	maxAbandonAfterMinutes     = 10080
	defaultAbandonedPageSize   = 20
	maxAbandonedPageSize       = 100
)

// GetCartSettings 读购物车/弃购设置；无行或读取失败时回落默认值（开启追踪、60 分钟判定）。
func (s *Service) GetCartSettings(ctx context.Context, projectID string) (*cartdto.CartSettingsResp, error) {
	out := &cartdto.CartSettingsResp{
		TrackingEnabled: true, AbandonAfterMinutes: defaultAbandonAfterMinutes,
		RecoveryCouponType: "fixed", RecoveryCouponExpireDays: 7,
		RecoveryEmailTemplateKey: "cart_abandoned",
	}
	if s == nil || s.snapshots == nil || projectID == "" {
		return out, nil
	}
	row, err := s.snapshots.GetSettings(ctx, projectID)
	if err == nil && row != nil {
		out.TrackingEnabled = row.TrackingEnabled
		if row.AbandonAfterMinutes >= minAbandonAfterMinutes && row.AbandonAfterMinutes <= maxAbandonAfterMinutes {
			out.AbandonAfterMinutes = row.AbandonAfterMinutes
		}
		out.RecoveryEnabled = row.RecoveryEnabled
		out.RecoveryCouponEnabled = row.RecoveryCouponEnabled
		if row.RecoveryCouponType == "percent" {
			out.RecoveryCouponType = "percent"
		}
		if row.RecoveryCouponAmount > 0 {
			out.RecoveryCouponAmount = row.RecoveryCouponAmount
		}
		if row.RecoveryCouponExpireDays >= 1 && row.RecoveryCouponExpireDays <= 365 {
			out.RecoveryCouponExpireDays = row.RecoveryCouponExpireDays
		}
		out.RecoveryEmailEnabled = row.RecoveryEmailEnabled
		if k := strings.TrimSpace(row.RecoveryEmailTemplateKey); k != "" {
			out.RecoveryEmailTemplateKey = k
		}
		return out, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return out, nil
}

// ListAbandonedCarts 列出购物车快照：status 为 active / abandoned / completed / 空（全部非 cleared）。
// 「已弃购」= 仍为 active 且最后活跃早于判定阈值（按当前设置计算，不额外写状态）。
func (s *Service) ListAbandonedCarts(ctx context.Context, projectID, status string, page, limit int) (*cartdto.AbandonedCartListResp, error) {
	out := &cartdto.AbandonedCartListResp{Rows: []*cartdto.AbandonedCartRow{}, Page: page, Limit: limit, Status: status}
	if s == nil || s.snapshots == nil || strings.TrimSpace(projectID) == "" {
		return out, nil
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = defaultAbandonedPageSize
	}
	if limit > maxAbandonedPageSize {
		limit = maxAbandonedPageSize
	}
	status = strings.TrimSpace(status)
	switch status {
	case "active", "abandoned", "completed":
	default:
		status = ""
	}
	settings, serr := s.GetCartSettings(ctx, projectID)
	if serr != nil {
		settings = &cartdto.CartSettingsResp{TrackingEnabled: true, AbandonAfterMinutes: defaultAbandonAfterMinutes}
	}
	cutoff := time.Now().UTC().Add(-time.Duration(settings.AbandonAfterMinutes) * time.Minute)
	rows, total, err := s.snapshots.ListSnapshots(ctx, projectID, status, cutoff, (page-1)*limit, limit)
	if err != nil {
		return nil, err
	}
	out.Total, out.Page, out.Limit, out.Status = total, page, limit, status
	for _, r := range rows {
		if r == nil {
			continue
		}
		display := r.Status
		if r.Status == "active" && r.LastActiveAt.Before(cutoff) {
			display = "abandoned"
		}
		var items []*cartdto.CartItem
		_ = json.Unmarshal(r.Items, &items)
		row := &cartdto.AbandonedCartRow{
			ID: r.ID, VisitorKey: r.VisitorKey, Items: items, LineCount: r.LineCount, ItemCount: r.ItemCount,
			Total: r.Total, Currency: r.Currency, Status: display,
			LastActiveAt: utils.NewJSONTime(r.LastActiveAt), CreateTime: utils.NewJSONTime(r.CreateTime),
			Email: r.Email,
			RecoveryCouponCode: r.RecoveryCouponCode, RecoveryAttempts: r.RecoveryAttempts,
		}
		if r.RecoveryEmailSentAt != nil {
			t := utils.NewJSONTime(*r.RecoveryEmailSentAt)
			row.RecoveryEmailSentAt = &t
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// SaveCartSettings 保存购物车/弃购设置并写设置审计。
func (s *Service) SaveCartSettings(ctx context.Context, projectID string, in *cartdto.CartSettingsResp, operatorID, operatorName string) error {
	if s == nil || s.snapshots == nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	if in == nil || in.AbandonAfterMinutes < minAbandonAfterMinutes || in.AbandonAfterMinutes > maxAbandonAfterMinutes {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	if in.RecoveryCouponType != "" && in.RecoveryCouponType != "fixed" && in.RecoveryCouponType != "percent" {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	if in.RecoveryCouponAmount < 0 || in.RecoveryCouponExpireDays < 1 || in.RecoveryCouponExpireDays > 365 {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	tplKey := strings.TrimSpace(in.RecoveryEmailTemplateKey)
	if tplKey == "" {
		tplKey = "cart_abandoned"
	}
	if len(tplKey) > 64 {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	in.RecoveryEmailTemplateKey = tplKey
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return cartenums.Err(cartenums.ErrProjectRequired)
	}
	now := time.Now().UTC()
	return s.snapshots.SaveSettings(ctx, &cartmodel.SettingsEntity{
		ID: uuid.NewString(), ProjectID: projectID,
		TrackingEnabled: in.TrackingEnabled, AbandonAfterMinutes: in.AbandonAfterMinutes,
		RecoveryEnabled: in.RecoveryEnabled, RecoveryCouponEnabled: in.RecoveryCouponEnabled,
		RecoveryCouponType: in.RecoveryCouponType, RecoveryCouponAmount: in.RecoveryCouponAmount,
		RecoveryCouponExpireDays: in.RecoveryCouponExpireDays, RecoveryEmailEnabled: in.RecoveryEmailEnabled,
		RecoveryEmailTemplateKey: in.RecoveryEmailTemplateKey,
		CreateTime: now, UpdateTime: now,
	}, operatorID, operatorName)
}

var _ = cartmodel.SnapshotEntity{}

// CreateRecoveryCoupon 为弃购快照生成召回优惠券；已有券码时幂等返回。
func (s *Service) CreateRecoveryCoupon(ctx context.Context, projectID, snapshotID string, operatorID uint64, operatorName string) (string, error) {
	if s == nil || s.snapshots == nil || s.orders == nil {
		return "", cartenums.Err(cartenums.ErrInvalidParam)
	}
	projectID, snapshotID = strings.TrimSpace(projectID), strings.TrimSpace(snapshotID)
	if projectID == "" || snapshotID == "" {
		return "", cartenums.Err(cartenums.ErrInvalidParam)
	}
	st, serr := s.GetCartSettings(ctx, projectID)
	if serr != nil {
		return "", serr
	}
	if !st.RecoveryEnabled || !st.RecoveryCouponEnabled {
		return "", cartenums.Err(cartenums.ErrRecoveryOff)
	}
	snap, gerr := s.snapshots.GetSnapshot(ctx, projectID, snapshotID)
	if gerr != nil || snap == nil {
		return "", cartenums.Err(cartenums.ErrInvalidParam)
	}
	if snap.Status != "active" {
		return "", cartenums.Err(cartenums.ErrInvalidParam)
	}
	if strings.TrimSpace(snap.RecoveryCouponCode) != "" {
		return snap.RecoveryCouponCode, nil
	}
	now := time.Now().UTC()
	req := &ordercontract.CouponSaveReq{
		ProjectID: projectID, Code: recoveryCouponCode(snap.VisitorKey), Name: "弃购召回券",
		DiscountType: st.RecoveryCouponType, DiscountValue: int64(st.RecoveryCouponAmount),
		PerUserLimit: 1, StartsAt: now.Format(time.RFC3339),
		EndsAt:  now.AddDate(0, 0, st.RecoveryCouponExpireDays).Format(time.RFC3339),
		Status:  1, Remark: "弃购挽回自动生成",
		OperatorID: operatorID, OperatorName: operatorName,
	}
	if _, cerr := s.orders.CreateCoupon(ctx, req); cerr != nil {
		return "", cerr
	}
	if uerr := s.snapshots.SetRecoveryCoupon(ctx, projectID, snapshotID, req.Code, now); uerr != nil {
		return "", uerr
	}
	return req.Code, nil
}

// recoveryCouponCode 生成召回券码：RECOVER-<访客键前 8 位字母数字>-<4 位随机十六进制>。
func recoveryCouponCode(visitorKey string) string {
	clean := make([]rune, 0, 8)
	for _, r := range strings.ToUpper(visitorKey) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			clean = append(clean, r)
			if len(clean) == 8 {
				break
			}
		}
	}
	if len(clean) == 0 {
		clean = []rune("CART")
	}
	buf := make([]byte, 2)
	_, _ = rand.Read(buf)
	return "RECOVER-" + string(clean) + "-" + strings.ToUpper(hex.EncodeToString(buf))
}

// SendRecoveryEmail 给弃购快照发送挽回邮件（模板 cart_abandoned）。
// 要求：已开启挽回与挽回邮件，快照为 active 且有邮箱；发送成功后记录 recovery_email_sent_at。
func (s *Service) SendRecoveryEmail(ctx context.Context, projectID, snapshotID string, operatorID uint64, siteName string) error {
	if s == nil || s.snapshots == nil || s.mail == nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	projectID, snapshotID = strings.TrimSpace(projectID), strings.TrimSpace(snapshotID)
	if projectID == "" || snapshotID == "" {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	st, serr := s.GetCartSettings(ctx, projectID)
	if serr != nil {
		return serr
	}
	if !st.RecoveryEnabled || !st.RecoveryEmailEnabled {
		return cartenums.Err(cartenums.ErrRecoveryOff)
	}
	snap, gerr := s.snapshots.GetSnapshot(ctx, projectID, snapshotID)
	if gerr != nil || snap == nil || snap.Status != "active" {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	to := strings.TrimSpace(snap.Email)
	if to == "" {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	// 同一快照 24 小时内不重复发挽回邮件。
	if snap.RecoveryEmailSentAt != nil && time.Since(*snap.RecoveryEmailSentAt) < 24*time.Hour {
		return cartenums.Err(cartenums.ErrRecoveryCool)
	}
	var items []*cartdto.CartItem
	_ = json.Unmarshal(snap.Items, &items)
	parts := make([]string, 0, len(items))
	for _, it := range items {
		if it == nil {
			continue
		}
		name := it.ProductName
		if name == "" {
			name = it.VariantID
		}
		parts = append(parts, fmt.Sprintf("%s x%d", name, it.Quantity))
	}
	tplKey := strings.TrimSpace(st.RecoveryEmailTemplateKey)
	if tplKey == "" {
		tplKey = "cart_abandoned"
	}
	if _, merr := s.mail.SendTemplate(ctx, &mailcontract.SendTemplateReq{
		TemplateKey: tplKey, To: to, Purpose: "marketing",
		Vars: map[string]any{
			"name": "", "site_name": strings.TrimSpace(siteName), "item_summary": strings.Join(parts, "、"),
			"cart_url": "/cart", "coupon_code": snap.RecoveryCouponCode,
		},
		OperatorID: operatorID,
	}); merr != nil {
		return merr
	}
	_ = s.snapshots.MarkRecoveryEmail(ctx, projectID, snapshotID, time.Now().UTC())
	return nil
}

// RecoveryTemplateOptions 交「可选作召回邮件的模板」清单（来自 mail 模板库，按 key 去重）。
func (s *Service) RecoveryTemplateOptions(ctx context.Context) []*cartdto.RecoveryTemplateOption {
	out := []*cartdto.RecoveryTemplateOption{}
	if s == nil || s.mail == nil {
		return out
	}
	list, err := s.mail.ListTemplates(ctx, "")
	if err != nil {
		return out
	}
	seen := map[string]bool{}
	for _, t := range list {
		if t == nil || strings.TrimSpace(t.TemplateKey) == "" || seen[t.TemplateKey] {
			continue
		}
		seen[t.TemplateKey] = true
		name := t.Name
		if name == "" {
			name = t.TemplateKey
		}
		out = append(out, &cartdto.RecoveryTemplateOption{Key: t.TemplateKey, Name: name})
	}
	return out
}
