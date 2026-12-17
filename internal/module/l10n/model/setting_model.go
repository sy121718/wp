package l10nmodel

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// ErrSettingConflict 表示设置版本已变化。
var ErrSettingConflict = errors.New("l10n setting version conflict")

// Setting 是 sys_l10n_setting 的一行；无行即默认值。
type Setting struct {
	ProjectID      string
	AutoTranslate  bool
	ProviderKey    string
	Model          string
	MaxConcurrency int
	BatchLimit     int
	Version        int64
	UpdateBy       int64
	UpdateTime     time.Time
}

// TableName 对齐 public/schema/tables/sys_l10n_setting.sql。
func (Setting) TableName() string { return "sys_l10n_setting" }

// DefaultSetting 返回无设置行时的默认值：关闭自动预译、供应商由 AI 模块择优、并发 2、单批 20。
func DefaultSetting(projectID string) Setting {
	return Setting{ProjectID: projectID, MaxConcurrency: 2, BatchLimit: 20, Version: 0}
}

// SettingModel 是设置表的读写入单元。
type SettingModel struct{ db *gorm.DB }

// NewSettingModel 构造设置模型。
func NewSettingModel(db *gorm.DB) *SettingModel { return &SettingModel{db: db} }

// GetTx 读工程设置；无行返回默认值（version=0）。
func (m *SettingModel) GetTx(ctx context.Context, tx *gorm.DB, projectID string) (Setting, error) {
	var rows []Setting
	if err := tx.WithContext(ctx).Where("project_id = ?", projectID).Limit(1).Find(&rows).Error; err != nil {
		return Setting{}, err
	}
	if len(rows) == 0 {
		return DefaultSetting(projectID), nil
	}
	return rows[0], nil
}

// Get 在工程作用域内读设置。
func (m *SettingModel) Get(ctx context.Context, projectID string) (Setting, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) (Setting, error) {
		return m.GetTx(ctx, tx, projectID)
	})
}

// SaveTx 保存设置；version=0 表示首次创建，否则必须与库内版本一致。
func (m *SettingModel) SaveTx(ctx context.Context, tx *gorm.DB, s Setting) error {
	if s.Version == 0 {
		var count int64
		if err := tx.WithContext(ctx).Model(&Setting{}).Where("project_id = ?", s.ProjectID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrSettingConflict
		}
		s.Version = 1
		s.UpdateTime = time.Now().UTC()
		return tx.WithContext(ctx).Create(&s).Error
	}
	res := tx.WithContext(ctx).Model(&Setting{}).
		Where("project_id = ? AND version = ?", s.ProjectID, s.Version).
		Updates(map[string]any{
			"auto_translate": s.AutoTranslate, "provider_key": s.ProviderKey, "model": s.Model,
			"max_concurrency": s.MaxConcurrency, "batch_limit": s.BatchLimit,
			"update_by": s.UpdateBy, "update_time": gorm.Expr("now()"), "version": gorm.Expr("version + 1"),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrSettingConflict
	}
	return nil
}
