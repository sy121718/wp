package model

import (
	"context"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"sort"
	"strconv"
	"strings"
	"time"

	"go_wp/pkg/database"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ContactSourceSystemUser = "system_user"
	ContactSourceImport     = "import"
	ContactSourceManual     = "manual"
	ContactSourceSubscribe  = "subscribe"
)

const (
	ContactStatusPending      = "pending"
	ContactStatusSubscribed   = "subscribed"
	ContactStatusUnsubscribed = "unsubscribed"
	ContactStatusBounced      = "bounced"
	ContactStatusComplained   = "complained"
)

const (
	CampaignStatusDraft     = "draft"
	CampaignStatusScheduled = "scheduled"
	CampaignStatusSending   = "sending"
	CampaignStatusSent      = "sent"
	CampaignStatusFailed    = "failed"
	CampaignStatusCanceled  = "canceled"
)

const (
	EventTypeOpen        = "open"
	EventTypeClick       = "click"
	EventTypeBounce      = "bounce"
	EventTypeUnsubscribe = "unsubscribe"
	EventTypeComplaint   = "complaint"

	EventTypeReply = "reply"
)

type StringArray = database.TextArray

type MailContactEntity struct {
	ID            uint64     `gorm:"column:id;primaryKey"`
	Email         string     `gorm:"column:email"`
	Name          *string    `gorm:"column:name"`
	UserID        *uint64    `gorm:"column:user_id"`
	Source        string     `gorm:"column:source"`
	Status        string     `gorm:"column:status"`
	SubscribedAt  *time.Time `gorm:"column:subscribed_at"`
	ConsentSource *string    `gorm:"column:consent_source"`

	Tags           StringArray `gorm:"column:tags;type:text[]"`
	Attributes     JSONMap     `gorm:"column:attributes;type:jsonb"`
	LastActivityAt *time.Time  `gorm:"column:last_activity_at"`
	SoftBounceCnt  int         `gorm:"column:soft_bounce_count"`
	SoftBounceAt   *time.Time  `gorm:"column:soft_bounce_at"`
	CreateTime     *time.Time  `gorm:"column:create_time;autoCreateTime"`
	UpdateTime     *time.Time  `gorm:"column:update_time"`
}

func (MailContactEntity) TableName() string { return "mail_contacts" }

type MailCampaignEntity struct {
	ID           uint64     `gorm:"column:id;primaryKey"`
	Name         string     `gorm:"column:name"`
	AccountID    uint64     `gorm:"column:account_id"`
	TemplateID   uint64     `gorm:"column:template_id"`
	SegmentID    *uint64    `gorm:"column:segment_id"`
	Subject      string     `gorm:"column:subject"`
	Variables    JSONMap    `gorm:"column:variables;type:jsonb"`
	Status       string     `gorm:"column:status"`
	ScheduledAt  *time.Time `gorm:"column:scheduled_at"`
	StartedAt    *time.Time `gorm:"column:started_at"`
	FinishedAt   *time.Time `gorm:"column:finished_at"`
	TotalCount   int        `gorm:"column:total_count"`
	SentCount    int        `gorm:"column:sent_count"`
	FailedCount  int        `gorm:"column:failed_count"`
	OpenCount    int        `gorm:"column:open_count"`
	ClickCount   int        `gorm:"column:click_count"`
	CreateBy     uint64     `gorm:"column:create_by"`
	ABEnabled    bool       `gorm:"column:ab_enabled"`
	ABSamplePct  int        `gorm:"column:ab_sample_pct"`
	ABWaitHours  int        `gorm:"column:ab_wait_hours"`
	ABMetric     string     `gorm:"column:ab_metric"`
	ABAutoWinner bool       `gorm:"column:ab_auto_winner"`
	CreateTime   *time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime   *time.Time `gorm:"column:update_time"`
}

func (MailCampaignEntity) TableName() string { return "mail_campaigns" }

type MailCampaignEventEntity struct {
	ID         uint64     `gorm:"column:id;primaryKey"`
	CampaignID uint64     `gorm:"column:campaign_id"`
	ContactID  uint64     `gorm:"column:contact_id"`
	EventType  string     `gorm:"column:event_type"`
	URL        *string    `gorm:"column:url"`
	IP         *string    `gorm:"column:ip"`
	UserAgent  *string    `gorm:"column:user_agent"`
	IsBot      bool       `gorm:"column:is_bot"`
	CreateTime *time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (MailCampaignEventEntity) TableName() string { return "mail_campaign_events" }

type ContactFilter struct {
	Keyword string

	Status   string
	Statuses []string

	Tags []string
}

func (m *MailModel) CreateContact(ctx context.Context, e *MailContactEntity) (err error) {
	if e.Tags == nil {
		e.Tags = StringArray{}
	}
	return m.tx(ctx).Create(e).Error
}

// CreateContactTx 在调用方事务内新建联系人。
func (m *MailModel) CreateContactTx(ctx context.Context, tx *gorm.DB, e *MailContactEntity) (err error) {
	if e.Tags == nil {
		e.Tags = StringArray{}
	}
	return tx.WithContext(ctx).Create(e).Error
}

func (m *MailModel) GetContact(ctx context.Context, id uint64) (e *MailContactEntity, err error) {
	e = &MailContactEntity{}
	err = m.tx(ctx).Where("id = ?", id).First(e).Error
	return e, err
}

func (m *MailModel) EnsureSubscriptionContactTx(ctx context.Context, tx *gorm.DB, e *MailContactEntity) (*MailContactEntity, error) {
	db := m.txOr(ctx, tx)
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(e).Error; err != nil {
		return nil, err
	}
	row := &MailContactEntity{}
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("lower(email)=lower(?)", e.Email).First(row).Error
	return row, err
}

func (m *MailModel) GetContactByEmail(ctx context.Context, email string) (e *MailContactEntity, err error) {
	return m.GetContactByEmailTx(ctx, nil, email)
}

func (m *MailModel) GetContactByEmailTx(ctx context.Context, tx *gorm.DB, email string) (e *MailContactEntity, err error) {
	addr := strings.TrimSpace(email)
	if addr == "" {
		return nil, gorm.ErrRecordNotFound
	}
	e = &MailContactEntity{}
	err = m.txOr(ctx, tx).Where("lower(email) = lower(?)", addr).First(e).Error
	return e, err
}

func (m *MailModel) ExistingContactIDs(ctx context.Context, emails []string) (ids map[string]uint64, err error) {
	return m.ExistingContactIDsTx(ctx, nil, emails)
}

func (m *MailModel) ExistingContactIDsTx(ctx context.Context, tx *gorm.DB, emails []string) (ids map[string]uint64, err error) {
	ids = map[string]uint64{}
	if len(emails) == 0 {
		return ids, nil
	}
	lowered := make([]string, 0, len(emails))
	for _, e := range emails {
		if v := strings.TrimSpace(e); v != "" {
			lowered = append(lowered, strings.ToLower(v))
		}
	}
	if len(lowered) == 0 {
		return ids, nil
	}
	var rows []struct {
		ID    uint64
		Email string
	}
	err = m.txOr(ctx, tx).Model(&MailContactEntity{}).
		Select("id, lower(email) AS email").
		Where("lower(email) IN ?", lowered).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		ids[strings.ToLower(r.Email)] = r.ID
	}
	return ids, nil
}

// ExistingContactIDsForUpdateTx 按邮箱锁定已存在的联系人（id 升序）：
// 导入的旧标签差集与随后的更新必须共用这把锁，避免并发导入互相覆盖或重复触发 tag_added。
func (m *MailModel) ExistingContactIDsForUpdateTx(ctx context.Context, tx *gorm.DB, emails []string) (ids map[string]uint64, err error) {
	ids = map[string]uint64{}
	if len(emails) == 0 {
		return ids, nil
	}
	lowered := make([]string, 0, len(emails))
	for _, e := range emails {
		if v := strings.TrimSpace(e); v != "" {
			lowered = append(lowered, strings.ToLower(v))
		}
	}
	if len(lowered) == 0 {
		return ids, nil
	}
	var rows []struct {
		ID    uint64
		Email string
	}
	err = m.txOr(ctx, tx).Model(&MailContactEntity{}).
		Select("id, lower(email) AS email").
		Where("lower(email) IN ?", lowered).
		Order("id ASC").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		ids[strings.ToLower(r.Email)] = r.ID
	}
	return ids, nil
}

const contactTagsChunkSize = 2000

func (m *MailModel) TagsByContactIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (tags map[uint64][]string, err error) {
	tags = make(map[uint64][]string, len(ids))
	if len(ids) == 0 {
		return tags, nil
	}
	uniq := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	for start := 0; start < len(uniq); start += contactTagsChunkSize {
		end := start + contactTagsChunkSize
		if end > len(uniq) {
			end = len(uniq)
		}
		var rows []struct {
			ID   uint64
			Tags StringArray
		}
		if qerr := m.txOr(ctx, tx).Model(&MailContactEntity{}).
			Select("id", "tags").
			Where("id IN ?", uniq[start:end]).
			Scan(&rows).Error; qerr != nil {
			return nil, qerr
		}
		for _, r := range rows {
			tags[r.ID] = r.Tags
		}
	}
	return tags, nil
}

func (m *MailModel) BatchInsertContactsTx(ctx context.Context, tx *gorm.DB, list []*MailContactEntity, batchSize int) (err error) {
	if len(list) == 0 {
		return nil
	}
	for _, e := range list {
		if e.Tags == nil {
			e.Tags = StringArray{}
		}
	}
	if batchSize <= 0 {
		batchSize = 200
	}
	return m.txOr(ctx, tx).CreateInBatches(list, batchSize).Error
}

type ContactImportUpdate struct {
	Email string   `json:"email"`
	Name  *string  `json:"name,omitempty"`
	Tags  []string `json:"tags,omitempty"`
}

func (m *MailModel) BatchUpdateContactImportFields(ctx context.Context, rows []ContactImportUpdate, source string, at time.Time) (emails []string, err error) {
	return m.BatchUpdateContactImportFieldsTx(ctx, nil, rows, source, at)
}

func (m *MailModel) BatchUpdateContactImportFieldsTx(ctx context.Context, tx *gorm.DB, rows []ContactImportUpdate, source string, at time.Time) (emails []string, err error) {
	if len(rows) == 0 {
		return nil, nil
	}
	payload, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	const q = `UPDATE mail_contacts AS c SET
    name        = COALESCE(v.name, c.name),
    tags        = COALESCE(v.tags, c.tags),
    source      = v.source,
    update_time = v.at
FROM (
    SELECT r->>'email' AS email,
           NULLIF(r->>'name', '') AS name,
           CASE WHEN jsonb_typeof(r->'tags') = 'array' AND jsonb_array_length(r->'tags') > 0
                THEN ARRAY(SELECT jsonb_array_elements_text(r->'tags'))::text[]
                ELSE NULL END AS tags,
           ?::text AS source,
           ?::timestamptz AS at
    FROM jsonb_array_elements(?::jsonb) AS r
) AS v
WHERE lower(c.email) = lower(v.email)
RETURNING lower(c.email)`
	if err = m.txOr(ctx, tx).Raw(q, source, at, string(payload)).Scan(&emails).Error; err != nil {
		return nil, err
	}
	return emails, nil
}

func (m *MailModel) ListContacts(ctx context.Context, f ContactFilter, resolve pagination.Range) (list []*MailContactEntity, total int64, err error) {
	q := m.tx(ctx).Model(&MailContactEntity{})
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("email ILIKE ? OR name ILIKE ?", like, like)
	}
	if statuses := utils.MergeTrimmed(f.Status, f.Statuses); len(statuses) == 1 {
		q = q.Where("status = ?", statuses[0])
	} else if len(statuses) > 1 {
		q = q.Where("status IN ?", statuses)
	}
	if len(f.Tags) > 0 {
		q = q.Where("tags @> ?::text[]", database.EncodeTextArray(f.Tags))
	}
	if err = q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset, limit := resolve(total)
	err = q.Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

func (m *MailModel) UpdateContactFields(ctx context.Context, id uint64, fields map[string]any) (err error) {
	return m.UpdateContactFieldsTx(ctx, nil, id, fields)
}

func (m *MailModel) UpdateContactFieldsTx(ctx context.Context, tx *gorm.DB, id uint64, fields map[string]any) (err error) {
	if len(fields) == 0 {
		return nil
	}
	return m.txOr(ctx, tx).Model(&MailContactEntity{}).Where("id = ?", id).Updates(fields).Error
}

func (m *MailModel) UpdateContactStatusByEmail(ctx context.Context, email, status string, at time.Time) (err error) {
	return m.UpdateContactStatusByEmailTx(ctx, nil, email, status, at)
}

func (m *MailModel) UpdateContactStatusByEmailTx(ctx context.Context, tx *gorm.DB, email, status string, at time.Time) (err error) {
	fields := map[string]any{"status": status, "update_time": at}
	if status == ContactStatusSubscribed {
		fields["subscribed_at"] = at
	}
	return m.txOr(ctx, tx).Model(&MailContactEntity{}).Where("lower(email) = lower(?)", strings.TrimSpace(email)).Updates(fields).Error
}

func (m *MailModel) LockContactTagsTx(ctx context.Context, tx *gorm.DB, contactID uint64) (tags StringArray, err error) {
	var row struct{ Tags StringArray }
	err = m.txOr(ctx, tx).Model(&MailContactEntity{}).
		Select("tags").Where("id = ?", contactID).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&row).Error
	if err != nil {
		return nil, err
	}
	return row.Tags, nil
}

// ContactsByIDsTx 按 id 升序锁定并取回联系人：批量写需要稳定顺序加锁，避免并发死锁。
func (m *MailModel) ContactsByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (list []*MailContactEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = m.txOr(ctx, tx).Model(&MailContactEntity{}).
		Where("id IN ?", ids).
		Order("id ASC").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Find(&list).Error
	return list, err
}

func (m *MailModel) DeleteContactsByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (deleted int64, err error) {
	uniq := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return 0, nil
	}
	res := m.txOr(ctx, tx).Where("id IN ?", uniq).Delete(&MailContactEntity{})
	return res.RowsAffected, res.Error
}

func (m *MailModel) ListContactTags(ctx context.Context) (tags []string, err error) {

	err = m.tx(ctx).
		Table(MailContactEntity{}.TableName() + ", unnest(tags) AS t").
		Select("DISTINCT btrim(t) AS tag").
		Where("btrim(t) <> ''").
		Order("tag ASC").
		Scan(&tags).Error
	return tags, err
}

func (m *MailModel) CreateCampaign(ctx context.Context, e *MailCampaignEntity) (err error) {
	return m.tx(ctx).Create(e).Error
}

func (m *MailModel) GetCampaign(ctx context.Context, id uint64) (e *MailCampaignEntity, err error) {
	e = &MailCampaignEntity{}
	err = m.tx(ctx).Where("id = ?", id).First(e).Error
	return e, err
}

func (m *MailModel) DeleteCampaign(ctx context.Context, id uint64) (err error) {
	return m.tx(ctx).Where("id = ?", id).Delete(&MailCampaignEntity{}).Error
}

func (m *MailModel) CampaignsByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (list []*MailCampaignEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = m.txOr(ctx, tx).Model(&MailCampaignEntity{}).
		Where("id IN ?", ids).
		Order("id ASC").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Find(&list).Error
	return list, err
}

func (m *MailModel) DeleteCampaignsByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (deleted int64, err error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := m.txOr(ctx, tx).Where("id IN ?", ids).Delete(&MailCampaignEntity{})
	return res.RowsAffected, res.Error
}

// CampaignListFilter 是活动列表的筛选事实（状态精确、关键词模糊匹配名称/主题）。
type CampaignListFilter struct {
	Status   string
	Statuses []string
	Keyword  string
	IDs      []uint64
}

func (m *MailModel) ListCampaigns(ctx context.Context, filter CampaignListFilter, resolve pagination.Range) (list []*MailCampaignEntity, total int64, err error) {
	ids := filter.IDs
	q := m.tx(ctx).Model(&MailCampaignEntity{})
	if ids != nil {
		if len(ids) == 0 {
			return nil, 0, nil
		}
		q = q.Where("id IN ?", ids)
	}
	if statuses := utils.MergeTrimmed(filter.Status, filter.Statuses); len(statuses) == 1 {
		q = q.Where("status = ?", statuses[0])
	} else if len(statuses) > 1 {
		q = q.Where("status IN ?", statuses)
	}
	if k := strings.TrimSpace(filter.Keyword); k != "" {
		like := "%" + k + "%"
		q = q.Where("(name ILIKE ? OR subject ILIKE ?)", like, like)
	}
	if err = q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset, limit := resolve(total)
	err = q.Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

func (m *MailModel) UpdateCampaignFields(ctx context.Context, id uint64, fields map[string]any) (err error) {
	if len(fields) == 0 {
		return nil
	}
	return m.tx(ctx).Model(&MailCampaignEntity{}).Where("id = ?", id).Updates(fields).Error
}

// CancelScheduledCampaign 原子取消仍处于 scheduled 状态的定时活动，避免与调度器抢占互相覆盖。
func (m *MailModel) CancelScheduledCampaign(ctx context.Context, id uint64) (cancelled bool, err error) {
	res := m.tx(ctx).Model(&MailCampaignEntity{}).
		Where("id = ? AND status = ?", id, CampaignStatusScheduled).
		Updates(map[string]any{
			"status":       CampaignStatusDraft,
			"scheduled_at": nil,
			"update_time":  time.Now(),
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// ClaimCampaignSending 原子抢占群发启动权：仅草稿/失败态允许进入发送中，防止并发双击双发。
func (m *MailModel) ClaimCampaignSending(ctx context.Context, id uint64, fields map[string]any) (claimed bool, err error) {
	res := m.tx(ctx).Model(&MailCampaignEntity{}).
		Where("id = ? AND status IN (?, ?)", id, CampaignStatusDraft, CampaignStatusFailed).
		Updates(fields)
	return res.RowsAffected == 1, res.Error
}

func (m *MailModel) IncrCampaignCountsTx(ctx context.Context, tx *gorm.DB, id uint64, sent, failed int) (err error) {
	if sent == 0 && failed == 0 {
		return nil
	}
	return m.txOr(ctx, tx).Model(&MailCampaignEntity{}).Where("id = ?", id).
		Updates(map[string]any{
			"sent_count":   gorm.Expr("sent_count + ?", sent),
			"failed_count": gorm.Expr("failed_count + ?", failed),
		}).Error
}

func (m *MailModel) CreateEvent(ctx context.Context, e *MailCampaignEventEntity) (err error) {
	return m.CreateEventTx(ctx, nil, e)
}

func (m *MailModel) CreateEventTx(ctx context.Context, tx *gorm.DB, e *MailCampaignEventEntity) (err error) {
	return m.txOr(ctx, tx).Create(e).Error
}

func (m *MailModel) ListCampaignsWithExpiredEvents(ctx context.Context, cutoff time.Time, limit int) (ids []uint64, err error) {
	if limit < 1 {
		return nil, nil
	}
	err = m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Select("campaign_id").
		Group("campaign_id").
		Having("MAX(create_time) < ?", cutoff).
		Order("campaign_id").
		Limit(limit).
		Pluck("campaign_id", &ids).Error
	return ids, err
}

func (m *MailModel) SetCampaignEventTotalsIfUnset(ctx context.Context, campaignID uint64, openCount, clickCount int64) (int64, error) {
	if campaignID == 0 {
		return 0, nil
	}

	res := m.tx(ctx).Model(&MailCampaignEntity{}).
		Where("id = ? AND open_count = 0 AND click_count = 0", campaignID).
		UpdateColumns(map[string]any{"open_count": openCount, "click_count": clickCount})
	return res.RowsAffected, res.Error
}

func (m *MailModel) DeleteEventsBefore(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	if limit < 1 {
		return 0, nil
	}
	sub := m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Select("id").Where("create_time < ?", cutoff).Order("id").Limit(limit)
	res := m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Where("id IN (?)", sub).Delete(&MailCampaignEventEntity{})
	return res.RowsAffected, res.Error
}

// EventTypeStat 是一类事件在单个活动内的总次数与去重联系人数（不含机器人）。
type EventTypeStat struct {
	EventType        string
	Total            int64
	DistinctContacts int64
}

// EventStatsByType 单条 GROUP BY event_type 一次取回总事件数与去重联系人数（严格 is_bot = false）。
func (m *MailModel) EventStatsByType(ctx context.Context, campaignID uint64) (map[string]EventTypeStat, error) {
	var rows []EventTypeStat
	err := m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Select("event_type, COUNT(*) AS total, COUNT(DISTINCT contact_id) AS distinct_contacts").
		Where("campaign_id = ? AND is_bot = false", campaignID).
		Group("event_type").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]EventTypeStat, len(rows))
	for _, r := range rows {
		out[r.EventType] = r
	}
	return out, nil
}

// DistinctEventCountsByCampaigns 对多个活动一次 GROUP BY campaign_id, event_type 统计去重人数（严格 is_bot = false）。
func (m *MailModel) DistinctEventCountsByCampaigns(ctx context.Context, campaignIDs []uint64, eventTypes []string) (map[uint64]map[string]int64, error) {
	out := make(map[uint64]map[string]int64, len(campaignIDs))
	if len(campaignIDs) == 0 || len(eventTypes) == 0 {
		return out, nil
	}
	type row struct {
		CampaignID uint64
		EventType  string
		Total      int64
	}
	var rows []row
	err := m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Select("campaign_id, event_type, COUNT(DISTINCT contact_id) AS total").
		Where("campaign_id IN ? AND event_type IN ? AND is_bot = false", campaignIDs, eventTypes).
		Group("campaign_id, event_type").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if out[r.CampaignID] == nil {
			out[r.CampaignID] = make(map[string]int64, len(eventTypes))
		}
		out[r.CampaignID][r.EventType] = r.Total
	}
	return out, nil
}

func (m *MailModel) CountEventsByType(ctx context.Context, campaignID uint64) (counts map[string]int64, err error) {
	type row struct {
		EventType string
		Total     int64
	}
	var rows []row
	err = m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Select("event_type, COUNT(*) AS total").
		Where("campaign_id = ? AND is_bot = false", campaignID).
		Group("event_type").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	counts = map[string]int64{}
	for _, r := range rows {
		counts[r.EventType] = r.Total
	}
	return counts, nil
}

// CountDistinctContactsByEvent 统计去重人数；默认排除机器人事件（is_bot = false）。
func (m *MailModel) CountDistinctContactsByEvent(ctx context.Context, campaignID uint64, eventType string) (count int64, err error) {
	err = m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Where("campaign_id = ? AND event_type = ? AND is_bot = false", campaignID, eventType).
		Distinct("contact_id").Count(&count).Error
	return count, err
}

// CountDistinctContactsByEventIncludeBot 统计含机器人事件的去重人数（页面可切换显示）。
func (m *MailModel) CountDistinctContactsByEventIncludeBot(ctx context.Context, campaignID uint64, eventType string) (count int64, err error) {
	err = m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Where("campaign_id = ? AND event_type = ?", campaignID, eventType).
		Distinct("contact_id").Count(&count).Error
	return count, err
}

type ClickStat struct {
	URL   string
	Total int64

	Contacts int64
}

func (m *MailModel) ClickRanking(ctx context.Context, campaignID uint64, limit int) (list []ClickStat, err error) {
	if limit <= 0 {
		limit = 20
	}
	err = m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Select("url, COUNT(*) AS total, COUNT(DISTINCT contact_id) AS contacts").
		Where("campaign_id = ? AND event_type = ? AND url IS NOT NULL AND url <> '' AND is_bot = false", campaignID, EventTypeClick).
		Group("url").Order("contacts DESC, total DESC").Limit(limit).Scan(&list).Error
	return list, err
}

type RecipientRow struct {
	ContactID uint64
	Email     string
	Name      *string
	Status    string
	SentAt    *time.Time
	ErrorKind *string
	Opened    int64
	Clicked   int64
}

func (m *MailModel) ListRecipients(ctx context.Context, campaignID uint64, resolve pagination.Range) (list []RecipientRow, total int64, err error) {
	base := m.tx(ctx).Table("mail_logs AS l").Where("l.campaign_id = ?", campaignID)
	if err = base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset, limit := resolve(total)
	err = m.tx(ctx).Table("mail_logs AS l").
		Select("l.contact_id AS contact_id, l.to_email AS email, c.name AS name, l.status AS status, "+
			"l.sent_at AS sent_at, l.error_kind AS error_kind, "+
			"COALESCE(o.total, 0) AS opened, COALESCE(k.total, 0) AS clicked").
		Joins("LEFT JOIN mail_contacts c ON c.id = l.contact_id").
		Joins("LEFT JOIN (SELECT contact_id, COUNT(*) AS total FROM mail_campaign_events WHERE campaign_id = ? AND event_type = 'open' AND is_bot = false GROUP BY contact_id) o ON o.contact_id = l.contact_id", campaignID).
		Joins("LEFT JOIN (SELECT contact_id, COUNT(*) AS total FROM mail_campaign_events WHERE campaign_id = ? AND event_type = 'click' AND is_bot = false GROUP BY contact_id) k ON k.contact_id = l.contact_id", campaignID).
		Where("l.campaign_id = ?", campaignID).
		Order("l.id DESC").Offset(offset).Limit(limit).Scan(&list).Error
	return list, total, err
}

// ClaimScheduledCampaigns 抢占到点的定时活动：事务内 FOR UPDATE SKIP LOCKED 选中，
// 再逐行置 sending。多实例并发扫描时同一行只会被一方锁到，其余实例跳过。
func (m *MailModel) ClaimScheduledCampaigns(ctx context.Context, now time.Time, limit int) (ids []uint64, err error) {
	if limit < 1 {
		return nil, nil
	}
	err = m.Transaction(ctx, func(tx *gorm.DB) error {
		var rows []*MailCampaignEntity
		if qerr := m.txOr(ctx, tx).Model(&MailCampaignEntity{}).
			Where("status = ? AND scheduled_at IS NOT NULL AND scheduled_at <= ?", CampaignStatusScheduled, now).
			Order("scheduled_at").
			Limit(limit).
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Find(&rows).Error; qerr != nil {
			return qerr
		}
		ids = ids[:0]
		for _, r := range rows {
			if uerr := m.txOr(ctx, tx).Model(&MailCampaignEntity{}).
				Where("id = ? AND status = ?", r.ID, CampaignStatusScheduled).
				Updates(map[string]any{"status": CampaignStatusSending, "update_time": now}).Error; uerr != nil {
				return uerr
			}
			ids = append(ids, r.ID)
		}
		return nil
	})
	return ids, err
}

// MailCampaignVariantEntity 是活动 A/B 变体。
type MailCampaignVariantEntity struct {
	ID         uint64     `gorm:"column:id;primaryKey"`
	CampaignID uint64     `gorm:"column:campaign_id"`
	Label      string     `gorm:"column:label"`
	Subject    string     `gorm:"column:subject"`
	TemplateID *uint64    `gorm:"column:template_id"`
	IsWinner   bool       `gorm:"column:is_winner"`
	SentCount  int        `gorm:"column:sent_count"`
	OpenCount  int        `gorm:"column:open_count"`
	ClickCount int        `gorm:"column:click_count"`
	CreateTime *time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime *time.Time `gorm:"column:update_time"`
}

func (MailCampaignVariantEntity) TableName() string { return "mail_campaign_variants" }

func (m *MailModel) CreateVariant(ctx context.Context, e *MailCampaignVariantEntity) error {
	return m.tx(ctx).Create(e).Error
}

func (m *MailModel) ListVariants(ctx context.Context, campaignID uint64) (list []*MailCampaignVariantEntity, err error) {
	err = m.tx(ctx).Where("campaign_id = ?", campaignID).Order("label ASC").Find(&list).Error
	return list, err
}

// VariantBelongs 判断变体属于哪个活动（事件回填按 campaign+variant 双键校验）。
func (m *MailModel) VariantBelongs(ctx context.Context, campaignID, variantID uint64) (bool, error) {
	if campaignID == 0 || variantID == 0 {
		return false, nil
	}
	var count int64
	err := m.tx(ctx).Model(&MailCampaignVariantEntity{}).
		Where("id = ? AND campaign_id = ?", variantID, campaignID).Count(&count).Error
	return count > 0, err
}

// BumpVariantOpenClick 按联系人在事件处理时回填变体的打开/点击计数。
// 用 (campaign_id, contact_id) 定位收件人当时命中的变体，不信任请求侧传来的变体 ID。
func (m *MailModel) BumpVariantOpenClick(ctx context.Context, campaignID, contactID uint64, eventType string) error {
	col := "open_count"
	if eventType == EventTypeClick {
		col = "click_count"
	}
	// 变体归属记录在发送日志上（同一活动同一联系人只可能命中一个变体）。
	var rows []uint64
	if err := m.tx(ctx).Model(&MailLogEntity{}).
		Where("campaign_id = ? AND contact_id = ? AND variant_id IS NOT NULL", campaignID, contactID).
		Order("id DESC").Limit(1).Pluck("variant_id", &rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	return m.tx(ctx).Model(&MailCampaignVariantEntity{}).
		Where("id = ? AND campaign_id = ?", rows[0], campaignID).
		Update(col, gorm.Expr(col+" + 1")).Error
}

// IncVariantSentCountsTx 在事务内按变体 ID 累加 sent_count（顺序稳定防死锁）。
func (m *MailModel) IncVariantSentCountsTx(ctx context.Context, tx *gorm.DB, counts map[uint64]int) error {
	if len(counts) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(counts))
	for id, cnt := range counts {
		if id > 0 && cnt > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	now := time.Now()
	db := m.txOr(ctx, tx)
	for _, id := range ids {
		if err := db.Model(&MailCampaignVariantEntity{}).Where("id = ?", id).Updates(map[string]any{
			"sent_count":  gorm.Expr("sent_count + ?", counts[id]),
			"update_time": now,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

// FinishCampaignIfSendingTx 仅在活动仍为 sending 时推进为 sent。
func (m *MailModel) FinishCampaignIfSendingTx(ctx context.Context, tx *gorm.DB, campaignID uint64, now time.Time) (bool, error) {
	if campaignID == 0 {
		return false, nil
	}
	res := m.txOr(ctx, tx).Model(&MailCampaignEntity{}).
		Where("id = ? AND status = ?", campaignID, CampaignStatusSending).
		Updates(map[string]any{
			"status":      CampaignStatusSent,
			"finished_at": now,
			"update_time": now,
		})
	return res.RowsAffected == 1, res.Error
}

func (m *MailModel) UpdateVariantCounts(ctx context.Context, id uint64, sent, opens, clicks int) error {
	return m.tx(ctx).Model(&MailCampaignVariantEntity{}).Where("id = ?", id).Updates(map[string]any{
		"sent_count":  gorm.Expr("sent_count + ?", sent),
		"open_count":  gorm.Expr("open_count + ?", opens),
		"click_count": gorm.Expr("click_count + ?", clicks),
		"update_time": time.Now(),
	}).Error
}

func (m *MailModel) LockVariantsTx(ctx context.Context, tx *gorm.DB, campaignID uint64) ([]*MailCampaignVariantEntity, error) {
	var rows []*MailCampaignVariantEntity
	err := m.txOr(ctx, tx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("campaign_id=?", campaignID).Order("label ASC,id ASC").Find(&rows).Error
	return rows, err
}

func (m *MailModel) MarkVariantWinnerTx(ctx context.Context, tx *gorm.DB, campaignID, variantID uint64) error {
	result := m.txOr(ctx, tx).Model(&MailCampaignVariantEntity{}).Where("campaign_id=? AND id=? AND NOT is_winner", campaignID, variantID).Update("is_winner", true)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// ListContactAttributeKeys 返回联系人 attributes 中出现过的键名（供变量目录，走 jsonb 键展开）。
func (m *MailModel) ListContactAttributeKeys(ctx context.Context, limit int) (keys []string, err error) {
	if limit <= 0 {
		limit = 200
	}
	err = m.tx(ctx).Table(MailContactEntity{}.TableName()+" AS c, jsonb_each(c.attributes) AS kv").
		Select("DISTINCT kv.key").
		Where("c.attributes IS NOT NULL").
		Order("kv.key ASC").Limit(limit).
		Pluck("kv.key", &keys).Error
	return keys, err
}

// MailStatBucket 是按日聚合的一桶投递事实。
type MailStatBucket struct {
	Day       string
	Sent      int64
	Delivered int64
	Opened    int64
	Clicked   int64
	Bounced   int64
	Complaint int64
	Unsub     int64
}

// mailDayBucketExpr 是统计桶的日期表达式：先按 UTC 切日，再转回同一时刻读回，
// 保证扫描出来的 time.Time 与桶键是同一口径（AGENTS.md 聚合口径：::date 不用）。
func mailDayBucketExpr(col string) string {
	return "(date_trunc('day', " + col + " AT TIME ZONE 'UTC') AT TIME ZONE 'UTC')"
}

// StatsSince 按日（UTC）聚合近 N 天投递与互动事实；桶键用 AT TIME ZONE 'UTC' 统一口径。
func (m *MailModel) StatsSince(ctx context.Context, since time.Time, includeBot bool) (buckets []MailStatBucket, err error) {
	// 发送事实：按 sent_at 计发送量（只含确实发出的日志）。
	var sent []struct {
		Day time.Time
		N   int64
	}
	if err = m.tx(ctx).Model(&MailLogEntity{}).
		Select(mailDayBucketExpr("sent_at")+" AS day, COUNT(*) AS n").
		Where("sent_at >= ? AND status IN ?", since, []string{LogStatusSent, LogStatusDelivered}).
		Group("day").Order("day").Scan(&sent).Error; err != nil {
		return nil, err
	}
	// 失败/退信按 create_time 计（failed 日志通常没有 sent_at，用 sent_at 过滤会恒漏算）。
	failByDay := map[string]int64{}
	var fails []struct {
		Day time.Time
		N   int64
	}
	if err = m.tx(ctx).Model(&MailLogEntity{}).
		Select(mailDayBucketExpr("create_time")+" AS day, COUNT(*) AS n").
		Where("create_time >= ? AND status = ?", since, LogStatusFailed).
		Group("day").Scan(&fails).Error; err != nil {
		return nil, err
	}
	for _, f := range fails {
		failByDay[f.Day.UTC().Format("2006-01-02")] = f.N
	}
	deliv := map[string]int64{}
	var dlv []struct {
		Day time.Time
		N   int64
	}
	if err = m.tx(ctx).Model(&MailLogEntity{}).
		Select(mailDayBucketExpr("delivered_at")+" AS day, COUNT(*) AS n").
		Where("delivered_at >= ?", since).
		Group("day").Scan(&dlv).Error; err != nil {
		return nil, err
	}
	for _, d := range dlv {
		deliv[d.Day.UTC().Format("2006-01-02")] = d.N
	}

	// 互动事实：mail_campaign_events 按事件类型 + 去重联系人。
	type evRow struct {
		Day  time.Time
		Type string
		N    int64
	}
	var evs []evRow
	q := m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Select(mailDayBucketExpr("create_time")+" AS day, event_type AS type, COUNT(DISTINCT contact_id) AS n").
		Where("create_time >= ?", since)
	if !includeBot {
		q = q.Where("is_bot = false")
	}
	if err = q.Group("day, event_type").Scan(&evs).Error; err != nil {
		return nil, err
	}
	evMap := map[string]map[string]int64{}
	for _, e := range evs {
		day := e.Day.UTC().Format("2006-01-02")
		if evMap[day] == nil {
			evMap[day] = map[string]int64{}
		}
		evMap[day][e.Type] = e.N
	}

	byDay := map[string]*MailStatBucket{}
	order := make([]string, 0, len(sent))
	for _, s := range sent {
		day := s.Day.UTC().Format("2006-01-02")
		byDay[day] = &MailStatBucket{
			Day:       day,
			Sent:      s.N,
			Delivered: deliv[day],
			Bounced:   failByDay[day],
		}
		order = append(order, day)
	}
	// 纯失败日（当日无成功发送、只有 failed/退信）也要成桶，否则整日丢失。
	for day, n := range failByDay {
		if byDay[day] == nil {
			byDay[day] = &MailStatBucket{Day: day, Bounced: n}
			order = append(order, day)
		}
	}
	for day, types := range evMap {
		if byDay[day] == nil {
			byDay[day] = &MailStatBucket{Day: day}
			order = append(order, day)
		}
		b := byDay[day]
		b.Opened = types[EventTypeOpen]
		b.Clicked = types[EventTypeClick]
		if types[EventTypeBounce] > b.Bounced {
			b.Bounced = types[EventTypeBounce]
		}
		b.Complaint = types[EventTypeComplaint]
		b.Unsub = types[EventTypeUnsubscribe]
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	for _, d := range order {
		buckets = append(buckets, *byDay[d])
	}
	return buckets, nil
}

// CountContactEventsSince 统计联系人某类事件在 since 之后的次数（自动化条件树用）。
func (m *MailModel) CountContactEventsSince(ctx context.Context, contactID uint64, eventType string, since time.Time) (count int64, err error) {
	err = m.tx(ctx).Model(&MailCampaignEventEntity{}).
		Where("contact_id = ? AND event_type = ? AND create_time >= ? AND is_bot = false",
			contactID, eventType, since).
		Count(&count).Error
	return count, err
}

// CountContactLogsSince 统计联系人在 since 之后的发信/送达次数（系统行为标签 event.sent / event.delivered 用）。
func (m *MailModel) CountContactLogsSince(ctx context.Context, contactID uint64, kind string, since time.Time) (count int64, err error) {
	q := m.tx(ctx).Model(&MailLogEntity{}).Where("contact_id = ?", contactID)
	switch kind {
	case "delivered":
		q = q.Where("status = ? AND COALESCE(delivered_at, create_time) >= ?", LogStatusDelivered, since)
	default:
		q = q.Where("status IN ? AND COALESCE(sent_at, create_time) >= ?", []string{LogStatusSent, LogStatusDelivered}, since)
	}
	err = q.Count(&count).Error
	return count, err
}

// MailCampaignRecipientEntity 是活动受众快照的一行。
type MailCampaignRecipientEntity struct {
	ID            uint64     `gorm:"column:id;primaryKey"`
	CampaignID    uint64     `gorm:"column:campaign_id"`
	ContactID     uint64     `gorm:"column:contact_id"`
	Status        string     `gorm:"column:status"`
	DispatchRound int        `gorm:"column:dispatch_round;not null;default:1"`
	ClaimToken    string     `gorm:"column:claim_token;not null;default:''"`
	ClaimedAt     *time.Time `gorm:"column:claimed_at"`
	LogID         *uint64    `gorm:"column:log_id"`
	CreateTime    *time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime    *time.Time `gorm:"column:update_time"`
}

func (MailCampaignRecipientEntity) TableName() string { return "mail_campaign_recipients" }

// ClearSnapshotRecipients 清理活动的旧受众快照（回退草稿或重跑前调用，防止旧分群收件人残留误发）。
func (m *MailModel) ClearSnapshotRecipients(ctx context.Context, campaignID uint64) error {
	if campaignID == 0 {
		return nil
	}
	return m.tx(ctx).Where("campaign_id = ?", campaignID).Delete(&MailCampaignRecipientEntity{}).Error
}

// SnapshotRecipients 把当前符合条件的分群成员写进活动快照（幂等：重复启动不重复插入）。
func (m *MailModel) SnapshotRecipients(ctx context.Context, campaignID uint64, contactIDs []uint64) (int64, error) {
	if campaignID == 0 || len(contactIDs) == 0 {
		return 0, nil
	}
	rows := make([]MailCampaignRecipientEntity, 0, len(contactIDs))
	for _, id := range contactIDs {
		rows = append(rows, MailCampaignRecipientEntity{CampaignID: campaignID, ContactID: id, Status: "pending"})
	}
	res := m.tx(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "campaign_id"}, {Name: "contact_id"}},
		DoNothing: true,
	}).CreateInBatches(rows, 500)
	return res.RowsAffected, res.Error
}

// ListSnapshotRecipients 取快照里的行（按快照行 id 游标分批）。
// statuses 非空时只取指定状态的行（A/B 阶段 1 只发 pending 的样本行）。
func (m *MailModel) ListSnapshotRecipients(ctx context.Context, campaignID, afterID uint64, statuses []string, limit int) (list []*MailCampaignRecipientEntity, err error) {
	if limit <= 0 {
		limit = 500
	}
	q := m.tx(ctx).Model(&MailCampaignRecipientEntity{}).
		Where("campaign_id = ?", campaignID)
	if len(statuses) > 0 {
		q = q.Where("status IN ?", statuses)
	}
	if afterID > 0 {
		q = q.Where("id > ?", afterID)
	}
	err = q.Order("id ASC").Limit(limit).Find(&list).Error
	return list, err
}

// ClaimSnapshotRecipients 独占领取 pending 或租约已失效的 claimed 快照行，返回实际被本执行器领取的行。
func (m *MailModel) ClaimSnapshotRecipients(ctx context.Context, campaignID uint64, ids []uint64, claimToken string, now, staleBefore time.Time) ([]*MailCampaignRecipientEntity, error) {
	if campaignID == 0 || len(ids) == 0 || strings.TrimSpace(claimToken) == "" {
		return nil, nil
	}
	var claimed []*MailCampaignRecipientEntity
	err := m.tx(ctx).Model(&claimed).
		Clauses(clause.Returning{}).
		Where("campaign_id = ? AND id IN ? AND (status = ? OR (status = ? AND (claim_token = '' OR claimed_at IS NULL OR claimed_at < ?)))",
			campaignID, ids, "pending", "claimed", staleBefore).
		Updates(map[string]any{
			"status":      "claimed",
			"claim_token": claimToken,
			"claimed_at":  now,
			"update_time": now,
		}).Error
	return claimed, err
}

// ReclaimEnqueuingSnapshotRecipients 独占接管已释放或租约过期的 enqueuing 行，用于恢复核对。
func (m *MailModel) ReclaimEnqueuingSnapshotRecipients(ctx context.Context, campaignID uint64, ids []uint64, claimToken string, now, staleBefore time.Time) ([]*MailCampaignRecipientEntity, error) {
	if campaignID == 0 || len(ids) == 0 || strings.TrimSpace(claimToken) == "" {
		return nil, nil
	}
	var claimed []*MailCampaignRecipientEntity
	err := m.tx(ctx).Model(&claimed).
		Clauses(clause.Returning{}).
		Where("campaign_id = ? AND id IN ? AND status = ? AND (claim_token = '' OR claimed_at IS NULL OR claimed_at < ?)",
			campaignID, ids, "enqueuing", staleBefore).
		Updates(map[string]any{
			"claim_token": claimToken,
			"claimed_at":  now,
			"update_time": now,
		}).Error
	return claimed, err
}

// ReleaseClaimToken 释放仍归本执行器持有且未进入终态（claimed/enqueuing）的租约令牌，
// 让异常退出后的重试无需等待 2 分钟租约超时即可接管。
func (m *MailModel) ReleaseClaimToken(ctx context.Context, campaignID uint64, claimToken string) error {
	if campaignID == 0 || strings.TrimSpace(claimToken) == "" {
		return nil
	}
	return m.tx(ctx).Model(&MailCampaignRecipientEntity{}).
		Where("campaign_id = ? AND claim_token = ? AND status IN ?", campaignID, claimToken, []string{"claimed", "enqueuing"}).
		Updates(map[string]any{
			"claim_token": "",
			"claimed_at":  nil,
			"update_time": time.Now(),
		}).Error
}

// LateReceipt 只投影原轮次已确认的日志，旧轮次和其他收件人的回执不能替代本次结果。
type LateReceipt struct {
	RecipientID uint64
	LogID       uint64
	Status      string
	VariantID   uint64
}

func lateReceipts(db *gorm.DB) *gorm.DB {
	return db.Table("mail_campaign_recipients AS r").
		Joins("JOIN mail_logs AS l ON l.campaign_id = r.campaign_id AND l.contact_id = r.contact_id AND l.dispatch_round = r.dispatch_round AND (r.log_id IS NULL OR r.log_id = l.id)").
		Where("r.status = ? AND r.claim_token = '' AND l.status IN ?", "uncertain", []string{LogStatusSent, LogStatusDelivered, LogStatusFailed, LogStatusSuppressed})
}

// CampaignIDsWithLateReceipts 仅扫描仍在发送且已有确定结果的活动。
func (m *MailModel) CampaignIDsWithLateReceipts(ctx context.Context, limit int) ([]uint64, error) {
	var ids []uint64
	err := lateReceipts(m.tx(ctx)).Joins("JOIN mail_campaigns AS c ON c.id = r.campaign_id").
		Where("c.status = ?", CampaignStatusSending).Distinct("r.campaign_id").Order("r.campaign_id").Limit(limit).Pluck("r.campaign_id", &ids).Error
	return ids, err
}

func (m *MailModel) LateReceiptsTx(ctx context.Context, tx *gorm.DB, campaignID uint64, limit int) ([]LateReceipt, error) {
	var rows []LateReceipt
	err := lateReceipts(m.txOr(ctx, tx)).Select("r.id AS recipient_id, l.id AS log_id, l.status, l.variant_id").
		Where("r.campaign_id = ?", campaignID).Order("r.id").Limit(limit).
		Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "r"}}).Find(&rows).Error
	return rows, err
}

// CountUnresolvedSnapshotRecipientsTx 统计活动下所有未解决（pending/claimed/enqueuing/uncertain）的快照行与状态明细。
func (m *MailModel) CountUnresolvedSnapshotRecipientsTx(ctx context.Context, tx *gorm.DB, campaignID uint64) (int64, map[string]int64, error) {
	detail := make(map[string]int64)
	if campaignID == 0 {
		return 0, detail, nil
	}
	type statusCount struct {
		Status string
		Total  int64
	}
	var rows []statusCount
	err := m.txOr(ctx, tx).Model(&MailCampaignRecipientEntity{}).
		Select("status, COUNT(*) AS total").
		Where("campaign_id = ? AND status IN ?", campaignID, []string{"pending", "claimed", "enqueuing", "uncertain"}).
		Group("status").
		Scan(&rows).Error
	if err != nil {
		return 0, nil, err
	}
	var total int64
	for _, r := range rows {
		detail[r.Status] = r.Total
		total += r.Total
	}
	return total, detail, nil
}

// SnapshotRowLogUpdate 是按快照行 ID 推进状态时的 (id, logID) 映射。
type SnapshotRowLogUpdate struct {
	ID    uint64
	LogID uint64
}

// TransitionSnapshotRecipientTx 在事务内带 claim_token 围栏推进单条快照行状态，返回实际影响行数。
func (m *MailModel) TransitionSnapshotRecipientTx(ctx context.Context, tx *gorm.DB, campaignID, id uint64, fromStatus, claimToken, toStatus string, logID *uint64, clearClaim bool, now time.Time) (int64, error) {
	if campaignID == 0 || id == 0 || strings.TrimSpace(fromStatus) == "" || strings.TrimSpace(toStatus) == "" {
		return 0, nil
	}
	updates := map[string]any{
		"status":      toStatus,
		"update_time": now,
	}
	if logID != nil {
		updates["log_id"] = *logID
	}
	if clearClaim {
		updates["claim_token"] = ""
		updates["claimed_at"] = nil
	}
	res := m.txOr(ctx, tx).Model(&MailCampaignRecipientEntity{}).
		Where("campaign_id = ? AND id = ? AND status = ? AND claim_token = ?", campaignID, id, fromStatus, claimToken).
		Updates(updates)
	return res.RowsAffected, res.Error
}

// MarkSnapshotRecipientEnqueuingTx 在入队调用前将 claimed 行推进为 enqueuing 并刷新租约时间。
func (m *MailModel) MarkSnapshotRecipientEnqueuingTx(ctx context.Context, tx *gorm.DB, campaignID, id, logID uint64, claimToken string, now time.Time) (int64, error) {
	if campaignID == 0 || id == 0 || strings.TrimSpace(claimToken) == "" {
		return 0, nil
	}
	updates := map[string]any{
		"status":      "enqueuing",
		"claimed_at":  now,
		"update_time": now,
	}
	if logID > 0 {
		updates["log_id"] = logID
	}
	res := m.txOr(ctx, tx).Model(&MailCampaignRecipientEntity{}).
		Where("campaign_id = ? AND id = ? AND status = ? AND claim_token = ?", campaignID, id, "claimed", claimToken).
		Updates(updates)
	return res.RowsAffected, res.Error
}

// BatchTransitionSnapshotRecipientsNoLogTx 在事务内带 claim_token 围栏批量推进无日志快照行（如 skipped），
// 返回实际迁移的快照行 id 集合。
func (m *MailModel) BatchTransitionSnapshotRecipientsNoLogTx(ctx context.Context, tx *gorm.DB, campaignID uint64, ids []uint64, fromStatus, claimToken, toStatus string, now time.Time) ([]uint64, error) {
	if campaignID == 0 || len(ids) == 0 || strings.TrimSpace(fromStatus) == "" || strings.TrimSpace(toStatus) == "" {
		return nil, nil
	}
	var updated []MailCampaignRecipientEntity
	err := m.txOr(ctx, tx).Model(&updated).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
		Where("campaign_id = ? AND id IN ? AND status = ? AND claim_token = ?", campaignID, ids, fromStatus, claimToken).
		Updates(map[string]any{
			"status":      toStatus,
			"log_id":      nil,
			"claim_token": "",
			"claimed_at":  nil,
			"update_time": now,
		}).Error
	if err != nil {
		return nil, err
	}
	out := make([]uint64, 0, len(updated))
	for _, r := range updated {
		out = append(out, r.ID)
	}
	return out, nil
}

// BatchTransitionSnapshotRecipientsWithLogTx 在事务内带 claim_token 围栏批量写入 log_id 并推进状态，
// 返回实际迁移的快照行 id 集合。
func (m *MailModel) BatchTransitionSnapshotRecipientsWithLogTx(ctx context.Context, tx *gorm.DB, campaignID uint64, fromStatus, claimToken, toStatus string, clearClaim bool, items []SnapshotRowLogUpdate, now time.Time) ([]uint64, error) {
	if campaignID == 0 || len(items) == 0 || strings.TrimSpace(fromStatus) == "" || strings.TrimSpace(toStatus) == "" {
		return nil, nil
	}
	ids, expr, args := buildSnapshotLogCaseExpr(items)
	if len(ids) == 0 {
		return nil, nil
	}
	updates := map[string]any{
		"status":      toStatus,
		"log_id":      gorm.Expr(expr, args...),
		"update_time": now,
	}
	if clearClaim {
		updates["claim_token"] = ""
		updates["claimed_at"] = nil
	}
	var updated []MailCampaignRecipientEntity
	err := m.txOr(ctx, tx).Model(&updated).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
		Where("campaign_id = ? AND id IN ? AND status = ? AND claim_token = ?", campaignID, ids, fromStatus, claimToken).
		Updates(updates).Error
	if err != nil {
		return nil, err
	}
	out := make([]uint64, 0, len(updated))
	for _, r := range updated {
		out = append(out, r.ID)
	}
	return out, nil
}

// SetSnapshotRecipientLogIDsTx 在事务内仅回填 log_id，保持当前 status 与 claim_token 不变（非事务队列入队前用）。
func (m *MailModel) SetSnapshotRecipientLogIDsTx(ctx context.Context, tx *gorm.DB, campaignID uint64, fromStatus, claimToken string, items []SnapshotRowLogUpdate, now time.Time) ([]uint64, error) {
	if campaignID == 0 || len(items) == 0 || strings.TrimSpace(fromStatus) == "" {
		return nil, nil
	}
	ids, expr, args := buildSnapshotLogCaseExpr(items)
	if len(ids) == 0 {
		return nil, nil
	}
	var updated []MailCampaignRecipientEntity
	err := m.txOr(ctx, tx).Model(&updated).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}}}).
		Where("campaign_id = ? AND id IN ? AND status = ? AND claim_token = ?", campaignID, ids, fromStatus, claimToken).
		Updates(map[string]any{
			"log_id":      gorm.Expr(expr, args...),
			"update_time": now,
		}).Error
	if err != nil {
		return nil, err
	}
	out := make([]uint64, 0, len(updated))
	for _, r := range updated {
		out = append(out, r.ID)
	}
	return out, nil
}

func buildSnapshotLogCaseExpr(items []SnapshotRowLogUpdate) ([]uint64, string, []any) {
	ids := make([]uint64, 0, len(items))
	var expr strings.Builder
	args := make([]any, 0, len(items)*2)
	expr.WriteString("CASE id")
	for _, it := range items {
		if it.ID == 0 {
			continue
		}
		ids = append(ids, it.ID)
		expr.WriteString(" WHEN ? THEN ?::bigint")
		args = append(args, it.ID, it.LogID)
	}
	expr.WriteString(" END")
	return ids, expr.String(), args
}

// HasQueueJob 检查 PG 持久化队列 sys_jobs 是否已存在匹配任务（unique_key=opKey 或 payload->>'log_id'=logID）。
// 用于 enqueuing 状态恢复核对；注意 pkg/queue/provider/postgres.go 当前未将 TaskID 写入独立列，
// 因此同时核对 unique_key 与 payload->>'log_id'。
func (m *MailModel) HasQueueJob(ctx context.Context, kind, opKey string, logID uint64) (bool, error) {
	kind = strings.TrimSpace(kind)
	opKey = strings.TrimSpace(opKey)
	if kind == "" {
		return false, nil
	}
	q := m.tx(ctx).Table("sys_jobs").Where("kind = ?", kind)
	switch {
	case opKey != "" && logID > 0:
		q = q.Where("(unique_key = ? OR payload->>'log_id' = ?)", opKey, strconv.FormatUint(logID, 10))
	case opKey != "":
		q = q.Where("unique_key = ?", opKey)
	case logID > 0:
		q = q.Where("payload->>'log_id' = ?", strconv.FormatUint(logID, 10))
	default:
		return false, nil
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// ResetSnapshotRecipientsToPending 把快照里指定状态的行退回 pending（A/B 阶段 2 或人工重发用），
// 同步递增 dispatch_round 并清空 log_id / claim_token / claimed_at。
func (m *MailModel) ResetSnapshotRecipientsToPending(ctx context.Context, campaignID uint64, statuses []string) (int64, error) {
	if campaignID == 0 || len(statuses) == 0 {
		return 0, nil
	}
	res := m.tx(ctx).Model(&MailCampaignRecipientEntity{}).
		Where("campaign_id = ? AND status IN ?", campaignID, statuses).
		Updates(map[string]any{
			"status":         "pending",
			"log_id":         nil,
			"claim_token":    "",
			"claimed_at":     nil,
			"dispatch_round": gorm.Expr("dispatch_round + 1"),
			"update_time":    time.Now(),
		})
	return res.RowsAffected, res.Error
}

// SetSnapshotRecipientsStatus 把快照里指定状态的行统一改为目标状态（A/B 非样本行跳过/退订处理）。
func (m *MailModel) SetSnapshotRecipientsStatus(ctx context.Context, campaignID uint64, from []string, to string) (int64, error) {
	if campaignID == 0 || strings.TrimSpace(to) == "" {
		return 0, nil
	}
	q := m.tx(ctx).Model(&MailCampaignRecipientEntity{}).Where("campaign_id = ?", campaignID)
	if len(from) > 0 {
		q = q.Where("status IN ?", from)
	}
	res := q.Updates(map[string]any{"status": to, "update_time": time.Now()})
	return res.RowsAffected, res.Error
}

// MarkSnapshotRecipient 把一条快照行推进到已处理状态（queued/suppressed/failed）
// 并记下对应发送日志。快照行与发送日志一一对应，逐行更新即可。
func (m *MailModel) MarkSnapshotRecipient(ctx context.Context, campaignID, contactID uint64, status string, logID uint64) error {
	if campaignID == 0 || contactID == 0 || strings.TrimSpace(status) == "" {
		return nil
	}
	return m.tx(ctx).Model(&MailCampaignRecipientEntity{}).
		Where("campaign_id = ? AND contact_id = ?", campaignID, contactID).
		Updates(map[string]any{"status": status, "log_id": logID, "update_time": time.Now()}).Error
}

// SnapshotRecipientLogUpdate 是批量推进快照行时的 (contactID, logID) 映射。
type SnapshotRecipientLogUpdate struct {
	ContactID uint64
	LogID     uint64
}

// BatchMarkSnapshotRecipients 用单条 UPDATE ... CASE 把一批快照行推进到目标状态并写入各自 log_id。
func (m *MailModel) BatchMarkSnapshotRecipients(ctx context.Context, campaignID uint64, status string, items []SnapshotRecipientLogUpdate) error {
	if campaignID == 0 || len(items) == 0 || strings.TrimSpace(status) == "" {
		return nil
	}
	contactIDs := make([]uint64, 0, len(items))
	var expr strings.Builder
	args := make([]any, 0, len(items)*2)
	expr.WriteString("CASE contact_id")
	for _, it := range items {
		if it.ContactID == 0 {
			continue
		}
		contactIDs = append(contactIDs, it.ContactID)
		expr.WriteString(" WHEN ? THEN ?::bigint")
		args = append(args, it.ContactID, it.LogID)
	}
	if len(contactIDs) == 0 {
		return nil
	}
	expr.WriteString(" END")
	return m.tx(ctx).Model(&MailCampaignRecipientEntity{}).
		Where("campaign_id = ? AND contact_id IN ?", campaignID, contactIDs).
		Updates(map[string]any{
			"status":      status,
			"log_id":      gorm.Expr(expr.String(), args...),
			"update_time": time.Now(),
		}).Error
}

// BatchMarkSnapshotRecipientsNoLog 批量推进快照行但不写 log_id（跳过/删除场景，保持 NULL）。
func (m *MailModel) BatchMarkSnapshotRecipientsNoLog(ctx context.Context, campaignID uint64, contactIDs []uint64, status string) error {
	if campaignID == 0 || len(contactIDs) == 0 || strings.TrimSpace(status) == "" {
		return nil
	}
	return m.tx(ctx).Model(&MailCampaignRecipientEntity{}).
		Where("campaign_id = ? AND contact_id IN ?", campaignID, contactIDs).
		Updates(map[string]any{
			"status":      status,
			"log_id":      nil,
			"update_time": time.Now(),
		}).Error
}

// MarkSnapshotRecipientNoLog 推进快照行但不写 log_id（无发送日志的跳过/删除场景，保持 NULL）。
func (m *MailModel) MarkSnapshotRecipientNoLog(ctx context.Context, campaignID, contactID uint64, status string) error {
	if campaignID == 0 || contactID == 0 || strings.TrimSpace(status) == "" {
		return nil
	}
	return m.tx(ctx).Model(&MailCampaignRecipientEntity{}).
		Where("campaign_id = ? AND contact_id = ?", campaignID, contactID).
		Updates(map[string]any{"status": status, "log_id": nil, "update_time": time.Now()}).Error
}

// ContactsByIDs 按 ID 集合取联系人（活动按快照发送时用）。
func (m *MailModel) ContactsByIDs(ctx context.Context, ids []uint64) (list []*MailContactEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = m.tx(ctx).Where("id IN ?", ids).Find(&list).Error
	return list, err
}

// CampaignChoiceRow 仅投影可用于草稿的资源标识与名称，不读取凭据、正文或圈选规则。
type CampaignChoiceRow struct {
	ID   uint64
	Name string
}

func campaignChoices(q *gorm.DB, resolve pagination.Range) (rows []CampaignChoiceRow, total int64, err error) {
	if err = q.Count(&total).Error; err != nil || total == 0 {
		return
	}
	offset, limit := resolve(total)
	if limit <= 0 || total <= int64(offset) {
		return
	}
	err = q.Select("id, name").Order("id").Offset(offset).Limit(limit).Scan(&rows).Error
	return
}

func (m *MailModel) CampaignAccounts(ctx context.Context, resolve pagination.Range) ([]CampaignChoiceRow, int64, error) {
	return campaignChoices(m.tx(ctx).Model(&MailAccountEntity{}).Where("status = ? AND purpose = ?", AccountStatusEnabled, AccountPurposeMarketing), resolve)
}

func (m *MailModel) CampaignTemplates(ctx context.Context, resolve pagination.Range) ([]CampaignChoiceRow, int64, error) {
	return campaignChoices(m.tx(ctx).Model(&MailTemplateEntity{}).Where("status = ? AND NOT is_system", TemplateStatusEnabled), resolve)
}

func (m *MailModel) CampaignSegments(ctx context.Context, resolve pagination.Range) ([]CampaignChoiceRow, int64, error) {
	return campaignChoices(m.tx(ctx).Model(&MailSegmentEntity{}).Where("status = ?", SegmentStatusActive), resolve)
}

// LockCampaignChoicesTx 在草稿写入事务内重新核验可用资源，禁用、删除、非营销资源均不允许。
func (m *MailModel) LockCampaignChoicesTx(ctx context.Context, tx *gorm.DB, account, template, segment uint64) error {
	lock := clause.Locking{Strength: "SHARE"}
	var a MailAccountEntity
	var t MailTemplateEntity
	var s MailSegmentEntity
	if err := tx.WithContext(ctx).Clauses(lock).Select("id").Where("id = ? AND status = ? AND purpose = ?", account, AccountStatusEnabled, AccountPurposeMarketing).Take(&a).Error; err != nil {
		return err
	}
	if err := tx.WithContext(ctx).Clauses(lock).Select("id").Where("id = ? AND status = ? AND NOT is_system", template, TemplateStatusEnabled).Take(&t).Error; err != nil {
		return err
	}
	return tx.WithContext(ctx).Clauses(lock).Select("id").Where("id = ? AND status = ?", segment, SegmentStatusActive).Take(&s).Error
}

func (m *MailModel) CreateCampaignTx(ctx context.Context, tx *gorm.DB, e *MailCampaignEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *MailModel) ReviseDraftSubjectTx(ctx context.Context, tx *gorm.DB, id uint64, expected, subject string, dryRun bool) (bool, error) {
	q := tx.WithContext(ctx).Model(&MailCampaignEntity{}).Where("id = ? AND status = ? AND subject = ? AND scheduled_at IS NULL AND NOT ab_enabled", id, CampaignStatusDraft, expected)
	if dryRun {
		var n int64
		err := q.Count(&n).Error
		return n == 1, err
	}
	result := q.Updates(map[string]any{"subject": subject, "update_time": time.Now().UTC()})
	return result.RowsAffected == 1, result.Error
}
