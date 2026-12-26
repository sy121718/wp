package feature

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	imbotmodel "go_wp/internal/module/imbot/model"
	"go_wp/pkg/pagination"
	"go_wp/public/test/support"
)

func TestWave5C_DeliveryLogsRLSIsolationPG(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projA := uuid.NewString()
	projB := uuid.NewString()
	now := time.Now().UTC()
	for _, p := range []struct{ id, name string }{{projA, "im-a"}, {projB, "im-b"}} {
		if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, ?, '{}'::jsonb, ?, ?)`, p.id, p.name, now, now).Error; err != nil {
			t.Fatalf("seed project: %v", err)
		}
	}
	botID := uuid.NewString()
	if err := db.Create(&imbotmodel.BotEntity{
		ID: botID, Name: "RLS Bot", Platform: "feishu", AppID: "cli_rls", Status: 1, CreatedAt: now, UpdatedAt: now,
	}).Error; err != nil {
		t.Fatalf("seed bot: %v", err)
	}
	m := imbotmodel.NewDeliveryLogModel(db)
	if err := m.Create(ctx, &imbotmodel.DeliveryLogEntity{ProjectID: &projA, BotID: botID, BizType: "report", TargetType: "chat", TargetID: "a", Status: "ok", CreatedAt: now}); err != nil {
		t.Fatalf("create A: %v", err)
	}
	if err := m.Create(ctx, &imbotmodel.DeliveryLogEntity{ProjectID: &projB, BotID: botID, BizType: "report", TargetType: "chat", TargetID: "b", Status: "ok", CreatedAt: now}); err != nil {
		t.Fatalf("create B: %v", err)
	}
	if err := m.Create(ctx, &imbotmodel.DeliveryLogEntity{ProjectID: nil, BotID: botID, BizType: "test", TargetType: "user", TargetID: "null", Status: "ok", CreatedAt: now}); err != nil {
		t.Fatalf("create NULL: %v", err)
	}

	rowsA, totalA, err := m.ListPage(ctx, projA, pagination.ByPage(999, 20))
	if err != nil || totalA != 1 || len(rowsA) != 1 || rowsA[0].TargetID != "a" {
		t.Fatalf("BUG-495 工程 A 应仅看到自身日志，实际 total=%d rows=%+v err=%v", totalA, rowsA, err)
	}
	rowsNull, totalNull, err := m.ListPage(ctx, "", pagination.ByPage(999, 20))
	if err != nil || totalNull != 1 || len(rowsNull) != 1 || rowsNull[0].TargetID != "null" {
		t.Fatalf("BUG-495 空工程应仅看到 NULL 平台日志，实际 total=%d rows=%+v err=%v", totalNull, rowsNull, err)
	}
}
