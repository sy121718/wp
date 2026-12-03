package clock

import (
	"context"
	"testing"
	"time"
)

func TestClockFallbackFixedAndFakeAdvance(t *testing.T) {
	if Now(context.Background()).IsZero() {
		t.Fatal("默认未注入时 Now 不应返回零值")
	}

	base := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	fixedCtx := WithFixed(context.Background(), base)
	if !Now(fixedCtx).Equal(base) {
		t.Fatalf("WithFixed 时刻不符: got=%v want=%v", Now(fixedCtx), base)
	}

	fake := NewFake(base)
	ctx := fake.With(context.Background())
	expireAt := base.Add(30 * time.Minute)
	if IsPast(ctx, expireAt) {
		t.Fatal("推进前不应判定已过期")
	}

	fake.Advance(31 * time.Minute)
	if !IsPast(ctx, expireAt) {
		t.Fatal("推进 31 分钟后应判定已过期")
	}
	if Since(ctx, base) != 31*time.Minute {
		t.Fatalf("Since 计算错误: got=%v", Since(ctx, base))
	}
}
