package cartservice

import (
	cartdto "go_wp/internal/module/cart/dto"
	cartmodel "go_wp/internal/module/cart/model"
	"testing"
	"time"
)

func TestAbandonedRecoveryActions(t *testing.T) {
	now := time.Now()
	settings := &cartdto.CartSettingsResp{RecoveryEnabled: true, RecoveryEmailEnabled: true, RecoveryCouponEnabled: true}
	snap := &cartmodel.SnapshotEntity{Status: "active", Email: "buyer@example.invalid"}
	check := func(coupon, email, send bool) {
		t.Helper()
		var row cartdto.AbandonedCartRow
		recoveryActions(&row, snap, settings)
		if row.CanCreateCoupon != coupon || row.EmailRecoveryEnabled != email || row.CanSendEmail != send {
			t.Fatalf("召回资格错误 %+v", row)
		}
	}
	check(true, true, true)
	snap.Email = " "
	check(true, true, false)
	snap.Email = "buyer@example.invalid"
	snap.RecoveryEmailSentAt = &now
	snap.RecoveryCouponCode = "RECOVER"
	check(false, true, false)
	snap.RecoveryEmailSentAt = nil
	snap.RecoveryCouponCode = ""
	settings.RecoveryEmailEnabled = false
	check(true, false, false)
	settings.RecoveryEmailEnabled = true
	settings.RecoveryCouponEnabled = false
	check(false, true, true)
	settings.RecoveryCouponEnabled = true
	settings.RecoveryEnabled = false
	check(false, false, false)
	settings.RecoveryEnabled = true
	snap.Status = "converted"
	check(false, false, false)
}
