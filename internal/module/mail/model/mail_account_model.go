package model

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"

	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type JSONMap map[string]any

func (j JSONMap) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

func (j *JSONMap) Scan(value any) error {
	if value == nil {
		*j = nil
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("JSONMap Scan: 类型不是 []byte")
	}
	return json.Unmarshal(bytes, j)
}

const (
	AccountPurposeTransactional = "transactional"
	AccountPurposeMarketing     = "marketing"
)

const (
	AccountStatusDisabled = 0
	AccountStatusEnabled  = 1
	AccountStatusPaused   = 2
)

const (
	TemplateStatusDisabled = 0
	TemplateStatusEnabled  = 1
)

const (
	SuppressionReasonUnsubscribe = "unsubscribe"
	SuppressionReasonHardBounce  = "hard_bounce"
	SuppressionReasonComplaint   = "complaint"
	SuppressionReasonManual      = "manual"
)

const (
	LogStatusPending    = "pending"
	LogStatusUnknown    = "unknown"
	LogStatusSent       = "sent"
	LogStatusDelivered  = "delivered"
	LogStatusFailed     = "failed"
	LogStatusSuppressed = "suppressed"
)

type MailAccountEntity struct {
	ID             uint64     `gorm:"column:id;primaryKey"`
	Name           string     `gorm:"column:name"`
	Purpose        string     `gorm:"column:purpose"`
	IsDefault      bool       `gorm:"column:is_default"`
	FromName       *string    `gorm:"column:from_name"`
	FromEmail      string     `gorm:"column:from_email"`
	ReplyTo        *string    `gorm:"column:reply_to"`
	Provider       string     `gorm:"column:provider"`
	Host           *string    `gorm:"column:host"`
	Port           *int       `gorm:"column:port"`
	Username       *string    `gorm:"column:username"`
	PasswordCipher *string    `gorm:"column:password_cipher"`
	ConfigCipher   *string    `gorm:"column:config_cipher"`
	WebhookToken   *string    `gorm:"column:webhook_token"`
	Encryption     string     `gorm:"column:encryption"`
	RatePerHour    int        `gorm:"column:rate_per_hour"`
	DailyLimit     int        `gorm:"column:daily_limit"`
	BounceBreakPct int        `gorm:"column:bounce_break_pct"`
	DomainGapSec   int        `gorm:"column:domain_gap_sec"`
	Status         int        `gorm:"column:status"`
	PauseReason    *string    `gorm:"column:pause_reason"`
	LastCheckAt    *time.Time `gorm:"column:last_check_at"`
	LastCheckError *string    `gorm:"column:last_check_error"`
	CreateTime     *time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime     *time.Time `gorm:"column:update_time"`
}

func (MailAccountEntity) TableName() string { return "mail_accounts" }

type MailTemplateEntity struct {
	ID          uint64 `gorm:"column:id;primaryKey"`
	TemplateKey string `gorm:"column:template_key"`
	Locale      string `gorm:"column:locale"`
	Name        string `gorm:"column:name"`
	Subject     string `gorm:"column:subject"`
	BodyHTML    string `gorm:"column:body_html"`
	BodyText    string `gorm:"column:body_text"`

	Variables StringArray `gorm:"column:variables;type:jsonb"`

	BodyJSON JSONMap `gorm:"column:body_json;type:jsonb"`

	BodyCompiledHTML string `gorm:"column:body_compiled_html"`
	BodyCompiledText string `gorm:"column:body_compiled_text"`
	Version          int64  `gorm:"column:version"`
	Status           int    `gorm:"column:status"`
	// IsSystem 标记预置模板：可改内容，但删除会让注册验证 / 找回密码 / 订单通知断链。
	IsSystem   bool       `gorm:"column:is_system"`
	CreateTime *time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime *time.Time `gorm:"column:update_time"`
}

func (MailTemplateEntity) TableName() string { return "mail_templates" }

type MailLogEntity struct {
	ID          uint64  `gorm:"column:id;primaryKey"`
	AccountID   *uint64 `gorm:"column:account_id"`
	TemplateKey *string `gorm:"column:template_key"`
	ToEmail     string  `gorm:"column:to_email"`

	CampaignID *uint64 `gorm:"column:campaign_id"`
	ContactID  *uint64 `gorm:"column:contact_id"`
	// VariantID 是 A/B 变体归属：追踪事件到达时按它回填变体的 open/click 计数。
	VariantID     *uint64    `gorm:"column:variant_id"`
	DispatchRound int        `gorm:"column:dispatch_round;not null;default:0"`
	Subject       *string    `gorm:"column:subject"`
	Status        string     `gorm:"column:status"`
	Provider      *string    `gorm:"column:provider"`
	ProviderMsgID *string    `gorm:"column:provider_msg_id"`
	ErrorKind     *string    `gorm:"column:error_kind"`
	ErrorMessage  *string    `gorm:"column:error_message"`
	RetryCount    int        `gorm:"column:retry_count"`
	SentAt        *time.Time `gorm:"column:sent_at"`
	DeliveredAt   *time.Time `gorm:"column:delivered_at"`
	CreateTime    *time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (MailLogEntity) TableName() string { return "mail_logs" }

type MailSuppressionEntity struct {
	ID         uint64     `gorm:"column:id;primaryKey"`
	Email      string     `gorm:"column:email"`
	Reason     string     `gorm:"column:reason"`
	Source     *string    `gorm:"column:source"`
	Note       *string    `gorm:"column:note"`
	CreateTime *time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (MailSuppressionEntity) TableName() string { return "mail_suppressions" }

type MailModel struct{ db *gorm.DB }

func NewMailModel(db *gorm.DB) *MailModel { return &MailModel{db: db} }

func (m *MailModel) tx(ctx context.Context) *gorm.DB { return m.db.WithContext(ctx) }

func (m *MailModel) txOr(ctx context.Context, tx *gorm.DB) *gorm.DB {
	if tx != nil {
		return tx.WithContext(ctx)
	}
	return m.tx(ctx)
}

func (m *MailModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

// TryCreateDefaultAccount 以唯一索引为准，暂停的默认账号仍占有默认位置。
func (m *MailModel) TryCreateDefaultAccount(ctx context.Context, e *MailAccountEntity) (bool, error) {
	r := m.tx(ctx).Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: "purpose"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "is_default"}}},
		DoNothing:   true,
	}).Create(e)
	return r.RowsAffected == 1, r.Error
}

func (m *MailModel) CreateAccount(ctx context.Context, e *MailAccountEntity) (err error) {
	return m.tx(ctx).Create(e).Error
}

func (m *MailModel) GetAccount(ctx context.Context, id uint64) (e *MailAccountEntity, err error) {
	e = &MailAccountEntity{}
	err = m.tx(ctx).Where("id = ?", id).First(e).Error
	return e, err
}

func (m *MailModel) ListAccounts(ctx context.Context, purpose string, onlyEnabled bool) (list []*MailAccountEntity, err error) {
	q := m.tx(ctx).Model(&MailAccountEntity{})
	if p := strings.TrimSpace(purpose); p != "" {
		q = q.Where("purpose = ?", p)
	}
	if onlyEnabled {
		q = q.Where("status = ?", AccountStatusEnabled)
	}
	err = q.Order("is_default DESC, id ASC").Find(&list).Error
	return list, err
}

func (m *MailModel) filteredAccounts(ctx context.Context, purpose string, onlyEnabled bool) *gorm.DB {
	q := m.tx(ctx).Model(&MailAccountEntity{})
	if p := strings.TrimSpace(purpose); p != "" {
		q = q.Where("purpose = ?", p)
	}
	if onlyEnabled {
		q = q.Where("status = ?", AccountStatusEnabled)
	}

	return q
}
func (m *MailModel) ListAccountsPage(ctx context.Context, purpose string, onlyEnabled bool, resolve pagination.Range) (list []*MailAccountEntity, total int64, err error) {
	q := m.filteredAccounts(ctx, purpose, onlyEnabled)
	if err = q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}
	offset, limit := resolve(total)
	err = q.Order("is_default DESC, id ASC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

func (m *MailModel) DefaultAccount(ctx context.Context, purpose string) (e *MailAccountEntity, err error) {
	e = &MailAccountEntity{}
	err = m.tx(ctx).Where("purpose = ? AND status = ? AND is_default", purpose, AccountStatusEnabled).First(e).Error
	return e, err
}

// RecordAccountCheck 只更新本次投递检测结果，账号已删除时不能假报记录成功。
func (m *MailModel) RecordAccountCheck(ctx context.Context, id uint64, at time.Time, failure *string) error {
	result := m.tx(ctx).Model(&MailAccountEntity{}).Where("id = ?", id).Updates(map[string]any{
		"last_check_at": at, "last_check_error": failure, "update_time": at,
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *MailModel) UpdateAccountFields(ctx context.Context, id uint64, fields map[string]any) (err error) {
	if len(fields) == 0 {
		return nil
	}
	return m.tx(ctx).Model(&MailAccountEntity{}).Where("id = ?", id).Updates(fields).Error
}

func (m *MailModel) ClearDefaultAccounts(ctx context.Context, tx *gorm.DB, purpose string) (err error) {
	return m.txOr(ctx, tx).Model(&MailAccountEntity{}).
		Where("purpose = ? AND is_default", purpose).Update("is_default", false).Error
}

func (m *MailModel) MarkAccountDefaultTx(ctx context.Context, tx *gorm.DB, id uint64) (err error) {
	return m.txOr(ctx, tx).Model(&MailAccountEntity{}).
		Where("id = ?", id).Updates(map[string]any{"is_default": true, "update_time": time.Now()}).Error
}

func (m *MailModel) DeleteAccount(ctx context.Context, id uint64) (err error) {
	return m.tx(ctx).Where("id = ?", id).Delete(&MailAccountEntity{}).Error
}

func (m *MailModel) AccountsByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (list []*MailAccountEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = m.txOr(ctx, tx).Model(&MailAccountEntity{}).
		Where("id IN ?", ids).
		Order("id ASC").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Find(&list).Error
	return list, err
}

func (m *MailModel) DeleteAccountsByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (deleted int64, err error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := m.txOr(ctx, tx).Where("id IN ?", ids).Delete(&MailAccountEntity{})
	return res.RowsAffected, res.Error
}

func (m *MailModel) TemplatesByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (list []*MailTemplateEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = m.txOr(ctx, tx).Model(&MailTemplateEntity{}).
		Where("id IN ?", ids).
		Order("id ASC").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Find(&list).Error
	return list, err
}

func (m *MailModel) DeleteTemplatesByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (deleted int64, err error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := m.txOr(ctx, tx).Where("id IN ?", ids).Delete(&MailTemplateEntity{})
	return res.RowsAffected, res.Error
}

func (m *MailModel) GetTemplate(ctx context.Context, key, locale string) (e *MailTemplateEntity, err error) {
	e = &MailTemplateEntity{}
	err = m.tx(ctx).Where("template_key = ? AND locale = ?", strings.TrimSpace(key), strings.TrimSpace(locale)).First(e).Error
	return e, err
}

func (m *MailModel) GetTemplateByID(ctx context.Context, id uint64) (e *MailTemplateEntity, err error) {
	e = &MailTemplateEntity{}
	err = m.tx(ctx).Where("id = ?", id).First(e).Error
	return e, err
}

func (m *MailModel) ListTemplates(ctx context.Context, key string) (list []*MailTemplateEntity, err error) {
	q := m.tx(ctx).Model(&MailTemplateEntity{})
	if k := strings.TrimSpace(key); k != "" {
		q = q.Where("template_key = ?", k)
	}
	err = q.Order("template_key ASC, locale ASC").Find(&list).Error
	return list, err
}

// TemplateListFilter 是模板列表的筛选事实：关键词模糊匹配标识/名称/主题，locale 精确。
type TemplateListFilter struct {
	Keyword       string
	Locale        string
	IncludeLocale bool
}

func (m *MailModel) filteredTemplates(ctx context.Context, filter TemplateListFilter) *gorm.DB {
	q := m.tx(ctx).Model(&MailTemplateEntity{})
	if k := strings.TrimSpace(filter.Keyword); k != "" {
		like := "%" + k + "%"
		q = q.Where("(template_key ILIKE ? OR name ILIKE ? OR subject ILIKE ?)", like, like, like)
	}
	if filter.IncludeLocale {
		q = q.Where("locale = ?", strings.TrimSpace(filter.Locale))
	}

	return q
}
func (m *MailModel) ListTemplatesPage(ctx context.Context, filter TemplateListFilter, resolve pagination.Range) (list []*MailTemplateEntity, total int64, err error) {
	q := m.filteredTemplates(ctx, filter)
	if err = q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}
	offset, limit := resolve(total)
	err = q.Order("template_key ASC, locale ASC, id ASC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

func (m *MailModel) UpsertTemplate(ctx context.Context, e *MailTemplateEntity) (err error) {
	return m.tx(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "template_key"}, {Name: "locale"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"name", "subject", "body_html", "body_text",

			"body_json", "body_compiled_html", "body_compiled_text",
			"variables", "status", "update_time",
		}),
	}).Create(e).Error
}

func (m *MailModel) CreateLog(ctx context.Context, e *MailLogEntity) (err error) {
	return m.tx(ctx).Create(e).Error
}

// CreateLogsInBatches 批量写入邮件发送日志（PG RETURNING id 自动回填每行 e.ID）。
func (m *MailModel) CreateLogsInBatches(ctx context.Context, list []*MailLogEntity, batchSize int) error {
	if len(list) == 0 {
		return nil
	}
	if batchSize <= 0 {
		batchSize = 200
	}
	return m.tx(ctx).CreateInBatches(list, batchSize).Error
}

// CampaignLogKey 唯一标识一条活动投递日志的业务键（不含 campaign_id）。
type CampaignLogKey struct {
	ContactID     uint64
	DispatchRound int
}

type campaignLogFullKey struct {
	campaignID    uint64
	contactID     uint64
	dispatchRound int
}

// CreateOrGetCampaignLogsTx 按部分唯一索引 (campaign_id, contact_id, dispatch_round) 幂等创建活动日志，
// 并按真实数据库行回填每个元素的 ID 与状态（避免 GORM 在 ON CONFLICT DO NOTHING 下错位回填 RETURNING id）。
func (m *MailModel) CreateOrGetCampaignLogsTx(ctx context.Context, tx *gorm.DB, list []*MailLogEntity) (map[uint64]bool, error) {
	inserted := make(map[uint64]bool, len(list))
	if len(list) == 0 {
		return inserted, nil
	}
	db := m.txOr(ctx, tx)
	existing, err := m.loadCampaignLogsByFullKeysTx(db, list)
	if err != nil {
		return nil, err
	}
	toInsert := make([]*MailLogEntity, 0, len(list))
	for _, lg := range list {
		if lg == nil || lg.CampaignID == nil || lg.ContactID == nil || *lg.CampaignID == 0 || *lg.ContactID == 0 || lg.DispatchRound <= 0 {
			return nil, errors.New("活动日志缺少有效的 campaign_id/contact_id/dispatch_round")
		}
		k := campaignLogFullKey{campaignID: *lg.CampaignID, contactID: *lg.ContactID, dispatchRound: lg.DispatchRound}
		if cur, ok := existing[k]; ok {
			copyCampaignLogState(lg, cur)
			continue
		}
		toInsert = append(toInsert, lg)
	}
	if len(toInsert) > 0 {
		onConflict := clause.OnConflict{
			Columns: []clause.Column{{Name: "campaign_id"}, {Name: "contact_id"}, {Name: "dispatch_round"}},
			TargetWhere: clause.Where{
				Exprs: []clause.Expression{
					clause.Expr{SQL: "(campaign_id IS NOT NULL) AND (contact_id IS NOT NULL) AND (dispatch_round > 0)"},
				},
			},
			DoNothing: true,
		}
		res := db.Clauses(onConflict).CreateInBatches(toInsert, 200)
		if res.Error != nil {
			return nil, res.Error
		}
		// 清除 GORM 可能因 ON CONFLICT 错位扫描的 ID，统一按业务键精确回查。
		for _, lg := range toInsert {
			lg.ID = 0
		}
		reloaded, rerr := m.loadCampaignLogsByFullKeysTx(db, toInsert)
		if rerr != nil {
			return nil, rerr
		}
		allNew := res.RowsAffected == int64(len(toInsert))
		for _, lg := range toInsert {
			k := campaignLogFullKey{campaignID: *lg.CampaignID, contactID: *lg.ContactID, dispatchRound: lg.DispatchRound}
			cur, ok := reloaded[k]
			if !ok || cur.ID == 0 {
				return nil, errors.New("幂等写入活动日志后回查缺失")
			}
			copyCampaignLogState(lg, cur)
			if allNew {
				inserted[cur.ID] = true
			}
		}
	}
	return inserted, nil
}

func (m *MailModel) loadCampaignLogsByFullKeysTx(db *gorm.DB, list []*MailLogEntity) (map[campaignLogFullKey]*MailLogEntity, error) {
	type groupKey struct {
		campaignID    uint64
		dispatchRound int
	}
	grouped := make(map[groupKey][]uint64)
	for _, lg := range list {
		if lg == nil || lg.CampaignID == nil || lg.ContactID == nil || *lg.CampaignID == 0 || *lg.ContactID == 0 || lg.DispatchRound <= 0 {
			continue
		}
		gk := groupKey{campaignID: *lg.CampaignID, dispatchRound: lg.DispatchRound}
		grouped[gk] = append(grouped[gk], *lg.ContactID)
	}
	out := make(map[campaignLogFullKey]*MailLogEntity, len(list))
	for gk, cids := range grouped {
		var rows []*MailLogEntity
		if err := db.Model(&MailLogEntity{}).
			Where("campaign_id = ? AND dispatch_round = ? AND contact_id IN ?", gk.campaignID, gk.dispatchRound, cids).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.CampaignID == nil || r.ContactID == nil {
				continue
			}
			k := campaignLogFullKey{campaignID: *r.CampaignID, contactID: *r.ContactID, dispatchRound: r.DispatchRound}
			out[k] = r
		}
	}
	return out, nil
}

func copyCampaignLogState(dst, src *MailLogEntity) {
	dst.ID = src.ID
	dst.Status = src.Status
	dst.ErrorKind = src.ErrorKind
	dst.ErrorMessage = src.ErrorMessage
	dst.SentAt = src.SentAt
	dst.DeliveredAt = src.DeliveredAt
	dst.VariantID = src.VariantID
}

// GetCampaignLogsByKeys 按 (campaign_id, contact_id, dispatch_round) 批量读取日志。
func (m *MailModel) GetCampaignLogsByKeys(ctx context.Context, campaignID uint64, keys []CampaignLogKey) (map[CampaignLogKey]*MailLogEntity, error) {
	out := make(map[CampaignLogKey]*MailLogEntity, len(keys))
	if campaignID == 0 || len(keys) == 0 {
		return out, nil
	}
	byRound := make(map[int][]uint64)
	for _, k := range keys {
		if k.ContactID == 0 || k.DispatchRound <= 0 {
			continue
		}
		byRound[k.DispatchRound] = append(byRound[k.DispatchRound], k.ContactID)
	}
	for round, cids := range byRound {
		var rows []*MailLogEntity
		if err := m.tx(ctx).Model(&MailLogEntity{}).
			Where("campaign_id = ? AND dispatch_round = ? AND contact_id IN ?", campaignID, round, cids).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.ContactID == nil {
				continue
			}
			out[CampaignLogKey{ContactID: *r.ContactID, DispatchRound: r.DispatchRound}] = r
		}
	}
	return out, nil
}

// UpdateLogResultIfStatusTx 条件更新邮件日志状态，返回实际迁移行数（防并发/重投双计）。
func (m *MailModel) UpdateLogResultIfStatusTx(ctx context.Context, tx *gorm.DB, id uint64, fromStatuses []string, fields map[string]any) (int64, error) {
	if id == 0 || len(fromStatuses) == 0 || len(fields) == 0 {
		return 0, nil
	}
	res := m.txOr(ctx, tx).Model(&MailLogEntity{}).
		Where("id = ? AND status IN ?", id, fromStatuses).
		Updates(fields)
	return res.RowsAffected, res.Error
}

// LogFailureUpdate 描述一条入队/准备失败日志的回滚信息。
type LogFailureUpdate struct {
	LogID     uint64
	ContactID uint64
	ErrorKind string
	Message   string
}

// MarkLogsEnqueueFailedBatch 在单个事务内把仍为 pending 的入队/准备失败子集回滚为 failed，
// 仅按实际迁移的日志行数累加活动失败计数。
func (m *MailModel) MarkLogsEnqueueFailedBatch(ctx context.Context, campaignID uint64, items []LogFailureUpdate) error {
	if len(items) == 0 {
		return nil
	}
	now := time.Now()
	logIDs := make([]uint64, 0, len(items))
	contactByLogID := make(map[uint64]uint64, len(items))
	var kindExpr, msgExpr strings.Builder
	kindArgs := make([]any, 0, len(items)*2)
	msgArgs := make([]any, 0, len(items)*2)
	kindExpr.WriteString("CASE id")
	msgExpr.WriteString("CASE id")
	for _, it := range items {
		logIDs = append(logIDs, it.LogID)
		if it.ContactID > 0 {
			contactByLogID[it.LogID] = it.ContactID
		}
		ek := it.ErrorKind
		if ek == "" {
			ek = "enqueue"
		}
		kindExpr.WriteString(" WHEN ? THEN ?")
		kindArgs = append(kindArgs, it.LogID, ek)
		msgExpr.WriteString(" WHEN ? THEN ?")
		msgArgs = append(msgArgs, it.LogID, it.Message)
	}
	kindExpr.WriteString(" END")
	msgExpr.WriteString(" END")

	return m.Transaction(ctx, func(tx *gorm.DB) error {
		var updated []MailLogEntity
		if err := m.txOr(ctx, tx).Model(&updated).
			Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
			Where("id IN ? AND status = ?", logIDs, LogStatusPending).
			Updates(map[string]any{
				"status":        LogStatusFailed,
				"error_kind":    gorm.Expr(kindExpr.String(), kindArgs...),
				"error_message": gorm.Expr(msgExpr.String(), msgArgs...),
			}).Error; err != nil {
			return err
		}
		if len(updated) == 0 {
			return nil
		}
		contactIDs := make([]uint64, 0, len(updated))
		for _, lg := range updated {
			if cid := contactByLogID[lg.ID]; cid > 0 {
				contactIDs = append(contactIDs, cid)
			}
		}
		if campaignID > 0 && len(contactIDs) > 0 {
			if err := m.txOr(ctx, tx).Model(&MailCampaignRecipientEntity{}).
				Where("campaign_id = ? AND contact_id IN ? AND status IN ?", campaignID, contactIDs, []string{"claimed", "enqueuing", "queued"}).
				Updates(map[string]any{"status": "failed", "claim_token": "", "claimed_at": nil, "update_time": now}).Error; err != nil {
				return err
			}
		}
		if campaignID > 0 {
			return m.IncrCampaignCountsTx(ctx, tx, campaignID, 0, len(updated))
		}
		return nil
	})
}

func (m *MailModel) DeleteLogsBefore(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	if limit < 1 {
		return 0, nil
	}

	sub := m.tx(ctx).Model(&MailLogEntity{}).
		Select("id").Where("create_time < ?", cutoff).Order("id").Limit(limit)
	res := m.tx(ctx).Model(&MailLogEntity{}).Where("id IN (?)", sub).Delete(&MailLogEntity{})
	return res.RowsAffected, res.Error
}

func (m *MailModel) DeleteNodeLogsBefore(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	if limit < 1 {
		return 0, nil
	}
	sub := m.tx(ctx).Model(&MailAutomationNodeLogEntity{}).
		Select("id").Where("create_time < ? AND status <> ?", cutoff, NodeStatusWaiting).Order("id").Limit(limit)
	res := m.tx(ctx).Model(&MailAutomationNodeLogEntity{}).
		Where("id IN (?)", sub).Delete(&MailAutomationNodeLogEntity{})
	return res.RowsAffected, res.Error
}

func (m *MailModel) UpdateLogResult(ctx context.Context, id uint64, fields map[string]any) (err error) {
	return m.UpdateLogResultTx(ctx, nil, id, fields)
}

func (m *MailModel) UpdateLogResultTx(ctx context.Context, tx *gorm.DB, id uint64, fields map[string]any) (err error) {
	if len(fields) == 0 {
		return nil
	}
	return m.txOr(ctx, tx).Model(&MailLogEntity{}).Where("id = ?", id).Updates(fields).Error
}

func (m *MailModel) IncrLogRetryTx(ctx context.Context, tx *gorm.DB, id uint64) (err error) {
	return m.txOr(ctx, tx).Model(&MailLogEntity{}).Where("id = ?", id).
		Update("retry_count", gorm.Expr("retry_count + 1")).Error
}

func (m *MailModel) ListLogs(ctx context.Context, toEmail, status string, resolve pagination.Range) (list []*MailLogEntity, total int64, err error) {
	q := m.tx(ctx).Model(&MailLogEntity{})
	if e := strings.TrimSpace(toEmail); e != "" {
		q = q.Where("lower(to_email) = lower(?)", e)
	}
	if s := strings.TrimSpace(status); s != "" {
		q = q.Where("status = ?", s)
	}
	if err = q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset, limit := resolve(total)
	err = q.Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

func (m *MailModel) IsSuppressed(ctx context.Context, email string) (suppressed bool, err error) {
	addr := strings.TrimSpace(email)
	if addr == "" {
		return false, nil
	}
	// GDPR 删除后只剩哈希形式的抑制行，按明文查不到；两种形式都要命中。
	var count int64
	err = m.tx(ctx).Model(&MailSuppressionEntity{}).
		Where("lower(email) = lower(?) OR lower(email) = ?", addr, HashEmailForSuppression(addr)).
		Count(&count).Error
	return count > 0, err
}

func (m *MailModel) SuppressedEmails(ctx context.Context, emails []string) (blocked map[string]bool, err error) {
	return m.SuppressedEmailsTx(ctx, nil, emails)
}

func (m *MailModel) SuppressedEmailsTx(ctx context.Context, tx *gorm.DB, emails []string) (blocked map[string]bool, err error) {
	return m.SuppressedEmailsByPurposeTx(ctx, tx, emails, nil)
}

// SuppressedEmailsByPurpose 按原因过滤抑制名单：reasons 为空表示全部原因都拦截。
// 营销来源传空列表（拦全部）；事务来源只传 hard_bounce/complaint，放行退订。
func (m *MailModel) SuppressedEmailsByPurpose(ctx context.Context, emails []string, reasons []string) (blocked map[string]bool, err error) {
	return m.SuppressedEmailsByPurposeTx(ctx, nil, emails, reasons)
}

func (m *MailModel) SuppressedEmailsByPurposeTx(ctx context.Context, tx *gorm.DB, emails []string, reasons []string) (blocked map[string]bool, err error) {
	blocked = map[string]bool{}
	if len(emails) == 0 {
		return blocked, nil
	}
	// 同时匹配明文邮箱与 GDPR 删除后保留的哈希形式，否则「彻底删除」后防再发失效。
	lowered := make([]string, 0, len(emails)*2)
	for _, e := range emails {
		v := strings.TrimSpace(e)
		if v == "" {
			continue
		}
		lowered = append(lowered, strings.ToLower(v), HashEmailForSuppression(v))
	}
	if len(lowered) == 0 {
		return blocked, nil
	}
	q := m.txOr(ctx, tx).Model(&MailSuppressionEntity{}).
		Where("lower(email) IN ?", lowered)
	if len(reasons) > 0 {
		q = q.Where("reason IN ?", reasons)
	}
	var rows []string
	if err = q.Pluck("lower(email)", &rows).Error; err != nil {
		return nil, err
	}
	// 查到的行可能是哈希形式（GDPR 删除后保留），调用方按明文邮箱查 map 会全部漏判；
	// 这里把命中的哈希重新映射回请求里的明文邮箱。
	hashToPlain := make(map[string]string, len(lowered))
	for _, e := range emails {
		v := strings.ToLower(strings.TrimSpace(e))
		if v != "" {
			hashToPlain[HashEmailForSuppression(v)] = v
		}
	}
	for _, e := range rows {
		if plain, ok := hashToPlain[e]; ok {
			blocked[plain] = true
			continue
		}
		blocked[e] = true
	}
	return blocked, nil
}

func (m *MailModel) AddSuppression(ctx context.Context, e *MailSuppressionEntity) (err error) {
	return m.AddSuppressionTx(ctx, nil, e)
}

func (m *MailModel) AddSuppressionTx(ctx context.Context, tx *gorm.DB, e *MailSuppressionEntity) (err error) {
	conflict := clause.OnConflict{DoNothing: true}
	if e.Reason == SuppressionReasonHardBounce || e.Reason == SuppressionReasonComplaint {
		conflict = clause.OnConflict{
			Columns:   []clause.Column{{Name: "lower(email)", Raw: true}},
			DoUpdates: clause.AssignmentColumns([]string{"reason", "source", "note", "create_time"}),
			Where:     clause.Where{Exprs: []clause.Expression{clause.IN{Column: clause.Column{Table: "mail_suppressions", Name: "reason"}, Values: []any{SuppressionReasonUnsubscribe, SuppressionReasonManual}}}},
		}
	}
	return m.txOr(ctx, tx).Clauses(conflict).Create(e).Error
}

func (m *MailModel) DeleteUnsubscribeTx(ctx context.Context, tx *gorm.DB, email string) error {
	return m.txOr(ctx, tx).Where("lower(email)=lower(?) AND reason=?", email, SuppressionReasonUnsubscribe).Delete(&MailSuppressionEntity{}).Error
}

func (m *MailModel) FindSuppressionByEmailTx(ctx context.Context, tx *gorm.DB, email string) (e *MailSuppressionEntity, err error) {
	addr := strings.TrimSpace(email)
	if addr == "" {
		return nil, gorm.ErrRecordNotFound
	}
	e = &MailSuppressionEntity{}
	err = m.txOr(ctx, tx).Where("lower(email) = lower(?)", addr).First(e).Error
	return e, err
}

func (m *MailModel) GetLog(ctx context.Context, id uint64) (e *MailLogEntity, err error) {
	e = &MailLogEntity{}
	err = m.tx(ctx).Where("id = ?", id).First(e).Error
	return e, err
}

func (m *MailModel) DeleteTemplate(ctx context.Context, key, locale string) (err error) {
	return m.tx(ctx).
		Where("template_key = ? AND locale = ?", strings.TrimSpace(key), strings.TrimSpace(locale)).
		Delete(&MailTemplateEntity{}).Error
}

// ---- 发送风控与限速的统计查询 ----

// CountSentSince 统计账号在 since 之后的成功发送量（走 (account_id, sent_at) 索引）。
func (m *MailModel) CountSentSince(ctx context.Context, accountID uint64, since time.Time) (count int64, err error) {
	err = m.tx(ctx).Model(&MailLogEntity{}).
		Where("account_id = ? AND sent_at >= ? AND status IN ?", accountID, since, []string{LogStatusSent, LogStatusDelivered}).
		Count(&count).Error
	return count, err
}

// AccountHealthStat 是单条 GROUP BY + FILTER 聚合出的账号健康统计。
type AccountHealthStat struct {
	AccountID uint64
	Sent7     int64
	Bounced7  int64
	UsedToday int64
}

// AccountHealthStats 一次聚合多个账号的近 7 天发送/退信量与今日成功发送量。
func (m *MailModel) AccountHealthStats(ctx context.Context, accountIDs []uint64, since7, dayStart time.Time) (map[uint64]AccountHealthStat, error) {
	out := make(map[uint64]AccountHealthStat, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	var rows []AccountHealthStat
	err := m.tx(ctx).Model(&MailLogEntity{}).
		Select(
			"account_id, "+
				"COUNT(*) FILTER (WHERE create_time >= ?) AS sent7, "+
				"COUNT(*) FILTER (WHERE create_time >= ? AND status = ? AND error_kind IN ?) AS bounced7, "+
				"COUNT(*) FILTER (WHERE sent_at >= ? AND status IN ?) AS used_today",
			since7,
			since7, LogStatusFailed, []string{"permanent", "bounce"},
			dayStart, []string{LogStatusSent, LogStatusDelivered},
		).
		Where("account_id IN ? AND (create_time >= ? OR sent_at >= ?)", accountIDs, since7, dayStart).
		Group("account_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.AccountID] = r
	}
	return out, nil
}

// SentAndBounced24h 一次聚合出近 24 小时的发送量与退信量（退信以 contact 退信状态或 bounce 事件近似）。
func (m *MailModel) SentAndBounced24h(ctx context.Context, accountID uint64, since time.Time) (sent, bounced int64, err error) {
	type row struct {
		Sent    int64
		Bounced int64
	}
	var r row
	var sq struct{ Total int64 }
	if err = m.tx(ctx).Model(&MailLogEntity{}).
		Select("COUNT(*) AS total").
		Where("account_id = ? AND create_time >= ?", accountID, since).
		Scan(&sq).Error; err != nil {
		return 0, 0, err
	}
	var bq struct{ Total int64 }
	if err = m.tx(ctx).Model(&MailLogEntity{}).
		Select("COUNT(*) AS total").
		Where("account_id = ? AND create_time >= ? AND status = ?", accountID, since, LogStatusFailed).
		Where("error_kind IN ?", []string{"permanent", "bounce"}).
		Scan(&bq).Error; err != nil {
		return 0, 0, err
	}
	r.Sent, r.Bounced = sq.Total, bq.Total
	return r.Sent, r.Bounced, nil
}

// LastSentAtToDomain 返回账号最近一次发往指定收件域的时刻；没有记录返回零值。
func (m *MailModel) LastSentAtToDomain(ctx context.Context, accountID uint64, domain string) (at time.Time, err error) {
	if strings.TrimSpace(domain) == "" {
		return time.Time{}, nil
	}
	var rows []time.Time
	err = m.tx(ctx).Model(&MailLogEntity{}).
		Where("account_id = ? AND status IN ?", accountID, []string{LogStatusSent, LogStatusDelivered}).
		Where("lower(split_part(to_email, '@', 2)) = lower(?)", domain).
		Order("sent_at DESC").Limit(1).Pluck("sent_at", &rows).Error
	if err != nil || len(rows) == 0 {
		return time.Time{}, err
	}
	return rows[0], nil
}

// NormalizeSubject 是去重键的规范化主题：去 Re:/Fwd:/FW: 前缀、小写、压缩空白。
func NormalizeSubject(subject string) string {
	s := strings.ToLower(strings.TrimSpace(subject))
	for {
		trimmed := s
		for _, prefix := range []string{"re:", "fw:", "fwd:"} {
			if strings.HasPrefix(trimmed, prefix) {
				trimmed = strings.TrimSpace(trimmed[len(prefix):])
			}
		}
		if trimmed == s {
			break
		}
		s = trimmed
	}
	return strings.Join(strings.Fields(s), " ")
}

// SentSameKeySince 判断窗口内是否已**成功发出**过「账号+收件人+规范化主题」的邮件（去重）。
// 只计 sent/delivered（pending 的当前这条不算自己），并排除 excludeLogID 指向的当前日志。
func (m *MailModel) SentSameKeySince(ctx context.Context, accountID uint64, to, subject string, since time.Time, excludeLogID uint64) (exists bool, err error) {
	norm := NormalizeSubject(subject)
	if norm == "" {
		return false, nil
	}
	var count int64
	// SQL 侧也做同样规范化（去 Re:/Fwd: 前缀、压缩空白），否则带前缀/多空格的历史主题匹配不到。
	// 前缀可叠加（Re: Fwd: …），用 + 一次剥净，与 Go 侧循环剥离一致。
	normExpr := `regexp_replace(regexp_replace(lower(btrim(subject)),
		'^((re:|fw:|fwd:)\s*)+', '', 'g'), '\s+', ' ', 'g')`
	q := m.tx(ctx).Model(&MailLogEntity{}).
		Where("account_id = ? AND lower(to_email) = lower(?) AND create_time >= ?",
			accountID, strings.TrimSpace(to), since).
		Where("status IN ?", []string{LogStatusSent, LogStatusDelivered}).
		Where(normExpr+" = ?", norm)
	if excludeLogID > 0 {
		q = q.Where("id <> ?", excludeLogID)
	}
	err = q.Count(&count).Error
	return count > 0, err
}

// PauseAccount 把账号置为 paused 并记录原因（人工恢复）。
func (m *MailModel) PauseAccount(ctx context.Context, id uint64, reason string, at time.Time) (err error) {
	return m.tx(ctx).Model(&MailAccountEntity{}).Where("id = ?", id).Updates(map[string]any{
		"status": AccountStatusPaused, "pause_reason": strings.TrimSpace(reason), "update_time": at,
	}).Error
}

// ResumeAccount 把账号恢复为启用并清空暂停原因。
func (m *MailModel) ResumeAccount(ctx context.Context, id uint64, at time.Time) (bool, error) {
	res := m.tx(ctx).Model(&MailAccountEntity{}).Where("id = ? AND status = ?", id, AccountStatusPaused).Updates(map[string]any{
		"status": AccountStatusEnabled, "pause_reason": nil, "update_time": at,
	})
	return res.RowsAffected > 0, res.Error
}

// MailProviderEventEntity 是投递商入站事件；以 (provider, provider_event_id) 唯一去重。
type MailProviderEventEntity struct {
	ID              uint64     `gorm:"column:id;primaryKey"`
	AccountID       uint64     `gorm:"column:account_id"`
	Provider        string     `gorm:"column:provider"`
	ProviderEventID string     `gorm:"column:provider_event_id"`
	EventType       string     `gorm:"column:event_type"`
	Email           string     `gorm:"column:email"`
	ProviderMsgID   *string    `gorm:"column:provider_msg_id"`
	BounceClass     *string    `gorm:"column:bounce_class"`
	Reason          *string    `gorm:"column:reason"`
	RawPayload      *string    `gorm:"column:raw_payload"`
	CreateTime      *time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (MailProviderEventEntity) TableName() string { return "mail_provider_events" }

// AccountByWebhookToken 按 webhook_token 定位账号；未找到返回 gorm.ErrRecordNotFound。
func (m *MailModel) AccountByWebhookToken(ctx context.Context, token string) (e *MailAccountEntity, err error) {
	e = &MailAccountEntity{}
	err = m.tx(ctx).Where("webhook_token = ?", strings.TrimSpace(token)).First(e).Error
	return e, err
}

// InsertProviderEventTx 幂等插入一条投递商事件：唯一键冲突时返回 inserted=false。
func (m *MailModel) InsertProviderEventTx(ctx context.Context, tx *gorm.DB, e *MailProviderEventEntity) (inserted bool, err error) {
	res := m.txOr(ctx, tx).Clauses(clause.OnConflict{DoNothing: true}).Create(e)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// FirstLogForUpdate 只锁定实际发出该消息的账号及对应收件人。
func (m *MailModel) FirstLogForUpdate(ctx context.Context, tx *gorm.DB, accountID uint64, provider, msgID, email string) (*MailLogEntity, error) {
	row := &MailLogEntity{}
	err := m.txOr(ctx, tx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("account_id=? AND provider=? AND provider_msg_id=? AND lower(to_email)=lower(?)", accountID, provider, msgID, email).Order("id DESC").First(row).Error
	return row, err
}

func (m *MailModel) HasProviderEventTx(ctx context.Context, tx *gorm.DB, accountID uint64, provider, msgID, kind, email string) (bool, error) {
	var count int64
	err := m.txOr(ctx, tx).Model(&MailProviderEventEntity{}).Where("account_id=? AND provider=? AND provider_msg_id=? AND event_type=? AND lower(email)=lower(?)", accountID, provider, msgID, kind, email).Count(&count).Error
	return count > 0, err
}

// BumpSoftBounceTx 累计软退信：7 天内计数，达到 3 次转 bounced。
func (m *MailModel) BumpSoftBounceTx(ctx context.Context, tx *gorm.DB, email string, now time.Time) (err error) {
	contact, err := m.contactByEmailTx(ctx, tx, email)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	count := contact.SoftBounceCnt
	if contact.SoftBounceAt == nil || now.Sub(*contact.SoftBounceAt) > 7*24*time.Hour {
		count = 0
	}
	count++
	fields := map[string]any{"soft_bounce_count": count, "soft_bounce_at": now, "update_time": now}
	if count >= 3 {
		fields["status"] = ContactStatusBounced
	}
	if err = m.UpdateContactFieldsTx(ctx, tx, contact.ID, fields); err != nil {
		return err
	}
	if count >= 3 {
		src := "soft_bounce"
		return m.AddSuppressionTx(ctx, tx, &MailSuppressionEntity{
			Email: contact.Email, Reason: SuppressionReasonHardBounce, Source: &src,
		})
	}
	return nil
}

func (m *MailModel) contactByEmailTx(ctx context.Context, tx *gorm.DB, email string) (c *MailContactEntity, err error) {
	c = &MailContactEntity{}
	err = m.txOr(ctx, tx).Where("lower(email) = lower(?)", strings.TrimSpace(email)).First(c).Error
	return c, err
}

// StopRunsOfContactTx 停止指定联系人在事务内所有运行中的实例。
func (m *MailModel) StopRunsOfContactTx(ctx context.Context, tx *gorm.DB, contactID uint64, at time.Time) (err error) {
	return m.txOr(ctx, tx).Model(&MailAutomationRunEntity{}).
		Where("contact_id = ? AND status IN ?", contactID, []string{RunStatusRunning, RunStatusWaiting}).
		Updates(map[string]any{
			"status": RunStatusStopped, "finished_at": at, "update_time": at, "next_run_at": nil,
		}).Error
}

// MailTemplateVersionEntity 是模板历史版本（保留最近 20 个）。
type MailTemplateVersionEntity struct {
	ID         uint64     `gorm:"column:id;primaryKey"`
	TemplateID uint64     `gorm:"column:template_id"`
	Version    int64      `gorm:"column:version"`
	Subject    string     `gorm:"column:subject"`
	BodyHTML   string     `gorm:"column:body_html"`
	BodyText   string     `gorm:"column:body_text"`
	BodyJSON   JSONMap    `gorm:"column:body_json;type:jsonb"`
	CreateBy   uint64     `gorm:"column:create_by"`
	CreateTime *time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (MailTemplateVersionEntity) TableName() string { return "mail_template_versions" }

// InsertTemplateVersionTx 写入一个历史版本。
func (m *MailModel) InsertTemplateVersionTx(ctx context.Context, tx *gorm.DB, e *MailTemplateVersionEntity) error {
	return m.txOr(ctx, tx).Clauses(clause.OnConflict{DoNothing: true}).Create(e).Error
}

// TrimTemplateVersionsTx 只保留最近 keep 个版本。
func (m *MailModel) TrimTemplateVersionsTx(ctx context.Context, tx *gorm.DB, templateID uint64, keep int) error {
	sub := m.txOr(ctx, tx).Model(&MailTemplateVersionEntity{}).
		Select("id").Where("template_id = ?", templateID).
		Order("version DESC").Offset(keep)
	return m.txOr(ctx, tx).Where("id IN (?)", sub).Delete(&MailTemplateVersionEntity{}).Error
}

// ListTemplateVersions 列出模板历史版本（最新在前）。
func (m *MailModel) ListTemplateVersions(ctx context.Context, templateID uint64, limit int) (list []*MailTemplateVersionEntity, err error) {
	if limit <= 0 || limit > 20 {
		limit = 20
	}
	err = m.tx(ctx).Where("template_id = ?", templateID).Order("version DESC").Limit(limit).Find(&list).Error
	return list, err
}

// GetTemplateVersion 读单个历史版本。
func (m *MailModel) GetTemplateVersion(ctx context.Context, templateID uint64, version int64) (*MailTemplateVersionEntity, error) {
	e := &MailTemplateVersionEntity{}
	if err := m.tx(ctx).Where("template_id = ? AND version = ?", templateID, version).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

// UpdateTemplateWithVersionTx 乐观锁更新模板：仅当当前 version=baseVersion 时更新并 +1。
// 返回 affected=false 表示版本冲突。
func (m *MailModel) UpdateTemplateWithVersionTx(ctx context.Context, tx *gorm.DB, id uint64, baseVersion int64, fields map[string]any) (affected bool, err error) {
	fields["version"] = gorm.Expr("version + 1")
	res := m.txOr(ctx, tx).Model(&MailTemplateEntity{}).
		Where("id = ? AND version = ?", id, baseVersion).
		Updates(fields)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// RetryExhausted 判断日志的重试次数是否已达上限（用于重试耗尽后落 failed）。
func (m *MailModel) RetryExhausted(ctx context.Context, id uint64, max int) (bool, error) {
	row, err := m.GetLog(ctx, id)
	if err != nil {
		return false, err
	}
	return row.RetryCount >= max, nil
}

// HashEmailForSuppression 与 service 的 hashEmail 同算法：GDPR 删除后保留的不可逆邮箱指纹。
// 放在 model 是为了抑制查询能在同一层同时匹配明文与哈希，避免跨层调用。
func HashEmailForSuppression(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return "gdpr-" + hex.EncodeToString(sum[:12]) + "@invalid"
}

// PauseAccountTx 是熔断暂停账号的事务内版本。
func (m *MailModel) PauseAccountTx(ctx context.Context, tx *gorm.DB, id uint64, reason string, at time.Time) error {
	return m.txOr(ctx, tx).Model(&MailAccountEntity{}).Where("id = ?", id).Updates(map[string]any{
		"status": AccountStatusPaused, "pause_reason": strings.TrimSpace(reason), "update_time": at,
	}).Error
}

// LastSentAtOfAccount 返回账号最近一次成功发送的时刻（低速率最小间隔判定用）。
func (m *MailModel) LastSentAtOfAccount(ctx context.Context, accountID uint64) (time.Time, error) {
	var rows []time.Time
	err := m.tx(ctx).Model(&MailLogEntity{}).
		Where("account_id = ? AND status IN ?", accountID, []string{LogStatusSent, LogStatusDelivered}).
		Order("sent_at DESC").Limit(1).Pluck("sent_at", &rows).Error
	if err != nil || len(rows) == 0 {
		return time.Time{}, err
	}
	return rows[0], nil
}

// ListTemplateLocales 返回已存在的语言清单（含空串「通用」），供筛选下拉使用。
func (m *MailModel) ListTemplateLocales(ctx context.Context) ([]string, error) {
	var out []string
	err := m.tx(ctx).Model(&MailTemplateEntity{}).
		Distinct().Order("locale ASC").Pluck("locale", &out).Error
	return out, err
}
