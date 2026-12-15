package database

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"
)

func TestWithTxNestedReusesActiveOuterTx(t *testing.T) {
	outerTx, err := gorm.Open(stubDialector{name: "mysql"}, &gorm.Config{
		ConnPool: failingTxPool{err: errors.New("outer stub")},
	})
	if err != nil {
		t.Fatalf("build outer stub failed: %v", err)
	}
	failingDB, err := gorm.Open(stubDialector{name: "mysql"}, &gorm.Config{
		ConnPool: failingTxPool{err: errors.New("nested WithTx must not open a second BeginTx")},
	})
	if err != nil {
		t.Fatalf("build failing stub failed: %v", err)
	}

	outerCtx := WithTxCtx(context.Background(), outerTx, "project-nested")
	var cbCtx context.Context
	var seenTx *gorm.DB

	got, err := WithTx(outerCtx, failingDB, func(tx *gorm.DB) (int, error) {
		seenTx = tx
		cbCtx = tx.Statement.Context
		return 42, nil
	})
	if err != nil {
		t.Fatalf("expected nested WithTx to reuse outer tx without error, got %v", err)
	}
	if got != 42 {
		t.Fatalf("expected result 42, got %d", got)
	}
	active, pid, inTx := ActiveTx(cbCtx)
	if !inTx || active != outerTx || pid != "project-nested" {
		t.Fatalf("expected callback context to carry outer tx, got inTx=%v pid=%q active=%p want=%p", inTx, pid, active, outerTx)
	}
	if seenTx == nil || seenTx == failingDB {
		t.Fatalf("expected callback tx derived from outerTx, got %p", seenTx)
	}
}
