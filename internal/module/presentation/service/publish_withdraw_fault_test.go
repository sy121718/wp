package presentationservice

import (
	"context"
	"errors"
	"testing"

	pubcontract "go_wp/internal/module/publication/contract"
)

type faultWithdrawRoutes struct {
	pubcontract.PublicationService
	completed int
}

func (f *faultWithdrawRoutes) CompletePublishReceipt(context.Context, string) error {
	f.completed++
	return nil
}

func TestExecuteWithdrawReceiptFailsClosedOnReceiptLoadError(t *testing.T) {
	routes := &faultWithdrawRoutes{}
	svc := &PublishTargetService{routes: routes}
	item := pubcontract.PendingReceiptResp{
		ID:                "99",
		SourceType:        pubcontract.ReceiptSourceProject,
		Action:            pubcontract.ReceiptActionWithdrawTarget,
		ProjectID:         "not-a-uuid",
		SiteID:            "11111111-1111-1111-1111-111111111111",
		BusinessCommitted: false,
	}
	err := svc.executeWithdrawReceipt(context.Background(), item)
	if err == nil {
		t.Fatalf("读取撤回回执失败时必须 fail-closed 返回错误")
	}
	if routes.completed != 0 {
		t.Fatalf("读取撤回回执失败时绝不能调用 CompletePublishReceipt 虚假结案，实际 %d", routes.completed)
	}
}

func TestExecuteWithdrawReceiptFailsClosedWhenMissingProjectOrSite(t *testing.T) {
	routes := &faultWithdrawRoutes{}
	svc := &PublishTargetService{routes: routes}
	err := svc.executeWithdrawReceipt(context.Background(), pubcontract.PendingReceiptResp{
		ID:         "100",
		SourceType: pubcontract.ReceiptSourceProject,
		Action:     pubcontract.ReceiptActionWithdrawTarget,
	})
	if err == nil || errors.Is(err, context.Canceled) {
		t.Fatalf("缺少 projectId/siteId 必须返回错误，实际 %v", err)
	}
	if routes.completed != 0 {
		t.Fatalf("不应虚假结案")
	}
}
