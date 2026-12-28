package feature

import (
	"context"
	productservice "go_wp/internal/module/product/service"
	json "go_wp/pkg/jsonx"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventoryservice "go_wp/internal/module/inventory/service"
	"go_wp/pkg/crypto"
	"go_wp/pkg/i18n"
	"go_wp/public/test/support"
)

const testCipherSecret = "inventory-test-secret"

func TestWarehouseTypeAndThirdPartyCredential(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	f.inventory = inventoryservice.NewService(f.db, f.projects, testCipherSecret, nil)
	f.inventory.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: f.products})
	f.products.Link(productservice.ProductLinkDeps{Inventory: f.inventory})

	sz := f.createWarehouse(t, "SZ", "苏州仓", true)
	if sz.Type != inventoryenums.WarehouseTypeSelf {
		t.Fatalf("默认类型应为 self，实际 %q", sz.Type)
	}
	if sz.ThirdParty != nil {
		t.Fatalf("自营仓不应带第三方对接配置：%+v", sz.ThirdParty)
	}

	third, err := f.inventory.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: f.projectID, Code: "NJ", Name: "南京三方仓",
		Type: inventoryenums.WarehouseTypeThirdParty,
		ThirdParty: &inventorydto.WarehouseThirdPartyReq{
			Provider: "菜鸟仓配", ExternalCode: "NJ-01", Address: "南京市江宁区 1 号",
			Contact: "王工 13800000000", AllowsShipping: true,
			APICredential: "sk-plain-do-not-store",
		},
	})
	if err != nil {
		t.Fatalf("建第三方仓失败: %v", err)
	}
	if third.Type != inventoryenums.WarehouseTypeThirdParty || third.ThirdParty == nil {
		t.Fatalf("第三方仓应带对接配置出参：%+v", third)
	}
	if third.ThirdParty.Provider != "菜鸟仓配" || third.ThirdParty.ExternalCode != "NJ-01" ||
		!third.ThirdParty.AllowsShipping {
		t.Fatalf("非敏感项未落库：%+v", third.ThirdParty)
	}

	var raw string
	if qerr := f.db.Raw("SELECT config::text FROM inventory_warehouses WHERE id = ?", third.ID).Scan(&raw).Error; qerr != nil {
		t.Fatalf("读 config 失败: %v", qerr)
	}
	if strings.Contains(raw, "sk-plain-do-not-store") {
		t.Fatalf("明文凭据不应落库，实际 config=%s", raw)
	}
	var cipherText string
	if qerr := f.db.Raw("SELECT config->>'apiKeyCipher' FROM inventory_warehouses WHERE id = ?", third.ID).Scan(&cipherText).Error; qerr != nil {
		t.Fatalf("读密文失败: %v", qerr)
	}
	if cipherText == "" {
		t.Fatalf("凭据应以密文形式存在 config 的 apiKeyCipher 键上：%s", raw)
	}
	plain, derr := crypto.Decrypt(cipherText, testCipherSecret)
	if derr != nil || plain != "sk-plain-do-not-store" {
		t.Fatalf("密文应能用注入的密钥还原：plain=%q err=%v", plain, derr)
	}

	if !third.ThirdParty.HasCredential || third.ThirdParty.CredentialMasked != inventoryenums.CredentialMask {
		t.Fatalf("凭据回显应只有掩码与存在标志：%+v", third.ThirdParty)
	}
	detail, err := f.inventory.GetWarehouse(ctx, &inventorydto.GetWarehouseReq{ID: third.ID, ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("读仓库详情失败: %v", err)
	}
	serialized, _ := json.Marshal(detail)
	for _, secret := range []string{"sk-plain-do-not-store", cipherText} {
		if strings.Contains(string(serialized), secret) {
			t.Fatalf("仓库接口不得返回凭据（明文或密文），实际 %s", string(serialized))
		}
	}
	listed, err := f.inventory.ListWarehouses(ctx, &inventorydto.ListWarehouseReq{ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("读仓库列表失败: %v", err)
	}
	listJSON, _ := json.Marshal(listed)
	if strings.Contains(string(listJSON), "sk-plain-do-not-store") || strings.Contains(string(listJSON), cipherText) {
		t.Fatalf("仓库列表不得返回凭据，实际 %s", string(listJSON))
	}

	addr := "南京市江宁区 2 号"
	updated, err := f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{
		ID: third.ID, Type: strPtr(inventoryenums.WarehouseTypeThirdParty),
		ThirdParty: &inventorydto.WarehouseThirdPartyReq{
			Provider: "菜鸟仓配", ExternalCode: "NJ-01", Address: addr,
			Contact: "王工 13800000000", AllowsShipping: true,

			APICredential: inventoryenums.CredentialMask,
		},
	})
	if err != nil {
		t.Fatalf("改地址失败: %v", err)
	}
	if updated.ThirdParty == nil || updated.ThirdParty.Address != addr {
		t.Fatalf("地址应已更新：%+v", updated.ThirdParty)
	}
	if !updated.ThirdParty.HasCredential {
		t.Fatalf("只改地址不该把凭据清掉：%+v", updated.ThirdParty)
	}
	var cipherAfter string
	if qerr := f.db.Raw("SELECT config->>'apiKeyCipher' FROM inventory_warehouses WHERE id = ?", third.ID).Scan(&cipherAfter).Error; qerr != nil {
		t.Fatalf("读密文失败: %v", qerr)
	}
	if cipherAfter != cipherText {
		t.Fatalf("未改动凭据时密文不应变化：前 %q 后 %q", cipherText, cipherAfter)
	}

	cleared, err := f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{
		ID: third.ID, Type: strPtr(inventoryenums.WarehouseTypeThirdParty),
		ThirdParty: &inventorydto.WarehouseThirdPartyReq{
			Provider: "菜鸟仓配", ExternalCode: "NJ-01", Address: addr, ClearCredential: true,
		},
	})
	if err != nil {
		t.Fatalf("清除凭据失败: %v", err)
	}
	if cleared.ThirdParty.HasCredential || cleared.ThirdParty.CredentialMasked != "" {
		t.Fatalf("显式清除后不应再有凭据：%+v", cleared.ThirdParty)
	}

	f.inventory = inventoryservice.NewService(f.db, f.projects, "", nil)
	f.inventory.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: f.products})
	f.products.Link(productservice.ProductLinkDeps{Inventory: f.inventory})
	_, err = f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{
		ID: third.ID, Type: strPtr(inventoryenums.WarehouseTypeThirdParty),
		ThirdParty: &inventorydto.WarehouseThirdPartyReq{APICredential: "sk-no-key"},
	})
	if err == nil || err.Error() != inventoryenums.ErrWarehouseCredentialKeyMissing {
		t.Fatalf("无密钥时写明文凭据应返回 ErrWhNoCredKey，实际 %v", err)
	}
	var noKeyRaw string
	if qerr := f.db.Raw("SELECT config::text FROM inventory_warehouses WHERE id = ?", third.ID).Scan(&noKeyRaw).Error; qerr != nil {
		t.Fatalf("读 config 失败: %v", qerr)
	}
	if strings.Contains(noKeyRaw, "sk-no-key") {
		t.Fatalf("无密钥时更不能落明文：%s", noKeyRaw)
	}

	ref, err := f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{
		ID: third.ID, Type: strPtr(inventoryenums.WarehouseTypeThirdParty),
		ThirdParty: &inventorydto.WarehouseThirdPartyReq{
			Provider: "菜鸟仓配", Address: addr, SecretRef: "kms://warehouse/nanjing",
		},
	})
	if err != nil {
		t.Fatalf("写引用名失败: %v", err)
	}
	if !ref.ThirdParty.HasCredential || ref.ThirdParty.SecretRef != "kms://warehouse/nanjing" {
		t.Fatalf("引用名应作为凭据存在标志回显：%+v", ref.ThirdParty)
	}
	f.inventory = inventoryservice.NewService(f.db, f.projects, testCipherSecret, nil)
	f.inventory.Link(inventoryservice.InventoryLinkDeps{VariantWarehouseStocks: f.products})
	f.products.Link(productservice.ProductLinkDeps{Inventory: f.inventory})

	if _, err = f.inventory.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: f.projectID, Code: "BAD", Name: "非法类型", Type: "somewhere",
	}); err == nil || err.Error() != inventoryenums.ErrWarehouseTypeInvalid {
		t.Fatalf("非法类型应返回 ErrWhTypeBad，实际 %v", err)
	}
	if _, err = f.inventory.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: f.projectID, Code: "SELF2", Name: "自营仓带对接配置",
		Type:       inventoryenums.WarehouseTypeSelf,
		ThirdParty: &inventorydto.WarehouseThirdPartyReq{Provider: "不该有"},
	}); err == nil || err.Error() != inventoryenums.ErrWarehouseConfigInvalid {
		t.Fatalf("非第三方仓不应接受对接配置，实际 %v", err)
	}

	if _, err = f.inventory.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: f.projectID, Code: "VIR", Name: "在途虚拟仓",
		Type: inventoryenums.WarehouseTypeVirtual, IsDefault: true,
	}); err == nil || err.Error() != inventoryenums.ErrWarehouseTypeVirtualDefault {
		t.Fatalf("虚拟仓不应能设为默认仓，实际 %v", err)
	}
	virtual, err := f.inventory.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: f.projectID, Code: "VIR", Name: "在途虚拟仓",
		Type: inventoryenums.WarehouseTypeVirtual,
	})
	if err != nil {
		t.Fatalf("建虚拟仓失败: %v", err)
	}
	if _, err = f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{
		ID: sz.ID, Type: strPtr(inventoryenums.WarehouseTypeVirtual),
	}); err == nil || err.Error() != inventoryenums.ErrWarehouseTypeVirtualDefault {
		t.Fatalf("默认仓不应能改成虚拟仓，实际 %v", err)
	}
	if virtual.Type != inventoryenums.WarehouseTypeVirtual {
		t.Fatalf("虚拟仓类型未落库：%+v", virtual)
	}
}

func TestInventoryAdjustEntryOnPage(t *testing.T) {
	engine, f := newInventoryPageEngine(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p := mustProduct(t, f, "Tee")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, wh.ID, 6, "purchase_in")

	// 库存概览页已删（遗留）：调整入口改由仓库 SKU 列表页的三个方向按钮提供。
	listBody := httptestGet(engine, "/admin/inventory/skus?project="+f.projectID).Body.String()
	for _, want := range []string{
		`data-drawer-src="/admin/inventory/adjust?project=` + f.projectID, "盘点调整", "入库", "出库",
	} {
		if !strings.Contains(listBody, want) {
			t.Fatalf("仓库 SKU 列表页缺少调整入口 %q", want)
		}
	}
	if strings.Contains(listBody, "action=\"/admin/inventory/stock/change?") {
		t.Fatalf("列表页不该内联调整表单（已拆到独立页）")
	}
	if strings.Contains(listBody, "action=\"/admin/inventory/production\"") {
		t.Fatalf("仓库 SKU 列表页不应有内联的生产入库表单")
	}

	movementsBody := httptestGet(engine, "/admin/inventory/movements?project="+f.projectID).Body.String()
	for _, want := range []string{"name=\"timeFrom\"", "name=\"timeTo\""} {
		if !strings.Contains(movementsBody, want) {
			t.Fatalf("库存流水页缺少 %q", want)
		}
	}

	// 调整抽屉是片段：标题与「提交变动」在发起页按钮上，片段本身只有表单字段。
	adjustBody := httptestGet(engine, "/admin/inventory/adjust?project="+f.projectID).Body.String()
	for _, want := range []string{
		"action=\"/admin/inventory/stock/change?",
		"盘点（填目标绝对量）", "报损（填本次减少量）",
	} {
		if !strings.Contains(adjustBody, want) {
			t.Fatalf("库存调整抽屉缺少 %q", want)
		}
	}

	future := time.Now().Add(24 * time.Hour).Format("2006-01-02 15:04:05")
	empty := httptestGet(engine, "/admin/inventory/movements?project="+f.projectID+"&timeFrom="+url.QueryEscape(future))
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), "没有符合条件的库存流水") {
		t.Fatalf("未来时间窗口应筛空，实际 %d", empty.Code)
	}
	from := time.Now().Add(-time.Hour).Format("2006-01-02 15:04:05")
	hit := httptestGet(engine, "/admin/inventory/movements?project="+f.projectID+"&timeFrom="+url.QueryEscape(from))
	// 流水行记的是仓库侧裸码（v.SKUCode 带仓码前缀），用它反查不到 —— 按原因与仓码断言。
	if hit.Code != http.StatusOK || !strings.Contains(hit.Body.String(), "purchase_in") ||
		!strings.Contains(hit.Body.String(), wh.Code) {
		t.Fatalf("当前时间窗口应查到流水，实际 %d", hit.Code)
	}

	bad := httptestGet(engine, "/admin/inventory/movements?project="+f.projectID+"&timeFrom=not-a-time")
	if bad.Code == http.StatusOK && strings.Contains(bad.Body.String(), "purchase_in") {
		t.Fatalf("非法时间不应被静默忽略并照常展示流水")
	}
	_ = ctx
}

func TestMovementTimeFilterService(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	wh := f.createWarehouse(t, "SZ", "苏州仓", true)
	p := mustProduct(t, f, "Tee")
	v := f.firstVariant(t, p.ID)
	changeIn(t, f, p, v, wh.ID, 3, "purchase_in")

	var stamped time.Time
	if err := f.db.Raw("SELECT create_time FROM inventory_stock_movements WHERE variant_id = ?", v.ID).Scan(&stamped).Error; err != nil {
		t.Fatalf("读流水时间失败: %v", err)
	}

	hit, err := f.inventory.ListMovements(ctx, &inventorydto.ListMovementReq{
		ProjectID: f.projectID, VariantID: v.ID,
		TimeFrom: stamped.Add(-time.Second).Format("2006-01-02 15:04:05"),
		TimeTo:   stamped.Add(time.Second).Format("2006-01-02 15:04:05"),
	})
	if err != nil || len(hit) != 1 {
		t.Fatalf("闭区间内的流水应命中：%v %+v", err, hit)
	}

	day := stamped.In(time.Local).Format("2006-01-02")
	sameDay, err := f.inventory.ListMovements(ctx, &inventorydto.ListMovementReq{
		ProjectID: f.projectID, VariantID: v.ID, TimeTo: day,
	})
	if err != nil || len(sameDay) != 1 {
		t.Fatalf("截止当天应包含当天流水：%v %+v", err, sameDay)
	}

	if _, err = f.inventory.ListMovements(ctx, &inventorydto.ListMovementReq{
		ProjectID: f.projectID, TimeFrom: "昨天",
	}); err == nil || err.Error() != inventoryenums.ErrMovementTimeRangeInvalid {
		t.Fatalf("非法时间应返回 ErrMoveBadRange，实际 %v", err)
	}
	if _, err = f.inventory.ListMovements(ctx, &inventorydto.ListMovementReq{
		ProjectID: f.projectID, TimeFrom: "2026-01-02", TimeTo: "2026-01-01",
	}); err == nil || err.Error() != inventoryenums.ErrMovementTimeRangeInvalid {
		t.Fatalf("起始晚于截止应返回 ErrMoveBadRange，实际 %v", err)
	}
}

func TestBuiltinReasonReadOnlyAndCustomDisableable(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	reasons, err := f.inventory.ListReasons(ctx, &inventorydto.ListReasonReq{
		ProjectID: f.projectID, IncludeDisabled: true,
	})
	if err != nil {
		t.Fatalf("查原因失败: %v", err)
	}
	builtinID, customID := "", ""
	for _, r := range reasons {
		if r.IsBuiltin && r.Code == "damage_out" {
			builtinID = r.ID
			if r.Name != "invWhyDamage" {
				t.Fatalf("内置原因的 name 应是 i18n key，实际 %q", r.Name)
			}
		}
	}
	if builtinID == "" {
		t.Fatalf("内置原因 damage_out 未 seed")
	}
	name := "改名"
	if _, err = f.inventory.UpdateReason(ctx, &inventorydto.UpdateReasonReq{
		ID: builtinID, ProjectID: f.projectID, Name: &name,
	}); err == nil || err.Error() != inventoryenums.ErrReasonBuiltin {
		t.Fatalf("内置原因改名应被拒，实际 %v", err)
	}
	disabled := inventoryenums.StatusDisabled
	updated, err := f.inventory.UpdateReason(ctx, &inventorydto.UpdateReasonReq{
		ID: builtinID, ProjectID: f.projectID, Status: &disabled,
	})
	if err == nil || err.Error() != inventoryenums.ErrReasonBuiltin || updated != nil {
		t.Fatalf("内置原因不可停用：%v %+v", err, updated)
	}
	if _, err := f.inventory.EditableReason(ctx, f.projectID, builtinID); err == nil || err.Error() != inventoryenums.ErrReasonBuiltin {
		t.Fatalf("内置原因不提供编辑数据：%v", err)
	}
	custom, err := f.inventory.CreateReason(ctx, &inventorydto.CreateReasonReq{
		ProjectID: f.projectID, Code: "Gift_Out", Name: "赠品出库", Direction: inventoryenums.DirectionOut,
	})
	if err != nil {
		t.Fatalf("建自定义原因失败: %v", err)
	}
	customID = custom.ID
	if !strings.HasPrefix(custom.Name, "inventory.reason.custom."+f.projectID+".") {
		t.Fatalf("自定义原因的 key 应带工程 id，实际 %q", custom.Name)
	}
	renamed := "会员赠品出库"
	after, err := f.inventory.UpdateReason(ctx, &inventorydto.UpdateReasonReq{
		ID: customID, ProjectID: f.projectID, Name: &renamed, Status: &disabled,
	})
	if err != nil {
		t.Fatalf("自定义原因改名失败: %v", err)
	}
	rows, err := f.inventory.ListReasons(ctx, &inventorydto.ListReasonReq{ProjectID: f.projectID, IncludeDisabled: true})
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[string]string{}
	for _, r := range rows {
		statuses[r.ID] = r.Status
	}
	if statuses[builtinID] != inventoryenums.StatusActive || statuses[customID] != disabled {
		t.Fatalf("变动原因落库状态错误：%+v", statuses)
	}
	if after.Name != custom.Name {
		t.Fatalf("改名不应改动 i18n key（文案进 sys_i18n）：前 %q 后 %q", custom.Name, after.Name)
	}
}

func TestWarehouseDefaultRequiresActivePhysicalWarehouse(t *testing.T) {
	f := newInvFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	disabled, active, virtual := inventoryenums.StatusDisabled, inventoryenums.StatusActive, inventoryenums.WarehouseTypeVirtual
	if _, err := f.inventory.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{ProjectID: f.projectID, Code: "OFF", Name: "停用", Status: disabled}); err == nil {
		t.Fatal("首仓不能默认停用")
	}
	org := f.createWarehouse(t, "A1", "原仓", true)
	for _, wh := range []*inventorydto.CreateWarehouseReq{
		{ProjectID: f.projectID, Code: "A2", Name: "停用仓", Status: disabled},
		{ProjectID: f.projectID, Code: "A3", Name: "虚拟仓", Type: virtual},
	} {
		created, err := f.inventory.CreateWarehouse(ctx, wh)
		if err != nil {
			t.Fatal(err)
		}
		yes := true
		if _, err = f.inventory.UpdateWarehouse(ctx, &inventorydto.UpdateWarehouseReq{ProjectID: f.projectID, ID: created.ID, IsDefault: &yes}); err == nil {
			t.Fatalf("不应设为默认 %s", created.Name)
		}
		if got, err := f.inventory.ResolveWarehouse(ctx, f.projectID, ""); err != nil || got.ID != org.ID {
			t.Fatalf("默认仓被篡改 %v %v", got, err)
		}
	}
	next := f.createWarehouse(t, "A4", "候选仓", false)
	yes := true
	req := &inventorydto.UpdateWarehouseReq{ProjectID: f.projectID, ID: next.ID, Status: &disabled, IsDefault: &yes}
	if _, err := f.inventory.UpdateWarehouse(ctx, req); err == nil {
		t.Fatal("同次提交不能同时停用并设为默认")
	}
	req.Status = &active
	if w, err := f.inventory.UpdateWarehouse(ctx, req); err != nil || !w.IsDefault {
		t.Fatalf("合法晋升失败 %v %v", w, err)
	}
}

func TestReasonTranslationsRollbackTogether(t *testing.T) {
	f := newInvFixtureWithDB(t, support.NewI18nTestDB(t))
	if f == nil {
		return
	}
	ctx := context.Background()
	probe := i18n.Entry{Key: "testNoTx", Lang: "zh-CN", Value: "未提交的内容"}
	if err := i18n.SaveEntriesTx(ctx, nil, probe); err == nil {
		t.Fatal("空事务应拒绝")
	}
	if err := i18n.SaveEntriesTx(ctx, f.db, probe); err == nil {
		t.Fatal("裸数据库连接应拒绝")
	}
	var orphan int64
	if err := f.db.Table("sys_i18n").Where("item_key = ?", probe.Key).Count(&orphan).Error; err != nil || orphan != 0 {
		t.Fatalf("拒绝无事务请求前不应落库 %d %v", orphan, err)
	}
	if err := f.db.Exec("ALTER TABLE sys_i18n ADD CONSTRAINT test_reject_second_language CHECK (lang <> 'en-US' OR item_value <> '拒绝英文写入')").Error; err != nil {
		t.Fatal(err)
	}
	create := &inventorydto.CreateReasonReq{ProjectID: f.projectID, Code: "rollback_out", Name: "拒绝英文写入", Direction: inventoryenums.DirectionOut}
	if _, err := f.inventory.CreateReason(ctx, create); err == nil {
		t.Fatal("英文写入失败时不应创建原因")
	}
	var n int64
	if err := f.db.Table("inventory_change_reasons").Where("code = ?", create.Code).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("原因未回滚 %d %v", n, err)
	}
	create.Name = "调整出库"
	item, err := f.inventory.CreateReason(ctx, create)
	if err != nil {
		t.Fatal(err)
	}
	checkCache := func(want string) {
		t.Helper()
		for _, lang := range []string{"zh-CN", "en-US"} {
			if got := i18n.Translate(item.Name, "", lang); got != want {
				t.Fatalf("%s 名称缓存 %q 期望 %q", lang, got, want)
			}
		}
	}
	checkCache(create.Name)
	bad, status := "拒绝英文写入", inventoryenums.StatusDisabled
	if _, err := f.inventory.UpdateReason(ctx, &inventorydto.UpdateReasonReq{ProjectID: f.projectID, ID: item.ID, Name: &bad, Status: &status}); err == nil {
		t.Fatal("英文写入失败时不应修改原因")
	}
	stored, err := f.inventory.EditableReason(ctx, f.projectID, item.ID)
	if err != nil || stored.Status != inventoryenums.StatusActive {
		t.Fatalf("状态未回滚 %+v %v", stored, err)
	}
	if err := f.db.Table("sys_i18n").Where("item_key = ? AND lang IN ? AND item_value = ?", item.Name, []string{"zh-CN", "en-US"}, create.Name).Count(&n).Error; err != nil || n != 2 {
		t.Fatalf("两种译文应保持原值 %d %v", n, err)
	}
	checkCache(create.Name)
	renamed := "正式调拨"
	if _, err := f.inventory.UpdateReason(ctx, &inventorydto.UpdateReasonReq{ProjectID: f.projectID, ID: item.ID, Name: &renamed}); err != nil {
		t.Fatal(err)
	}
	checkCache(renamed)
}
