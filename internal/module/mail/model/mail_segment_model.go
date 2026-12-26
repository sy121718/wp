package model

import (
	"context"
	"go_wp/pkg/pagination"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MailSegmentEntity 是联系人分群：只存条件树，不存结果。
type MailSegmentEntity struct {
	ID                   uint64     `gorm:"column:id;primaryKey"`
	Name                 string     `gorm:"column:name"`
	ConditionJSON        JSONMap    `gorm:"column:condition_json;type:jsonb"`
	Status               string     `gorm:"column:status"`
	MemberCount          int        `gorm:"column:member_count"`
	CountedAt            *time.Time `gorm:"column:counted_at"`
	LastScannedContactID uint64     `gorm:"column:last_scanned_contact_id;not null"`
	WatermarkUpdateTime  *time.Time `gorm:"column:watermark_update_time"`
	CreateTime           *time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime           *time.Time `gorm:"column:update_time"`
}

func (MailSegmentEntity) TableName() string { return "mail_segments" }

// MailListEntity 是订阅列表。
type MailListEntity struct {
	ID          uint64     `gorm:"column:id;primaryKey"`
	Name        string     `gorm:"column:name"`
	Description *string    `gorm:"column:description"`
	DoubleOptIn bool       `gorm:"column:double_opt_in"`
	IsPublic    bool       `gorm:"column:is_public"`
	CreateTime  *time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime  *time.Time `gorm:"column:update_time"`
}

func (MailListEntity) TableName() string { return "mail_lists" }

const (
	ListMemberStatusPending      = "pending"
	SegmentStatusActive          = "active"
	ListMemberStatusActive       = "active"
	ListMemberStatusUnsubscribed = "unsubscribed"
	ListMemberStatusBounced      = "bounced"
	ListMemberStatusComplained   = "complained"
)

// MailListMemberEntity 是列表订阅关系。
type MailListMemberEntity struct {
	ID             uint64     `gorm:"column:id;primaryKey"`
	ListID         uint64     `gorm:"column:list_id"`
	ContactID      uint64     `gorm:"column:contact_id"`
	Status         string     `gorm:"column:status"`
	SubscribedAt   *time.Time `gorm:"column:subscribed_at"`
	UnsubscribedAt *time.Time `gorm:"column:unsubscribed_at"`
	ConsentSource  *string    `gorm:"column:consent_source"`
	ConsentIP      *string    `gorm:"column:consent_ip"`
	CreateTime     *time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime     *time.Time `gorm:"column:update_time"`
}

func (MailListMemberEntity) TableName() string { return "mail_list_members" }

func (m *MailModel) CreateSegment(ctx context.Context, e *MailSegmentEntity) error {
	return m.tx(ctx).Create(e).Error
}

func (m *MailModel) UpdateSegmentFields(ctx context.Context, id uint64, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	return m.tx(ctx).Model(&MailSegmentEntity{}).Where("id = ?", id).Updates(fields).Error
}

func (m *MailModel) GetSegment(ctx context.Context, id uint64) (*MailSegmentEntity, error) {
	e := &MailSegmentEntity{}
	if err := m.tx(ctx).Where("id = ?", id).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

func (m *MailModel) ListSegments(ctx context.Context, status string, resolve pagination.Range) (list []*MailSegmentEntity, total int64, err error) {
	q := m.tx(ctx).Model(&MailSegmentEntity{})
	if s := status; s != "" {
		q = q.Where("status = ?", s)
	}
	if err = q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset, limit := resolve(total)
	err = q.Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

func (m *MailModel) DeleteSegment(ctx context.Context, id uint64) error {
	return m.tx(ctx).Where("id = ?", id).Delete(&MailSegmentEntity{}).Error
}

func (m *MailModel) SegmentsByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (list []*MailSegmentEntity, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = m.txOr(ctx, tx).Model(&MailSegmentEntity{}).
		Where("id IN ?", ids).
		Order("id ASC").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Find(&list).Error
	return list, err
}

func (m *MailModel) DeleteSegmentsByIDsTx(ctx context.Context, tx *gorm.DB, ids []uint64) (deleted int64, err error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res := m.txOr(ctx, tx).Where("id IN ?", ids).Delete(&MailSegmentEntity{})
	return res.RowsAffected, res.Error
}

// CountContactsByCondition 统计满足编译条件的联系人（只读 mail_contacts 单表 + 半连接）。
func (m *MailModel) CountContactsByCondition(ctx context.Context, cond string, args []any, subscribedOnly bool) (count int64, err error) {
	q := m.tx(ctx).Model(&MailContactEntity{})
	if subscribedOnly {
		q = q.Where("status = ?", ContactStatusSubscribed)
	}
	if cond != "" {
		q = q.Where(cond, args...)
	}
	err = q.Count(&count).Error
	return count, err
}

// ListContactsByCondition 分批列取满足条件的联系人，用于活动受众快照与发送。
func (m *MailModel) ListContactsByCondition(ctx context.Context, cond string, args []any, afterID uint64, limit int) (list []*MailContactEntity, err error) {
	q := m.tx(ctx).Where("status = ?", ContactStatusSubscribed)
	if cond != "" {
		q = q.Where(cond, args...)
	}
	if afterID > 0 {
		q = q.Where("id > ?", afterID)
	}
	if limit <= 0 {
		limit = 500
	}
	err = q.Order("id ASC").Limit(limit).Find(&list).Error
	return list, err
}

// ListActiveSegmentsAfterID 列出启用中的分群（按 id 稳定排序）。
func (m *MailModel) ListActiveSegmentsAfterID(ctx context.Context, afterID uint64, limit int) (list []*MailSegmentEntity, err error) {
	if limit <= 0 {
		limit = 100
	}
	q := m.tx(ctx).Model(&MailSegmentEntity{}).Where("status = ?", SegmentStatusActive)
	if afterID > 0 {
		q = q.Where("id > ?", afterID)
	}
	err = q.Order("id ASC").Limit(limit).Find(&list).Error
	return list, err
}

// ListContactsAfterID 列取 id 大于游标的联系人（segment_joined 增量扫描用）。
func (m *MailModel) ListContactsAfterID(ctx context.Context, afterID uint64, limit int) (list []*MailContactEntity, err error) {
	if limit <= 0 {
		limit = 500
	}
	err = m.tx(ctx).Where("id > ?", afterID).Order("id ASC").Limit(limit).Find(&list).Error
	return list, err
}

// SegmentWatermark 读取分群扫描水位；不存在返回 0。
func (m *MailModel) SegmentWatermark(ctx context.Context, segmentID uint64) (uint64, error) {
	var rows []uint64
	err := m.tx(ctx).Model(&MailSegmentEntity{}).
		Where("id = ?", segmentID).Pluck("last_scanned_contact_id", &rows).Error
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	return rows[0], nil
}

// SetSegmentWatermark 推进分群扫描水位。
func (m *MailModel) SetSegmentWatermark(ctx context.Context, segmentID, lastContactID uint64, at time.Time) error {
	return m.tx(ctx).Model(&MailSegmentEntity{}).Where("id = ?", segmentID).Updates(map[string]any{
		"last_scanned_contact_id": lastContactID,
		"watermark_update_time":   at,
	}).Error
}

// SetSegmentCount 记录分群预览人数。
func (m *MailModel) SetSegmentCount(ctx context.Context, id uint64, count int, at time.Time) error {
	return m.tx(ctx).Model(&MailSegmentEntity{}).Where("id = ?", id).Updates(map[string]any{
		"member_count": count, "counted_at": at, "update_time": at,
	}).Error
}

func (m *MailModel) CreateList(ctx context.Context, e *MailListEntity) error {
	return m.tx(ctx).Create(e).Error
}

func (m *MailModel) GetList(ctx context.Context, id uint64) (*MailListEntity, error) {
	e := &MailListEntity{}
	if err := m.tx(ctx).Where("id = ?", id).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

func (m *MailModel) ListLists(ctx context.Context, publicOnly bool) (list []*MailListEntity, err error) {
	q := m.tx(ctx).Model(&MailListEntity{})
	if publicOnly {
		q = q.Where("is_public")
	}
	err = q.Order("id ASC").Find(&list).Error
	return list, err
}

func (m *MailModel) UpdateListFields(ctx context.Context, id uint64, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	return m.tx(ctx).Model(&MailListEntity{}).Where("id = ?", id).Updates(fields).Error
}

func (m *MailModel) DeleteList(ctx context.Context, id uint64) error {
	return m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := m.txOr(ctx, tx).Where("list_id = ?", id).Delete(&MailListMemberEntity{}).Error; err != nil {
			return err
		}
		return m.txOr(ctx, tx).Where("id = ?", id).Delete(&MailListEntity{}).Error
	})
}

// UpsertListMemberTx 幂等写入订阅关系：同 (list_id, contact_id) 只保留一条。
func (m *MailModel) UpsertListMemberTx(ctx context.Context, tx *gorm.DB, e *MailListMemberEntity) error {
	return m.txOr(ctx, tx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "list_id"}, {Name: "contact_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"status", "subscribed_at", "unsubscribed_at", "consent_source", "consent_ip", "update_time"}),
	}).Create(e).Error
}

func (m *MailModel) GetListMember(ctx context.Context, listID, contactID uint64) (*MailListMemberEntity, error) {
	e := &MailListMemberEntity{}
	if err := m.tx(ctx).Where("list_id = ? AND contact_id = ?", listID, contactID).First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

func (m *MailModel) UpdateListMemberStatus(ctx context.Context, listID, contactID uint64, status string, at time.Time) error {
	fields := map[string]any{"status": status, "update_time": at}
	if status == ListMemberStatusActive {
		fields["subscribed_at"] = at
		fields["unsubscribed_at"] = nil
	}
	if status == ListMemberStatusUnsubscribed {
		fields["unsubscribed_at"] = at
	}
	return m.tx(ctx).Model(&MailListMemberEntity{}).
		Where("list_id = ? AND contact_id = ?", listID, contactID).Updates(fields).Error
}

// MemberListsOfContact 返回联系人所在的公共列表及订阅状态（偏好中心）。
func (m *MailModel) MemberListsOfContact(ctx context.Context, contactID uint64) (rows []ListMembershipRow, err error) {
	type row struct {
		ListID      uint64
		Name        string
		Description *string
		Status      *string
	}
	var raw []row
	err = m.tx(ctx).Table("mail_lists AS l").
		Select("l.id AS list_id, l.name, l.description, m.status").
		Joins("LEFT JOIN mail_list_members m ON m.list_id = l.id AND m.contact_id = ?", contactID).
		Where("l.is_public").
		Order("l.id ASC").
		Scan(&raw).Error
	if err != nil {
		return nil, err
	}
	for _, r := range raw {
		status := ""
		if r.Status != nil {
			status = *r.Status
		}
		rows = append(rows, ListMembershipRow{
			ListID: r.ListID, Name: r.Name, Description: r.Description, Status: status,
		})
	}
	return rows, nil
}

// ListMembershipRow 是偏好中心一行：公共列表 + 该联系人的订阅状态（空 = 未订阅）。
type ListMembershipRow struct {
	ListID      uint64
	Name        string
	Description *string
	Status      string
}

func (m *MailModel) ConfirmPendingMemberTx(ctx context.Context, tx *gorm.DB, listID, contactID uint64, at time.Time) (bool, error) {
	r := m.txOr(ctx, tx).Model(&MailListMemberEntity{}).
		Where("list_id=? AND contact_id=? AND status=?", listID, contactID, ListMemberStatusPending).
		Updates(map[string]any{"status": ListMemberStatusActive, "update_time": at, "subscribed_at": at, "unsubscribed_at": nil})
	return r.RowsAffected == 1, r.Error
}

// UpdateListMemberStatusTx 是确认链接/偏好中心的事务内状态更新。
func (m *MailModel) UpdateListMemberStatusTx(ctx context.Context, tx *gorm.DB, listID, contactID uint64, status string, at time.Time) error {
	fields := map[string]any{"status": status, "update_time": at}
	if status == ListMemberStatusActive {
		fields["subscribed_at"] = at
		fields["unsubscribed_at"] = nil
	}
	if status == ListMemberStatusUnsubscribed {
		fields["unsubscribed_at"] = at
	}
	return m.txOr(ctx, tx).Model(&MailListMemberEntity{}).
		Where("list_id = ? AND contact_id = ?", listID, contactID).Updates(fields).Error
}

// UpdateListMembersStatusByContactTx 批量更新某联系人的所有列表关系。
func (m *MailModel) UpdateListMembersStatusByContactTx(ctx context.Context, tx *gorm.DB, contactID uint64, status string, at time.Time) error {
	return m.txOr(ctx, tx).Model(&MailListMemberEntity{}).
		Where("contact_id = ?", contactID).
		Updates(map[string]any{"status": status, "unsubscribed_at": at, "update_time": at}).Error
}

// DeleteListMembersByContactTx 删除某联系人的全部列表关系（GDPR）。
func (m *MailModel) DeleteListMembersByContactTx(ctx context.Context, tx *gorm.DB, contactID uint64) error {
	return m.txOr(ctx, tx).Where("contact_id = ?", contactID).Delete(&MailListMemberEntity{}).Error
}

// AllListsInactiveTx 判断联系人在其所属公共列表里是否已没有 active 订阅（事务内）。
func (m *MailModel) AllListsInactiveTx(ctx context.Context, tx *gorm.DB, contactID uint64) (bool, error) {
	var active int64
	err := m.txOr(ctx, tx).Model(&MailListMemberEntity{}).
		Where("contact_id = ? AND status = ?", contactID, ListMemberStatusActive).
		Count(&active).Error
	if err != nil {
		return false, err
	}
	return active == 0, nil
}

// ListMembershipsOfContact 返回联系人在指定列表集合里的订阅关系。
func (m *MailModel) ListMembershipsOfContact(ctx context.Context, contactID uint64, listIDs []uint64) (rows []*MailListMemberEntity, err error) {
	if len(listIDs) == 0 {
		return nil, nil
	}
	err = m.tx(ctx).Where("contact_id = ? AND list_id IN ?", contactID, listIDs).Find(&rows).Error
	return rows, err
}

// CreateListTx 是创建列表的事务内版本。
func (m *MailModel) CreateListTx(ctx context.Context, tx *gorm.DB, e *MailListEntity) error {
	return m.txOr(ctx, tx).Create(e).Error
}

// UpdateListFieldsTx 是更新列表字段的事务内版本。
func (m *MailModel) UpdateListFieldsTx(ctx context.Context, tx *gorm.DB, id uint64, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	return m.txOr(ctx, tx).Model(&MailListEntity{}).Where("id = ?", id).Updates(fields).Error
}

// CreateSegmentTx 是创建分群的事务内版本。
func (m *MailModel) CreateSegmentTx(ctx context.Context, tx *gorm.DB, e *MailSegmentEntity) error {
	return m.txOr(ctx, tx).Create(e).Error
}

// UpdateSegmentFieldsTx 是更新分群字段的事务内版本。
func (m *MailModel) UpdateSegmentFieldsTx(ctx context.Context, tx *gorm.DB, id uint64, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	return m.txOr(ctx, tx).Model(&MailSegmentEntity{}).Where("id = ?", id).Updates(fields).Error
}

// MailGDPRAuditEntity 是一条 GDPR 操作的审计行（写入全站共用的追加式 setting_audit_logs）。
// mail 模块不依赖审计模块的模型类型；表结构是全站契约（见 public/schema/tables/setting_audit_logs.sql）。
type MailGDPRAuditEntity struct {
	ProjectID    *string   `gorm:"column:project_id"`
	Module       string    `gorm:"column:module"`
	SettingKey   string    `gorm:"column:setting_key"`
	OldValue     string    `gorm:"column:old_value"`
	NewValue     string    `gorm:"column:new_value"`
	OperatorID   string    `gorm:"column:operator_id"`
	OperatorName string    `gorm:"column:operator_name"`
	CreateTime   time.Time `gorm:"column:create_time"`
}

func (MailGDPRAuditEntity) TableName() string { return "setting_audit_logs" }

// InsertGDPRAuditTx 在给定事务内写一条 GDPR 审计（export/erase 与业务写同事务，保证可追责）。
func (m *MailModel) InsertGDPRAuditTx(ctx context.Context, tx *gorm.DB, e *MailGDPRAuditEntity) error {
	if e == nil {
		return nil
	}
	return m.txOr(ctx, tx).Create(e).Error
}
