package adminmodel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go_wp/pkg/database"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils/sitetz"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AuditLogEntity 是 sys_audit_logs 的一行（追加式，平台控制面审计流水）。
type AuditLogEntity struct {
	ID           string    `gorm:"column:id;default:gen_random_uuid();primaryKey"`
	ProjectID    *string   `gorm:"column:project_id"`
	OperatorID   int64     `gorm:"column:operator_id"`
	OperatorName string    `gorm:"column:operator_name"`
	Method       string    `gorm:"column:method"`
	Path         string    `gorm:"column:path"`
	Module       string    `gorm:"column:module"`
	Action       string    `gorm:"column:action"`
	StatusCode   int       `gorm:"column:status_code"`
	LatencyMs    int64     `gorm:"column:latency_ms"`
	ClientIP     string    `gorm:"column:client_ip"`
	UserAgent    string    `gorm:"column:user_agent"`
	QuerySummary string    `gorm:"column:query_summary"`
	CreateTime   time.Time `gorm:"column:create_time;autoCreateTime:false;default:now()"`
}

func (AuditLogEntity) TableName() string { return "sys_audit_logs" }

// SettingAuditLogEntity 是共享表 setting_audit_logs 的只读投影。
type SettingAuditLogEntity struct {
	ID           string    `gorm:"column:id;primaryKey"`
	ProjectID    *string   `gorm:"column:project_id"`
	Module       string    `gorm:"column:module"`
	SettingKey   string    `gorm:"column:setting_key"`
	OldValue     string    `gorm:"column:old_value"`
	NewValue     string    `gorm:"column:new_value"`
	OperatorID   string    `gorm:"column:operator_id"`
	OperatorName string    `gorm:"column:operator_name"`
	CreateTime   time.Time `gorm:"column:create_time"`
}

func (SettingAuditLogEntity) TableName() string { return "setting_audit_logs" }

type AuditQueryFilter struct {
	IDs        []string
	Keyword    string
	Module     string
	Method     string
	ActionType string
	Operator   string
	Status     string
	DateFrom   string
	DateTo     string
}

type SettingAuditQueryFilter struct {
	ProjectID string
	Keyword   string
	Module    string
	Operator  string
	DateFrom  string
	DateTo    string
}

type AuditSummaryRow struct {
	Total           int64
	Today           int64
	Failed          int64
	ActiveOperators int64
	SettingTotal    int64
}

type AuditLogModel struct {
	db *gorm.DB
}

func NewAuditLogModel(db *gorm.DB) *AuditLogModel {
	return &AuditLogModel{db: db}
}

func (m *AuditLogModel) Insert(ctx context.Context, row *AuditLogEntity) error {
	if m == nil || m.db == nil || row == nil {
		return nil
	}
	return m.db.WithContext(ctx).Create(row).Error
}

// RequireGovernanceTx 拒绝普通连接、缺失事务及与上下文不同的底层事务。
func RequireGovernanceTx(ctx context.Context, tx *gorm.DB) error {
	if err := database.EnsureActiveTx(ctx); err != nil {
		return err
	}
	active, _, ok := database.ActiveTx(ctx)
	if !ok || active == nil || tx == nil || active.Statement == nil || tx.Statement == nil || tx.Error != nil || active.Error != nil {
		return errors.New("admin governance: 缺少活跃事务")
	}
	if tx.Statement.ConnPool == nil || tx.Statement.ConnPool != active.Statement.ConnPool {
		return errors.New("admin governance: 事务连接不一致")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return errors.New("admin governance: 必须使用底层事务")
	}
	return nil
}

// GovernanceAdminTx 锁定真实账号直到外层事务结束，阻止并发禁用或降权。
func (m *AuditLogModel) GovernanceAdminTx(ctx context.Context, tx *gorm.DB, id uint64) (*AdminEntity, error) {
	if err := RequireGovernanceTx(ctx, tx); err != nil {
		return nil, err
	}
	var row AdminEntity
	if err := tx.WithContext(ctx).Select("id", "status", "is_admin").Clauses(clause.Locking{Strength: "SHARE"}).Where("id = ?", id).First(&row).Error; err != nil {
		return nil, fmt.Errorf("锁定治理操作账号: %w", err)
	}
	return &row, nil
}

// InsertTx 严格加入调用方事务；绝不回退独立连接或吞掉插入错误。
func (m *AuditLogModel) InsertTx(ctx context.Context, tx *gorm.DB, row *AuditLogEntity) error {
	if err := RequireGovernanceTx(ctx, tx); err != nil {
		return err
	}
	if m == nil || row == nil {
		return errors.New("admin governance: 缺少审计模型或记录")
	}
	return tx.WithContext(ctx).Create(row).Error
}

// withSettingScope 在指定了工程 UUID 时进入 RLS 工程作用域事务，确保可读取该工程及全局设置审计行。
func (m *AuditLogModel) withSettingScope(ctx context.Context, projectID string, fn func(db *gorm.DB) error) error {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return fn(m.db.WithContext(ctx))
	}
	return rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		// 即使连接角色能绕过 RLS，指定工程时也只读本工程及全局行。
		return fn(tx.Where("(project_id = ? OR project_id IS NULL)", pid))
	})
}

func (m *AuditLogModel) Summary(ctx context.Context, projectID string) (AuditSummaryRow, error) {
	var out AuditSummaryRow
	if m == nil || m.db == nil {
		return out, nil
	}
	db := m.db.WithContext(ctx)
	var errs []error
	if err := db.Model(&AuditLogEntity{}).Count(&out.Total).Error; err != nil {
		errs = append(errs, err)
	}
	if err := db.Model(&AuditLogEntity{}).Where("create_time >= date_trunc('day', now())").Count(&out.Today).Error; err != nil {
		errs = append(errs, err)
	}
	if err := db.Model(&AuditLogEntity{}).Where("status_code >= 400").Count(&out.Failed).Error; err != nil {
		errs = append(errs, err)
	}
	if err := db.Model(&AuditLogEntity{}).Where("operator_id > 0").Distinct("operator_id").Count(&out.ActiveOperators).Error; err != nil {
		errs = append(errs, err)
	}
	if err := m.withSettingScope(ctx, projectID, func(sdb *gorm.DB) error {
		return sdb.Model(&SettingAuditLogEntity{}).Count(&out.SettingTotal).Error
	}); err != nil {
		errs = append(errs, err)
	}
	return out, errors.Join(errs...)
}

func (m *AuditLogModel) applyAuditFilter(q *gorm.DB, f AuditQueryFilter) *gorm.DB {
	if len(f.IDs) > 0 {
		q = q.Where("id IN ?", f.IDs)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("(path ILIKE ? OR operator_name ILIKE ? OR module ILIKE ? OR action ILIKE ? OR query_summary ILIKE ? OR client_ip ILIKE ? OR user_agent ILIKE ?)",
			like, like, like, like, like, like, like)
	}
	if mod := strings.TrimSpace(f.Module); mod != "" {
		q = q.Where("module = ?", mod)
	}
	if meth := strings.ToUpper(strings.TrimSpace(f.Method)); meth != "" {
		q = q.Where("method = ?", meth)
	}
	if op := strings.TrimSpace(f.Operator); op != "" {
		q = q.Where("operator_name ILIKE ?", "%"+op+"%")
	}
	switch strings.ToLower(strings.TrimSpace(f.ActionType)) {
	case "login":
		q = q.Where("action = 'login'")
	case "logout":
		q = q.Where("action = 'logout'")
	case "export":
		q = q.Where("(action = 'export' OR path LIKE '%/export')")
	case "create":
		q = q.Where("(action IN ('create','new','add','bind','upload','import') OR action LIKE '%create%')")
	case "update":
		q = q.Where("(action IN ('update','edit','save','patch','apply','approve','reject','verify','set','default','activate','disable','resolve') OR action LIKE '%save%' OR action LIKE '%update%')")
	case "delete":
		q = q.Where("(method = 'DELETE' OR action IN ('delete','remove','unbind','revoke','clear','purge') OR action LIKE '%delete%')")
	}
	switch strings.ToLower(strings.TrimSpace(f.Status)) {
	case "2xx", "ok":
		q = q.Where("status_code >= 200 AND status_code < 300")
	case "3xx":
		q = q.Where("status_code >= 300 AND status_code < 400")
	case "400":
		q = q.Where("status_code IN (400, 422)")
	case "401":
		q = q.Where("status_code IN (401, 403)")
	case "404":
		q = q.Where("status_code = 404")
	case "409":
		q = q.Where("status_code = 409")
	case "4xx":
		q = q.Where("status_code >= 400 AND status_code < 500")
	case "5xx":
		q = q.Where("status_code >= 500")
	case "fail":
		q = q.Where("status_code >= 400")
	}
	if from := parseAuditDate(f.DateFrom); !from.IsZero() {
		q = q.Where("create_time >= ?", from)
	}
	if to := parseAuditDate(f.DateTo); !to.IsZero() {
		q = q.Where("create_time < ?", to.Add(24*time.Hour))
	}
	return q
}

func (m *AuditLogModel) List(ctx context.Context, f AuditQueryFilter, resolve pagination.Range) ([]AuditLogEntity, int64, error) {
	q := m.applyAuditFilter(m.db.WithContext(ctx).Model(&AuditLogEntity{}), f)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []AuditLogEntity
	offset, limit := resolve(total)
	if err := q.Order("create_time DESC,id DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (m *AuditLogModel) ListForExport(ctx context.Context, f AuditQueryFilter, maxRows int) ([]AuditLogEntity, error) {
	q := m.applyAuditFilter(m.db.WithContext(ctx).Model(&AuditLogEntity{}), f)
	var rows []AuditLogEntity
	if err := q.Order("create_time DESC").Limit(maxRows).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (m *AuditLogModel) ListModules(ctx context.Context) ([]string, error) {
	var out []string
	err := m.db.WithContext(ctx).Model(&AuditLogEntity{}).
		Where("module <> ''").
		Distinct("module").
		Order("module ASC").
		Limit(200).
		Pluck("module", &out).Error
	return out, err
}

func (m *AuditLogModel) ListOperators(ctx context.Context) ([]string, error) {
	var out []string
	err := m.db.WithContext(ctx).Model(&AuditLogEntity{}).
		Where("operator_name <> ''").
		Distinct("operator_name").
		Order("operator_name ASC").
		Limit(200).
		Pluck("operator_name", &out).Error
	return out, err
}

func (m *AuditLogModel) ListSettingAudits(ctx context.Context, f SettingAuditQueryFilter, resolve pagination.Range) ([]SettingAuditLogEntity, int64, error) {
	var (
		total int64
		rows  []SettingAuditLogEntity
	)
	err := m.withSettingScope(ctx, f.ProjectID, func(sdb *gorm.DB) error {
		q := sdb.Model(&SettingAuditLogEntity{})
		if kw := strings.TrimSpace(f.Keyword); kw != "" {
			like := "%" + kw + "%"
			q = q.Where("(module ILIKE ? OR setting_key ILIKE ? OR operator_name ILIKE ? OR old_value ILIKE ? OR new_value ILIKE ?)", like, like, like, like, like)
		}
		if mod := strings.TrimSpace(f.Module); mod != "" {
			q = q.Where("module = ?", mod)
		}
		if op := strings.TrimSpace(f.Operator); op != "" {
			q = q.Where("operator_name ILIKE ?", "%"+op+"%")
		}
		if from := parseAuditDate(f.DateFrom); !from.IsZero() {
			q = q.Where("create_time >= ?", from)
		}
		if to := parseAuditDate(f.DateTo); !to.IsZero() {
			q = q.Where("create_time < ?", to.Add(24*time.Hour))
		}
		if err := q.Count(&total).Error; err != nil {
			return err
		}
		offset, limit := resolve(total)
		return q.Order("create_time DESC,id DESC").Limit(limit).Offset(offset).Find(&rows).Error
	})
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (m *AuditLogModel) ListSettingModules(ctx context.Context, projectID string) ([]string, error) {
	var out []string
	err := m.withSettingScope(ctx, projectID, func(sdb *gorm.DB) error {
		return sdb.Model(&SettingAuditLogEntity{}).
			Where("module <> ''").
			Distinct("module").
			Order("module ASC").
			Limit(200).
			Pluck("module", &out).Error
	})
	return out, err
}

func (m *AuditLogModel) ListSettingOperators(ctx context.Context, projectID string) ([]string, error) {
	var out []string
	err := m.withSettingScope(ctx, projectID, func(sdb *gorm.DB) error {
		return sdb.Model(&SettingAuditLogEntity{}).
			Where("operator_name <> ''").
			Distinct("operator_name").
			Order("operator_name ASC").
			Limit(200).
			Pluck("operator_name", &out).Error
	})
	return out, err
}

func parseAuditDate(raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}
	}
	t, err := sitetz.ParseDay(s)
	if err != nil {
		return time.Time{}
	}
	return t
}
