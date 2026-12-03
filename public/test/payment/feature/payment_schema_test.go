package feature

import (
	"testing"

	"go_wp/pkg/rls"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

func TestPaymentSchemaRejectsCrossProjectChannelAndLogEdits(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	const projectA = "c439966c-dd64-432d-aaad-c73108f7d2c0"
	const projectB = "3c63ab94-26fb-432a-ab02-09f16f323abd"
	support.SeedProjectRow(t, db, projectA, "支付工程 A")
	support.SeedProjectRow(t, db, projectB, "支付工程 B")

	var channelID string
	if err := rls.InProjectScope(t.Context(), db, projectA, func(tx *gorm.DB) error {
		return tx.Raw(`INSERT INTO payment_channels (project_id, code, driver, title)
			VALUES (?, 'bacs', 'bacs', 'Bank transfer') RETURNING id`, projectA).Scan(&channelID).Error
	}); err != nil {
		t.Fatal(err)
	}
	if err := rls.InProjectScope(t.Context(), db, projectB, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO payment_transactions
			(project_id, order_id, order_no, channel_id, channel_code, driver, kind, status, currency, amount_minor, idempotency_key)
			VALUES (?, 1, 'TEST-1', ?, 'bacs', 'bacs', 'charge', 'pending', 'USD', 100, 'charge-test')`, projectB, channelID).Error
	}); err == nil {
		t.Fatal("跨工程支付流水引用了其他工程的通道")
	}

	var logID string
	if err := rls.InProjectScope(t.Context(), db, projectA, func(tx *gorm.DB) error {
		return tx.Raw(`INSERT INTO payment_webhook_logs (project_id, channel_id, direction, verified)
			VALUES (?, ?, 'webhook', false) RETURNING id`, projectA, channelID).Scan(&logID).Error
	}); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"UPDATE payment_webhook_logs SET verified = true WHERE id = ?",
		"DELETE FROM payment_webhook_logs WHERE id = ?",
	} {
		if err := rls.InProjectScope(t.Context(), db, projectA, func(tx *gorm.DB) error {
			return tx.Exec(stmt, logID).Error
		}); err == nil {
			t.Fatalf("只追加日志允许写入 %q", stmt)
		}
	}
}
