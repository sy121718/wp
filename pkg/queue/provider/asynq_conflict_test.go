package queueprovider

import (
	"errors"
	"fmt"
	"github.com/hibiken/asynq"
	"testing"
)

func TestAsynqTaskIDConflictKeepsProviderError(t *testing.T) {
	original := fmt.Errorf("enqueue: %w", asynq.ErrTaskIDConflict)
	got := normalizeAsynqEnqueueError(original)
	if !errors.Is(got, ErrTaskAlreadyExists) || !errors.Is(got, original) || !errors.Is(got, asynq.ErrTaskIDConflict) {
		t.Fatalf("确定冲突未保留来源: %v", got)
	}
	for _, err := range []error{nil, errors.New("network timeout"), asynq.ErrDuplicateTask} {
		if got := normalizeAsynqEnqueueError(err); got != err || errors.Is(got, ErrTaskAlreadyExists) {
			t.Fatalf("错误被误判为已派发: %v", got)
		}
	}
}
