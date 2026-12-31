package adminservice

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	admincontract "go_wp/internal/module/admin/contract"
	adminmodel "go_wp/internal/module/admin/model"
	"go_wp/pkg/database"
	"go_wp/pkg/facing"
	"go_wp/pkg/test/testenv"
	"go_wp/public/schema"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	admindto "go_wp/internal/module/admin/dto"
	"go_wp/pkg/web/actor"
)

func validGovernanceAudit() admindto.GovernanceAudit {
	return admindto.GovernanceAudit{SubjectID: "11111111-1111-4111-8111-111111111111", TargetKind: "subject", TargetKey: "11111111-1111-4111-8111-111111111111", Action: "create", AfterRevision: 1, Reason: "创建主体"}
}

func TestGovernanceRejectMissingTransaction(t *testing.T) {
	s := &Service{}
	for _, id := range []int64{0, -1, 1} {
		ctx := actor.WithActor(context.Background(), actor.Actor{ID: id, Name: "root"})
		if err := s.RequireActiveSuperAdminTx(ctx, nil); err == nil {
			t.Fatalf("actor=%d 接受空事务", id)
		}
		if err := s.RecordGovernanceTx(ctx, nil, validGovernanceAudit()); err == nil {
			t.Fatalf("actor=%d 审计接受空事务", id)
		}
	}
}

func TestGovernanceSummaryValidation(t *testing.T) {
	cases := []struct {
		name   string
		change func(*admindto.GovernanceAudit)
	}{
		{"subject", func(v *admindto.GovernanceAudit) { v.SubjectID = "bad" }},
		{"nil_uuid", func(v *admindto.GovernanceAudit) { v.SubjectID = "00000000-0000-0000-0000-000000000000" }},
		{"kind", func(v *admindto.GovernanceAudit) { v.TargetKind = "unknown" }},
		{"key", func(v *admindto.GovernanceAudit) { v.TargetKey = strings.Repeat("界", 27) }},
		{"action", func(v *admindto.GovernanceAudit) { v.Action = "delete" }},
		{"capability", func(v *admindto.GovernanceAudit) { v.Capability = "all" }},
		{"revision", func(v *admindto.GovernanceAudit) { v.AfterRevision = 0 }},
		{"create_revision", func(v *admindto.GovernanceAudit) { v.BeforeRevision = 1; v.AfterRevision = 2 }},
		{"reason", func(v *admindto.GovernanceAudit) { v.Reason = " " }},
		{"reason_length", func(v *admindto.GovernanceAudit) { v.Reason = strings.Repeat("界", 65) }},
		{"encoded_budget", func(v *admindto.GovernanceAudit) {
			v.Reason = strings.Repeat("<", 64)
			v.TargetKey = strings.Repeat("<", 80)
		}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			v := validGovernanceAudit()
			tt.change(&v)
			if _, err := governanceSummary(v); err == nil {
				t.Fatal("接受非法摘要")
			}
		})
	}
	v := validGovernanceAudit()
	v.TargetKey = strings.Repeat("x", 80)
	v.Reason = strings.Repeat("界", 64)
	summary, err := governanceSummary(v)
	if err != nil {
		t.Fatal(err)
	}
	if len(summary) > 512 || !strings.Contains(summary, v.TargetKey) || !strings.Contains(summary, v.SubjectID) || !strings.Contains(summary, v.Reason) {
		t.Fatalf("摘要截断或越界: %s", summary)
	}
}

func governancePG(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("GOWP_GOVERNANCE_PG") != "1" {
		t.Skip("需显式GOWP_GOVERNANCE_PG=1及独占PG环境")
	}
	for _, key := range []string{"PGHOST", "PGPORT", "PGUSER", "PGPASSWORD", "PGDATABASE"} {
		if os.Getenv(key) == "" {
			t.Fatalf("缺少显式环境%s", key)
		}
	}
	ep := testenv.PGEndpoint{Host: os.Getenv("PGHOST"), Port: os.Getenv("PGPORT"), User: os.Getenv("PGUSER"), Password: os.Getenv("PGPASSWORD"), Database: os.Getenv("PGDATABASE")}
	// 本包内部测试不能导入support（会经routers导入本包），复用底层隔离库API生成迁移模板后克隆。
	template, err := testenv.PostgresDatabase(t, ep, "", "public", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Apply(template); err != nil {
		t.Fatalf("初始化独占模板: %v", err)
	}
	var name string
	if err := template.Raw("SELECT current_database()").Scan(&name).Error; err != nil {
		t.Fatal(err)
	}
	pool, err := template.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := testenv.PostgresDatabase(t, ep, name, "public", false)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestGovernancePGIdentityAndCommit(t *testing.T) {
	db := governancePG(t)
	s := NewService(db)
	var _ admincontract.GovernancePort = s
	cases := []struct {
		name            string
		id              int64
		status, isAdmin int
		allowed         bool
		statusCode      int
	}{
		{"actor0", 0, 1, 1, false, http.StatusUnauthorized}, {"negative", -1, 1, 1, false, http.StatusUnauthorized}, {"missing", 999999, 1, 1, false, http.StatusUnauthorized},
		{"disabled", 1, 2, 1, false, http.StatusForbidden}, {"banned", 1, 3, 1, false, http.StatusForbidden}, {"ordinary", 1, 1, 0, false, http.StatusForbidden}, {"active_super", 1, 1, 1, true, 0},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := database.WithTx(context.Background(), db, func(tx *gorm.DB) (struct{}, error) {
				if err := tx.Model(&adminmodel.AdminEntity{}).Where("id = ?", 1).UpdateColumns(map[string]any{"status": tt.status, "is_admin": tt.isAdmin}).Error; err != nil {
					return struct{}{}, err
				}
				ctx := actor.WithActor(tx.Statement.Context, actor.Actor{ID: tt.id, Name: "可信操作者"})
				err := s.RequireActiveSuperAdminTx(ctx, tx)
				if (err == nil) != tt.allowed {
					t.Fatalf("身份核验错误: %v", err)
				}
				if !tt.allowed {
					if status, ok := facing.StatusOf(err); !ok || status != tt.statusCode {
						t.Fatalf("治理拒绝状态=%d, declared=%v, want=%d, err=%v", status, ok, tt.statusCode, err)
					}
				}
				if tt.allowed {
					if err := s.RecordGovernanceTx(ctx, tx, validGovernanceAudit()); err != nil {
						return struct{}{}, err
					}
				}
				return struct{}{}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
	var rows []adminmodel.AuditLogEntity
	if err := db.Where("module = ?", "businessentity").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("已提交审计=%d", len(rows))
	}
	row := rows[0]
	if row.OperatorID != 1 || row.OperatorName != "可信操作者" || row.ProjectID != nil || row.Method != "INTERNAL" || row.Path != "businessentity/governance" || row.Action != "governance.create" || row.StatusCode != 200 {
		t.Fatalf("审计事实错误: %+v", row)
	}
}

func TestGovernancePGAuditFailureRollsBackBusiness(t *testing.T) {
	db := governancePG(t)
	s := NewService(db)
	injected := errors.New("governance insert fault")
	if err := db.Callback().Create().Before("gorm:create").Register("governance_fail_audit", func(tx *gorm.DB) {
		if tx.Statement.Table == "sys_audit_logs" {
			tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Callback().Create().Remove("governance_fail_audit"); err != nil {
			t.Error(err)
		}
	})
	_, err := database.WithTx(context.Background(), db, func(tx *gorm.DB) (struct{}, error) {
		if err := tx.Model(&adminmodel.AdminEntity{}).Where("id = ?", 1).UpdateColumn("username", "must_rollback").Error; err != nil {
			return struct{}{}, err
		}
		ctx := actor.WithActor(tx.Statement.Context, actor.Actor{ID: 1, Name: "root"})
		return struct{}{}, s.RecordGovernanceTx(ctx, tx, validGovernanceAudit())
	})
	if !errors.Is(err, injected) {
		t.Fatalf("插入故障未传播: %v", err)
	}
	var row adminmodel.AdminEntity
	if err := db.First(&row, 1).Error; err != nil {
		t.Fatal(err)
	}
	if row.Username != "admin" {
		t.Fatalf("主事务未回滚: %s", row.Username)
	}
	var count int64
	if err := db.Model(&adminmodel.AuditLogEntity{}).Where("module = ?", "businessentity").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("失败审计残留=%d", count)
	}
	t.Log("强审计插入故障经errors.Is保留，独立连接读回账号仍为admin，治理审计为0")
}

func TestGovernancePGRollbackAndConnectionBoundary(t *testing.T) {
	db := governancePG(t)
	s := NewService(db)
	rollback := errors.New("rollback governance")
	var escaped context.Context
	var escapedTx *gorm.DB
	_, err := database.WithTx(context.Background(), db, func(tx *gorm.DB) (struct{}, error) {
		ctx := actor.WithActor(tx.Statement.Context, actor.Actor{ID: 1, Name: "root"})
		escaped = ctx
		escapedTx = tx
		if err := s.RequireActiveSuperAdminTx(ctx, db); err == nil {
			t.Fatal("普通连接伪装事务")
		}
		if err := db.Transaction(func(other *gorm.DB) error {
			if err := s.RequireActiveSuperAdminTx(ctx, other); err == nil {
				t.Fatal("接受另一底层事务")
			}
			return nil
		}); err != nil {
			return struct{}{}, err
		}
		if err := s.RecordGovernanceTx(ctx, tx, validGovernanceAudit()); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if err := s.RequireActiveSuperAdminTx(escaped, escapedTx); err == nil {
		t.Fatal("接受已关闭事务")
	}
	var count int64
	if err := db.Model(&adminmodel.AuditLogEntity{}).Where("module = ?", "businessentity").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("外层回滚后审计残留=%d", count)
	}
}

func TestGovernancePGAccountShareLock(t *testing.T) {
	db := governancePG(t)
	s := NewService(db)
	_, err := database.WithTx(context.Background(), db, func(tx *gorm.DB) (struct{}, error) {
		ctx := actor.WithActor(tx.Statement.Context, actor.Actor{ID: 1})
		if err := s.RequireActiveSuperAdminTx(ctx, tx); err != nil {
			return struct{}{}, err
		}
		// 独立事务以NOWAIT抢排他锁，必须被治理身份的共享锁阻止。
		err := db.Transaction(func(other *gorm.DB) error {
			var row adminmodel.AdminEntity
			return other.Clauses(clause.Locking{Strength: "UPDATE", Options: "NOWAIT"}).First(&row, 1).Error
		})
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != "55P03" {
			t.Fatalf("账号未被FOR SHARE锁住: %v", err)
		}
		return struct{}{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGovernancePGInsertConstraintFailureRollsBack(t *testing.T) {
	db := governancePG(t)
	m := adminmodel.NewAuditLogModel(db)
	_, err := database.WithTx(context.Background(), db, func(tx *gorm.DB) (struct{}, error) {
		if err := tx.Model(&adminmodel.AdminEntity{}).Where("id = ?", 1).UpdateColumn("username", "constraint_rollback").Error; err != nil {
			return struct{}{}, err
		}
		return struct{}{}, m.InsertTx(tx.Statement.Context, tx, &adminmodel.AuditLogEntity{Method: "INTERNAL", Path: "", Module: "businessentity", CreateTime: time.Now()})
	})
	var pgerr *pgconn.PgError
	if !errors.As(err, &pgerr) || pgerr.Code != "23514" {
		t.Fatalf("应由真实审计CHECK约束拒绝: %v", err)
	}
	var row adminmodel.AdminEntity
	if err := db.First(&row, 1).Error; err != nil {
		t.Fatal(err)
	}
	if row.Username != "admin" {
		t.Fatalf("数据库审计失败未回滚账号: %s", row.Username)
	}
	t.Log("真实sys_audit_logs CHECK违反23514，主事务账号写入回滚")
}

func TestAuditPGRecordAuditKeepsBestEffort(t *testing.T) {
	db := governancePG(t)
	s := NewService(db)
	injected := errors.New("legacy audit failure")
	if err := db.Callback().Create().Before("gorm:create").Register("legacy_audit_failure", func(tx *gorm.DB) {
		if tx.Statement.Table == "sys_audit_logs" {
			tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	s.RecordAudit(context.Background(), admindto.AuditLogRecord{Method: "POST", Path: "/legacy", QuerySummary: strings.Repeat("x", 600)})
	if err := db.Callback().Create().Remove("legacy_audit_failure"); err != nil {
		t.Fatal(err)
	}
	s.RecordAudit(context.Background(), admindto.AuditLogRecord{Method: "POST", Path: "/legacy", QuerySummary: strings.Repeat("x", 600)})
	var row adminmodel.AuditLogEntity
	if err := db.Where("path = ?", "/legacy").First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if len(row.QuerySummary) != 512 {
		t.Fatalf("旧截断行为改变: %d", len(row.QuerySummary))
	}
}
