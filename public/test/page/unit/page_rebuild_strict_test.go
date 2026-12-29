package unit

import (
	"context"
	"strings"
	"testing"
)

func TestRebuildStaleStrictReportsMissingPage(t *testing.T) {
	_, svc, _, _ := newPageService(t)
	ctx := context.Background()
	missing := "99999999-9999-9999-9999-999999999999"

	err := svc.RebuildStaleStrict(ctx, []string{missing})
	if err == nil {
		t.Fatal("严格模式下不存在的页面必须返回错误（否则调用方会把「什么都没重建」当成成功）")
	}
	if !strings.Contains(err.Error(), missing) {
		t.Fatalf("错误必须带上页面 ID 便于定位，实际 %v", err)
	}
}

func TestRebuildStaleWithoutQueueReportsMissingPage(t *testing.T) {
	_, svc, _, _ := newPageService(t)
	ctx := context.Background()
	missing := "99999999-9999-9999-9999-999999999998"

	if err := svc.RebuildStale(ctx, []string{missing}); err == nil {
		t.Fatal("无队列时同步执行也必须报告页面不存在")
	}
}

func TestRebuildStaleEmptyInputIsNoop(t *testing.T) {
	_, svc, _, _ := newPageService(t)
	ctx := context.Background()
	if err := svc.RebuildStale(ctx, nil); err != nil {
		t.Fatalf("自动重建空列表应无操作，实际 %v", err)
	}
	if err := svc.RebuildStaleStrict(ctx, nil); err != nil {
		t.Fatalf("空列表严格模式应无操作，实际 %v", err)
	}
}
