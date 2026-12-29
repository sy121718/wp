package routers_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	admindto "go_wp/internal/module/admin/dto"
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	aicontract "go_wp/internal/module/ai/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	imbotdto "go_wp/internal/module/imbot/dto"
	imbotmodel "go_wp/internal/module/imbot/model"
	imbotservice "go_wp/internal/module/imbot/service"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationservice "go_wp/internal/module/presentation/service"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubcontract "go_wp/internal/module/publication/contract"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/casbin"
	"go_wp/pkg/facing"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

// TestADM002PolicyReloadFailureAndReplay 注入首次 ReloadPolicy 失败，
// 验证 admin_side_effect_tasks 保留待办并在故障解除后由 ReplaySideEffects 幂等收敛。
func TestADM002PolicyReloadFailureAndReplay(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	// 重置全局 enforcer，确保初始化绑定到当前测试独立的 PG 实例而非前序已关闭的测试库。
	prevEnforcer := casbin.InstallEnforcerForTest(nil)
	t.Cleanup(func() { prevEnforcer() })
	if err := casbin.InitCasbin(db); err != nil {
		t.Fatalf("InitCasbin: %v", err)
	}
	svc := adminservice.NewService(db)

	roleCode := "adm002_replay_" + uuid.NewString()[:6]
	enabled := adminmodel.RoleStatusEnabled

	// 临时置空 enforcer 使 FlushSideEffect 内的第一次 ReloadPolicy 失败（ActivateRoleTx 仅操作事务表）。
	restore := casbin.InstallEnforcerForTest(nil)
	restored := false
	t.Cleanup(func() {
		if !restored {
			restore()
		}
	})

	if err := svc.RoleCreate(ctx, &admindto.RoleCreateReq{
		RoleCode: roleCode,
		RoleName: "ADM002 Replay Role",
		Status:   &enabled,
	}); err != nil {
		t.Fatalf("首次重载失败时 RoleCreate 仍应提交成功，实际 %v", err)
	}

	var task adminmodel.SideEffectTaskEntity
	if err := db.Where("kind = ? AND processed_time IS NULL", adminmodel.SideEffectPolicyReload).
		Order("id DESC").First(&task).Error; err != nil {
		t.Fatalf("首次 ReloadPolicy 失败后应保留未完成的 policy_reload 任务: %v", err)
	}
	if task.ProcessedTime != nil {
		t.Fatalf("失败任务不应已标记 processed_time: %+v", task)
	}
	if task.Attempts != 1 || !strings.Contains(task.LastError, "casbin 未初始化") {
		t.Fatalf("失败任务应记录尝试次数与失败原因，实际 attempts=%d last_error=%q", task.Attempts, task.LastError)
	}

	// 解除故障：恢复 enforcer 后调用重放，任务应成功收敛且策略生效。
	restore()
	restored = true

	n, err := svc.ReplaySideEffects(ctx)
	if err != nil {
		t.Fatalf("ReplaySideEffects 失败: %v", err)
	}
	if n < 1 {
		t.Fatalf("ReplaySideEffects 应至少重放 1 条待办，实际 %d", n)
	}

	var after adminmodel.SideEffectTaskEntity
	if err := db.First(&after, task.ID).Error; err != nil {
		t.Fatalf("读回任务失败: %v", err)
	}
	if after.ProcessedTime == nil {
		t.Fatalf("重放成功后 processed_time 不得为空: %+v", after)
	}
	if after.LastError != "" || after.Attempts != 2 {
		t.Fatalf("重放成功后应清空 last_error 并累计 attempts=2，实际 last_error=%q attempts=%d", after.LastError, after.Attempts)
	}

	// 验证策略确实已加载进内存 enforcer（g2: roleCode -> active）。
	e := casbin.GetEnforcer()
	ok, err := e.HasNamedGroupingPolicy("g2", roleCode, "active")
	if err != nil || !ok {
		t.Fatalf("重放后 enforcer 应包含角色启用标记 g2(%s, active)，实际 ok=%v err=%v", roleCode, ok, err)
	}

	// 幂等再重放一次：无待办重复处理。
	n2, err := svc.ReplaySideEffects(ctx)
	if err != nil || n2 != 0 {
		t.Fatalf("收敛后再次 ReplaySideEffects 应返回 (0, nil)，实际 (%d, %v)", n2, err)
	}
}

// TestCMS002TwoSiteTwoLocaleDeleteAndBulkDeleteWithdraw 真实 PG 验证两站两语场景下：
// 单删与批删均会禁用两站全部 site_publish_targets、登记并收尾 withdraw_target 回执、
// 清理物理软链；同时显式校验既有 l10n 译文边界（当前不自动删除 sys_localization）。
func TestCMS002TwoSiteTwoLocaleDeleteAndBulkDeleteWithdraw(t *testing.T) {
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	projects := projectservice.NewService(db)
	siteSvc := projectservice.NewSiteService(db, nil)
	proj, err := projects.Create(ctx, &projectdto.CreateReq{Name: "CMS002 两站两语工程"})
	if err != nil {
		t.Fatal(err)
	}
	siteA, err := siteSvc.GetDefaultSite(ctx, proj.ID)
	if err != nil {
		t.Fatal(err)
	}
	siteB, err := siteSvc.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID:     proj.ID,
		Code:          "site-b-" + uuid.NewString()[:6],
		Name:          "站点B",
		PrimaryDomain: "b-" + uuid.NewString()[:6] + ".example.test",
		DefaultLang:   "zh-CN",
		EnabledLangs:  []string{"zh-CN", "en-US"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 给工程配置双语（zh-CN + en-US）。
	for idx, loc := range []struct {
		lang string
		def  bool
	}{
		{"zh-CN", true},
		{"en-US", false},
	} {
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, proj.ID); err != nil {
				return err
			}
			return tx.Exec(`INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time)
				VALUES (?, ?, ?, ?, true, now(), now())
				ON CONFLICT (project_id, lang) DO UPDATE SET enabled = true`,
				proj.ID, loc.lang, idx, loc.def).Error
		}); err != nil {
			t.Fatalf("seed locale %s: %v", loc.lang, err)
		}
	}

	contentSvc := contentservice.NewService(db, nil, nil)
	registry := core.NewEntitySourceRegistry()
	if err := contentSvc.RegisterEntityTypes(registry); err != nil {
		t.Fatal(err)
	}
	tplSvc := contenttemplateservice.NewService(db, projects, registry)
	if _, err := tplSvc.Create(ctx, &contenttemplatedto.CreateReq{
		ProjectID: proj.ID, EntityType: contentcontract.EntityTypeArticle, Name: "CMS002模板",
		DraftDocument: []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h1","type":"core.heading","props":{"text":"hello"}}]}`),
	}); err != nil {
		t.Fatal(err)
	}
	pubSvc := pubservice.NewService(db)
	targets := presentationservice.NewPublishTargetService(db)
	targets.Link(presentationservice.PublishTargetLinkDeps{
		Routes: pubSvc, Projects: projects, PathLocker: publish.DefaultPathLocker(),
	})
	presSvc := presentationservice.NewService(db, tplSvc, registry, projects, nil, pubSvc, presentationservice.WithPerformanceAudit(support.MobileAudit))
	presSvc.Link(presentationservice.PresentationLinkDeps{Sites: siteSvc, Targets: targets})
	contentSvc.Link(contentservice.ContentLinkDeps{Targets: targets})

	publishArticleTwoSites := func(slug string) string {
		t.Helper()
		art, err := contentSvc.Create(ctx, &contentdto.CreateReq{
			ProjectID: proj.ID, EntityType: contentcontract.EntityTypeArticle, Slug: slug,
			Data:               map[string]any{"title": "双站双语-" + slug},
			TargetSitesPresent: "1", TargetSiteIDs: []string{siteA.ID, siteB.ID},
		})
		if err != nil {
			t.Fatalf("create article %s: %v", slug, err)
		}
		for _, sid := range []string{siteA.ID, siteB.ID} {
			if _, err := presSvc.CreateInstance(ctx, &presentationdto.CreateInstanceReq{
				ProjectID: proj.ID, SiteID: sid, EntityType: contentcontract.EntityTypeArticle,
				EntityID: art.ID, URLPath: "/articles/" + slug,
			}); err != nil {
				t.Fatalf("CreateInstance(%s, %s): %v", slug, sid, err)
			}
			if _, err := presSvc.Rebuild(ctx, &presentationdto.RebuildReq{
				ProjectID: proj.ID, SiteID: sid, EntityID: art.ID,
			}); err != nil {
				t.Fatalf("Rebuild(%s, %s): %v", slug, sid, err)
			}
			space, err := publish.SpaceRoot(publish.ActiveRoot(), sid)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(filepath.Join(space, "articles", slug)); err != nil {
				t.Fatalf("发布后应存在物理软链 site=%s slug=%s: %v", sid, slug, err)
			}
		}
		// 写入一条 en-US 已审译文，验证既有 l10n 边界（删除文章不自动清理 sys_localization）。
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, proj.ID); err != nil {
				return err
			}
			return tx.Exec(`INSERT INTO sys_localization
				(project_id, entity_type, entity_id, slot_path, lang, field_kind,
				 approved_text, approved_source_hash, approved_source_text, approved_engine, approved_at,
				 row_token, version, update_time)
				VALUES (?, 'article', ?, 'title', 'en-US', 'plain',
				 'Translated', repeat('a', 64), '原标题', 'manual', now(),
				 gen_random_uuid(), 1, now())`,
				proj.ID, art.ID).Error
		}); err != nil {
			t.Fatalf("seed sys_localization for %s: %v", slug, err)
		}
		return art.ID
	}

	assertWithdrawn := func(slug, artID string) {
		t.Helper()
		var enabledCount int64
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, proj.ID); err != nil {
				return err
			}
			return tx.Raw(`SELECT COUNT(*) FROM site_publish_targets
				WHERE project_id = ? AND entity_type = 'article' AND entity_id = ? AND enabled = true`,
				proj.ID, artID).Scan(&enabledCount).Error
		}); err != nil {
			t.Fatal(err)
		}
		if enabledCount != 0 {
			t.Fatalf("文章 %s 删除后两站投放应全部禁用，仍有 %d 条 enabled", slug, enabledCount)
		}
		var totalReceipts, pendingReceipts int64
		if err := db.Raw(`SELECT COUNT(*) FROM publication_receipts
			WHERE action = ? AND receipt_data->>'entityId' = ?`,
			pubcontract.ReceiptActionWithdrawTarget, artID).Scan(&totalReceipts).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Raw(`SELECT COUNT(*) FROM publication_receipts
			WHERE action = ? AND receipt_state = 'pending' AND receipt_data->>'entityId' = ?`,
			pubcontract.ReceiptActionWithdrawTarget, artID).Scan(&pendingReceipts).Error; err != nil {
			t.Fatal(err)
		}
		if totalReceipts < 2 || pendingReceipts != 0 {
			t.Fatalf("文章 %s 应记录两站撤回回执并全部收尾，实际 total=%d pending=%d", slug, totalReceipts, pendingReceipts)
		}
		for _, sid := range []string{siteA.ID, siteB.ID} {
			space, err := publish.SpaceRoot(publish.ActiveRoot(), sid)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(filepath.Join(space, "articles", slug)); !os.IsNotExist(err) {
				t.Fatalf("文章 %s 删除后站点 %s 物理软链应被清理，lstat err=%v", slug, sid, err)
			}
		}
		// 既有边界记录：sys_localization 译文当前保留（不随文章删除级联清理）。
		var l10nCount int64
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, proj.ID); err != nil {
				return err
			}
			return tx.Raw(`SELECT COUNT(*) FROM sys_localization WHERE project_id = ? AND entity_type = 'article' AND entity_id = ?`,
				proj.ID, artID).Scan(&l10nCount).Error
		}); err != nil {
			t.Fatal(err)
		}
		if l10nCount != 1 {
			t.Fatalf("既有 l10n 策略边界：sys_localization 应保留 1 条，实际 %d", l10nCount)
		}
	}

	singleSlug := "cms002-single-" + uuid.NewString()[:6]
	bulkSlug1 := "cms002-bulk1-" + uuid.NewString()[:6]
	bulkSlug2 := "cms002-bulk2-" + uuid.NewString()[:6]

	artSingle := publishArticleTwoSites(singleSlug)
	artBulk1 := publishArticleTwoSites(bulkSlug1)
	artBulk2 := publishArticleTwoSites(bulkSlug2)

	if err := contentSvc.Delete(ctx, &contentdto.DeleteReq{ProjectID: proj.ID, ID: artSingle}); err != nil {
		t.Fatalf("单删文章失败: %v", err)
	}
	assertWithdrawn(singleSlug, artSingle)

	if err := contentSvc.BulkDeleteArticles(ctx, proj.ID, []string{artBulk1, artBulk2}); err != nil {
		t.Fatalf("批删文章失败: %v", err)
	}
	assertWithdrawn(bulkSlug1, artBulk1)
	assertWithdrawn(bulkSlug2, artBulk2)
}

type hookEmbeddingAI struct {
	embedFn func(ctx context.Context, req *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error)
}

func (h *hookEmbeddingAI) Embed(ctx context.Context, req *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error) {
	return h.embedFn(ctx, req)
}

func (h *hookEmbeddingAI) ListProviders(context.Context) ([]aicontract.Provider, error) {
	return nil, nil
}

func makeUnitVectors(n int) *aicontract.EmbeddingResult {
	vecs := make([][]float64, n)
	for i := range vecs {
		v := make([]float64, 1536)
		v[0] = 1
		vecs[i] = v
	}
	return &aicontract.EmbeddingResult{Vectors: vecs}
}

// TestOPS002KnowledgeBuildSpaceCancelAndReentryGuard 验证：
// 1) 调用方 ctx 在构建中途取消后，状态通过 WithoutCancel+5s 超时可靠收敛到 inactive（build_canceled），不卡 building；
// 2) 同一 space 正在 building 时，并发重复触发被原子拒绝（HTTP 409）。
func TestOPS002KnowledgeBuildSpaceCancelAndReentryGuard(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	var vecCount int64
	if err := db.Table("pg_extension").Where("extname = ?", "vector").Count(&vecCount).Error; err != nil || vecCount == 0 {
		t.Skipf("当前测试 PG 未启用 pgvector 扩展（count=%d err=%v），跳过 OPS-002 真实 PG 测试", vecCount, err)
	}
	ctx := context.Background()
	projID, _, _ := seedProjectAndSite(t, db)
	docID := uuid.NewString()
	verID := uuid.NewString()
	spaceID := uuid.NewString()

	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO kb_documents (id, project_id, doc_key, title, create_time, update_time)
			VALUES (?, ?, 'ops002-doc', 'OPS002 Doc', now(), now())`, docID, projID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO kb_document_versions (id, project_id, document_id, version_no, content, content_sha256, is_current, create_time)
			VALUES (?, ?, ?, 1, 'body', 'h2', true, now())`, verID, projID, docID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO kb_chunks (id, project_id, document_id, document_version_id, chunk_no, content, start_offset, end_offset, create_time)
			VALUES (gen_random_uuid(), ?, ?, ?, 0, 'ops002 chunk', 0, 12, now())`, projID, docID, verID).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO kb_embedding_spaces (id, project_id, space_key, name, provider_id, provider_key, model, dimensions, distance, normalization, status, create_time, update_time)
			VALUES (?, ?, 'ops002-space', 'Space', 1, 'fake', 'm1', 1536, 'cosine', 'l2', 'inactive', now(), now())`,
			spaceID, projID).Error
	}); err != nil {
		t.Fatalf("seed OPS-002 fixtures: %v", err)
	}

	readStatus := func() (status, lastErr string) {
		t.Helper()
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, projID); err != nil {
				return err
			}
			return tx.Raw(`SELECT status, last_error FROM kb_embedding_spaces WHERE project_id = ? AND id = ?`, projID, spaceID).
				Row().Scan(&status, &lastErr)
		}); err != nil {
			t.Fatalf("readStatus: %v", err)
		}
		return
	}

	// 场景 1：Embed 期间请求 ctx 被取消 -> 不得卡在 building，须落 inactive/build_canceled。
	cancelCtx, cancel := context.WithCancel(ctx)
	svcCancel := knowledgeservice.New(db, nil)
	svcCancel.Link(knowledgeservice.KnowledgeLinkDeps{
		AI: &hookEmbeddingAI{
			embedFn: func(_ context.Context, req *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error) {
				cancel()
				return makeUnitVectors(len(req.Input)), nil
			},
		},
	})
	if err := svcCancel.BuildSpace(cancelCtx, projID, spaceID); !errors.Is(err, context.Canceled) {
		t.Fatalf("构建中途取消 ctx 应返回 context.Canceled，实际 %v", err)
	}
	if st, lastErr := readStatus(); st != "inactive" || lastErr != "build_canceled" {
		t.Fatalf("ctx 取消后应落 inactive/build_canceled，实际 status=%q last_error=%q", st, lastErr)
	}

	// 场景 2：并发防重入 -> 首个构建处于 building 期间，第二次并发触发立即被拒（409）。
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	svcBlock := knowledgeservice.New(db, nil)
	svcBlock.Link(knowledgeservice.KnowledgeLinkDeps{
		AI: &hookEmbeddingAI{
			embedFn: func(_ context.Context, req *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error) {
				once.Do(func() { close(entered) })
				<-release
				return makeUnitVectors(len(req.Input)), nil
			},
		},
	})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- svcBlock.BuildSpace(ctx, projID, spaceID)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("首个 BuildSpace 未进入 Embed 阶段")
	}

	errDup := svcBlock.BuildSpace(ctx, projID, spaceID)
	if errDup == nil {
		close(release)
		<-firstDone
		t.Fatal("同 space building 时并发重复触发必须被拒绝")
	}
	if status, ok := facing.StatusOf(errDup); !ok || status != http.StatusConflict {
		close(release)
		<-firstDone
		t.Fatalf("并发重复触发应返回 409 Conflict，实际 status=%d ok=%v err=%v", status, ok, errDup)
	}

	close(release)
	if err := <-firstDone; err != nil {
		t.Fatalf("首个 BuildSpace 放行后应成功完成，实际 %v", err)
	}
	if st, _ := readStatus(); st != "active" {
		t.Fatalf("首个构建完成后状态应为 active，实际 %q", st)
	}
}

// TestOPS004DirectBindAllowWriteFalse 真实 PG 验证 DirectBindAdmin 支持显式 AllowWrite=false / true / nil 默认兼容。
func TestOPS004DirectBindAllowWriteFalse(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	svc := imbotservice.NewService(imbotservice.ServiceDeps{DB: db})

	botID := uuid.NewString()
	if err := db.Create(&imbotmodel.BotEntity{
		ID: botID, Name: "OPS004 Final Bot", Platform: "feishu", Status: 1,
		AppID: "cli_ops004_final", CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}).Error; err != nil {
		t.Fatalf("seed bot: %v", err)
	}

	readOnly := false
	readWrite := true
	cases := []struct {
		extID      string
		adminID    uint64
		allowWrite *bool
		want       bool
	}{
		{"ou_ro_pg", 10, &readOnly, false},
		{"ou_rw_pg", 11, &readWrite, true},
		{"ou_default_pg", 12, nil, true},
	}
	for _, tc := range cases {
		if err := svc.DirectBindAdmin(ctx, tc.adminID, false, &imbotdto.DirectBindReq{
			BotID:          botID,
			AdminUserID:    tc.adminID,
			ExternalUserID: tc.extID,
			ExternalName:   tc.extID,
			AllowWrite:     tc.allowWrite,
		}); err != nil {
			t.Fatalf("DirectBindAdmin(%s): %v", tc.extID, err)
		}
		var got bool
		if err := db.Raw(`SELECT allow_write FROM im_admin_bindings WHERE bot_id = ? AND external_user_id = ?`,
			botID, tc.extID).Scan(&got).Error; err != nil {
			t.Fatalf("query allow_write(%s): %v", tc.extID, err)
		}
		if got != tc.want {
			t.Fatalf("binding %s allow_write 不符: got=%v want=%v", tc.extID, got, tc.want)
		}
		resp, err := svc.FindBindingByExternal(ctx, botID, tc.extID)
		if err != nil || resp == nil || resp.AllowWrite != tc.want {
			t.Fatalf("FindBindingByExternal(%s) 不符: resp=%+v err=%v want=%v", tc.extID, resp, err, tc.want)
		}
	}
}
