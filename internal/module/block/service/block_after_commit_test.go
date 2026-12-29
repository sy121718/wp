package blockservice

import (
	"context"
	"testing"

	"go_wp/pkg/task"
)

type blockTranslationRecorder struct{ calls int }

func (r *blockTranslationRecorder) EnqueueAuto(context.Context, string, string, string) { r.calls++ }

func TestBlockTranslationWaitsForBodyAssociation(t *testing.T) {
	spy := &blockTranslationRecorder{}
	svc := &Service{enqueuer: spy}
	for _, commit := range []bool{false, true} {
		ctx, hook, _ := task.EnterTxScope(t.Context())
		svc.enqueueAutoL10n(ctx, "project", "block")
		if spy.calls != 0 {
			t.Fatal("关联未提交时不应派发预译")
		}
		if commit {
			hook.RunCommitted(nil)
		} else {
			hook.Discard()
		}
	}
	if spy.calls != 1 {
		t.Fatalf("仅已提交的关联应派发任务，实际 %d 次", spy.calls)
	}
}
