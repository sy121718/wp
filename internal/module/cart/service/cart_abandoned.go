package cartservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	cartdto "go_wp/internal/module/cart/dto"
	cartenums "go_wp/internal/module/cart/enums"
	cartmodel "go_wp/internal/module/cart/model"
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
	TrackingEnabled          bool                         `json:"tracking_enabled"`
	AbandonAfterMinutes      int                          `json:"abandon_after_minutes"`
	RecoveryEnabled          bool                         `json:"recovery_enabled"`
	RecoveryCouponEnabled    bool                         `json:"recovery_coupon_enabled"`
	RecoveryCouponType       string                       `json:"recovery_coupon_type"`
	RecoveryCouponAmount     int                          `json:"recovery_coupon_amount"`
	RecoveryCouponExpireDays int                          `json:"recovery_coupon_expire_days"`
	RecoveryEmailEnabled     bool                         `json:"recovery_email_enabled"`
	RecoverySteps            []cartdto.RecoveryStepConfig `json:"recovery_steps"`
	RecoverySequenceEnabled  bool                         `json:"recovery_sequence_enabled"`
	RecoverySequenceSince    *time.Time                   `json:"recovery_sequence_since"`
}

// GetCartSettings 从 projects.settings.modules.cart 读购物车/弃购设置；未配置或无端口时回落默认值（开启追踪、60 分钟判定）。
func (s *Service) GetCartSettings(ctx context.Context, projectID string) (*cartdto.CartSettingsResp, error) {
	if !s.recoveryEnabled(projectID, "") {
		return &cartdto.CartSettingsResp{AbandonAfterMinutes: defaultAbandonAfterMinutes}, nil
	}
	out := &cartdto.CartSettingsResp{
		TrackingEnabled: true, AbandonAfterMinutes: defaultAbandonAfterMinutes,
		RecoveryCouponType: "fixed", RecoveryCouponExpireDays: 7,
		RecoverySteps: defaultRecoverySteps(),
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
		return nil, err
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
	out.RecoverySequenceEnabled = row.RecoverySequenceEnabled && row.RecoverySequenceSince != nil
	out.RecoverySequenceSince = row.RecoverySequenceSince
	if len(row.RecoverySteps) > 0 {
		out.RecoverySteps = row.RecoverySteps
	}
	return out, nil
}

// 资格使用存储状态。弃购是 active 快照超过时限后的展示状态。
func recoveryActions(row *cartdto.AbandonedCartRow, snap *cartmodel.SnapshotEntity, settings *cartdto.CartSettingsResp) {
	active := snap.Status == "active" && settings.RecoveryEnabled
	row.CanCreateCoupon = active && settings.RecoveryCouponEnabled && strings.TrimSpace(snap.RecoveryCouponCode) == ""
	row.EmailRecoveryEnabled = active && settings.RecoveryEmailEnabled
	// 人工入口只提供首次发送，已有发送记录继续展示发送时间。
	row.CanSendEmail = row.EmailRecoveryEnabled && (snap.RecoveryEmailSentAt == nil || time.Since(*snap.RecoveryEmailSentAt) >= 24*time.Hour) && strings.TrimSpace(snap.Email) != ""
}

func (s *Service) listAbandonedCarts(ctx context.Context, projectID, status string, page, limit int, settings *cartdto.CartSettingsResp, cutoff time.Time) (*cartdto.AbandonedCartListResp, error) {
	page, limit = pagination.NormalizePageParams(page, limit, defaultAbandonedPageSize, maxAbandonedPageSize)
	out := &cartdto.AbandonedCartListResp{Rows: []*cartdto.AbandonedCartRow{}, Page: 1, Limit: limit, Status: status}
	if s == nil || s.snapshots == nil || strings.TrimSpace(projectID) == "" {
		return out, nil
	}
	status = strings.TrimSpace(status)
	switch status {
	case "active", "abandoned", "completed":
	default:
		status = ""
	}
	rows, total, err := s.snapshots.ListSnapshots(ctx, projectID, s.recoverySites(projectID), status, cutoff, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	page = pagination.ClampPage(page, limit, total)
	out.Total, out.Page, out.Limit, out.Status = total, page, limit, status
	snapIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if r != nil && r.ID != "" {
			snapIDs = append(snapIDs, r.ID)
		}
	}
	logCounts, lerr := s.snapshots.CountRecoveryLogsBySnapshots(ctx, projectID, snapIDs)
	if lerr != nil {
		return nil, lerr
	}
	for _, r := range rows {
		if r == nil {
			continue
		}
		out.Rows = append(out.Rows, buildAbandonedCartRow(r, settings, cutoff, logCounts[r.ID]))
	}
	return out, nil
}

func buildAbandonedCartRow(r *cartmodel.SnapshotEntity, settings *cartdto.CartSettingsResp, cutoff time.Time, logCount int64) *cartdto.AbandonedCartRow {
	display := r.Status
	if r.Status == "active" && r.LastActiveAt.Before(cutoff) {
		display = "abandoned"
	}
	var items []*cartdto.CartItem
	_ = json.Unmarshal(r.Items, &items)
	var custID, ordID uint64
	if r.UserID != nil {
		custID = *r.UserID
	}
	if r.LastOrderID != nil {
		ordID = *r.LastOrderID
	}
	row := &cartdto.AbandonedCartRow{
		ID: r.ID, VisitorKey: r.VisitorKey, Items: items, LineCount: r.LineCount, ItemCount: r.ItemCount,
		Total: r.Total, Currency: r.Currency, Status: display,
		LastActiveAt: utils.NewJSONTime(r.LastActiveAt), CreateTime: utils.NewJSONTime(r.CreateTime),
		Email:              r.Email,
		UserID:             r.UserID,
		CustomerID:         custID,
		LastOrderID:        r.LastOrderID,
		OrderID:            ordID,
		RecoveryCouponCode: r.RecoveryCouponCode, RecoveryAttempts: r.RecoveryAttempts,
		RecoveryLogCount: logCount,
	}
	if r.RecoveryEmailSentAt != nil {
		t := utils.NewJSONTime(*r.RecoveryEmailSentAt)
		row.RecoveryEmailSentAt = &t
	}
	if r.RecoveredAt != nil {
		t := utils.NewJSONTime(*r.RecoveredAt)
		row.RecoveredAt = &t
	}
	recoveryActions(row, r, settings)
	return row
}

// SaveCartSettings 保存购物车/弃购设置到 projects.settings.modules.cart 并写设置审计。
func (s *Service) SaveCartSettings(ctx context.Context, projectID string, in *cartdto.CartSettingsResp, operatorID, operatorName string) error {
	if !s.recoveryEnabled(projectID, "") {
		return cartenums.Err(cartenums.ErrRecoveryOff)
	}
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
	if err := validateRecoverySteps(in.RecoverySteps); err != nil {
		return err
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return cartenums.Err(cartenums.ErrProjectRequired)
	}
	previous, err := s.GetCartSettings(ctx, projectID)
	if err != nil {
		return err
	}
	in.RecoverySequenceEnabled = in.RecoverySequenceEnabled && in.TrackingEnabled && in.RecoveryEnabled && in.RecoveryEmailEnabled
	if in.RecoverySequenceEnabled {
		if previous.RecoverySequenceEnabled && previous.RecoverySequenceSince != nil {
			in.RecoverySequenceSince = previous.RecoverySequenceSince
		} else {
			since := time.Now().UTC()
			in.RecoverySequenceSince = &since
		}
	} else {
		in.RecoverySequenceSince = nil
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
		RecoverySteps:            in.RecoverySteps,
		RecoverySequenceEnabled:  in.RecoverySequenceEnabled, RecoverySequenceSince: in.RecoverySequenceSince,
	})
	if err != nil {
		return err
	}
	if s.snapshots == nil {
		return s.moduleSettings.SaveModuleSettings(ctx, projectID, cartSettingsNamespace, raw)
	}
	var oldRaw string
	prev, gerr := s.moduleSettings.GetModuleSettings(ctx, projectID, cartSettingsNamespace)
	if gerr != nil {
		return gerr
	}
	if len(prev) > 0 {
		oldRaw = string(prev)
	}
	now := time.Now().UTC()
	return s.snapshots.InProjectScopeTx(ctx, projectID, func(tx *gorm.DB) error {
		txCtx := database.WithTxCtx(ctx, tx, projectID)
		if !in.TrackingEnabled || !in.RecoveryEnabled || !in.RecoveryEmailEnabled {
			if err := s.snapshots.CancelRecoveryRunsForSettingsTx(tx, projectID, false, now); err != nil {
				return err
			}
		} else if !in.RecoverySequenceEnabled {
			if err := s.snapshots.CancelRecoveryRunsForSettingsTx(tx, projectID, true, now); err != nil {
				return err
			}
		}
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
	if gerr != nil || snap == nil || !s.recoveryEnabled(projectID, snap.SiteID) {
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
		if lerr := s.snapshots.CreateRecoveryLogTx(txCtx, tx, &cartmodel.RecoveryLogEntity{
			ID:           uuid.NewString(),
			ProjectID:    projectID,
			SnapshotID:   latest.ID,
			UserID:       latest.UserID,
			OrderID:      latest.LastOrderID,
			ActionType:   "coupon",
			CouponCode:   req.Code,
			Status:       "sent",
			Note:         "",
			OperatorID:   operatorID,
			OperatorName: strings.TrimSpace(operatorName),
			CreateTime:   now,
		}); lerr != nil {
			return lerr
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

// SendRecoveryEmail 保存弃购快照的跟进序列；成功只表示运行已持久化，实际接收结果由步骤记录。
func (s *Service) SendRecoveryEmail(ctx context.Context, projectID, snapshotID string, operatorID uint64, siteName string) error {
	return s.sendRecoveryEmailWithOperator(ctx, projectID, snapshotID, operatorID, "", siteName)
}

func (s *Service) sendRecoveryEmailWithOperator(ctx context.Context, projectID, snapshotID string, operatorID uint64, operatorName, siteName string) error {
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
	if gerr != nil || snap == nil || !s.recoveryEnabled(projectID, snap.SiteID) {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	return s.sendRecoveryEmailFor(ctx, projectID, snap, st, operatorID, operatorName, siteName)
}

// sendRecoveryEmailFor 持久启动同一条序列；不会把queued描述成已发送。
func (s *Service) sendRecoveryEmailFor(ctx context.Context, projectID string, snap *cartmodel.SnapshotEntity, st *cartdto.CartSettingsResp, operatorID uint64, operatorName, siteName string) error {
	return s.startRecoverySequence(ctx, projectID, snap, st, time.Now().UTC(), false, operatorID)
}

// AbandonedCartsPageData 组装后台「弃购购物车」页面数据（列表 + 单次三态计数 + 设置 + 邮件模板）。
func (s *Service) AbandonedCartsPageData(ctx context.Context, projects []projectcontract.ProjectResp, q *cartdto.AbandonedCartsQuery) (*cartdto.AbandonedCartsPageResp, error) {
	status, page, rawProject := "", 1, ""
	if q != nil {
		status, page, rawProject = q.Status, q.Page, q.Project
	}
	projects = slices.DeleteFunc(slices.Clone(projects), func(p projectcontract.ProjectResp) bool { return !s.recoveryEnabled(p.ID, "") })
	selected := projectcontract.PickSelected(rawProject, projects)
	if !s.recoveryEnabled(selected, "") {
		return nil, cartenums.Err(cartenums.ErrRecoveryOff)
	}
	settings, serr := s.GetCartSettings(ctx, selected)
	if serr != nil {
		return nil, serr
	}
	cutoff := time.Now().UTC().Add(-time.Duration(settings.AbandonAfterMinutes) * time.Minute)
	res, err := s.listAbandonedCarts(ctx, selected, status, page, defaultAbandonedPageSize, settings, cutoff)
	if err != nil {
		return nil, err
	}
	stats := map[string]int64{"active": 0, "abandoned": 0, "completed": 0}
	if s != nil && s.snapshots != nil && selected != "" {
		if counts, cerr := s.snapshots.CountSnapshotsByStatus(ctx, selected, s.recoverySites(selected), cutoff); cerr == nil && counts != nil {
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
		RecoveryEmailEnabled:    form.RecoveryEmailEnabled == "1",
		RecoverySteps:           stepsFromRecoveryForm(form),
		RecoverySequenceEnabled: form.RecoverySequenceEnabled == "1",
	}, operatorID, operatorName)
}

// SendRecoveryEmailFromForm 解析表单与站点名，发送弃购挽回邮件。
func (s *Service) SendRecoveryEmailFromForm(ctx context.Context, form *cartdto.CartRecoveryEmailReq, operatorID uint64, operatorName string, projects []projectcontract.ProjectResp) error {
	if form == nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	projectID := strings.TrimSpace(form.ProjectID)
	allowed := false
	for _, project := range projects {
		if project.ID == projectID {
			allowed = true
			break
		}
	}
	if !allowed {
		return cartenums.SiteForbidden()
	}
	if form.RunID != "" {
		return s.resumeRecoverySequence(ctx, form, operatorID)
	}
	siteName := ""
	return s.sendRecoveryEmailWithOperator(ctx, projectID, strings.TrimSpace(form.SnapshotID), operatorID, operatorName, siteName)
}

// AddRecoveryNote 登记一条人工挽回动作（备注或电话回访），并同步累加快照挽回次数。
func (s *Service) AddRecoveryNote(ctx context.Context, req *cartdto.CartRecoveryNoteReq, operatorID uint64, operatorName string) error {
	if s == nil || s.snapshots == nil || req == nil {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	snapshotID := strings.TrimSpace(req.SnapshotID)
	note := strings.TrimSpace(req.Note)
	if projectID == "" || snapshotID == "" || note == "" || len([]rune(note)) > 500 {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	actionType := strings.TrimSpace(req.ActionType)
	if actionType == "" {
		actionType = "note"
	}
	if actionType != "note" && actionType != "call" {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "recorded"
	}
	if status != "recorded" && status != "converted" && status != "sent" {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	snap, err := s.snapshots.GetSnapshot(ctx, projectID, snapshotID)
	if err != nil || snap == nil || !s.recoveryEnabled(projectID, snap.SiteID) {
		return cartenums.Err(cartenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	return s.snapshots.InProjectScopeTx(ctx, projectID, func(tx *gorm.DB) error {
		txCtx := database.WithTxCtx(ctx, tx, projectID)
		if err := s.snapshots.CreateRecoveryLogTx(txCtx, tx, &cartmodel.RecoveryLogEntity{
			ID:           uuid.NewString(),
			ProjectID:    projectID,
			SnapshotID:   snap.ID,
			UserID:       snap.UserID,
			OrderID:      snap.LastOrderID,
			ActionType:   actionType,
			CouponCode:   snap.RecoveryCouponCode,
			Status:       status,
			Note:         note,
			OperatorID:   operatorID,
			OperatorName: strings.TrimSpace(operatorName),
			CreateTime:   now,
		}); err != nil {
			return err
		}
		return s.snapshots.IncrementRecoveryAttemptsTx(txCtx, tx, projectID, snap.ID, now)
	})
}

// RecoveryLogsDrawerData 组装单个弃购快照的挽回流水抽屉数据。
func (s *Service) RecoveryLogsDrawerData(ctx context.Context, projectID, snapshotID string) (*cartdto.CartRecoveryLogsView, error) {
	if s == nil || s.snapshots == nil {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	projectID = strings.TrimSpace(projectID)
	snapshotID = strings.TrimSpace(snapshotID)
	if projectID == "" || snapshotID == "" {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	snap, err := s.snapshots.GetSnapshot(ctx, projectID, snapshotID)
	if err != nil || snap == nil || !s.recoveryEnabled(projectID, snap.SiteID) {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	settings, serr := s.GetCartSettings(ctx, projectID)
	if serr != nil {
		return nil, serr
	}
	if settings == nil {
		return nil, cartenums.Err(cartenums.ErrInvalidParam)
	}
	cutoff := time.Now().UTC().Add(-time.Duration(settings.AbandonAfterMinutes) * time.Minute)
	logs, lerr := s.snapshots.ListRecoveryLogs(ctx, projectID, snap.ID, 50)
	if lerr != nil {
		return nil, lerr
	}
	outLogs := make([]*cartdto.CartRecoveryLogRow, 0, len(logs))
	for _, l := range logs {
		if l == nil {
			continue
		}
		outLogs = append(outLogs, &cartdto.CartRecoveryLogRow{
			ID:           l.ID,
			SnapshotID:   l.SnapshotID,
			UserID:       l.UserID,
			OrderID:      l.OrderID,
			ActionType:   l.ActionType,
			CouponCode:   l.CouponCode,
			Status:       l.Status,
			Note:         l.Note,
			OperatorID:   l.OperatorID,
			OperatorName: l.OperatorName,
			CreateTime:   utils.NewJSONTime(l.CreateTime),
		})
	}
	runs, rerr := s.recoverySequenceFacts(ctx, projectID, snap, settings)
	if rerr != nil {
		return nil, rerr
	}
	return &cartdto.CartRecoveryLogsView{
		Runs:      runs,
		ProjectID: projectID,
		Snapshot:  buildAbandonedCartRow(snap, settings, cutoff, int64(len(outLogs))),
		Logs:      outLogs,
	}, nil
}

// RunAbandonedRecovery 复用既有后台循环，保存业务序列并有界派发；发送交给当前队列worker。
func (s *Service) RunAbandonedRecovery(ctx context.Context, projects []string) int {
	if s == nil || s.snapshots == nil || s.mail == nil {
		return 0
	}
	now := time.Now().UTC()
	count := 0
	for _, p := range projects {
		sites := s.recoverySites(p)
		if len(sites) == 0 {
			continue
		}
		st, err := s.GetCartSettings(ctx, p)
		if err != nil {
			logger.Scene("cart").Error(err, "读取弃购跟进配置失败")
			continue
		}
		if st.TrackingEnabled && st.RecoveryEnabled && st.RecoveryEmailEnabled && st.RecoverySequenceEnabled && st.RecoverySequenceSince != nil {
			snaps, err := s.snapshots.ListSequenceCandidates(ctx, p, sites, recoveryRevision(st), *st.RecoverySequenceSince, now.Add(-time.Duration(st.AbandonAfterMinutes)*time.Minute), 50)
			if err != nil {
				logger.Scene("cart").Error(err, "读取弃购序列候选失败")
			} else {
				for _, snap := range snaps {
					if err := s.startRecoverySequence(ctx, p, snap, st, now, true, 0); err != nil {
						logger.Scene("cart").With("snapshot", snap.ID).Error(err, "保存弃购序列失败")
					}
				}
			}
		}
		n, err := s.DispatchRecoverySequences(ctx, p, 100)
		count += n
		if err != nil {
			logger.Scene("cart").Error(err, "派发弃购序列失败")
		}
	}
	return count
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
