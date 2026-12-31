package rls

import (
	"context"
	"errors"
	"testing"

	"go_wp/pkg/database/txctx"
	"gorm.io/gorm"
)

func TestSubjectArguments(t *testing.T) {
	for _, id := range []string{"", "invalid", "00000000-0000-0000-0000-000000000000"} {
		if _, err := InSubjectScopeTx[int](nil, nil, id, 1, nil); !errors.Is(err, ErrInvalidSubjectID) {
			t.Fatalf("无效主体 %q: %v", id, err)
		}
	}
	if _, err := InSubjectScopeTx[int](nil, nil, pidA, 0, nil); !errors.Is(err, ErrInvalidActorID) {
		t.Fatal(err)
	}
	if _, err := InSubjectScopeTx[int](nil, nil, pidA, 1, nil); !errors.Is(err, ErrTxDBNil) {
		t.Fatal(err)
	}
	if _, err := InSubjectScopeTx[int](nil, &gorm.DB{}, pidA, 1, nil); !errors.Is(err, ErrTxFuncNil) {
		t.Fatal(err)
	}
	if err := ScopeSiteTx(nil, pidA); !errors.Is(err, ErrNotInTransaction) {
		t.Fatal(err)
	}
	if err := ScopeSiteTx(nil, "bad"); !errors.Is(err, ErrInvalidSiteID) {
		t.Fatal(err)
	}
}

func TestSubjectSetConfigFailureReturnsZero(t *testing.T) {
	resetScopeSQL()
	defer resetScopeSQL()
	db := newScopeDB(t)
	ctx := txctx.With(context.Background(), db, "")
	failure := errors.New("设置失败")
	setScopeExecErr(failure)
	got, err := InSubjectScopeTx(ctx, db, pidA, 1, func(*gorm.DB) (int, error) { t.Fatal("设置失败后执行回调"); return 1, nil })
	if got != 0 || !errors.Is(err, failure) {
		t.Fatalf("got=%d err=%v", got, err)
	}
	if _, _, _, ok := txctx.ActiveSubject(ctx); ok {
		t.Fatal("设置失败不得绑定主体")
	}
}

func TestSubjectGovernanceUsesBoundActor(t *testing.T) {
	resetScopeSQL()
	defer resetScopeSQL()
	db := newScopeDB(t)
	if err := ScopeGovernanceTx(nil); !errors.Is(err, ErrNotInTransaction) {
		t.Fatal(err)
	}
	ctx := txctx.With(context.Background(), db, "")
	if err := ScopeGovernanceTx(db.WithContext(ctx)); !errors.Is(err, ErrNotInTransaction) {
		t.Fatal(err)
	}
	if !txctx.BindSubject(ctx, pidA, 23) {
		t.Fatal("主体绑定失败")
	}
	if err := ScopeGovernanceTx(db.WithContext(ctx)); err != nil {
		t.Fatal(err)
	}
	calls := scopeSQLCalls()
	if len(calls) != 1 || calls[0].Query != "SELECT set_config(?, ?, true)" || len(calls[0].Args) != 2 || calls[0].Args[0] != GovernanceSettingKey || calls[0].Args[1] != "23" {
		t.Fatalf("治理参数: %+v", calls)
	}
	txctx.Close(ctx)
	if err := ScopeGovernanceTx(db.WithContext(ctx)); !errors.Is(err, txctx.ErrTxClosed) {
		t.Fatal(err)
	}
}

func TestSubjectMismatchedContextRejectsBeforeSQL(t *testing.T) {
	resetScopeSQL()
	defer resetScopeSQL()
	a, b := newScopeDB(t), newScopeDB(t)
	ca, cb := txctx.With(context.Background(), a, ""), txctx.With(context.Background(), b, "")
	if !txctx.BindSubject(ca, pidA, 7) || !txctx.BindSubject(cb, pidB, 8) {
		t.Fatal("绑定失败")
	}
	if err := ScopeSiteTx(a.WithContext(ca), pidA); err != nil {
		t.Fatal(err)
	}
	resetScopeSQL()
	for name, run := range map[string]func() error{
		"site":       func() error { return ScopeSiteTx(a.WithContext(cb), pidB) },
		"governance": func() error { return ScopeGovernanceTx(a.WithContext(cb)) },
		"directory":  func() error { return ScopeGovernanceDirectoryTx(a.WithContext(cb), 8) },
	} {
		t.Run(name, func(t *testing.T) {
			if err := run(); !errors.Is(err, txctx.ErrTxMismatch) {
				t.Fatalf("事务错配未拒绝: %v", err)
			}
			if calls := scopeSQLCalls(); len(calls) != 0 {
				t.Fatalf("拒绝前执行SQL: %+v", calls)
			}
		})
	}
	_, aa, sa, _ := txctx.ActiveSubject(ca)
	_, ab, sb, _ := txctx.ActiveSubject(cb)
	if aa != 7 || ab != 8 || sa != pidA || sb != "" {
		t.Fatalf("槽被污染: A=%d/%s B=%d/%s", aa, sa, ab, sb)
	}
}

func TestSubjectProjectNestedFailureReturnsZero(t *testing.T) {
	for _, project := range []string{"", pidA} {
		t.Run(project, func(t *testing.T) {
			resetScopeSQL()
			defer resetScopeSQL()
			db := newScopeDB(t)
			ctx := txctx.With(context.Background(), db, project)
			failure := errors.New("嵌套失败")
			got, err := InProjectScopeTx(ctx, db, pidA, func(*gorm.DB) (int, error) { return 42, failure })
			if got != 0 || !errors.Is(err, failure) {
				t.Fatalf("结果=%d 错误=%v", got, err)
			}
		})
	}
}

func TestSubjectNewDBDerivedCannotReplaceBinding(t *testing.T) {
	resetScopeSQL()
	defer resetScopeSQL()
	db := newScopeDB(t)
	ctx := txctx.With(context.Background(), db, "")
	if !txctx.BindSubject(ctx, pidA, 7) {
		t.Fatal("主体绑定失败")
	}
	derived := db.WithContext(context.Background()).Session(&gorm.Session{NewDB: true}).Model(&struct{ ID int }{})
	called := false
	_, err := InProjectScopeTx(context.Background(), derived, pidA, func(inner *gorm.DB) (int, error) {
		return InSubjectScopeTx(inner.Statement.Context, inner, pidB, 8, func(*gorm.DB) (int, error) { called = true; return 42, nil })
	})
	if called || !errors.Is(err, ErrSubjectScopeMismatch) {
		t.Fatalf("更换主体执行=%v 错误=%v", called, err)
	}
	subject, actor, _, _ := txctx.ActiveSubject(ctx)
	if subject != pidA || actor != 7 {
		t.Fatalf("原槽被覆盖: %s %d", subject, actor)
	}
}
