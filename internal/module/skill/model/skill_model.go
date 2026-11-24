package skillmodel

import (
	"context"
	"database/sql/driver"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

// RawJSON 是 jsonb 列的读写形状。
type RawJSON []byte

func (j RawJSON) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return []byte(j), nil
}

func (j *RawJSON) Scan(value any) error {
	switch v := value.(type) {
	case []byte:
		*j = append((*j)[:0], v...)
	case string:
		*j = append((*j)[:0], v...)
	}
	return nil
}

type packageEntity struct {
	SkillKey   string    `gorm:"column:skill_key;primaryKey"`
	Name       string    `gorm:"column:name"`
	Source     string    `gorm:"column:source"`
	License    string    `gorm:"column:license"`
	Manifest   RawJSON   `gorm:"column:manifest;type:jsonb"`
	Status     string    `gorm:"column:status"`
	CreateTime time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime time.Time `gorm:"column:update_time;autoUpdateTime"`
}

func (packageEntity) TableName() string { return "skill_packages" }

type versionEntity struct {
	ID            string    `gorm:"column:id;primaryKey"`
	SkillKey      string    `gorm:"column:skill_key"`
	Version       string    `gorm:"column:version"`
	ContentSHA256 string    `gorm:"column:content_sha256"`
	Manifest      RawJSON   `gorm:"column:manifest;type:jsonb"`
	CreateTime    time.Time `gorm:"column:create_time;autoCreateTime"`
}

func (versionEntity) TableName() string { return "skill_versions" }

// PackageRow 是技能目录聚合行。
type PackageRow struct {
	SkillKey string  `gorm:"column:skill_key"`
	Name     string  `gorm:"column:name"`
	Source   string  `gorm:"column:source"`
	License  string  `gorm:"column:license"`
	Manifest RawJSON `gorm:"column:manifest"`
	Version  string  `gorm:"column:version"`
}

// Binding 是工程启停技能。
type Binding struct {
	ProjectID  string    `gorm:"column:project_id"`
	SkillKey   string    `gorm:"column:skill_key"`
	Enabled    bool      `gorm:"column:enabled"`
	Config     RawJSON   `gorm:"column:config"`
	CreateTime time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime time.Time `gorm:"column:update_time;autoUpdateTime"`
}

func (Binding) TableName() string { return "skill_bindings" }

// Run 是技能运行快照。
type Run struct {
	ID           string     `gorm:"column:id;primaryKey"`
	ProjectID    string     `gorm:"column:project_id"`
	SkillKey     string     `gorm:"column:skill_key"`
	SkillVersion string     `gorm:"column:skill_version"`
	ParamsHash   string     `gorm:"column:params_hash"`
	Params       RawJSON    `gorm:"column:params;type:jsonb"`
	Status       string     `gorm:"column:status"`
	Result       RawJSON    `gorm:"column:result;type:jsonb"`
	Evidence     RawJSON    `gorm:"column:evidence;type:jsonb"`
	Error        string     `gorm:"column:error"`
	StartedAt    time.Time  `gorm:"column:started_at;autoCreateTime"`
	FinishedAt   *time.Time `gorm:"column:finished_at"`
}

func (Run) TableName() string { return "skill_run_snapshots" }

// Model 是技能表访问单元。
type Model struct{ db *gorm.DB }

// New 构造 model。
func New(db *gorm.DB) *Model { return &Model{db: db} }

// EnsureBuiltin 幂等写入内置技能包与版本快照。
func (m *Model) EnsureBuiltin(ctx context.Context, key, name, version, hash string, manifest []byte) error {
	if err := m.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "skill_key"}},
		DoUpdates: clause.Assignments(map[string]any{
			"name": name, "manifest": RawJSON(manifest), "update_time": time.Now(),
		}),
	}).Create(&packageEntity{
		SkillKey: key, Name: name, Source: "builtin",
		License: "project-internal", Manifest: RawJSON(manifest), Status: "active",
	}).Error; err != nil {
		return err
	}
	return m.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&versionEntity{
		ID: uuid.NewString(), SkillKey: key, Version: version,
		ContentSHA256: hash, Manifest: RawJSON(manifest),
	}).Error
}

// ListPackages 读取全局技能目录。
func (m *Model) ListPackages(ctx context.Context) ([]PackageRow, error) {
	var packages []packageEntity
	if err := m.db.WithContext(ctx).Where("status = ?", "active").
		Order("name ASC, skill_key ASC").Find(&packages).Error; err != nil {
		return nil, err
	}
	rows := make([]PackageRow, 0, len(packages))
	for i := range packages {
		var version versionEntity
		verr := m.db.WithContext(ctx).Where("skill_key = ?", packages[i].SkillKey).
			Order("create_time DESC, version DESC").First(&version).Error
		if verr != nil && !errors.Is(verr, gorm.ErrRecordNotFound) {
			return nil, verr
		}
		rows = append(rows, PackageRow{
			SkillKey: packages[i].SkillKey, Name: packages[i].Name,
			Source: packages[i].Source, License: packages[i].License,
			Manifest: packages[i].Manifest, Version: version.Version,
		})
	}
	return rows, nil
}

// BindingMap 返回本工程技能启停映射。
func (m *Model) BindingMap(ctx context.Context, projectID string) (map[string]Binding, error) {
	out := map[string]Binding{}
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var rows []Binding
		if err := tx.Where("project_id = ?", projectID).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			out[row.SkillKey] = row
		}
		return nil
	})
	return out, err
}

// SetBinding 幂等写入工程技能启停。
func (m *Model) SetBinding(ctx context.Context, projectID, skillKey string, enabled bool) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "project_id"}, {Name: "skill_key"}},
			DoUpdates: clause.Assignments(map[string]any{
				"enabled": enabled, "update_time": time.Now(),
			}),
		}).Create(&Binding{ProjectID: projectID, SkillKey: skillKey, Enabled: enabled, Config: RawJSON(`{}`)}).Error
	})
}

// CreateRun 写入运行快照。
func (m *Model) CreateRun(ctx context.Context, projectID string, run *Run) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		run.ProjectID = projectID
		if len(run.Params) == 0 {
			run.Params = RawJSON(`{}`)
		}
		if len(run.Evidence) == 0 {
			run.Evidence = RawJSON(`{}`)
		}
		return tx.Create(run).Error
	})
}

// FinishRun 写入运行终态。
func (m *Model) FinishRun(ctx context.Context, projectID string, run *Run) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&Run{}).Where("project_id = ? AND id = ?", projectID, run.ID).
			Updates(map[string]any{
				"status": run.Status, "result": run.Result, "evidence": run.Evidence,
				"error": run.Error, "finished_at": run.FinishedAt,
			}).Error
	})
}

// ListRuns 读取最近运行。
func (m *Model) ListRuns(ctx context.Context, projectID string, limit int) ([]Run, error) {
	var rows []Run
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).
			Order("started_at DESC, id DESC").Limit(limit).Find(&rows).Error
	})
	return rows, err
}

// PackageExists 判断技能包是否存在且启用。
func (m *Model) PackageExists(ctx context.Context, skillKey string) (bool, error) {
	var count int64
	err := m.db.WithContext(ctx).Table("skill_packages").
		Where("skill_key = ? AND status = 'active'", skillKey).Count(&count).Error
	return count > 0, err
}

// Enabled 判断工程是否启用了技能。
func (m *Model) Enabled(ctx context.Context, projectID, skillKey string) (bool, error) {
	var binding Binding
	err := rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND skill_key = ?", projectID, skillKey).First(&binding).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return binding.Enabled, nil
}
