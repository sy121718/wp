package database

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

func TestIsUniqueViolation(t *testing.T) {
	if IsUniqueViolation(nil) {
		t.Fatal("nil should be false")
	}
	if !IsUniqueViolation(gorm.ErrDuplicatedKey) {
		t.Fatal("gorm.ErrDuplicatedKey should match")
	}
	if !IsUniqueViolation(fmt.Errorf("wrap: %w", gorm.ErrDuplicatedKey)) {
		t.Fatal("wrapped gorm.ErrDuplicatedKey should match")
	}
	if !IsUniqueViolation(&pgconn.PgError{Code: "23505", Message: "dup"}) {
		t.Fatal("pgconn.PgError 23505 should match")
	}
	if IsUniqueViolation(&pgconn.PgError{Code: "23503", Message: "fk"}) {
		t.Fatal("pgconn.PgError 23503 should not match unique violation")
	}
	if !IsUniqueViolation(errors.New("ERROR: duplicate key value (SQLSTATE 23505)")) {
		t.Fatal("23505 should match")
	}
	if IsUniqueViolation(errors.New("other error")) {
		t.Fatal("unrelated error should be false")
	}
}
