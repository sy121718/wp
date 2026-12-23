package imbotmodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// ReportJobEntity 对应 public.im_report_jobs 表。
type ReportJobEntity struct {
	ID          string     `gorm:"column:id;primaryKey"`
	ProjectID   string     `gorm:"column:project_id"`
	BotID       string     `gorm:"column:bot_id"`
	Name        string     `gorm:"column:name"`
	TargetType  string     `gorm:"column:target_type"`
	TargetID    string     `gorm:"column:target_id"`
	CronExpr    string     `gorm:"column:cron_expr"`
	MetricsJSON []byte     `gorm:"column:metrics_json"`
	AISummary   bool       `gorm:"column:ai_summary"`
	Status      int        `gorm:"column:status"`
	LastRunAt   *time.Time `gorm:"column:last_run_at"`
	LastStatus  string     `gorm:"column:last_status"`
	LastError   string     `gorm:"column:last_error"`
	CreatedAt   time.Time  `gorm:"column:create_time"`
	UpdatedAt   time.Time  `gorm:"column:update_time"`
	DeletedAt   *time.Time `gorm:"column:deleted_at"`
}

func (ReportJobEntity) TableName() string { return "im_report_jobs" }

// ReportJobModel 封装 im_report_jobs 表的 RLS 作用域读写原语。
type ReportJobModel struct {
	db *gorm.DB
}

func NewReportJobModel(db *gorm.DB) *ReportJobModel { return &ReportJobModel{db: db} }

func (m *ReportJobModel) InProjectTx(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error {
	if m == nil || m.db == nil {
		return errors.New("imbot: db unavailable")
	}
	return rls.InProjectScope(ctx, m.db, strings.TrimSpace(projectID), fn)
}

func (m *ReportJobModel) List(ctx context.Context, projectID string) ([]*ReportJobEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var list []*ReportJobEntity
	err := rls.InProjectScope(ctx, m.db, strings.TrimSpace(projectID), func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND deleted_at IS NULL", strings.TrimSpace(projectID)).
			Order("create_time DESC, id ASC").
			Find(&list).Error
	})
	return list, err
}

func (m *ReportJobModel) ListEnabled(ctx context.Context, projectID string) ([]*ReportJobEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var list []*ReportJobEntity
	err := rls.InProjectScope(ctx, m.db, strings.TrimSpace(projectID), func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND deleted_at IS NULL AND status = ?", strings.TrimSpace(projectID), 1).
			Order("create_time ASC, id ASC").
			Find(&list).Error
	})
	return list, err
}

func (m *ReportJobModel) Get(ctx context.Context, projectID, id string) (*ReportJobEntity, error) {
	if m == nil || m.db == nil {
		return nil, errors.New("imbot: db unavailable")
	}
	var e ReportJobEntity
	err := rls.InProjectScope(ctx, m.db, strings.TrimSpace(projectID), func(tx *gorm.DB) error {
		return tx.Where("id = ? AND project_id = ? AND deleted_at IS NULL", strings.TrimSpace(id), strings.TrimSpace(projectID)).
			First(&e).Error
	})
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *ReportJobModel) GetTx(ctx context.Context, tx *gorm.DB, projectID, id string) (*ReportJobEntity, error) {
	if tx == nil {
		return m.Get(ctx, projectID, id)
	}
	var e ReportJobEntity
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", strings.TrimSpace(id), strings.TrimSpace(projectID)).
		First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *ReportJobModel) ExistsActiveByBot(ctx context.Context, projectID, botID string) (bool, error) {
	if m == nil || m.db == nil {
		return false, errors.New("imbot: db unavailable")
	}
	var cnt int64
	err := rls.InProjectScope(ctx, m.db, strings.TrimSpace(projectID), func(tx *gorm.DB) error {
		return tx.Model(&ReportJobEntity{}).
			Where("project_id = ? AND bot_id = ? AND deleted_at IS NULL", strings.TrimSpace(projectID), strings.TrimSpace(botID)).
			Count(&cnt).Error
	})
	return cnt > 0, err
}

func (m *ReportJobModel) CreateTx(ctx context.Context, tx *gorm.DB, e *ReportJobEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *ReportJobModel) UpdateTx(ctx context.Context, tx *gorm.DB, e *ReportJobEntity) (int64, error) {
	res := tx.WithContext(ctx).Model(&ReportJobEntity{}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", e.ID, e.ProjectID).
		Select("bot_id", "name", "target_type", "target_id", "cron_expr", "metrics_json", "ai_summary", "status", "update_time").
		Updates(e)
	return res.RowsAffected, res.Error
}

func (m *ReportJobModel) SoftDeleteTx(ctx context.Context, tx *gorm.DB, projectID, id string, deletedAt time.Time) (int64, error) {
	res := tx.WithContext(ctx).Model(&ReportJobEntity{}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", strings.TrimSpace(id), strings.TrimSpace(projectID)).
		Select("deleted_at", "update_time").
		Updates(&ReportJobEntity{DeletedAt: &deletedAt, UpdatedAt: deletedAt})
	return res.RowsAffected, res.Error
}

func (m *ReportJobModel) MarkRunResultTx(ctx context.Context, tx *gorm.DB, projectID, id string, runAt time.Time, status, errMsg string) error {
	return tx.WithContext(ctx).Model(&ReportJobEntity{}).
		Where("id = ? AND project_id = ? AND deleted_at IS NULL", strings.TrimSpace(id), strings.TrimSpace(projectID)).
		Select("last_run_at", "last_status", "last_error", "update_time").
		Updates(&ReportJobEntity{
			LastRunAt:  &runAt,
			LastStatus: status,
			LastError:  errMsg,
			UpdatedAt:  runAt,
		}).Error
}
