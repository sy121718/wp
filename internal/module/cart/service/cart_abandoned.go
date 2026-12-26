package cartservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	cartmodel "go_wp/internal/module/cart/model"
	mailcontract "go_wp/internal/module/mail/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

const (
	defaultAbandonAfterMinutes = 60
	minAbandonAfterMinutes     = 5
	maxAbandonAfterMinutes     = 10080
	defaultAbandonedPageSize   = 20
	maxAbandonedPageSize       = 100
	maxRecoveryAttempts        = 5
	cartSettingsNamespace      = "cart"
)

type cartModuleSettingsPayload struct {
	TrackingEnabled          bool   `json:"tracking_enabled"`
	AbandonAfterMinutes      int    `json:"abandon_after_minutes"`
	RecoveryEnabled          bool   `json:"recovery_enabled"`
	RecoveryCouponEnabled    bool   `json:"recovery_coupon_enabled"`
	RecoveryCouponType       string `json:"recovery_coupon_type"`
	RecoveryCouponAmount     int    `json:"recovery_coupon_amount"`
	RecoveryCouponExpireDays int    `json:"recovery_coupon_expire_days"`
	RecoveryEmailEnabled     bool   `json:"recovery_email_enabled"`
	RecoveryEmailTemplateKey string `json:"recovery_email_template_key"`
}

// GetCartSettings 从 projects.settings.modules.cart 读购物车/弃购设置；未配置或无端口时回落默认值（开启追踪、60 分钟判定）。
func (s *Service) GetCartSettings(ctx context.Context, projectID string) (*cartdto.CartSettingsResp, error) {
	out := &cartdto.CartSettingsResp{
		TrackingEnabled: true, AbandonAfterMinutes: defaultAbandonAfterMinutes,
		RecoveryCouponType: "fixed", RecoveryCouponExpireDays: 7,
		RecoveryEmailTemplateKey: "cart_abandoned",
	}
	projectID = strings.TrimSpace(projectID)
	if s == nil || s.moduleSettings == nil || projectID == "" {
		return out, nil
	}
	raw, err := s.moduleSettings.GetModuleSettings(ctx, projectID, cartSettingsNamespace)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return out, nil
	}
	var row cartModuleSettingsPayload
	if err := json.Unmarshal(raw, &row); err != nil {
		return out, nil
	}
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

// 资格使用存储状态。弃购是 active 快照超过时限后的展示状态。
func recoveryActions(row *cartdto.AbandonedCartRow, snap *cartmodel.SnapshotEntity, settings *cartdto.CartSettingsResp) {
	active := snap.Status == "active" && settings.RecoveryEnabled
	row.CanCreateCoupon = active && settings.RecoveryCouponEnabled && strings.TrimSpace(snap.RecoveryCouponCode) == ""
	row.EmailRecoveryEnabled = active && settings.RecoveryEmailEnabled
	// 人工入口只提供首次发送，已有发送记录继续展示发送时间。
	row.CanSendEmail = row.EmailRecoveryEnabled && snap.RecoveryEmailSentAt == nil && strings.TrimSpace(snap.Email) != ""
}

func (s *Service) listAbandonedCarts(ctx context.Context, projectID, status string, page, limit int, settings *cartdto.CartSettingsResp, cutoff time.Time) (*cartdto.AbandonedCartListResp, error) {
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
	rows, total, err := s.snapshots.ListSnapshots(ctx, projectID, status, cutoff, pagination.PageOffset(page, limit), limit)
	if err != nil {
		return nil, err
	}
	if effective := pagination.ClampPage(page, limit, total); effective != page {
		page = effective
		if total > 0 {
			rows, _, err = s.snapshots.ListSnapshots(ctx, projectID, status, cutoff, pagination.PageOffset(page, limit), limit)
			if err != nil {
				return nil, err
			}
		}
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
			Email:              r.Email,
			RecoveryCouponCode: r.RecoveryCouponCode, RecoveryAttempts: r.RecoveryAttempts,
		}
		if r.RecoveryEmailSentAt != nil {
			t := utils.NewJSONTime(*r.RecoveryEmailSentAt)
			row.RecoveryEmailSentAt = &t
		}
		recoveryActions(row, r, settings)
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// SaveCartSettings 保存购物车/弃购设置到 projects.settings.modules.cart 并写设置审计。
func (s *Service) SaveCartSettings(ctx context.Context, projectID string, in *cartdto.CartSettingsResp, operatorID, operatorName string) error {
	if s == nil || s.moduleSettings == nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	if in == nil || in.AbandonAfterMinutes < minAbandonAfterMinutes || in.AbandonAfterMinutes > maxAbandonAfterMinutes {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	if in.RecoveryCouponType != "" && in.RecoveryCouponType != "fixed" && in.RecoveryCouponType != "percent" {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	couponType := in.RecoveryCouponType
	if couponType == "" {
		couponType = "fixed"
	}
	if in.RecoveryCouponAmount < 0 || (couponType == "percent" && in.RecoveryCouponAmount > 100) {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	if in.RecoveryCouponEnabled && in.RecoveryCouponAmount <= 0 {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	if in.RecoveryCouponExpireDays < 1 || in.RecoveryCouponExpireDays > 365 {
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
	raw, err := json.Marshal(cartModuleSettingsPayload{
		TrackingEnabled:          in.TrackingEnabled,
		AbandonAfterMinutes:      in.AbandonAfterMinutes,
		RecoveryEnabled:          in.RecoveryEnabled,
		RecoveryCouponEnabled:    in.RecoveryCouponEnabled,
		RecoveryCouponType:       couponType,
		RecoveryCouponAmount:     in.RecoveryCouponAmount,
		RecoveryCouponExpireDays: in.RecoveryCouponExpireDays,
		RecoveryEmailEnabled:     in.RecoveryEmailEnabled,
		RecoveryEmailTemplateKey: in.RecoveryEmailTemplateKey,
	})
	if err != nil {
		return err
	}
	if s.snapshots == nil {
		return s.moduleSettings.SaveModuleSettings(ctx, projectID, cartSettingsNamespace, raw)
	}
	var oldRaw string
	if prev, gerr := s.moduleSettings.GetModuleSettings(ctx, projectID, cartSettingsNamespace); gerr == nil && len(prev) > 0 {
		oldRaw = string(prev)
	}
	now := time.Now().UTC()
	return s.snapshots.InProjectScopeTx(ctx, projectID, func(tx *gorm.DB) error {
		txCtx := database.WithTxCtx(ctx, tx, projectID)
		if err := s.moduleSettings.SaveModuleSettings(txCtx, projectID, cartSettingsNamespace, raw); err != nil {
			return err
		}
		return s.snapshots.InsertCartSettingAuditTx(txCtx, tx, projectID, oldRaw, string(raw), operatorID, operatorName, now)
	})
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
	return s.createRecoveryCouponFor(ctx, projectID, snap, st, operatorID, operatorName)
}

// createRecoveryCouponFor 用已加载的快照与设置生成召回券，避免批量挽回时每张快照重复查库。
// 在单个 RLS 事务内条件绑定快照券码并创建优惠券：任一步骤失败整事务回滚，不再产生孤儿优惠券。
func (s *Service) createRecoveryCouponFor(ctx context.Context, projectID string, snap *cartmodel.SnapshotEntity, st *cartdto.CartSettingsResp, operatorID uint64, operatorName string) (string, error) {
	if s == nil || s.snapshots == nil || s.orders == nil || snap == nil || st == nil {
		return "", cartenums.Err(cartenums.ErrInvalidParam)
	}
	if !st.RecoveryEnabled || !st.RecoveryCouponEnabled {
		return "", cartenums.Err(cartenums.ErrRecoveryOff)
	}
	if snap.Status != "active" {
		return "", cartenums.Err(cartenums.ErrInvalidParam)
	}
	if strings.TrimSpace(snap.RecoveryCouponCode) != "" {
		return snap.RecoveryCouponCode, nil
	}
	muVal, _ := s.couponMu.LoadOrStore(projectID+":"+snap.ID, &sync.Mutex{})
	mu := muVal.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	latest, gerr := s.snapshots.GetSnapshot(ctx, projectID, snap.ID)
	if gerr != nil || latest == nil {
		return "", cartenums.Err(cartenums.ErrInvalidParam)
	}
	if latest.Status != "active" {
		return "", cartenums.Err(cartenums.ErrInvalidParam)
	}
	if code := strings.TrimSpace(latest.RecoveryCouponCode); code != "" {
		snap.RecoveryCouponCode = code
		return code, nil
	}
	now := time.Now().UTC()
	req := &ordercontract.CouponSaveReq{
		ProjectID: projectID, Code: recoveryCouponCode(latest.VisitorKey), Name: "弃购召回券",
		DiscountType: st.RecoveryCouponType, DiscountValue: int64(st.RecoveryCouponAmount),
		MaxUses: 1, PerUserLimit: 1, StartsAt: now.Format("2006-01-02 15:04:05"),
		EndsAt: now.AddDate(0, 0, st.RecoveryCouponExpireDays).Format("2006-01-02 15:04:05"),
		Status: 1, Remark: "弃购挽回自动生成",
		OperatorID: operatorID, OperatorName: operatorName,
	}
	var finalCode string
	txErr := s.snapshots.InProjectScopeTx(ctx, projectID, func(tx *gorm.DB) error {
		txCtx := database.WithTxCtx(ctx, tx, projectID)
		applied, currentCode, uerr := s.snapshots.SetRecoveryCouponIfEmptyTx(txCtx, tx, projectID, latest.ID, req.Code, now)
		if uerr != nil {
			return uerr
		}
		if !applied {
			if currentCode != "" {
				finalCode = currentCode
				return nil
			}
			return cartenums.Err(cartenums.ErrInvalidParam)
		}
		if _, cerr := s.orders.CreateCouponTx(txCtx, tx, req); cerr != nil {
			return cerr
		}
		finalCode = req.Code
		return nil
	})
	if txErr != nil {
		return "", txErr
	}
	snap.RecoveryCouponCode = finalCode
	return finalCode, nil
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
	if gerr != nil || snap == nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	return s.sendRecoveryEmailFor(ctx, projectID, snap, st, operatorID, siteName)
}

// sendRecoveryEmailFor 用已加载的快照与设置发送挽回邮件，避免批量挽回循环内重复查询。
func (s *Service) sendRecoveryEmailFor(ctx context.Context, projectID string, snap *cartmodel.SnapshotEntity, st *cartdto.CartSettingsResp, operatorID uint64, siteName string) error {
	if s == nil || s.snapshots == nil || s.mail == nil || snap == nil || st == nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	if !st.RecoveryEnabled || !st.RecoveryEmailEnabled {
		return cartenums.Err(cartenums.ErrRecoveryOff)
	}
	if snap.Status != "active" {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	to := strings.TrimSpace(snap.Email)
	if to == "" {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	// 先原子占位挽回邮件发送资格（加行锁校验状态、邮箱和 24h 冷却，同时累加尝试次数），避免并发重复发信与吞掉 DB 错误。
	now := time.Now().UTC()
	claimed, prevSentAt, cerr := s.snapshots.ClaimRecoveryEmail(ctx, projectID, snap.ID, now, now.Add(-24*time.Hour))
	if cerr != nil {
		return cerr
	}
	if !claimed {
		if snap.RecoveryEmailSentAt != nil && now.Sub(*snap.RecoveryEmailSentAt) < 24*time.Hour {
			return cartenums.Err(cartenums.ErrRecoveryCool)
		}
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
	cartURL := "/cart"
	if base := s.resolveSiteOrigin(ctx, projectID, snap.SiteID); base != "" {
		cartURL = base + cartURL
	}
	if _, merr := s.mail.SendTemplate(ctx, &mailcontract.SendTemplateReq{
		TemplateKey: tplKey, To: to, Purpose: "marketing",
		Vars: map[string]any{
			"name": "", "site_name": strings.TrimSpace(siteName), "item_summary": strings.Join(parts, "、"),
			"cart_url": cartURL, "coupon_code": snap.RecoveryCouponCode,
		},
		OperatorID: operatorID,
	}); merr != nil {
		if rerr := s.snapshots.ReleaseRecoveryEmail(ctx, projectID, snap.ID, prevSentAt, time.Now().UTC()); rerr != nil {
			logger.Scene("cart").With("project_id", projectID).With("snapshot_id", snap.ID).Error(rerr, "回滚弃购挽回邮件占位失败")
		}
		return merr
	}
	snap.RecoveryEmailSentAt = &now
	snap.RecoveryAttempts++
	return nil
}

// AbandonedCartsPageData 组装后台「弃购购物车」页面数据（列表 + 单次三态计数 + 设置 + 邮件模板）。
func (s *Service) AbandonedCartsPageData(ctx context.Context, projects []projectcontract.ProjectResp, q *cartdto.AbandonedCartsQuery) (*cartdto.AbandonedCartsPageResp, error) {
	status, page, rawProject := "", 1, ""
	if q != nil {
		status, page, rawProject = q.Status, q.Page, q.Project
	}
	selected := projectcontract.PickSelected(rawProject, projects)
	settings, serr := s.GetCartSettings(ctx, selected)
	if serr != nil {
		settings = &cartdto.CartSettingsResp{TrackingEnabled: true, AbandonAfterMinutes: defaultAbandonAfterMinutes}
	}
	cutoff := time.Now().UTC().Add(-time.Duration(settings.AbandonAfterMinutes) * time.Minute)
	res, err := s.listAbandonedCarts(ctx, selected, status, page, defaultAbandonedPageSize, settings, cutoff)
	if err != nil {
		return nil, err
	}
	stats := map[string]int64{"active": 0, "abandoned": 0, "completed": 0}
	if s != nil && s.snapshots != nil && selected != "" {
		if counts, cerr := s.snapshots.CountSnapshotsByStatus(ctx, selected, cutoff); cerr == nil && counts != nil {
			stats = counts
		}
	}
	return &cartdto.AbandonedCartsPageResp{
		Projects: projects, SelectedProject: selected,
		Rows: res.Rows, Total: res.Total, Page: res.Page, Limit: res.Limit,
		Pagination: pagination.NewPage(res.Total, res.Page, res.Limit),
		Status:     res.Status,
		Settings:   settings, TemplateOptions: s.RecoveryTemplateOptions(ctx), Stats: stats,
	}, nil
}

// SaveCartSettingsFromForm 解析后台表单并保存购物车/弃购设置。
func (s *Service) SaveCartSettingsFromForm(ctx context.Context, form *cartdto.CartSettingsFormReq, operatorID, operatorName string) error {
	if form == nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	size, err := strconv.Atoi(strings.TrimSpace(form.AbandonAfterMinutes))
	if err != nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	rawAmount := strings.TrimSpace(form.RecoveryCouponAmount)
	amount := 0
	if rawAmount != "" {
		var aerr error
		amount, aerr = strconv.Atoi(rawAmount)
		if aerr != nil {
			return cartenums.Err(cartenums.ErrInvalidParam)
		}
	}
	days, derr := strconv.Atoi(strings.TrimSpace(form.RecoveryCouponExpireDays))
	if derr != nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	return s.SaveCartSettings(ctx, strings.TrimSpace(form.ProjectID), &cartdto.CartSettingsResp{
		TrackingEnabled: form.TrackingEnabled == "1", AbandonAfterMinutes: size,
		RecoveryEnabled: form.RecoveryEnabled == "1", RecoveryCouponEnabled: form.RecoveryCouponEnabled == "1",
		RecoveryCouponType:   strings.TrimSpace(form.RecoveryCouponType),
		RecoveryCouponAmount: amount, RecoveryCouponExpireDays: days,
		RecoveryEmailEnabled:     form.RecoveryEmailEnabled == "1",
		RecoveryEmailTemplateKey: strings.TrimSpace(form.RecoveryEmailTemplateKey),
	}, operatorID, operatorName)
}

// SendRecoveryEmailFromForm 解析表单与站点名，发送弃购挽回邮件。
func (s *Service) SendRecoveryEmailFromForm(ctx context.Context, form *cartdto.CartRecoveryCouponReq, operatorID uint64, projects []projectcontract.ProjectResp) error {
	if form == nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	projectID := strings.TrimSpace(form.ProjectID)
	siteName := ""
	for _, p := range projects {
		if p.ID == projectID {
			if ss := projectcontract.ParseSiteSettings(p.Settings).SiteName; ss != "" {
				siteName = ss
			} else {
				siteName = p.Name
			}
			break
		}
	}
	return s.SendRecoveryEmail(ctx, projectID, strings.TrimSpace(form.SnapshotID), operatorID, siteName)
}

// RunAbandonedRecovery 扫描启用了弃购追踪与自动挽回邮件的工程，批量补发挽回券与挽回邮件。
func (s *Service) RunAbandonedRecovery(ctx context.Context, projects []projectcontract.ProjectResp) int {
	if s == nil || s.snapshots == nil || s.mail == nil || len(projects) == 0 {
		return 0
	}
	now := time.Now().UTC()
	sent := 0
	for _, p := range projects {
		st, err := s.GetCartSettings(ctx, p.ID)
		if err != nil || st == nil || !st.TrackingEnabled || !st.RecoveryEnabled || !st.RecoveryEmailEnabled {
			continue
		}
		cutoff := now.Add(-time.Duration(st.AbandonAfterMinutes) * time.Minute)
		snaps, err := s.snapshots.ListPendingRecovery(ctx, p.ID, cutoff, maxRecoveryAttempts, 50)
		if err != nil {
			continue
		}
		siteName := p.Name
		if ss := strings.TrimSpace(projectcontract.ParseSiteSettings(p.Settings).SiteName); ss != "" {
			siteName = ss
		}
		for _, snap := range snaps {
			if snap == nil {
				continue
			}
			if st.RecoveryCouponEnabled && strings.TrimSpace(snap.RecoveryCouponCode) == "" && s.orders != nil {
				if code, cerr := s.createRecoveryCouponFor(ctx, p.ID, snap, st, 0, "system"); cerr == nil && code != "" {
					snap.RecoveryCouponCode = code
				}
			}
			if err := s.sendRecoveryEmailFor(ctx, p.ID, snap, st, 0, siteName); err == nil {
				sent++
			}
		}
	}
	return sent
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
