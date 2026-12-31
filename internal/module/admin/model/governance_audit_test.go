package adminmodel

import (
	"context"
	"testing"

	"go_wp/pkg/database"
	"gorm.io/gorm"
)

func TestGovernanceInsertTxRejectsMissingTransaction(t *testing.T) {
	m := NewAuditLogModel(nil)
	if err := m.InsertTx(context.Background(), nil, &AuditLogEntity{}); err == nil {
		t.Fatal("接受nil事务")
	}
	fake := &gorm.DB{}
	ctx := database.WithTxCtx(context.Background(), fake, "")
	if err := m.InsertTx(ctx, fake, &AuditLogEntity{}); err == nil {
		t.Fatal("接受伪事务")
	}
	if _, err := m.GovernanceAdminTx(ctx, fake, 1); err == nil {
		t.Fatal("伪事务核验成功")
	}
}
