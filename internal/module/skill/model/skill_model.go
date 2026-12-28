package skillmodel

import (
	"context"
	"database/sql/driver"
	"strconv"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	Manifest   RawJSON   `gorm:"column:manifest"`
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
	Manifest      RawJSON   `gorm:"column:manifest"`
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

// Scope 的两种归属使用不同物理表。工程表仍由数据库 RLS 和项目条件共同保护。
type Scope struct {
	ProjectID string
	OwnerID   int64
}

// ScopeOwnerTx 仅设置当前事务的账号，所有个人表访问仍显式过滤 owner_id。
func ScopeOwnerTx(tx *gorm.DB, uid int64) error {
	var value string
	return tx.Table("set_config('app.skill_owner_id', ?, true) AS owner_scope(value)", strconv.FormatInt(uid, 10)).Select("value").Row().Scan(&value)
}

func (k Scope) table(tx *gorm.DB, project, personal string, omit ...string) *gorm.DB {
	if k.ProjectID != "" {
		return tx.Table(project).Omit(append(omit, "OwnerID")...).Where("project_id = ?", k.ProjectID)
	}
	return tx.Table(personal).Omit(append(omit, "ProjectID")...).Where("owner_id = ?", k.OwnerID)
}

// Binding 记录指定范围的启停状态。
type Binding struct {
	Scope      `gorm:"embedded"`
	SkillKey   string    `gorm:"column:skill_key"`
	Enabled    bool      `gorm:"column:enabled"`
	Config     RawJSON   `gorm:"column:config"`
	CreateTime time.Time `gorm:"column:create_time;autoCreateTime"`
	UpdateTime time.Time `gorm:"column:update_time;autoUpdateTime"`
}

func (Binding) TableName() string { return "skill_bindings" }

// Run 是技能运行快照。
type Run struct {
	ID           string `gorm:"column:id;primaryKey"`
	Scope        `gorm:"embedded"`
	SkillKey     string     `gorm:"column:skill_key"`
	SkillVersion string     `gorm:"column:skill_version"`
	ParamsHash   string     `gorm:"column:params_hash"`
	Params       RawJSON    `gorm:"column:params"`
	Status       string     `gorm:"column:status"`
	Result       RawJSON    `gorm:"column:result"`
	Evidence     RawJSON    `gorm:"column:evidence"`
	Error        string     `gorm:"column:error"`
	StartedAt    time.Time  `gorm:"column:started_at;autoCreateTime"`
	FinishedAt   *time.Time `gorm:"column:finished_at"`
}

func (Run) TableName() string { return "skill_run_snapshots" }

// Model 是技能表访问单元。
type Model struct{ db *gorm.DB }

// New 构造 model。
func New(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) DB() *gorm.DB { return m.db }

// EnsureBuiltinTx 同步内置目录，不修改既有的全局停用状态或历史版本。
func (m *Model) EnsureBuiltinTx(tx *gorm.DB, key, name, version, hash string, manifest []byte) error {
	if err := tx.Clauses(clause.OnConflict{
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
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&versionEntity{
		ID: uuid.NewString(), SkillKey: key, Version: version,
		ContentSHA256: hash, Manifest: RawJSON(manifest),
	}).Error
}

// ListPackages 读取全局技能目录。
func (m *Model) ListPackages(ctx context.Context) ([]PackageRow, error) {
	var rows []PackageRow
	err := m.db.WithContext(ctx).Table("skill_packages AS p").
		Select("p.skill_key,p.name,p.source,p.license,p.manifest,v.version").
		Joins("JOIN LATERAL (SELECT version FROM skill_versions WHERE skill_key=p.skill_key ORDER BY create_time DESC,version DESC LIMIT 1) AS v ON true").
		Where("p.status = ?", "active").Order("p.name,p.skill_key").Scan(&rows).Error
	return rows, err
}

func (m *Model) BindingMapTx(tx *gorm.DB, k Scope) (map[string]Binding, error) {
	var rows []Binding
	if err := k.table(tx, "skill_bindings", "skill_personal_bindings").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]Binding, len(rows))
	for _, row := range rows {
		out[row.SkillKey] = row
	}
	return out, nil
}

func (m *Model) SetBindingTx(tx *gorm.DB, k Scope, key string, enabled bool) error {
	column := "project_id"
	if k.ProjectID == "" {
		column = "owner_id"
	}
	return k.table(tx, "skill_bindings", "skill_personal_bindings").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: column}, {Name: "skill_key"}},
		DoUpdates: clause.Assignments(map[string]any{"enabled": enabled, "update_time": time.Now()}),
	}).Create(&Binding{Scope: k, SkillKey: key, Enabled: enabled, Config: RawJSON(`{}`)}).Error
}

func (m *Model) CreateRunTx(tx *gorm.DB, run *Run) error {
	return run.Scope.table(tx, "skill_run_snapshots", "skill_personal_run_snapshots").Create(run).Error
}

func (m *Model) FinishRunTx(tx *gorm.DB, run *Run) error {
	q := run.Scope.table(tx, "skill_run_snapshots", "skill_personal_run_snapshots").Where("id = ? AND status = ?", run.ID, "running").
		Updates(map[string]any{"status": run.Status, "result": run.Result, "evidence": run.Evidence, "error": run.Error, "finished_at": run.FinishedAt})
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *Model) ListRunsTx(tx *gorm.DB, k Scope, limit int) ([]Run, error) {
	var rows []Run
	err := k.table(tx, "skill_run_snapshots", "skill_personal_run_snapshots").Select("id,skill_key,status,started_at,error").Order("started_at DESC,id DESC").Limit(limit).Find(&rows).Error
	return rows, err
}

// PackageExists 判断技能包是否存在且启用。
func (m *Model) PackageExists(ctx context.Context, skillKey string) (bool, error) {
	var count int64
	err := m.db.WithContext(ctx).Table("skill_packages").
		Where("skill_key = ? AND status = 'active'", skillKey).Count(&count).Error
	return count > 0, err
}
