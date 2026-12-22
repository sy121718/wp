package pageservice

import (
	"context"
	"errors"
	"testing"

	pagemodel "go_wp/internal/module/page/model"
	pubcontract "go_wp/internal/module/publication/contract"
)

type pub004StubRoutes struct {
	pubcontract.PublicationService
	abortCalls int
	abortedIDs []string
}

func (s *pub004StubRoutes) AbortPublishReceipt(_ context.Context, receiptID string) error {
	s.abortCalls++
	s.abortedIDs = append(s.abortedIDs, receiptID)
	return nil
}

// TestPUB004SettleUpdateURLInputMovedKeepsPendingAndNotifies 验证改址在访问面切换后遇 ErrInputMoved 时，
// settleUpdateURLFailure 不会调用 AbortPublishReceipt 终结回执，并向 convergeWake 发送待办收敛唤醒信号。
func TestPUB004SettleUpdateURLInputMovedKeepsPendingAndNotifies(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	t.Setenv("GO_WP_ACTIVE_ROOT", t.TempDir())

	routes := &pub004StubRoutes{}
	svc := NewService(nil, nil, routes, nil, nil, nil, nil, nil)
	page := &pagemodel.PageEntity{
		ID:           "11111111-1111-1111-1111-111111111111",
		ProjectID:    "22222222-2222-2222-2222-222222222222",
		SiteID:       "33333333-3333-3333-3333-333333333333",
		InputVersion: 1,
	}

	gotErr := svc.settleUpdateURLFailure(context.Background(), page, "zh-CN", "/new-path", "42", false, ErrInputMoved)
	if !errors.Is(gotErr, ErrInputMoved) {
		t.Fatalf("期望返回 ErrInputMoved，实际 %v", gotErr)
	}
	if routes.abortCalls != 0 {
		t.Fatalf("访问面切换后遇 ErrInputMoved 不得终结回执，但调用了 AbortPublishReceipt %d 次: %v", routes.abortCalls, routes.abortedIDs)
	}
	select {
	case <-svc.convergeWake:
	default:
		t.Fatalf("访问面切换后遇 ErrInputMoved 必须调用 NotifyPendingReceipt 唤醒待办收敛")
	}
}
