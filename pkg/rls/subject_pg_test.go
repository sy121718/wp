package rls_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"go_wp/pkg/database"
	"go_wp/pkg/database/txctx"
	"go_wp/pkg/rls"
	"go_wp/pkg/task"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const (
	subjectS = "6f8b1b0e-0000-4000-8000-000000000001"
	subjectT = "6f8b1b0e-0000-4000-8000-000000000002"
	projectP = "6f8b1b0e-0000-4000-8000-000000000003"
	projectQ = "6f8b1b0e-0000-4000-8000-000000000004"
	siteA    = "6f8b1b0e-0000-4000-8000-000000000005"
	siteB    = "6f8b1b0e-0000-4000-8000-000000000006"
)

func subjectPG(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("GOWP_SUBJECT_TEST_DSN")
	if dsn == "" {
		t.Skip("仅使用显式 GOWP_SUBJECT_TEST_DSN 的隔离PG；不读业务配置")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func scopeValues(t *testing.T, db *gorm.DB) (string, string, string) {
	t.Helper()
	var row struct {
		Subject string
		Actor   string
		Site    string
	}
	if err := db.Raw("SELECT coalesce(current_setting('app.subject_id',true),'') AS subject, coalesce(current_setting('app.actor_id',true),'') AS actor, coalesce(current_setting('app.site_id',true),'') AS site").Scan(&row).Error; err != nil {
		t.Fatal(err)
	}
	return row.Subject, row.Actor, row.Site
}

func TestSubjectPGScopeMatrixAndHooks(t *testing.T) {
	db := subjectPG(t)
	ctx := context.Background()
	for _, rollback := range []bool{false, true} {
		t.Run(map[bool]string{false: "提交", true: "回滚"}[rollback], func(t *testing.T) {
			count := 0
			failure := errors.New("主动回滚")
			var completed *gorm.DB
			result, err := database.WithTx(ctx, db, func(outer *gorm.DB) (int, error) {
				completed = outer
				conn := outer.Statement.ConnPool
				oldCtx := outer.Statement.Context
				if !task.AfterCommit(oldCtx, func() { count++ }) {
					t.Fatal("外层回调登记失败")
				}
				value, err := rls.InSubjectScopeTx(oldCtx, outer, subjectS, 7, func(tx *gorm.DB) (int, error) {
					if tx.Statement.ConnPool != conn {
						t.Fatal("主体另开连接")
					}
					if _, project, _ := txctx.Active(tx.Statement.Context); project != "" {
						t.Fatal("纯主体不得绑定工程")
					}
					if s, a, site := scopeValues(t, tx); s != subjectS || a != "7" || site != "" {
						t.Fatalf("主体GUC: %s %s %s", s, a, site)
					}
					return rls.InSubjectScopeTx(tx.Statement.Context, tx, subjectS, 7, func(inner *gorm.DB) (int, error) {
						if inner.Statement.ConnPool != conn {
							t.Fatal("同主体另开连接")
						}
						if !task.AfterCommit(inner.Statement.Context, func() { count++ }) {
							t.Fatal("内层回调登记失败")
						}
						return 9, nil
					})
				})
				if err != nil || value != 9 {
					t.Fatalf("绑定主体: %d %v", value, err)
				}
				for _, derived := range []*gorm.DB{outer, outer.WithContext(ctx), outer.Session(&gorm.Session{NewDB: true}).WithContext(ctx)} {
					for _, change := range []struct {
						id    string
						actor uint64
					}{{subjectT, 7}, {subjectS, 8}} {
						_, err := rls.InSubjectScopeTx(ctx, derived, change.id, change.actor, func(*gorm.DB) (int, error) { t.Fatal("异主体或换actor进入回调"); return 0, nil })
						if !errors.Is(err, rls.ErrSubjectScopeMismatch) {
							t.Fatalf("旧ctx换主体/actor: %v", err)
						}
					}
					_, err := rls.InSubjectScopeTx(ctx, derived, subjectS, 7, func(tx *gorm.DB) (int, error) {
						if err := rls.ScopeSiteTx(tx, siteA); err != nil {
							return 0, err
						}
						if err := rls.ScopeSiteTx(tx.WithContext(ctx), siteA); err != nil {
							return 0, err
						}
						if err := rls.ScopeSiteTx(tx.WithContext(ctx), siteB); !errors.Is(err, rls.ErrSiteScopeMismatch) {
							t.Fatalf("换站: %v", err)
						}
						return rls.InProjectScopeTx(tx.Statement.Context, tx, projectP, func(project *gorm.DB) (int, error) {
							_, err := rls.InProjectScopeTx(ctx, derived, projectQ, func(*gorm.DB) (int, error) { t.Fatal("异工程进入回调"); return 0, nil })
							if !errors.Is(err, rls.ErrProjectScopeMismatch) {
								t.Fatalf("异工程: %v", err)
							}
							if s, a, site := scopeValues(t, project); s != subjectS || a != "7" || site != siteA {
								t.Fatal("组合scope丢失")
							}
							return 9, nil
						})
					})
					if err != nil {
						t.Fatal(err)
					}
				}
				if count != 0 {
					t.Fatal("最外commit之前执行回调")
				}
				if rollback {
					return 99, failure
				}
				return 9, nil
			})
			if rollback {
				if !errors.Is(err, failure) || result != 0 || count != 0 {
					t.Fatalf("回滚: %d %d %v", result, count, err)
				}
			} else if err != nil || result != 9 || count != 2 {
				t.Fatalf("提交: %d %d %v", result, count, err)
			}
			if s, a, site := scopeValues(t, db); s != "" || a != "" || site != "" {
				t.Fatalf("事务后GUC泄漏: %s %s %s", s, a, site)
			}
			for _, oldCtx := range []context.Context{ctx, completed.Statement.Context} {
				forbidden := func(*gorm.DB) (int, error) { t.Fatal("已结束事务进入零SQL回调"); return 1, nil }
				_, err = rls.InSubjectScopeTx(oldCtx, completed, subjectS, 7, forbidden)
				if !errors.Is(err, txctx.ErrTxClosed) {
					t.Fatalf("已结束主体句柄: %v", err)
				}
				_, err = rls.InProjectScopeTx(oldCtx, completed, projectP, forbidden)
				if !errors.Is(err, txctx.ErrTxClosed) {
					t.Fatalf("已结束工程句柄: %v", err)
				}
				_, err = database.WithTx(oldCtx, completed, forbidden)
				if !errors.Is(err, txctx.ErrTxClosed) {
					t.Fatalf("已结束普通句柄: %v", err)
				}
			}
		})
	}
}

func TestSubjectPGStandaloneAndProjectFirst(t *testing.T) {
	db := subjectPG(t)
	ctx := context.Background()
	for _, projectFirst := range []bool{false, true} {
		count := 0
		callback := func(tx *gorm.DB) (int, error) {
			if !task.AfterCommit(tx.Statement.Context, func() { count++ }) {
				t.Fatal("回调登记失败")
			}
			if s, a, _ := scopeValues(t, tx); s != subjectS || a != "7" {
				t.Fatal("主体GUC缺失")
			}
			return 1, nil
		}
		var err error
		if projectFirst {
			_, err = rls.InProjectScopeTx(ctx, db, projectP, func(tx *gorm.DB) (int, error) {
				return rls.InSubjectScopeTx(tx.Statement.Context, tx, subjectS, 7, callback)
			})
		} else {
			_, err = rls.InSubjectScopeTx(ctx, db, subjectS, 7, callback)
		}
		if err != nil || count != 1 {
			t.Fatalf("projectFirst=%v count=%d err=%v", projectFirst, count, err)
		}
	}
}

func TestSubjectPGOwnerClosesScope(t *testing.T) {
	db := subjectPG(t)
	entries := []struct {
		name string
		run  func(context.Context, *gorm.DB, func(*gorm.DB) (int, error)) (int, error)
	}{
		{"普通", func(ctx context.Context, db *gorm.DB, fn func(*gorm.DB) (int, error)) (int, error) {
			return database.WithTx(ctx, db, fn)
		}},
		{"工程", func(ctx context.Context, db *gorm.DB, fn func(*gorm.DB) (int, error)) (int, error) {
			return rls.InProjectScopeTx(ctx, db, projectP, fn)
		}},
		{"主体", func(ctx context.Context, db *gorm.DB, fn func(*gorm.DB) (int, error)) (int, error) {
			return rls.InSubjectScopeTx(ctx, db, subjectS, 7, fn)
		}},
	}
	for _, entry := range entries {
		for _, outcome := range []string{"commit", "rollback", "panic"} {
			t.Run(entry.name+outcome, func(t *testing.T) {
				var completed *gorm.DB
				func() {
					defer func() {
						r := recover()
						if outcome == "panic" {
							if r != "测试panic" {
								t.Fatalf("panic丢失: %v", r)
							}
						} else if r != nil {
							panic(r)
						}
					}()
					_, err := entry.run(context.Background(), db, func(tx *gorm.DB) (int, error) {
						completed = tx
						if err := database.EnsureActiveTx(tx.Statement.Context); err != nil {
							t.Fatalf("活跃事务包装校验: %v", err)
						}
						if outcome == "panic" {
							panic("测试panic")
						}
						if outcome == "rollback" {
							return 0, errors.New("回滚")
						}
						return 1, nil
					})
					if (err != nil) != (outcome == "rollback") {
						t.Fatalf("outcome=%s err=%v", outcome, err)
					}
				}()
				if completed == nil {
					t.Fatal("未进入事务")
				}
				if !database.InTx(completed.Statement.Context) {
					t.Fatal("闭槽不得丢失事务事实")
				}
				if err := database.EnsureActiveTx(completed.Statement.Context); !errors.Is(err, txctx.ErrTxClosed) {
					t.Fatalf("闭槽包装校验: %v", err)
				}
				forbidden := func(*gorm.DB) (int, error) { t.Fatal("过期槽进入零SQL回调"); return 1, nil }
				for _, ctx := range []context.Context{context.Background(), completed.Statement.Context} {
					if _, err := entry.run(ctx, completed, forbidden); !errors.Is(err, txctx.ErrTxClosed) {
						t.Fatalf("过期槽: %v", err)
					}
				}
			})
		}
	}
}

func TestSubjectPGGovernanceScope(t *testing.T) {
	db := subjectPG(t)
	if err := rls.ScopeGovernanceTx(db); !errors.Is(err, rls.ErrNotInTransaction) {
		t.Fatalf("事务外治理: %v", err)
	}
	for _, rollback := range []bool{false, true} {
		var completed *gorm.DB
		failure := errors.New("回滚治理")
		_, err := database.WithTx(context.Background(), db, func(plain *gorm.DB) (int, error) {
			if err := rls.ScopeGovernanceTx(plain); !errors.Is(err, rls.ErrNotInTransaction) {
				t.Fatalf("未绑定主体治理: %v", err)
			}
			return rls.InSubjectScopeTx(plain.Statement.Context, plain, subjectS, 7, func(tx *gorm.DB) (int, error) {
				completed = tx
				if err := rls.ScopeGovernanceTx(tx.WithContext(context.Background())); err != nil {
					return 0, err
				}
				var actor string
				if err := tx.Raw("SELECT current_setting('app.subject_governance',true)").Scan(&actor).Error; err != nil {
					return 0, err
				}
				if actor != "7" {
					t.Fatalf("治理actor=%s", actor)
				}
				if rollback {
					return 0, failure
				}
				return 1, nil
			})
		})
		if rollback {
			if !errors.Is(err, failure) {
				t.Fatal(err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		var actor string
		if err := db.Raw("SELECT coalesce(current_setting('app.subject_governance',true),'')").Scan(&actor).Error; err != nil {
			t.Fatal(err)
		}
		if actor != "" {
			t.Fatalf("治理GUC泄漏: %s", actor)
		}
		if err := rls.ScopeGovernanceTx(completed); !errors.Is(err, txctx.ErrTxClosed) {
			t.Fatalf("闭槽治理: %v", err)
		}
	}
}

func TestSubjectPGGovernanceDirectory(t *testing.T) {
	db := subjectPG(t)
	if err := rls.ScopeGovernanceDirectoryTx(db, 7); !errors.Is(err, rls.ErrNotInTransaction) {
		t.Fatal(err)
	}
	for _, rollback := range []bool{false, true} {
		var completed *gorm.DB
		failure := errors.New("目录回滚")
		_, err := database.WithTx(context.Background(), db, func(tx *gorm.DB) (int, error) {
			completed = tx
			if err := rls.ScopeGovernanceDirectoryTx(tx, 0); !errors.Is(err, rls.ErrInvalidActorID) {
				t.Fatal(err)
			}
			if err := rls.ScopeGovernanceDirectoryTx(tx, 7); err != nil {
				return 0, err
			}
			if s, a, site, ok := database.ActiveSubject(tx.Statement.Context); s != "" || a != 7 || site != "" || ok {
				t.Fatalf("目录不应绑定主体: %s %d %s %v", s, a, site, ok)
			}
			if s, a, _ := scopeValues(t, tx); s != "" || a != "7" {
				t.Fatalf("目录GUC: %s %s", s, a)
			}
			if err := rls.ScopeGovernanceDirectoryTx(tx.WithContext(context.Background()), 8); !errors.Is(err, rls.ErrSubjectScopeMismatch) {
				t.Fatalf("目录换actor: %v", err)
			}
			_, err := rls.InSubjectScopeTx(tx.Statement.Context, tx, subjectS, 8, func(*gorm.DB) (int, error) { t.Fatal("目录后换actor进入主体"); return 0, nil })
			if !errors.Is(err, rls.ErrSubjectScopeMismatch) {
				t.Fatal(err)
			}
			_, err = rls.InSubjectScopeTx(tx.Statement.Context, tx, subjectS, 7, func(subject *gorm.DB) (int, error) {
				if err := rls.ScopeGovernanceDirectoryTx(subject, 8); !errors.Is(err, rls.ErrSubjectScopeMismatch) {
					t.Fatalf("主体后目录换actor: %v", err)
				}
				if err := rls.ScopeGovernanceDirectoryTx(subject, 7); err != nil {
					return 0, err
				}
				return 1, nil
			})
			if err != nil {
				return 0, err
			}
			if rollback {
				return 0, failure
			}
			return 1, nil
		})
		if rollback {
			if !errors.Is(err, failure) {
				t.Fatal(err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		if err := rls.ScopeGovernanceDirectoryTx(completed, 7); !errors.Is(err, txctx.ErrTxClosed) {
			t.Fatalf("目录闭槽: %v", err)
		}
		if s, a, _ := scopeValues(t, db); s != "" || a != "" {
			t.Fatalf("目录GUC泄漏: %s %s", s, a)
		}
		var governance string
		if err := db.Raw("SELECT coalesce(current_setting('app.subject_governance',true),'')").Scan(&governance).Error; err != nil {
			t.Fatal(err)
		}
		if governance != "" {
			t.Fatal("目录治理GUC泄漏")
		}
	}
}

func TestSubjectPGMismatchedContextDoesNotPolluteGUC(t *testing.T) {
	a, b := subjectPG(t), subjectPG(t)
	_, err := rls.InSubjectScopeTx(context.Background(), a, subjectS, 7, func(ta *gorm.DB) (int, error) {
		if err := rls.ScopeSiteTx(ta, siteA); err != nil {
			return 0, err
		}
		_, err := rls.InSubjectScopeTx(context.Background(), b, subjectT, 8, func(tb *gorm.DB) (int, error) {
			if err := rls.ScopeSiteTx(tb, siteB); err != nil {
				return 0, err
			}
			for name, run := range map[string]func() error{
				"site":       func() error { return rls.ScopeSiteTx(ta.WithContext(tb.Statement.Context), siteB) },
				"governance": func() error { return rls.ScopeGovernanceTx(ta.WithContext(tb.Statement.Context)) },
				"directory":  func() error { return rls.ScopeGovernanceDirectoryTx(ta.WithContext(tb.Statement.Context), 8) },
			} {
				if err := run(); !errors.Is(err, txctx.ErrTxMismatch) {
					t.Fatalf("%s未拒绝错配: %v", name, err)
				}
			}
			for _, row := range []struct {
				tx                   *gorm.DB
				subject, actor, site string
			}{{ta, subjectS, "7", siteA}, {tb, subjectT, "8", siteB}} {
				s, a, site := scopeValues(t, row.tx)
				if s != row.subject || a != row.actor || site != row.site {
					t.Fatalf("GUC被污染: %s %s %s", s, a, site)
				}
				var governance string
				if err := row.tx.Raw("SELECT coalesce(current_setting('app.subject_governance',true),'')").Scan(&governance).Error; err != nil {
					return 0, err
				}
				if governance != "" {
					t.Fatalf("治理GUC被污染: %s", governance)
				}
			}
			return 1, nil
		})
		return 1, err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSubjectPGNewDBDerivedKeepsOwner(t *testing.T) {
	db := subjectPG(t)
	for _, prepare := range []bool{false, true} {
		for _, rollback := range []bool{false, true} {
			t.Run(map[bool]string{false: "plain/", true: "prepared/"}[prepare]+map[bool]string{false: "commit", true: "rollback"}[rollback], func(t *testing.T) {
				count := 0
				failure := errors.New("回滚")
				var derived *gorm.DB
				got, err := rls.InSubjectScopeTx(context.Background(), db, subjectS, 7, func(tx *gorm.DB) (int, error) {
					derived = tx.WithContext(context.Background()).Session(&gorm.Session{NewDB: true, PrepareStmt: prepare}).Model(&struct{ ID int }{})
					_, err := database.WithTx(context.Background(), derived, func(inner *gorm.DB) (int, error) {
						if !task.AfterCommit(inner.Statement.Context, func() { count++ }) {
							t.Fatal("登记失败")
						}
						if err := rls.ScopeSiteTx(inner, siteA); err != nil {
							return 0, err
						}
						s, a, site := scopeValues(t, inner)
						if s != subjectS || a != "7" || site != siteA {
							t.Fatalf("派生GUC=%s/%s/%s", s, a, site)
						}
						called := false
						_, err := rls.InSubjectScopeTx(context.Background(), derived, subjectT, 8, func(*gorm.DB) (int, error) { called = true; return 42, nil })
						if called || !errors.Is(err, rls.ErrSubjectScopeMismatch) {
							t.Fatalf("派生更换主体执行=%v 错误=%v", called, err)
						}
						return 1, nil
					})
					if err != nil {
						return 0, err
					}
					if count != 0 {
						t.Fatal("内层提前执行回调")
					}
					if err := database.EnsureActiveTx(tx.Statement.Context); err != nil {
						return 0, err
					}
					if rollback {
						return 42, failure
					}
					return 1, nil
				})
				want := 1
				if rollback {
					want = 0
					if got != 0 || !errors.Is(err, failure) {
						t.Fatalf("回滚结果=%d 错误=%v", got, err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				if count != want {
					t.Fatalf("提交回调次数=%d 期望=%d", count, want)
				}
				called := false
				_, err = database.WithTx(context.Background(), derived, func(*gorm.DB) (int, error) { called = true; return 1, nil })
				if called || !errors.Is(err, txctx.ErrTxClosed) {
					t.Fatalf("闭槽执行=%v 错误=%v", called, err)
				}
			})
		}
	}
}

func TestSubjectPGWrappedPoolSupportsPreparedStatement(t *testing.T) {
	db := subjectPG(t)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := pool.PrepareContext(context.Background(), "SELECT 17")
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	_, err = database.WithTx(context.Background(), db, func(tx *gorm.DB) (int, error) {
		wrapped, ok := tx.Statement.ConnPool.(gorm.Tx)
		if !ok {
			t.Fatal("包装连接不满足gorm.Tx")
		}
		scoped := wrapped.StmtContext(tx.Statement.Context, stmt)
		defer scoped.Close()
		var value int
		if err := scoped.QueryRowContext(tx.Statement.Context).Scan(&value); err != nil {
			return 0, err
		}
		if value != 17 {
			t.Fatalf("预编译结果=%d", value)
		}
		prepared := tx.Session(&gorm.Session{PrepareStmt: true})
		derivedPool, err := prepared.DB()
		if err != nil || derivedPool != pool {
			t.Fatalf("派生DB()未保留基础池: got=%p want=%p err=%v", derivedPool, pool, err)
		}
		if err := prepared.Raw("SELECT 19").Scan(&value).Error; err != nil {
			return 0, err
		}
		if value != 19 {
			t.Fatalf("GORM预编译结果=%d", value)
		}
		return value, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
