package businessentitymodel

import (
	"context"
	"go_wp/pkg/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Model struct{ db *gorm.DB }

func New(db *gorm.DB) *Model { return &Model{db: db} }
func (m *Model) Subject(ctx context.Context, id string, lock bool) (*Subject, error) {
	var r Subject
	q := database.DB(ctx, m.db).Where("id = ?", id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.First(&r).Error
	return &r, err
}
func (m *Model) CreateSubjectTx(ctx context.Context, tx *gorm.DB, r *Subject) error {
	return tx.WithContext(ctx).Create(r).Error
}
func (m *Model) SaveSubjectTx(ctx context.Context, tx *gorm.DB, r *Subject) error {
	return tx.WithContext(ctx).Model(&Subject{}).Where("id = ?", r.ID).Updates(map[string]any{"status": r.Status, "auth_revision": r.AuthRevision, "update_by": r.UpdateBy, "update_time": r.UpdateTime, "reason": r.Reason}).Error
}
func (m *Model) Member(ctx context.Context, s string, a uint64) (*Member, error) {
	var r Member
	err := database.DB(ctx, m.db).Where("subject_id = ? AND admin_id = ?", s, a).First(&r).Error
	return &r, err
}
func (m *Model) PutMemberTx(ctx context.Context, tx *gorm.DB, r *Member) error {
	return tx.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "subject_id"}, {Name: "admin_id"}}, DoUpdates: clause.AssignmentColumns([]string{"status", "reason", "update_by", "update_time"})}).Create(r).Error
}
func (m *Model) Project(ctx context.Context, id string) (*Project, error) {
	var r Project
	err := database.DB(ctx, m.db).Where("project_id = ?", id).First(&r).Error
	return &r, err
}
func (m *Model) BindProjectTx(ctx context.Context, tx *gorm.DB, r *Project) error {
	return tx.WithContext(ctx).Create(r).Error
}
func (m *Model) Resource(ctx context.Context, r ResourceGrant) (*ResourceGrant, error) {
	var row ResourceGrant
	err := database.DB(ctx, m.db).Where("subject_id = ? AND admin_id = ? AND resource_kind = ? AND resource_key = ? AND capability = ?", r.SubjectID, r.AdminID, r.ResourceKind, r.ResourceKey, r.Capability).First(&row).Error
	return &row, err
}
func (m *Model) PutResourceTx(ctx context.Context, tx *gorm.DB, r *ResourceGrant) error {
	return tx.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "subject_id"}, {Name: "admin_id"}, {Name: "resource_kind"}, {Name: "resource_key"}, {Name: "capability"}}, DoUpdates: clause.AssignmentColumns([]string{"status", "revision", "reason", "update_by", "update_time"})}).Create(r).Error
}
func (m *Model) Site(ctx context.Context, r SiteGrant) (*SiteGrant, error) {
	var row SiteGrant
	err := database.DB(ctx, m.db).Where("subject_id = ? AND admin_id = ? AND site_id = ? AND capability = ?", r.SubjectID, r.AdminID, r.SiteID, r.Capability).First(&row).Error
	return &row, err
}
func (m *Model) PutSiteTx(ctx context.Context, tx *gorm.DB, r *SiteGrant) error {
	return tx.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "subject_id"}, {Name: "admin_id"}, {Name: "site_id"}, {Name: "capability"}}, DoUpdates: clause.AssignmentColumns([]string{"status", "revision", "reason", "update_by", "update_time"})}).Create(r).Error
}
func (m *Model) Grants(ctx context.Context, s string, a uint64) ([]ResourceGrant, []SiteGrant, error) {
	resources := []ResourceGrant{}
	sites := []SiteGrant{}
	if err := database.DB(ctx, m.db).Where("subject_id = ? AND admin_id = ? AND status = ?", s, a, "active").Order("resource_kind,resource_key,capability").Find(&resources).Error; err != nil {
		return nil, nil, err
	}
	err := database.DB(ctx, m.db).Where("subject_id = ? AND admin_id = ? AND status = ?", s, a, "active").Order("site_id,capability").Find(&sites).Error
	return resources, sites, err
}
func (m *Model) HasResourceHistory(ctx context.Context, s string) (bool, error) {
	var n int64
	err := database.DB(ctx, m.db).Model(&ResourceGrant{}).Where("subject_id = ?", s).Count(&n).Error
	return n > 0, err
}
func (m *Model) List(ctx context.Context, after string, limit int) ([]Subject, error) {
	rows := []Subject{}
	q := database.DB(ctx, m.db).Order("id").Limit(limit)
	if after != "" {
		q = q.Where("id > ?", after)
	}
	err := q.Find(&rows).Error
	return rows, err
}
func (m *Model) Detail(ctx context.Context, s string) ([]Member, []SiteGrant, error) {
	members := []Member{}
	sites := []SiteGrant{}
	if err := database.DB(ctx, m.db).Where("subject_id = ?", s).Order("admin_id").Limit(201).Find(&members).Error; err != nil {
		return nil, nil, err
	}
	err := database.DB(ctx, m.db).Where("subject_id = ?", s).Order("admin_id,site_id,capability").Limit(201).Find(&sites).Error
	return members, sites, err
}
