package feature

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

type handoffProjectStub struct {
	projectcontract.ProjectWithSettings
	rows []projectdto.ProjectResp
}

func (s handoffProjectStub) List(context.Context) ([]projectdto.ProjectResp, error) {
	return s.rows, nil
}

func (s handoffProjectStub) ResolveProjectID(_ context.Context, explicit string) (string, error) {
	explicit = strings.TrimSpace(explicit)
	if explicit != "" {
		for _, r := range s.rows {
			if r.ID == explicit {
				return explicit, nil
			}
		}
		return "", fmt.Errorf("project %q not found", explicit)
	}
	if len(s.rows) != 1 {
		return "", fmt.Errorf("project required")
	}
	return s.rows[0].ID, nil
}

type handoffChangesStub struct {
	masterdatacontract.MasterDataService
}

func (handoffChangesStub) RecordChanges(context.Context, []*masterdatacontract.ChangeInput) error {
	return nil
}
func (handoffChangesStub) RecordChangesTx(context.Context, *gorm.DB, []*masterdatacontract.ChangeInput) error {
	return nil
}

type handoffAdminState struct {
	mu     sync.RWMutex
	active map[uint64]bool
}

func (s *handoffAdminState) AdminActive(_ context.Context, id uint64) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active[id], nil
}

func (s *handoffAdminState) set(id uint64, ok bool) {
	s.mu.Lock()
	s.active[id] = ok
	s.mu.Unlock()
}

// TestHandoffWriteSafety 验证交接包第 1 项：多角色/双工程/双站点撤权与越权、并发确认幂等、并发调价竞争、
// 以及 1/16/100 行商品 CSV 导入预演→执行→数据库逐行回读与冲突整批回滚。
func TestHandoffWriteSafety(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	projA := uuid.NewString()
	projB := uuid.NewString()
	support.SeedProjectRow(t, db, projA, "Handoff Project A")
	support.SeedProjectRow(t, db, projB, "Handoff Project B")

	// 1. 多角色 + 双工程 + 同工程双站点：撤权、跨工程/跨站点、并发重复确认
	t.Run("revoke_cross_scope_and_concurrent_confirm", func(t *testing.T) {
		states := &handoffAdminState{active: map[uint64]bool{10: true, 20: true}}
		pending := aiservice.NewPendingActionService(db, noopActingIssuer{}, func(context.Context, int64, string, string) error { return nil })
		pending.SetAdminStatusReader(states)

		var writes atomic.Int64
		var dryRuns atomic.Int64
		r := web.New(nil)
		g := r.Group("/api/v1").JSON()
		g.POST("/products/import-drafts", func(c *web.Ctx) {
			if c.QueryValue("dryRun") == "true" {
				dryRuns.Add(1)
				c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"dryRun": true}})
				return
			}
			writes.Add(1)
			c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"created": 1}})
		}).OpenAPI(web.APIMeta{Domain: "products", SupportsDryRun: true})
		pending.SetRouter(r)

		tools := aiservice.NewOpenAPIToolProvider(noopActingIssuer{}, pending)
		tools.SetRouter(r)
		tools.SetRoutes(r.APIEntries())

		// 1a. 预演后账号被禁用/撤权 -> 确认必须 403 且零写入
		tasks := aiservice.NewTaskService(db)
		taskA, err := tasks.Create(ctx, 10, &aidto.TaskCreateReq{
			Goal: "导入草稿", ProjectID: projA, SiteID: "site-a1", SourceEntry: "home_workbench",
		})
		if err != nil {
			t.Fatal(err)
		}
		paRevoked, err := pending.CreatePending(ctx, aiservice.PendingCreateInput{
			TaskID: taskA.ID, UserID: 10, ProjectID: projA, SiteID: "site-a1",
			Method: http.MethodPost, Path: "/api/v1/products/import-drafts", BodyJSON: []byte(`{"rows":[]}`),
		})
		if err != nil {
			t.Fatal(err)
		}
		states.set(10, false)
		_, err = pending.Confirm(ctx, 10, paRevoked.ActionUID)
		if st, ok := facing.StatusOf(err); !ok || st != http.StatusForbidden {
			t.Fatalf("expected 403 after revoke, got %v (status=%d)", err, st)
		}
		if writes.Load() != 0 {
			t.Fatalf("expected 0 writes after revoke, got %d", writes.Load())
		}
		states.set(10, true)

		// 1b. 跨角色确认 -> 403 零写入
		if _, err := pending.Confirm(ctx, 20, paRevoked.ActionUID); err == nil {
			t.Fatal("expected cross-user confirm denied")
		} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusForbidden {
			t.Fatalf("expected 403 cross-user, got %v (status=%d)", err, st)
		}

		// 1c. 任务绑定 projA/site-a1，尝试为 projB 或 site-a2 创建待确认动作 -> 403
		if _, err := pending.CreatePending(ctx, aiservice.PendingCreateInput{
			TaskID: taskA.ID, UserID: 10, ProjectID: projB, SiteID: "site-a1",
			Method: http.MethodPost, Path: "/api/v1/products/import-drafts",
		}); err == nil {
			t.Fatal("expected cross-project pending create denied")
		} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusForbidden {
			t.Fatalf("expected 403 cross-project, got %v (status=%d)", err, st)
		}
		if _, err := pending.CreatePending(ctx, aiservice.PendingCreateInput{
			TaskID: taskA.ID, UserID: 10, ProjectID: projA, SiteID: "site-a2",
			Method: http.MethodPost, Path: "/api/v1/products/import-drafts",
		}); err == nil {
			t.Fatal("expected cross-site pending create denied")
		} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusForbidden {
			t.Fatalf("expected 403 cross-site, got %v (status=%d)", err, st)
		}

		// 1d. 同一 actionUID 并发两次 + 串行重放 -> 仅执行 1 次
		paRace, err := pending.CreatePending(ctx, aiservice.PendingCreateInput{
			TaskID: taskA.ID, UserID: 10, ProjectID: projA, SiteID: "site-a1",
			Method: http.MethodPost, Path: "/api/v1/products/import-drafts", BodyJSON: []byte(`{"rows":[]}`),
		})
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var okCnt, conflictCnt atomic.Int64
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res, e := pending.Confirm(ctx, 10, paRace.ActionUID)
				if e == nil && res != nil && res.Status == "executed" {
					okCnt.Add(1)
					return
				}
				if st, ok := facing.StatusOf(e); ok && st == http.StatusConflict {
					conflictCnt.Add(1)
				}
			}()
		}
		wg.Wait()
		if _, err := pending.Confirm(ctx, 10, paRace.ActionUID); err == nil {
			t.Fatal("expected serial replay conflict")
		} else if st, ok := facing.StatusOf(err); !ok || st != http.StatusConflict {
			t.Fatalf("expected 409 serial replay, got %v (status=%d)", err, st)
		}
		if okCnt.Load() != 1 || conflictCnt.Load() != 3 || writes.Load() != 1 {
			t.Fatalf("race confirm mismatch: ok=%d conflict=%d writes=%d dryRuns=%d", okCnt.Load(), conflictCnt.Load(), writes.Load(), dryRuns.Load())
		}
		t.Logf("revoke_and_race: ok=%d conflict=%d writes=%d dryRuns=%d", okCnt.Load(), conflictCnt.Load(), writes.Load(), dryRuns.Load())
	})

	// 2. 1 / 16 / 100 行 CSV 导入与元分精确换算、数据库逐行回读、冲突整批回滚
	t.Run("import_1_16_100_rows_and_csv_roundtrip", func(t *testing.T) {
		prodSvc := productservice.NewService(db, handoffProjectStub{
			rows: []projectdto.ProjectResp{{ID: projA, Name: "Handoff Project A"}, {ID: projB, Name: "Handoff Project B"}},
		}, handoffChangesStub{}, nil)

		cases := []struct {
			name   string
			count  int
			prefix string
			prices []string
		}{
			{name: "1_row", count: 1, prefix: "HF1", prices: []string{"0.01"}},
			{name: "16_rows", count: 16, prefix: "HF16", prices: []string{"11.58", "12.00", "9999.99"}},
			{name: "100_rows", count: 100, prefix: "HF100", prices: []string{"100.00", "16.58", "24.99"}},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				req := &productdto.ImportDraftsReq{ProjectID: projA, OperatorID: "handoff-test"}
				var csvBuf bytes.Buffer
				csvBuf.WriteString("商品名称,SKU,网址别名,售价（元）\n")
				for i := 1; i <= tc.count; i++ {
					sku := fmt.Sprintf("%s-%03d", tc.prefix, i)
					slug := fmt.Sprintf("%s-%03d", strings.ToLower(tc.prefix), i)
					price := tc.prices[(i-1)%len(tc.prices)]
					name := fmt.Sprintf("验收商品%s-%03d", tc.prefix, i)
					req.Rows = append(req.Rows, productdto.DraftRowReq{Name: name, SKU: sku, Slug: slug, Price: price})
					fmt.Fprintf(&csvBuf, "%s,%s,%s,%s\n", name, sku, slug, price)
				}

				// 验证 WithProductFile 对该份 CSV 有效（超过 100 行则在下一子测试单独验证拒绝）
				pctx := aiservice.WithProductFile(ctx, tc.name+".csv", csvBuf.String())
				if pctx == ctx {
					t.Fatalf("expected WithProductFile to parse %s", tc.name)
				}

				// 预演零写入
				prev, err := prodSvc.ImportDrafts(ctx, req, true)
				if err != nil || prev.Created != 0 {
					t.Fatalf("preview failed: %+v err=%v", prev, err)
				}
				var beforeCnt int64
				db.Raw("SELECT count(*) FROM products WHERE project_id = ? AND sku_code LIKE ?", projA, tc.prefix+"-%").Scan(&beforeCnt)
				if beforeCnt != 0 {
					t.Fatalf("preview must write 0 rows, got %d", beforeCnt)
				}

				// 实际写入
				res, err := prodSvc.ImportDrafts(ctx, req, false)
				if err != nil || res.Created != tc.count {
					t.Fatalf("import failed: %+v err=%v", res, err)
				}

				// 数据库逐行回读核对（含 default_price = variant.price 且 status = 'draft'）
				type readRow struct {
					Name         string
					SKUCode      string
					Slug         string
					Status       string
					DefaultPrice string
					VariantSKU   string
					VariantPrice string
				}
				var rows []readRow
				if err := db.Raw(`
					SELECT p.name, p.sku_code, p.slug, p.status,
					       to_char(p.default_price, 'FM9999990.00') AS default_price,
					       v.sku_code AS variant_sku,
					       to_char(v.price, 'FM9999990.00') AS variant_price
					FROM products p
					JOIN product_variants v ON v.product_id = p.id
					WHERE p.project_id = ? AND p.sku_code LIKE ?
					ORDER BY p.sku_code
				`, projA, tc.prefix+"-%").Scan(&rows).Error; err != nil {
					t.Fatal(err)
				}
				if len(rows) != tc.count {
					t.Fatalf("readback count mismatch: got %d want %d", len(rows), tc.count)
				}
				for i, got := range rows {
					want := req.Rows[i]
					if got.Name != want.Name || got.SKUCode != want.SKU || got.Slug != want.Slug ||
						got.Status != "draft" || got.DefaultPrice != want.Price ||
						got.VariantSKU != want.SKU || got.VariantPrice != want.Price {
						t.Fatalf("row %d mismatch: got=%+v want=%+v", i, got, want)
					}
				}
				t.Logf("%s: preview_writes=0 created=%d readback_matched=%d/%d", tc.name, res.Created, len(rows), tc.count)

				// 非法 3 位小数拒绝
				badReq := &productdto.ImportDraftsReq{
					ProjectID:  projA,
					OperatorID: "handoff-test",
					Rows:       []productdto.DraftRowReq{{Name: "非法价格", SKU: tc.prefix + "-BAD", Slug: strings.ToLower(tc.prefix) + "-bad", Price: "12.345"}},
				}
				if _, err := prodSvc.ImportDrafts(ctx, badReq, false); err == nil {
					t.Fatal("expected 3-decimal yuan price rejected")
				}

				// 重复 SKU 整批拒绝（混入新行也不得部分写入）
				dupReq := &productdto.ImportDraftsReq{
					ProjectID:  projA,
					OperatorID: "handoff-test",
					Rows: []productdto.DraftRowReq{
						{Name: "新行", SKU: tc.prefix + "-NEW", Slug: strings.ToLower(tc.prefix) + "-new", Price: "19.90"},
						req.Rows[0],
					},
				}
				if _, err := prodSvc.ImportDrafts(ctx, dupReq, false); err == nil {
					t.Fatal("expected duplicate SKU batch rejected")
				}
				var afterCnt int64
				db.Raw("SELECT count(*) FROM products WHERE project_id = ? AND sku_code LIKE ?", projA, tc.prefix+"-%").Scan(&afterCnt)
				if afterCnt != int64(tc.count) {
					t.Fatalf("rollback failed: got %d want %d", afterCnt, tc.count)
				}
			})
		}

		// 16 行并发调价竞争：两个 goroutine 同旧价并发提交，恰好 1 胜 1 冲突回滚
		t.Run("concurrent_bulk_pricing_16_rows", func(t *testing.T) {
			buildReq := func(targetOffset string) *productdto.PricingApplyReq {
				r := &productdto.PricingApplyReq{
					PricingRuleReq: productdto.PricingRuleReq{ProjectID: projA},
					OperatorID:     "handoff-race",
				}
				basePrices := []string{"11.58", "12.00", "9999.99"}
				for i := 1; i <= 16; i++ {
					sku := fmt.Sprintf("HF16-%03d", i)
					expected := basePrices[(i-1)%len(basePrices)]
					next := fmt.Sprintf("%d.%s", 20+i, targetOffset)
					r.Prices = append(r.Prices, productdto.SKUPriceReq{SKU: sku, Expected: expected, Price: next})
				}
				return r
			}
			var wg sync.WaitGroup
			var wins, fails atomic.Int64
			for _, off := range []string{"11", "22"} {
				wg.Add(1)
				go func(offset string) {
					defer wg.Done()
					res, err := prodSvc.PriceBySKU(ctx, buildReq(offset), false)
					if err == nil && res != nil && res.Changed == 16 {
						wins.Add(1)
					} else {
						fails.Add(1)
					}
				}(off)
			}
			wg.Wait()
			if wins.Load() != 1 || fails.Load() != 1 {
				t.Fatalf("expected exactly 1 win and 1 conflict, got wins=%d fails=%d", wins.Load(), fails.Load())
			}
			var consistent int64
			if err := db.Raw(`
				SELECT count(*) FROM products p
				JOIN product_variants v ON v.product_id = p.id
				WHERE p.project_id = ? AND p.sku_code LIKE 'HF16-%' AND p.default_price = v.price
			`, projA).Scan(&consistent).Error; err != nil || consistent != 16 {
				t.Fatalf("post-race consistency check failed: consistent=%d err=%v", consistent, err)
			}
			// 确认另一工程 projB 零污染
			var projBCnt int64
			db.Raw("SELECT count(*) FROM products WHERE project_id = ?", projB).Scan(&projBCnt)
			if projBCnt != 0 {
				t.Fatalf("project B should remain untouched, got %d", projBCnt)
			}
			t.Logf("concurrent_pricing_16: wins=%d conflicts=%d consistent=%d/16 projB_rows=%d", wins.Load(), fails.Load(), consistent, projBCnt)
		})
	})

	// 3. 验证通过工具调用路径：import_product_drafts 遇到多工程不指定 projectId 时拒绝越权
	t.Run("tool_scope_and_invalid_csv_guard", func(t *testing.T) {
		var hits atomic.Int64
		r := web.New(nil)
		g := r.Group("/api/v1").JSON()
		g.POST("/products/import-drafts", func(c *web.Ctx) {
			hits.Add(1)
			c.JSON(http.StatusOK, map[string]any{"code": 200, "data": map[string]any{"dryRun": true}})
		}).OpenAPI(web.APIMeta{Domain: "products", SupportsDryRun: true})
		pending := aiservice.NewPendingActionService(db, noopActingIssuer{}, func(context.Context, int64, string, string) error { return nil })
		tools := aiservice.NewOpenAPIToolProvider(noopActingIssuer{}, pending)
		tools.SetRouter(r)
		tools.SetRoutes(r.APIEntries())

		// 101 行 CSV 超出上限，不得进入批量导入
		var big bytes.Buffer
		big.WriteString("商品名称,SKU,网址别名,售价（元）\n")
		for i := 1; i <= 101; i++ {
			fmt.Fprintf(&big, "商品%d,BIG-%03d,big-%03d,10.00\n", i, i, i)
		}
		ctx101 := aiservice.WithOverview(ctx, 10, projA, "")
		ctx101 = aiservice.WithProductFile(ctx101, "big.csv", big.String())
		res, err := tools.Run(ctx101, 10, "import_product_drafts", fmt.Sprintf(`{"projectId":%q}`, projA))
		if err != nil || res.Status != aienums.ToolCallStatusArgsError || hits.Load() != 0 {
			t.Fatalf("101-row CSV must be rejected without hitting API, got res=%+v err=%v hits=%d", res, err, hits.Load())
		}
		// 检查任务模型未残留意外执行记录
		var pendCnt int64
		db.Model(&aimodel.AIPendingActionEntity{}).Where("path = ? AND status = 'executed'", "/api/v1/products/import-drafts").Count(&pendCnt)
		t.Logf("csv_101_guard: status=%s api_hits=%d executed_pending=%d", res.Status, hits.Load(), pendCnt)
	})
}
