package aiservice

import (
	"errors"
	"fmt"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/facing"
	"testing"
)

func TestSessionReplyErrorRoundTrip(t *testing.T) {
	if callErrorKey(ErrContextLengthExceeded) != aienums.ErrContextLimit {
		t.Fatal("上游上下文超限不能丢失错误身份")
	}
	for _, key := range []string{aienums.ErrOutputLimit, aienums.ErrContextLimit, aienums.ErrSearchDown, aienums.ErrPDFParser, aienums.ErrPDFText, aienums.ErrInvalidParam} {
		saved := callErrorKey(fmt.Errorf("private: %w", aienums.Err(key)))
		for _, raw := range []string{saved, key + "|private"} {
			got := eventMetaForReader(aimodel.JSONMap{eventMetaReplyError: raw})
			if saved != key || got[eventMetaReplyError] != key {
				t.Errorf("声明 %q，写入 %q，回读 %v", key, saved, got)
			}
		}
	}
	for _, raw := range []string{"untrusted", "ErrUndeclared", "ai.err.raw", "private|secret", "aiPDFText: secret"} {
		if got := stableReplyErrorKey(raw); got != aienums.ErrInternal {
			t.Errorf("不应公开存量文本 %q", got)
		}
		for _, cause := range []error{errors.New(raw), facing.New(raw)} {
			if got := callErrorKey(cause); got != aienums.ErrInternal {
				t.Errorf("不应存储任意原文 %q", got)
			}
		}
	}
}
