package adminservice

import (
	"context"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	"go_wp/pkg/facing"
)

// TestUpdateAdminPasswordRejectsMismatchBeforeDB 钉住「两次新密码不一致」在进库前被拒：
// 该分支不读库，零 Service 即可验证，避免把纯校验错误拖成 500。
func TestUpdateAdminPasswordRejectsMismatchBeforeDB(t *testing.T) {
	s := &Service{}
	err := s.UpdateAdminPassword(context.Background(), 1, &admindto.AdminPasswordUpdateReq{
		OldPassword:     "old123",
		NewPassword:     "new123",
		ConfirmPassword: "new456",
	})
	fact, ok := facing.FactOf(err)
	if !ok || fact.Key != adminenums.ErrPasswordMismatch {
		t.Fatalf("不一致应返回 %s，实际 %v", adminenums.ErrPasswordMismatch, err)
	}
}
