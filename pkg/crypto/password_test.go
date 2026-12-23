package crypto

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHashAndComparePasswordContext(t *testing.T) {
	ctx := context.Background()
	hashed, err := HashPasswordContext(ctx, "SecretPass123!", bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("HashPasswordContext failed: %v", err)
	}
	if err := ComparePasswordContext(ctx, hashed, []byte("SecretPass123!")); err != nil {
		t.Fatalf("ComparePasswordContext valid failed: %v", err)
	}
	if err := ComparePasswordContext(ctx, hashed, []byte("WrongPass")); !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		t.Fatalf("expected ErrMismatchedHashAndPassword, got %v", err)
	}
}

func TestBcryptSemaphoreRespectsContextCancel(t *testing.T) {
	sem := bcryptSemaphore()
	capN := cap(sem)
	for i := 0; i < capN; i++ {
		sem <- struct{}{}
	}
	defer func() {
		for i := 0; i < capN; i++ {
			<-sem
		}
	}()

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := HashPasswordContext(canceled, "abc12345", bcrypt.DefaultCost); !errors.Is(err, context.Canceled) {
		t.Fatalf("期望已取消 ctx 快速返回 context.Canceled，实际 %v", err)
	}
}
