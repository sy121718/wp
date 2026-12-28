package mediamodel

import (
	"context"
	"go_wp/pkg/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type OptimizationJob struct {
	ScopeProjectID         string
	ID, State, VariantType string
	Version                int
	OperatorID             uint64
	CreateTime, UpdateTime time.Time
}

func (OptimizationJob) TableName() string { return "media_optimization_jobs" }

type OptimizationItem struct {
	ID, JobID, SourceKey, SourceDigest, State, OutputKey, FailureKind      string
	AttachmentID                                                           uint64
	SourceGeneration, SourceWidth, SourceHeight, OutputWidth, OutputHeight int
	SourceBytes, OutputBytes                                               int64
	ClaimToken                                                             *string
	ClaimVersion                                                           *int
	LeaseUntil                                                             *time.Time
	Reused                                                                 bool
	CreateTime, UpdateTime                                                 time.Time
}

func (OptimizationItem) TableName() string { return "media_optimization_items" }

type OptimizationModel struct{ db *gorm.DB }

func NewOptimizationModel(db *gorm.DB) *OptimizationModel { return &OptimizationModel{db: db} }
func (m *OptimizationModel) Transaction(ctx context.Context, fn func(*gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) { return struct{}{}, fn(tx) })
	return err
}
func (m *OptimizationModel) CreateJobTx(tx *gorm.DB, job *OptimizationJob, items []OptimizationItem) error {
	if err := tx.Create(job).Error; err != nil {
		return err
	}
	return tx.Create(&items).Error
}
func (m *OptimizationModel) LockJobTx(tx *gorm.DB, id string) (*OptimizationJob, error) {
	var row OptimizationJob
	err := tx.Where("id=?", id).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error
	return &row, err
}
func (m *OptimizationModel) LockItemTx(tx *gorm.DB, id string) (*OptimizationItem, error) {
	var row OptimizationItem
	err := tx.Where("id=?", id).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error
	return &row, err
}
func (m *OptimizationModel) LockAttachmentTx(tx *gorm.DB, id uint64) (*AttachmentEntity, error) {
	var row AttachmentEntity
	err := tx.Where("id=?", id).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error
	return &row, err
}
func (m *OptimizationModel) ListJobs(ctx context.Context, projects []string) ([]OptimizationJob, error) {
	rows := []OptimizationJob{}
	err := m.db.WithContext(ctx).Where("scope_project_id IN ?", projects).Order("create_time DESC,id").Limit(40).Find(&rows).Error
	return rows, err
}
func (m *OptimizationModel) Job(ctx context.Context, id string) (*OptimizationJob, error) {
	var row OptimizationJob
	err := m.db.WithContext(ctx).Where("id=?", id).Take(&row).Error
	return &row, err
}
func (m *OptimizationModel) Items(ctx context.Context, id string) ([]OptimizationItem, error) {
	rows := []OptimizationItem{}
	err := m.db.WithContext(ctx).Where("job_id=?", id).Order("create_time,id").Limit(200).Find(&rows).Error
	return rows, err
}
func (m *OptimizationModel) Candidates(ctx context.Context) ([]AttachmentEntity, error) {
	rows := []AttachmentEntity{}
	err := m.db.WithContext(ctx).Where("status=1 AND storage_type='local' AND file_type='image'").Order("id DESC").Limit(100).Find(&rows).Error
	return rows, err
}
func (m *OptimizationModel) ClaimCandidatesTx(tx *gorm.DB, projects []string, now time.Time, limit int) ([]OptimizationItem, error) {
	rows := []OptimizationItem{}
	err := tx.Table("media_optimization_items i").Select("i.*").Joins("JOIN media_optimization_jobs j ON j.id=i.job_id").Where("j.scope_project_id IN ?", projects).Where("j.state IN ('queued','running') AND (i.state='pending' OR (i.state='processing' AND i.lease_until<=?))", now).Order("i.create_time,i.id").Limit(limit).Scan(&rows).Error
	return rows, err
}
func (m *OptimizationModel) ClaimItemTx(tx *gorm.DB, row *OptimizationItem, job *OptimizationJob, token string, at time.Time) error {
	if err := tx.Model(&OptimizationItem{}).Where("id=?", row.ID).Updates(map[string]any{"state": "processing", "claim_token": token, "claim_version": job.Version, "lease_until": at.Add(3 * time.Minute), "failure_kind": "", "update_time": at}).Error; err != nil {
		return err
	}
	return tx.Model(&OptimizationJob{}).Where("id=?", job.ID).Updates(map[string]any{"state": "running", "update_time": at}).Error
}
func (m *OptimizationModel) ControlJobTx(tx *gorm.DB, job *OptimizationJob, state string, at time.Time) error {
	if err := tx.Model(&OptimizationJob{}).Where("id=?", job.ID).Updates(map[string]any{"state": state, "version": job.Version + 1, "update_time": at}).Error; err != nil {
		return err
	}
	target := "pending"
	states := []string{"processing"}
	if state == "cancelled" {
		target = "cancelled"
		states = append(states, "pending")
	} else if state == "queued" {
		states = append(states, "failed")
	}
	return tx.Model(&OptimizationItem{}).Where("job_id=? AND state IN ?", job.ID, states).Updates(map[string]any{"state": target, "claim_token": nil, "claim_version": nil, "lease_until": nil, "update_time": at}).Error
}
func (m *OptimizationModel) FinishItemTx(tx *gorm.DB, row *OptimizationItem, state, kind string, result VariantReady, reused bool, at time.Time) error {
	return tx.Model(&OptimizationItem{}).Where("id=? AND claim_token=? AND claim_version=? AND state='processing'", row.ID, row.ClaimToken, row.ClaimVersion).Updates(map[string]any{"state": state, "failure_kind": kind, "output_key": result.FilePath, "output_bytes": result.FileSize, "output_width": result.Width, "output_height": result.Height, "reused": reused, "lease_until": nil, "update_time": at}).Error
}
func (m *OptimizationModel) CompleteJobIfIdleTx(tx *gorm.DB, id string, at time.Time) error {
	var pending int64
	if err := tx.Model(&OptimizationItem{}).Where("job_id=? AND state IN ('pending','processing')", id).Count(&pending).Error; err != nil {
		return err
	}
	if pending > 0 {
		return nil
	}
	return tx.Model(&OptimizationJob{}).Where("id=? AND state IN ('queued','running')", id).Updates(map[string]any{"state": "completed", "update_time": at}).Error
}
func (m *OptimizationModel) PublishVariantTx(tx *gorm.DB, item *OptimizationItem, variantType string, result VariantReady) error {
	mime, w, h := result.MimeType, result.Width, result.Height
	row := MediaVariantEntity{AttachmentID: item.AttachmentID, VariantType: variantType, FilePath: result.FilePath, Width: &w, Height: &h, FileSize: result.FileSize, MimeType: &mime, Status: VariantStatusReady, CreateTime: time.Now().UTC(), UpdateTime: &result.UpdatedAt}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "attachment_id"}, {Name: "variant_type"}}, DoUpdates: clause.AssignmentColumns([]string{"file_path", "width", "height", "file_size", "mime_type", "status", "update_time"})}).Create(&row).Error
}

func (m *OptimizationModel) LockAttachmentsTx(tx *gorm.DB, ids []uint64) ([]AttachmentEntity, error) {
	rows := []AttachmentEntity{}
	err := tx.Where("id IN ?", ids).Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
	return rows, err
}
func (m *OptimizationModel) CountFailedTx(tx *gorm.DB, id string) (int64, error) {
	var count int64
	err := tx.Model(&OptimizationItem{}).Where("job_id=? AND state='failed'", id).Count(&count).Error
	return count, err
}
