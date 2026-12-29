package feature

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
)

func TestWarehouseAndPurchaseSettingsIsolation(t *testing.T) {
	f := newPurchaseFixture(t)
	if f == nil {
		return
	}
	ctx, pid := t.Context(), f.projectID
	stock, err := f.inventory.GetInventorySettings(ctx, pid)
	if err != nil || !stock.RequireShipVoucher || !stock.AlertEnabled {
		t.Fatalf("缺失仓库默认值 %v %v", stock, err)
	}
	purchase, err := f.purchase.GetPurchaseSettings(ctx, pid)
	if err != nil || !purchase.RequireReceiptVoucher || purchase.MatchTolerancePct != 5 {
		t.Fatalf("缺失采购默认值 %v %v", purchase, err)
	}
	stock.AlertEnabled, stock.RequireShipVoucher, stock.FallbackThreshold = false, false, 0
	purchase.MatchTolerancePct, purchase.DueAlertDays, purchase.RequireReceiptVoucher = 0, 0, false
	if err = f.inventory.SaveInventorySettings(ctx, pid, stock, "1", "仓库"); err != nil {
		t.Fatal(err)
	}
	if err = f.purchase.SavePurchaseSettings(ctx, pid, purchase, "2", "采购"); err != nil {
		t.Fatal(err)
	}
	nextStock, nextPurchase := *stock, *purchase
	nextStock.RequireShipVoucher = true
	nextPurchase.RequireReceiptVoucher = true
	if err = f.inventory.SaveInventorySettings(ctx, pid, &nextStock, "1", "失败\x00"); err == nil {
		t.Fatal("仓库审计写失败却返回成功")
	}
	if err = f.purchase.SavePurchaseSettings(ctx, pid, &nextPurchase, "2", "失败\x00"); err == nil {
		t.Fatal("采购审计写失败却返回成功")
	}
	invalid := *purchase
	invalid.AllocMethod = "invalid"
	if err = f.purchase.SavePurchaseSettings(ctx, pid, &invalid, "2", "采购"); err == nil {
		t.Fatal("不应接受未知分配方式")
	}
	fresh := projectservice.NewService(f.db)
	for ns, want := range map[string]any{"inventory": stock, "purchase": purchase} {
		raw, err := fresh.GetModuleSettings(ctx, pid, ns)
		if err != nil {
			t.Fatal(err)
		}
		expected, err := jsonx.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		if err := raw.Format(jsonx.ReorderRawObjects(true)); err != nil {
			t.Fatal(err)
		}
		data := jsonx.RawMessage(expected)
		if err := data.Format(jsonx.ReorderRawObjects(true)); err != nil {
			t.Fatal(err)
		}
		if string(raw) != string(data) {
			t.Fatalf("模块 %s 在审计失败后未回滚 %s %s", ns, raw, data)
		}
	}

	// 只在临时库事务内创建受限角色，随外层回滚一并撤销。
	rollback := errors.New("回滚受限角色与配置")
	err = rls.InProjectScope(ctx, f.db, pid, func(tx *gorm.DB) error {
		role := "settings_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		for _, q := range []string{"CREATE ROLE " + role + " NOLOGIN NOSUPERUSER NOBYPASSRLS", "GRANT USAGE ON SCHEMA public TO " + role, "GRANT SELECT,UPDATE ON projects TO " + role, "GRANT SELECT,INSERT ON setting_audit_logs TO " + role, "SET LOCAL ROLE " + role} {
			if e := tx.Exec(q).Error; e != nil {
				return e
			}
		}
		var active bool
		if e := tx.Raw("SELECT row_security_active('setting_audit_logs')").Scan(&active).Error; e != nil {
			return e
		}
		if !active {
			return errors.New("审计表未启用行级安全")
		}
		txCtx := tx.Statement.Context
		if e := f.inventory.SaveInventorySettings(txCtx, pid, &nextStock, "3", "仓库"); e != nil {
			return e
		}
		if e := f.purchase.SavePurchaseSettings(txCtx, pid, &nextPurchase, "4", "采购"); e != nil {
			return e
		}
		var count int64
		if e := tx.Table("setting_audit_logs").Where("project_id=? AND module IN ?", pid, []string{"inventory", "purchase"}).Count(&count).Error; e != nil {
			return e
		}
		if count != 4 {
			return errors.New("审计记录未按工程同步写入")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("非特权写入失败 %v", err)
	}
	if got, err := f.purchase.GetPurchaseSettings(ctx, pid); err != nil || *got != *purchase {
		t.Fatalf("采购配置未回滚 %v %v", got, err)
	}
	if got, err := f.inventory.GetInventorySettings(ctx, pid); err != nil || *got != *stock {
		t.Fatalf("仓库配置未回滚 %v %v", got, err)
	}
}
