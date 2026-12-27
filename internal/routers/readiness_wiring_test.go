package routers_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	artifactdto "go_wp/internal/module/artifact/dto"
	artifactservice "go_wp/internal/module/artifact/service"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	inventorycontract "go_wp/internal/module/inventory/contract"
	inventorydto "go_wp/internal/module/inventory/dto"
	inventoryenums "go_wp/internal/module/inventory/enums"
	inventoryservice "go_wp/internal/module/inventory/service"
	mailmodel "go_wp/internal/module/mail/model"
	mailservice "go_wp/internal/module/mail/service"
	orderdto "go_wp/internal/module/order/dto"
	ordermodel "go_wp/internal/module/order/model"
	orderservice "go_wp/internal/module/order/service"
	pageservice "go_wp/internal/module/page/service"
	presentationservice "go_wp/internal/module/presentation/service"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/routers"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

func seedProjectAndSite(t *testing.T, db *gorm.DB) (string, string, string) {
	t.Helper()
	projID := uuid.NewString()
	siteID := uuid.NewString()
	adminID := uuid.NewString()
	if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time)
		VALUES (?, 'Readiness Test', '{}'::jsonb, now(), now())`, projID).Error; err != nil {
		t.Fatalf("seed project: %v", err)
	}
	if err := db.Exec(`INSERT INTO sites (id, project_id, code, name, status, create_time, update_time)
		VALUES (?, ?, ?, 'Site', 'active', now(), now())`,
		siteID, projID, "st-"+siteID[:8]).Error; err != nil {
		t.Fatalf("seed site: %v", err)
	}
	return projID, siteID, adminID
}

func TestPUB001CompositeTemplateRefReaderCoversAllFKs(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projID, siteID, adminID := seedProjectAndSite(t, db)

	tplBinding := uuid.NewString()
	tplInst := uuid.NewString()
	tplPage := uuid.NewString()
	tplFree := uuid.NewString()
	verInst := uuid.NewString()
	instID := uuid.NewString()
	snapID := uuid.NewString()
	pageID := uuid.NewString()
	entityID := uuid.NewString()

	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		for _, tc := range []struct{ id, role, name string }{
			{tplBinding, "detail", "Bind"},
			{tplInst, "detail", "Inst"},
			{tplPage, "header", "Page"},
			{tplFree, "detail", "Free"},
		} {
			if err := tx.Exec(`INSERT INTO content_templates
				(id, project_id, name, entity_type, template_role, draft_document, create_time, update_time)
				VALUES (?, ?, ?, 'product', ?, '{}'::jsonb, now(), now())`,
				tc.id, projID, tc.name, tc.role).Error; err != nil {
				return fmt.Errorf("insert template %s: %w", tc.name, err)
			}
		}
		if err := tx.Exec(`INSERT INTO content_template_versions
			(id, template_id, version, document, source_hash, created_by, create_time)
			VALUES (?, ?, 1, '{}'::jsonb, 'h1', ?, now())`,
			verInst, tplInst, adminID).Error; err != nil {
			return fmt.Errorf("insert template version: %w", err)
		}
		if err := tx.Exec(`INSERT INTO site_template_bindings
			(project_id, site_id, entity_type, template_role, template_id, create_time, update_time)
			VALUES (?, ?, 'product', 'detail', ?, now(), now())`,
			projID, siteID, tplBinding).Error; err != nil {
			return fmt.Errorf("insert binding: %w", err)
		}
		if err := tx.Exec(`INSERT INTO presentation_instances
			(id, project_id, site_id, entity_type, entity_id, url_path, template_id, instance_role, render_mode, create_time, update_time)
			VALUES (?, ?, ?, 'product', ?, '/p/1', ?, 'detail', 'template', now(), now())`,
			instID, projID, siteID, entityID, tplInst).Error; err != nil {
			return fmt.Errorf("insert instance: %w", err)
		}
		if err := tx.Exec(`INSERT INTO document_snapshots
			(id, presentation_instance_id, source_template_version_id, source_entity_revision_id, document, create_time)
			VALUES (?, ?, ?, ?, '{}'::jsonb, now())`,
			snapID, instID, verInst, uuid.NewString()).Error; err != nil {
			return fmt.Errorf("insert snapshot: %w", err)
		}
		doc := fmt.Sprintf(`{"settings":{"seo":{"title":"Home"},"structure":{"headerTemplateId":"%s"}}}`, tplPage)
		if err := tx.Exec(`INSERT INTO pages
			(id, project_id, site_id, kind, content_target_type, draft_path, draft_document, create_time, update_time)
			VALUES (?, ?, ?, 'home', 'none', '/home', ?::jsonb, now(), now())`,
			pageID, projID, siteID, doc).Error; err != nil {
			return fmt.Errorf("insert page: %w", err)
		}
		return nil
	}); err != nil {
		t.Fatalf("seed PUB-001 fixtures: %v", err)
	}

	pageSvc := pageservice.NewService(db, nil, nil, nil, nil, nil, nil, nil)
	presSvc := presentationservice.NewService(db, nil, nil, nil, nil, nil)
	projSvc := projectservice.NewService(db)
	reader := routers.NewCompositeTemplateRefReader(pageSvc, presSvc, projSvc)

	var rows []contenttemplatecontract.TemplateReferenceRow
	var bindRefs []contenttemplatemodel.SiteTemplateBindingEntity
	err := db.Transaction(func(tx *gorm.DB) error {
		var qerr error
		rows, qerr = reader.ListTemplateReferencesTx(ctx, tx, projID, &contenttemplatecontract.TemplateRefQuery{
			TemplateIDs: []string{tplBinding, tplInst, tplPage, tplFree},
			VersionIDs:  []string{verInst},
		})
		if qerr != nil {
			return qerr
		}
		bindRefs, qerr = contenttemplatemodel.NewModel(db).SiteTemplateBindingRefsTx(ctx, tx, projID, []string{tplBinding, tplInst, tplPage, tplFree})
		return qerr
	})
	if err != nil {
		t.Fatalf("ListTemplateReferencesTx: %v", err)
	}
	byTpl := map[string][]contenttemplatecontract.TemplateReferenceRow{}
	for _, r := range rows {
		byTpl[r.TemplateID] = append(byTpl[r.TemplateID], r)
	}
	if len(bindRefs) == 0 || bindRefs[0].TemplateID != tplBinding {
		t.Fatalf("site_template_bindings 引用未被 contenttemplate 属主检出：%v", bindRefs)
	}
	if len(byTpl[tplInst]) < 2 {
		t.Fatalf("presentation_instances + document_snapshots 引用应至少 2 条，实际 %v", byTpl[tplInst])
	}
	if len(byTpl[tplPage]) == 0 {
		t.Fatalf("pages 结构槽引用未被检出：%v", rows)
	}
	if len(byTpl[tplFree]) != 0 {
		t.Fatalf("无引用模板不应返回引用：%v", byTpl[tplFree])
	}
}

func TestPUB002PresentationExternalContentRefsProtectsGC(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projID, siteID, adminID := seedProjectAndSite(t, db)

	tplID := uuid.NewString()
	verID := uuid.NewString()
	instID := uuid.NewString()
	snapID := uuid.NewString()
	entityID := uuid.NewString()

	hashActive := "sha256:active-" + uuid.NewString()[:8]
	hashDeleted := "sha256:deleted-" + uuid.NewString()[:8]
	hashOrphan := "sha256:orphan-" + uuid.NewString()[:8]
	oldTime := time.Now().UTC().Add(-72 * time.Hour)

	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		for _, h := range []string{hashActive, hashDeleted, hashOrphan} {
			if err := tx.Exec(`INSERT INTO content_objects (content_hash, provider, object_key, create_time)
				VALUES (?, 'local', ?, ?)`, h, "obj/"+h, oldTime).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec(`INSERT INTO content_templates
			(id, project_id, name, entity_type, template_role, draft_document, create_time, update_time)
			VALUES (?, ?, 'T', 'product', 'detail', '{}'::jsonb, now(), now())`, tplID, projID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO content_template_versions
			(id, template_id, version, document, source_hash, created_by, create_time)
			VALUES (?, ?, 1, '{}'::jsonb, 'h1', ?, now())`, verID, tplID, adminID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO presentation_instances
			(id, project_id, site_id, entity_type, entity_id, url_path, template_id, instance_role, render_mode, create_time, update_time)
			VALUES (?, ?, ?, 'product', ?, '/p/gc', ?, 'detail', 'template', now(), now())`,
			instID, projID, siteID, entityID, tplID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO document_snapshots
			(id, presentation_instance_id, source_template_version_id, source_entity_revision_id, document, create_time)
			VALUES (?, ?, ?, ?, '{}'::jsonb, now())`, snapID, instID, verID, uuid.NewString()).Error; err != nil {
			return err
		}
		mActive := fmt.Sprintf(`{"files":{"index.html":"%s"}}`, hashActive)
		if err := tx.Exec(`INSERT INTO presentation_artifacts
			(id, presentation_instance_id, snapshot_id, version, source_hash, build_input_hash, artifact_provider, artifact_key, artifact_hash, compiler_version, registry_version, manifest, payload_state, created_by, create_time, lang)
			VALUES (?, ?, ?, 1, 's', 'b', 'local', 'k1', 'ah1', 'c1', 'r1', ?::jsonb, 'available', ?, now(), 'zh-CN')`,
			uuid.NewString(), instID, snapID, mActive, adminID).Error; err != nil {
			return err
		}
		mDeleted := fmt.Sprintf(`{"files":{"index.html":"%s"}}`, hashDeleted)
		if err := tx.Exec(`INSERT INTO presentation_artifacts
			(id, presentation_instance_id, snapshot_id, version, source_hash, build_input_hash, artifact_provider, artifact_key, artifact_hash, compiler_version, registry_version, manifest, payload_state, created_by, create_time, lang)
			VALUES (?, ?, ?, 2, 's', 'b', 'local', 'k2', 'ah2', 'c1', 'r1', ?::jsonb, 'deleted', ?, now(), 'zh-CN')`,
			uuid.NewString(), instID, snapID, mDeleted, adminID).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("seed PUB-002 fixtures: %v", err)
	}

	artSvc := artifactservice.NewService(db)
	presSvc := presentationservice.NewService(db, nil, nil, nil, nil, nil)
	artSvc.Link(artifactservice.ArtifactLinkDeps{
		ExternalContent:   presSvc.ListReferencedArtifactHashes,
		ExternalContentTx: presSvc.ListReferencedArtifactHashesTx,
	})
	dryRun := false
	res, err := artSvc.GarbageCollectContentObjects(ctx, &artifactdto.ContentObjectGCReq{
		RetentionDays: 1,
		DryRun:        &dryRun,
		Limit:         100,
	})
	if err != nil {
		t.Fatalf("GarbageCollectContentObjects: %v", err)
	}
	if res.SkippedExtern != 1 {
		t.Fatalf("期望保护 1 个被展示产物引用的对象，实际 SkippedExtern=%d res=%+v", res.SkippedExtern, res)
	}
	var left []string
	if err := db.Raw(`SELECT content_hash FROM content_objects ORDER BY content_hash`).Scan(&left).Error; err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0] != hashActive {
		t.Fatalf("期望仅保留 %s，实际 %v", hashActive, left)
	}
}

func TestBUS005CancelOrderCancelsPendingOutboundsAndBlocksRace(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projID, _, _ := seedProjectAndSite(t, db)
	projSvc := projectservice.NewService(db)
	invSvc := inventoryservice.NewService(db, projSvc, "test-secret-0123456789abcdef0123", nil)
	ordSvc := orderservice.NewService(orderservice.ServiceDeps{
		DB:        db,
		Inventory: invSvc,
		Projects:  projSvc,
	})

	sku := "SKU-BUS005"
	prodID := uuid.NewString()
	varID := uuid.NewString()
	whResp, err := invSvc.CreateWarehouse(ctx, &inventorydto.CreateWarehouseReq{
		ProjectID: projID, Code: "WH1", Name: "Main Warehouse",
	})
	if err != nil {
		t.Fatalf("CreateWarehouse: %v", err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO products (id, project_id, name, slug, status, create_time, update_time)
			VALUES (?, ?, 'Test Product', ?, 'draft', now(), now())`, prodID, projID, "prod-"+prodID[:8]).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO product_variants (id, product_id, sku_code, price, enabled, create_time, update_time)
			VALUES (?, ?, ?, 10.00, true, now(), now())`, varID, prodID, sku).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO inventory_settings (project_id, require_ship_voucher, create_time, update_time)
			VALUES (?, false, now(), now())
			ON CONFLICT (project_id) DO UPDATE SET require_ship_voucher = false`, projID).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO inventory_stocks
			(id, project_id, warehouse_id, product_id, variant_id, sku_code, quantity, reserved_quantity, track_quantity, cost_price, status, create_time, update_time)
			VALUES (?, ?, ?, ?, ?, ?, 10, 0, true, 5.00, 'active', now(), now())`,
			uuid.NewString(), projID, whResp.ID, prodID, varID, sku).Error
	}); err != nil {
		t.Fatalf("seed stock/settings: %v", err)
	}

	makeOrderWithTwoPackages := func(orderNo string) (uint64, uint64) {
		var orderID, itemID uint64
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, projID); err != nil {
				return err
			}
			ord := &ordermodel.OrderEntity{
				ProjectID: projID, OrderNo: orderNo, Status: ordermodel.OrderStatusPaid,
				Currency: "USD", Total: 2000, Subtotal: 2000, NetSubtotal: 2000,
				ShipName: "Alice", ShipPhone: "123", ShipCountry: "US", ShipAddress: "1 St",
				Attribution: []byte("{}"), DiscountDetails: []byte("[]"),
				CreateTime: time.Now(), UpdateTime: time.Now(),
			}
			if err := ordermodel.NewOrderModel(db).CreateTx(ctx, tx, ord); err != nil {
				return err
			}
			item := &ordermodel.OrderItemEntity{
				OrderID: ord.ID, ProductID: prodID, VariantID: varID, ProductName: "Test Item",
				SKU: sku, Quantity: 2, UnitPrice: 1000, LineSubtotal: 2000, LineTotal: 2000,
				SKULines:   ordermodel.EncodeSKULines([]ordermodel.SKULine{{SKUCode: sku, Qty: 1}}),
				CreateTime: time.Now(),
			}
			if err := tx.Create(item).Error; err != nil {
				return err
			}
			if err := invSvc.ReserveStockTx(ctx, tx, &inventorycontract.ReserveStockReq{
				ProjectID: projID, SourceType: "order", SourceRef: orderNo, Remark: "reserve",
				Lines: []inventorycontract.ReserveStockLine{{ProductID: prodID, VariantID: varID, SKUCode: sku, Quantity: 2}},
			}); err != nil {
				return err
			}
			orderID, itemID = ord.ID, item.ID
			return nil
		}); err != nil {
			t.Fatalf("seed order %s: %v", orderNo, err)
		}
		if _, err := ordSvc.DispatchPackages(ctx, &orderdto.DispatchPackagesReq{
			ProjectID: projID, OrderID: orderID,
			Packages: []orderdto.PackagePlanReq{
				{PackageNo: 1, Lines: []orderdto.PackagePlanLine{{OrderItemID: itemID, Quantity: 1}}},
				{PackageNo: 2, Lines: []orderdto.PackagePlanLine{{OrderItemID: itemID, Quantity: 1}}},
			},
		}); err != nil {
			t.Fatalf("DispatchPackages %s: %v", orderNo, err)
		}
		return orderID, itemID
	}

	readStock := func() (onHand, reserved int) {
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, projID); err != nil {
				return err
			}
			return tx.Raw(`SELECT quantity, reserved_quantity FROM inventory_stocks WHERE project_id = ? AND sku_code = ?`, projID, sku).
				Row().Scan(&onHand, &reserved)
		}); err != nil {
			t.Fatal(err)
		}
		return
	}

	// 场景 A：取消先于发包 -> 两张待出库单与分包方案同事务 cancelled、预占归零、迟到发包被拒、迟到 SyncFulfillment 不覆写终态
	ordA, _ := makeOrderWithTwoPackages("ORD-A-" + uuid.NewString()[:6])
	if _, err := ordSvc.CancelOrder(ctx, &orderdto.CancelOrderReq{
		ProjectID: projID, OrderID: ordA, Reason: "customer cancel",
	}); err != nil {
		t.Fatalf("CancelOrder A: %v", err)
	}
	onHand, reserved := readStock()
	if onHand != 10 || reserved != 0 {
		t.Fatalf("取消后库存应为 quantity=10 reserved=0，实际 %d/%d", onHand, reserved)
	}
	var outStatuses, planStatuses, outIDs []string
	_ = db.Transaction(func(tx *gorm.DB) error {
		_ = rls.ScopeTx(tx, projID)
		_ = tx.Raw(`SELECT id FROM inventory_outbound_orders WHERE project_id = ? AND source_ref LIKE 'ORD-A-%' ORDER BY source_ref`, projID).Scan(&outIDs).Error
		_ = tx.Raw(`SELECT status FROM inventory_outbound_orders WHERE project_id = ? AND source_ref LIKE 'ORD-A-%' ORDER BY source_ref`, projID).Scan(&outStatuses).Error
		_ = tx.Raw(`SELECT status FROM order_package_plans WHERE project_id = ? AND order_id = ? ORDER BY package_no`, projID, ordA).Scan(&planStatuses).Error
		return nil
	})
	if len(outStatuses) != 2 || outStatuses[0] != "cancelled" || outStatuses[1] != "cancelled" {
		t.Fatalf("期望 2 张出库单均为 cancelled，实际 %v", outStatuses)
	}
	if len(planStatuses) != 2 || planStatuses[0] != "cancelled" || planStatuses[1] != "cancelled" {
		t.Fatalf("期望 2 个分包方案均为 cancelled，实际 %v", planStatuses)
	}
	// 重复取消不得重复释放预占
	if _, err := ordSvc.CancelOrder(ctx, &orderdto.CancelOrderReq{
		ProjectID: projID, OrderID: ordA, Reason: "repeat cancel",
	}); err == nil {
		t.Fatal("重复取消应被拒绝")
	}
	// 迟到发包被拒且不扣库存
	var outItemID string
	_ = db.Transaction(func(tx *gorm.DB) error {
		_ = rls.ScopeTx(tx, projID)
		return tx.Raw(`SELECT id FROM inventory_outbound_order_items WHERE outbound_order_id = ? LIMIT 1`, outIDs[0]).Scan(&outItemID).Error
	})
	if _, err := invSvc.ShipOutbound(ctx, &inventorydto.ShipOutboundReq{
		ProjectID: projID, ID: outIDs[0], CarrierName: "UPS", TrackingNo: "T1",
		ItemID: []string{outItemID}, ItemShipQty: []string{"1"}, ItemWarehouse: []string{whResp.ID},
	}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrOutboundStatusInvalid)) {
		t.Fatalf("对已撤销出库单发包必须返回 ErrOutboundStatusInvalid，实际 %v", err)
	}
	onHand, reserved = readStock()
	if onHand != 10 || reserved != 0 {
		t.Fatalf("迟到发包被拒后库存不得变动，实际 %d/%d", onHand, reserved)
	}
	// 迟到 SyncFulfillment 不得覆写 cancelled 终态
	if err := ordSvc.SyncFulfillment(ctx, projID, ordA); err != nil {
		t.Fatalf("late SyncFulfillment: %v", err)
	}
	var statusA string
	_ = db.Raw(`SELECT status FROM orders WHERE id = ?`, ordA).Scan(&statusA).Error
	if statusA != ordermodel.OrderStatusCancelled {
		t.Fatalf("迟到 SyncFulfillment 后订单仍须 cancelled，实际 %s", statusA)
	}

	// 场景 B：包裹 1 先发包 -> 取消订单必须失败且不释放预占、不撤销包裹 2
	ordB, _ := makeOrderWithTwoPackages("ORD-B-" + uuid.NewString()[:6])
	var bOutIDs []string
	var bItemID string
	_ = db.Transaction(func(tx *gorm.DB) error {
		_ = rls.ScopeTx(tx, projID)
		_ = tx.Raw(`SELECT id FROM inventory_outbound_orders WHERE project_id = ? AND source_ref LIKE 'ORD-B-%' ORDER BY source_ref`, projID).Scan(&bOutIDs).Error
		return tx.Raw(`SELECT id FROM inventory_outbound_order_items WHERE outbound_order_id = ? LIMIT 1`, bOutIDs[0]).Scan(&bItemID).Error
	})
	if _, err := invSvc.ShipOutbound(ctx, &inventorydto.ShipOutboundReq{
		ProjectID: projID, ID: bOutIDs[0], CarrierName: "DHL", TrackingNo: "T2",
		ItemID: []string{bItemID}, ItemShipQty: []string{"1"}, ItemWarehouse: []string{whResp.ID},
	}); err != nil {
		t.Fatalf("ShipOutbound B package 1: %v", err)
	}
	if _, err := ordSvc.CancelOrder(ctx, &orderdto.CancelOrderReq{
		ProjectID: projID, OrderID: ordB, Reason: "late cancel after ship",
	}); !errors.Is(err, inventoryenums.Err(inventoryenums.ErrOutboundStatusInvalid)) {
		t.Fatalf("已有包裹发包后取消订单必须返回 ErrOutboundStatusInvalid，实际 %v", err)
	}
	onHand, reserved = readStock()
	if onHand != 9 || reserved != 1 {
		t.Fatalf("发包 1 件且取消被拒后库存应为 quantity=9 reserved=1，实际 %d/%d", onHand, reserved)
	}
	// 核对物理库存流水账本：取消订单 A 零物理出库；订单 B 包裹 1 精确产生 1 条 outbound_order delta=-1 流水。
	var movs []struct {
		SourceType string
		Delta      int
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		return tx.Raw(`SELECT source_type, delta FROM inventory_stock_movements WHERE project_id = ? AND sku_code = ? ORDER BY create_time ASC, id ASC`, projID, sku).Scan(&movs).Error
	}); err != nil {
		t.Fatalf("query inventory_stock_movements: %v", err)
	}
	if len(movs) != 1 || movs[0].SourceType != "outbound_order" || movs[0].Delta != -1 {
		t.Fatalf("期望精确 1 条物理出库流水（outbound_order delta=-1），实际 %+v", movs)
	}
	var statusB string
	_ = db.Raw(`SELECT status FROM orders WHERE id = ?`, ordB).Scan(&statusB).Error
	if statusB == ordermodel.OrderStatusCancelled {
		t.Fatalf("取消被拒后订单不得进入 cancelled")
	}
}

func TestOPS006CancelScheduleDoesNotOverrideClaimedCampaign(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	mailModel := mailmodel.NewMailModel(db)
	mailSvc := mailservice.NewService(db, "0123456789abcdef0123456789abcdef", nil)

	due := time.Now().UTC().Add(-time.Minute)
	createdAt := time.Now().UTC()
	c := &mailmodel.MailCampaignEntity{
		Name: "Scheduled Race", AccountID: 1, TemplateID: 1,
		Subject: "Hello", Status: mailmodel.CampaignStatusScheduled,
		ScheduledAt: &due, CreateTime: &createdAt,
	}
	if err := db.Create(c).Error; err != nil {
		t.Fatalf("seed campaign: %v", err)
	}
	claimed, err := mailModel.ClaimScheduledCampaigns(ctx, time.Now().UTC(), 10)
	if err != nil {
		t.Fatalf("ClaimScheduledCampaigns: %v", err)
	}
	if len(claimed) != 1 || claimed[0] != c.ID {
		t.Fatalf("期望抢占 %d，实际 %v", c.ID, claimed)
	}
	if err := mailSvc.CancelSchedule(ctx, c.ID); err == nil {
		t.Fatal("已抢占为 sending 的活动取消必须失败")
	}
	got, err := mailModel.GetCampaign(ctx, c.ID)
	if err != nil || got.Status != mailmodel.CampaignStatusSending {
		t.Fatalf("CancelSchedule 不得覆写 sending 状态：got=%+v err=%v", got, err)
	}

	c2 := &mailmodel.MailCampaignEntity{
		Name: "Scheduled Cancel OK", AccountID: 1, TemplateID: 1,
		Subject: "Hi", Status: mailmodel.CampaignStatusScheduled,
		ScheduledAt: &due, CreateTime: &createdAt,
	}
	if err := db.Create(c2).Error; err != nil {
		t.Fatalf("seed campaign 2: %v", err)
	}
	if err := mailSvc.CancelSchedule(ctx, c2.ID); err != nil {
		t.Fatalf("scheduled 活动取消应成功：%v", err)
	}
	got2, err := mailModel.GetCampaign(ctx, c2.ID)
	if err != nil || got2.Status != mailmodel.CampaignStatusDraft || got2.ScheduledAt != nil {
		t.Fatalf("取消后应回到 draft 且 scheduled_at 为空：got=%+v err=%v", got2, err)
	}
}

func TestCMS007BulkDeleteArticlesRejectsMixedEntityTypeAtomically(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projID, _, _ := seedProjectAndSite(t, db)
	contentSvc := contentservice.NewService(db, nil, nil)

	artID := uuid.NewString()
	otherID := uuid.NewString()
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO contents (id, project_id, entity_type, slug, data, create_time, update_time)
			VALUES (?, ?, 'article', ?, '{"title":"Art 1"}'::jsonb, now(), now())`, artID, projID, "art-"+artID[:6]).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO contents (id, project_id, entity_type, slug, data, create_time, update_time)
			VALUES (?, ?, 'article_category', ?, '{"title":"Cat 1"}'::jsonb, now(), now())`, otherID, projID, "cat-"+otherID[:6]).Error
	}); err != nil {
		t.Fatalf("seed contents: %v", err)
	}

	if err := contentSvc.BulkDeleteArticles(ctx, projID, []string{artID, otherID}); err == nil {
		t.Fatal("包含非 article 实体的批删必须失败并整体回滚")
	}

	var left int64
	_ = db.Transaction(func(tx *gorm.DB) error {
		_ = rls.ScopeTx(tx, projID)
		return tx.Raw(`SELECT COUNT(*) FROM contents WHERE project_id = ? AND id IN (?, ?)`, projID, artID, otherID).Scan(&left).Error
	})
	if left != 2 {
		t.Fatalf("整批回滚后 2 行都必须保留，实际 %d", left)
	}
}
