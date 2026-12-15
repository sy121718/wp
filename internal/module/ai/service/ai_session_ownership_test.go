package aiservice_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	aiservice "go_wp/internal/module/ai/service"
)

func TestEnsureSessionRejectsDifferentUserAndRace(t *testing.T) {
	sessSvc, _ := newSessionChatService(t)
	ctx := context.Background()

	ownerSess, err := sessSvc.EnsureSession(ctx, "sess-own-1", "openai", "gpt-4o-mini", "Owner Session", 101)
	if err != nil {
		t.Fatalf("create owner session failed: %v", err)
	}
	if ownerSess.CreateBy != 101 {
		t.Fatalf("expected CreateBy=101, got %d", ownerSess.CreateBy)
	}

	if _, err := sessSvc.EnsureSession(ctx, "sess-own-1", "openai", "gpt-4o-mini", "Hijack", 202); !errors.Is(err, aiservice.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound for non-owner user, got %v", err)
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	var okCount, errNotFoundCount atomic.Int32
	for _, uid := range []int64{101, 202} {
		userID := uid
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, rerr := sessSvc.EnsureSession(ctx, "sess-race-1", "openai", "gpt-4o-mini", "Race", userID)
			if rerr == nil {
				okCount.Add(1)
			} else if errors.Is(rerr, aiservice.ErrSessionNotFound) {
				errNotFoundCount.Add(1)
			} else {
				t.Errorf("unexpected error for user %d: %v", userID, rerr)
			}
		}()
	}
	close(start)
	wg.Wait()

	if okCount.Load() != 1 || errNotFoundCount.Load() != 1 {
		t.Fatalf("expected 1 owner success and 1 ErrSessionNotFound under race, got ok=%d notFound=%d", okCount.Load(), errNotFoundCount.Load())
	}
}
