package routers_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	aicontract "go_wp/internal/module/ai/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsservice "go_wp/internal/module/analytics/service"
	commentdto "go_wp/internal/module/comment/dto"
	commenthttp "go_wp/internal/module/comment/inbound/http"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contentservice "go_wp/internal/module/content/service"
	imbotdto "go_wp/internal/module/imbot/dto"
	imbotenums "go_wp/internal/module/imbot/enums"
	imbotmodel "go_wp/internal/module/imbot/model"
	imbotservice "go_wp/internal/module/imbot/service"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	l10nservice "go_wp/internal/module/l10n/service"
	mediaservice "go_wp/internal/module/media/service"
	presentationservice "go_wp/internal/module/presentation/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	sysconfigservice "go_wp/internal/module/sysconfig/service"
	"go_wp/pkg/casbin"
	"go_wp/pkg/l10n"
	"go_wp/pkg/rls"
	"go_wp/pkg/storage/upload"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/webtest"
	"go_wp/public/test/support"
)

type stubProjectsLister struct {
	projectcontract.ProjectLister
	list []projectdto.ProjectResp
}

func (s stubProjectsLister) List(context.Context) ([]projectdto.ProjectResp, error) {
	return s.list, nil
}

// TestOPS005AnalyticsSummaryCanceledCtxAndInsertFailureReplay 验证：
// 1) 双工程均有待刷事件时，用已取消的 ctx 调 Summary/PathViews 不会丢弃另一工程事件；
// 2) InsertBatch 失败时事件回放至缓冲不丢，故障解除后再次 Flush 成功落库。
func TestOPS005AnalyticsSummaryCanceledCtxAndInsertFailureReplay(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projA, siteA, _ := seedProjectAndSite(t, db)
	projB, siteB, _ := seedProjectAndSite(t, db)

	svc := analyticsservice.NewService(db, stubProjectsLister{list: []projectdto.ProjectResp{
		{ID: projA, Name: "A"},
		{ID: projB, Name: "B"},
	}}, "ops005-pepper-0123456789abcdef0123")

	countViews := func(projID, path string) int64 {
		t.Helper()
		var n int64
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, projID); err != nil {
				return err
			}
			return tx.Raw(`SELECT COUNT(*) FROM page_views WHERE project_id = ? AND path = ?`, projID, path).Scan(&n).Error
		}); err != nil {
			t.Fatalf("count page_views(%s,%s): %v", projID, path, err)
		}
		return n
	}

	// 场景 1：双工程缓冲后，用已取消 ctx 调 Summary(projA) → FlushProject 立即持久化工程 A，
	// 不拖慢工程 A 也不丢弃工程 B 缓冲（随后显式 Flush 确认 B 仍完整落库）。
	_ = svc.Collect(ctx, &analyticsdto.CollectReq{ProjectID: projA, SiteID: siteA, Path: "/sum-a", Visitor: "v1"})
	_ = svc.Collect(ctx, &analyticsdto.CollectReq{ProjectID: projB, SiteID: siteB, Path: "/sum-b", Visitor: "v2"})
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	_, _ = svc.Summary(canceledCtx, &analyticsdto.SummaryReq{ProjectID: projA, SiteID: siteA})
	if got := countViews(projA, "/sum-a"); got != 1 {
		t.Fatalf("Summary(canceledCtx) 后工程 A 应落库 1 条，实际 %d", got)
	}
	if err := svc.Flush(ctx); err != nil {
		t.Fatalf("Flush after Summary(canceledCtx): %v", err)
	}
	if got := countViews(projB, "/sum-b"); got != 1 {
		t.Fatalf("Summary(canceledCtx) 不得丢弃工程 B 事件，实际落库 %d", got)
	}

	// 场景 2：PathViews 同样走 FlushProject(projA)，不因调用方 ctx 已取消而丢弃工程 A 或工程 B 缓冲。
	_ = svc.Collect(ctx, &analyticsdto.CollectReq{ProjectID: projA, SiteID: siteA, Path: "/pv-a", Visitor: "v3"})
	_ = svc.Collect(ctx, &analyticsdto.CollectReq{ProjectID: projB, SiteID: siteB, Path: "/pv-b", Visitor: "v4"})
	_, _ = svc.PathViews(canceledCtx, &analyticsdto.PathViewsReq{ProjectID: projA, Paths: []string{"/pv-a"}})
	if got := countViews(projA, "/pv-a"); got != 1 {
		t.Fatalf("PathViews(canceledCtx) 后工程 A 应落库 1 条，实际 %d", got)
	}
	if err := svc.Flush(ctx); err != nil {
		t.Fatalf("Flush after PathViews(canceledCtx): %v", err)
	}
	if got := countViews(projB, "/pv-b"); got != 1 {
		t.Fatalf("PathViews(canceledCtx) 不得丢弃工程 B 事件，实际落库 %d", got)
	}

	// 场景 3：用 DB 触发器让工程 B 的 InsertBatch 失败 → A 正常落库，B 回放保留在缓冲，恢复后重刷落库。
	if err := db.Exec(fmt.Sprintf(`
		CREATE OR REPLACE FUNCTION ops005_fail_proj_b() RETURNS trigger AS $$
		BEGIN
			IF NEW.project_id = '%s'::uuid THEN
				RAISE EXCEPTION 'ops005 injected insert failure';
			END IF;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql;
		DROP TRIGGER IF EXISTS trg_ops005_fail_proj_b ON page_views;
		CREATE TRIGGER trg_ops005_fail_proj_b BEFORE INSERT ON page_views
			FOR EACH ROW EXECUTE FUNCTION ops005_fail_proj_b();
	`, projB)).Error; err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	dropTrigger := func() {
		_ = db.Exec(`DROP TRIGGER IF EXISTS trg_ops005_fail_proj_b ON page_views; DROP FUNCTION IF EXISTS ops005_fail_proj_b();`)
	}
	t.Cleanup(func() {
		dropTrigger()
		_ = svc.Flush(context.Background())
	})

	_ = svc.Collect(ctx, &analyticsdto.CollectReq{ProjectID: projA, SiteID: siteA, Path: "/replay-a", Visitor: "v5"})
	_ = svc.Collect(ctx, &analyticsdto.CollectReq{ProjectID: projB, SiteID: siteB, Path: "/replay-b", Visitor: "v6"})
	if err := svc.Flush(ctx); err == nil {
		t.Fatal("触发器拒绝工程 B 插入时 Flush 必须返回错误")
	}
	if got := countViews(projA, "/replay-a"); got != 1 {
		t.Fatalf("工程 A 正常批不应受 B 失败影响，实际 %d", got)
	}
	if got := countViews(projB, "/replay-b"); got != 0 {
		t.Fatalf("注入失败时工程 B 不应已落库，实际 %d", got)
	}

	dropTrigger()
	if err := svc.Flush(ctx); err != nil {
		t.Fatalf("解除故障后重刷不应报错，实际 %v", err)
	}
	if got := countViews(projB, "/replay-b"); got != 1 {
		t.Fatalf("回放缓冲后工程 B 事件应成功落库 1 条，实际 %d", got)
	}
}

type captureSearchReader struct {
	calls int
	got   string
}

func (s *captureSearchReader) PublicSearch(_ context.Context, req *contentdto.PublicSearchReq) (*contentcontract.PublicSearchData, error) {
	s.calls++
	s.got = req.ProjectID
	return &contentcontract.PublicSearchData{}, nil
}

type captureCommentSvc struct {
	listCalls   int
	listProj    string
	submitCalls int
	submitProj  string
}

func (s *captureCommentSvc) ListApproved(_ context.Context, req *commentdto.ListReq) (*commentdto.ListResp, error) {
	s.listCalls++
	s.listProj = req.ProjectID
	return &commentdto.ListResp{}, nil
}

func (s *captureCommentSvc) Submit(_ context.Context, req *commentdto.SubmitReq) (*commentdto.SubmitResp, error) {
	s.submitCalls++
	s.submitProj = req.ProjectID
	return &commentdto.SubmitResp{}, nil
}

func (s *captureCommentSvc) AdminList(context.Context, *commentdto.AdminListReq) (*commentdto.AdminListResp, error) {
	return nil, nil
}
func (s *captureCommentSvc) Review(context.Context, *commentdto.ReviewReq) (*commentdto.ReviewResp, error) {
	return nil, nil
}
func (s *captureCommentSvc) EntityTypeLabels() []commentdto.EntityType {
	return nil
}
func (s *captureCommentSvc) IsRegisteredEntityType(string) bool { return true }

// TestCMS001PublicSearchAndCommentScopeIsolation 验证公开搜索与公开评论统一使用 host scope 工程归属。
func TestCMS001PublicSearchAndCommentScopeIsolation(t *testing.T) {
	projA := uuid.NewString()
	projB := uuid.NewString()
	siteA := uuid.NewString()

	setHostScope := func(c interface{ Set(string, any) }) {
		c.Set(builtin.SiteProjectIDKey, projA)
		c.Set(builtin.SiteIDKey, siteA)
	}

	// 公开搜索：跨站 projectId=B → 403 且不调服务
	searchStub := &captureSearchReader{}
	searchHandle := contenthttp.NewContentPublicHandle(searchStub)
	cmtStub := &captureCommentSvc{}
	cmtHandle := commenthttp.NewHandle(cmtStub, nil)
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.Use(func(c *web.Ctx) { setHostScope(c); c.Next() })
	r.Scene("content").JSON().GET("/api/public/search", searchHandle.Search)
	r.Scene("comment").JSON().GET("/api/public/comments", cmtHandle.PublicList)
	{
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/search?q=hi&projectId="+projB, nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("搜索传跨站 projectId=B 应返回 403，实际 %d %s", rec.Code, rec.Body.String())
		}
		if searchStub.calls != 0 {
			t.Fatalf("搜索跨站被拒时不得调用底层服务，实际 %d 次", searchStub.calls)
		}
	}
	// 公开搜索：未传 projectId → 自动绑定 A
	{
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/search?q=hi", nil))
		if rec.Code != http.StatusOK || searchStub.got != projA {
			t.Fatalf("搜索未传 projectId 应自动绑定 A(%s)，实际 code=%d got=%s body=%s", projA, rec.Code, searchStub.got, rec.Body.String())
		}
	}

	// 公开评论列表：跨站 projectId=B → 403；未传 → 自动绑定 A
	{
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/comments?entityType=article&entityId=e1&projectId="+projB, nil))
		if rec.Code != http.StatusForbidden || cmtStub.listCalls != 0 {
			t.Fatalf("评论列表跨站应返回 403 且不调服务，实际 code=%d calls=%d", rec.Code, cmtStub.listCalls)
		}
	}
	{
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/comments?entityType=article&entityId=e1", nil))
		if rec.Code != http.StatusOK || cmtStub.listProj != projA {
			t.Fatalf("评论列表未传 projectId 应自动绑定 A(%s)，实际 code=%d got=%s", projA, rec.Code, cmtStub.listProj)
		}
	}

	// 公开评论提交：跨站 projectId=B → 403；未传 → 自动绑定 A
	{
		body := fmt.Sprintf(`{"projectId":%q,"entityType":"article","entityId":"e1","body":"hello"}`, projB)
		req := httptest.NewRequest(http.MethodPost, "/api/public/comments", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		c := webtest.Context(req, rec)
		setHostScope(c)
		cmtHandle.PublicSubmit(c)
		if rec.Code != http.StatusForbidden || cmtStub.submitCalls != 0 {
			t.Fatalf("评论提交跨站应返回 403 且不调服务，实际 code=%d calls=%d", rec.Code, cmtStub.submitCalls)
		}
	}
	{
		body := `{"entityType":"article","entityId":"e1","body":"hello"}`
		req := httptest.NewRequest(http.MethodPost, "/api/public/comments", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		c := webtest.Context(req, rec)
		setHostScope(c)
		cmtHandle.PublicSubmit(c)
		if rec.Code != http.StatusOK || cmtStub.submitProj != projA {
			t.Fatalf("评论提交未传 projectId 应自动绑定 A(%s)，实际 code=%d got=%s body=%s", projA, rec.Code, cmtStub.submitProj, rec.Body.String())
		}
	}
}

// TestADM001DataRuleSaveMissingRuleNoOrphan 真实 PG 验证不存在规则保存分配时报错且不留孤儿记录。
func TestADM001DataRuleSaveMissingRuleNoOrphan(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	svc := adminservice.NewService(db)

	const missingRuleID uint64 = 999999
	err := svc.RuleAssignmentSave(ctx, &admindto.RuleAssignmentSaveReq{
		RuleID: missingRuleID,
		Assignments: []admindto.RuleAssignmentItem{
			{TargetType: 1, TargetID: 1},
		},
	})
	if err == nil || !errors.Is(err, adminenums.Err(adminenums.ErrRuleNotFound)) {
		t.Fatalf("不存在的规则保存分配应返回 ErrRuleNotFound，实际 %v", err)
	}
	var orphans int64
	if err := db.Raw(`SELECT COUNT(*) FROM sys_rule_assignment WHERE rule_id = ?`, missingRuleID).Scan(&orphans).Error; err != nil {
		t.Fatalf("count sys_rule_assignment: %v", err)
	}
	if orphans != 0 {
		t.Fatalf("不得留下孤儿分配记录，实际 %d 条", orphans)
	}

	// 正例：真实规则可正常保存分配。
	rule := &adminmodel.SysRuleEntity{
		RuleName: "ADM001 Test Rule",
		Domain:   "order",
		Config:   `{}`,
		Status:   adminmodel.RuleStatusEnabled,
	}
	if err := db.Create(rule).Error; err != nil {
		t.Fatalf("seed rule: %v", err)
	}
	if err := svc.RuleAssignmentSave(ctx, &admindto.RuleAssignmentSaveReq{
		RuleID: rule.ID,
		Assignments: []admindto.RuleAssignmentItem{
			{TargetType: 1, TargetID: 42},
		},
	}); err != nil {
		t.Fatalf("合法规则保存分配应成功，实际 %v", err)
	}
	var saved int64
	_ = db.Raw(`SELECT COUNT(*) FROM sys_rule_assignment WHERE rule_id = ?`, rule.ID).Scan(&saved)
	if saved != 1 {
		t.Fatalf("期望合法规则写入 1 条分配记录，实际 %d", saved)
	}
}

// TestADM002RoleUpdateEnqueueReplayablePolicyReload 真实 PG 验证
// RoleCreate/RoleUpdate 均在事务内写入 admin_side_effect_tasks(policy_reload)。
func TestADM002RoleUpdateEnqueueReplayablePolicyReload(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	// InitCasbin 会复用已安装的执行器。每轮使用当前测试库，销毁前恢复原执行器。
	t.Cleanup(casbin.InstallEnforcerForTest(nil))
	if err := casbin.InitCasbin(db); err != nil {
		t.Fatalf("InitCasbin: %v", err)
	}
	svc := adminservice.NewService(db)

	countTasks := func() int64 {
		t.Helper()
		var n int64
		if err := db.Raw(`SELECT COUNT(*) FROM admin_side_effect_tasks WHERE kind = ?`, adminmodel.SideEffectPolicyReload).Scan(&n).Error; err != nil {
			t.Fatalf("count side effect tasks: %v", err)
		}
		return n
	}

	before := countTasks()
	enabled := adminmodel.RoleStatusEnabled
	roleCode := "adm002_role_" + uuid.NewString()[:6]
	if err := svc.RoleCreate(ctx, &admindto.RoleCreateReq{
		RoleCode: roleCode,
		RoleName: "ADM002 Role",
		Status:   &enabled,
	}); err != nil {
		t.Fatalf("RoleCreate: %v", err)
	}
	afterCreate := countTasks()
	if afterCreate != before+1 {
		t.Fatalf("RoleCreate 启用角色应写入 1 条 policy_reload 待办，实际 delta=%d", afterCreate-before)
	}

	var role adminmodel.RoleEntity
	if err := db.Where("role_code = ?", roleCode).First(&role).Error; err != nil {
		t.Fatalf("load created role: %v", err)
	}
	if err := svc.RoleUpdate(ctx, &admindto.RoleUpdateReq{
		ID:       role.ID,
		RoleName: "ADM002 Role Disabled",
		Status:   adminmodel.RoleStatusDisabled,
	}); err != nil {
		t.Fatalf("RoleUpdate disable: %v", err)
	}
	afterUpdate := countTasks()
	if afterUpdate != afterCreate+1 {
		t.Fatalf("RoleUpdate 停用角色应再写入 1 条 policy_reload 待办，实际 delta=%d", afterUpdate-afterCreate)
	}

	// 已授权的资源不能通过编辑路由转移已有策略。
	code := "adm002." + uuid.NewString()
	perm := &adminmodel.MenuEntity{Title: "权限", PermissionCode: &code, Type: 2, Path: "/admin/old", Method: "GET", APIPath: "/api/old", APIMethod: "GET", Status: 1}
	if err := db.Create(perm).Error; err != nil {
		t.Fatal(err)
	}
	if err := casbin.ReplaceRolePermissions(roleCode, [][3]string{{perm.APIPath, perm.APIMethod, code}}); err != nil {
		t.Fatal(err)
	}
	svc.SetResourceRoutes([]admindto.ResourceRoute{{Path: "/admin/new", Method: "GET", APIPath: "/api/new", APIMethod: "GET", Navigable: true}})
	if err := svc.MenuUpdate(ctx, &admindto.MenuUpdateReq{ID: perm.ID, Title: perm.Title, Type: 2, Route: "GET /admin/new", Status: 1}); err == nil {
		t.Fatal("已分配的授权不应被转移")
	}
	if countTasks() != afterUpdate {
		t.Fatal("失败的修改不能触发策略重载")
	}
	// 核验待办可被幂等执行并标 processed_time。
	var unprocessed int64
	_ = db.Raw(`SELECT COUNT(*) FROM admin_side_effect_tasks WHERE kind = ? AND processed_time IS NULL`, adminmodel.SideEffectPolicyReload).Scan(&unprocessed)
	if unprocessed != 0 {
		t.Fatalf("FlushSideEffect 后所有 policy_reload 任务应已完成，实际未完成 %d 条", unprocessed)
	}
}

// TestCMS002ArticleDeleteAndBulkDeleteWithdrawTargets 验证单删/批删文章时同步撤回站点投放。
func TestCMS002ArticleDeleteAndBulkDeleteWithdrawTargets(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projID, siteID, _ := seedProjectAndSite(t, db)
	targetSvc := presentationservice.NewPublishTargetService(db)
	contentSvc := contentservice.NewService(db, nil, nil)
	contentSvc.Link(contentservice.ContentLinkDeps{Targets: targetSvc})

	seedPublishedArticle := func(slug string) string {
		t.Helper()
		id := uuid.NewString()
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, projID); err != nil {
				return err
			}
			return tx.Exec(`INSERT INTO contents (id, project_id, entity_type, slug, data, create_time, update_time)
				VALUES (?, ?, ?, ?, '{"title":"Art"}'::jsonb, now(), now())`, id, projID, contentcontract.EntityTypeArticle, slug).Error
		}); err != nil {
			t.Fatalf("seed article %s: %v", slug, err)
		}
		if _, err := targetSvc.SetTarget(ctx, projID, siteID, contentcontract.EntityTypeArticle, id, true, nil); err != nil {
			t.Fatalf("SetTarget %s: %v", slug, err)
		}
		return id
	}

	isTargetEnabled := func(entityID string) bool {
		t.Helper()
		var enabled bool
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, projID); err != nil {
				return err
			}
			return tx.Raw(`SELECT enabled FROM site_publish_targets WHERE project_id = ? AND site_id = ? AND entity_type = ? AND entity_id = ?`,
				projID, siteID, contentcontract.EntityTypeArticle, entityID).Scan(&enabled).Error
		}); err != nil {
			t.Fatalf("query target %s: %v", entityID, err)
		}
		return enabled
	}

	artSingle := seedPublishedArticle("art-single-" + uuid.NewString()[:6])
	artBulk1 := seedPublishedArticle("art-bulk1-" + uuid.NewString()[:6])
	artBulk2 := seedPublishedArticle("art-bulk2-" + uuid.NewString()[:6])

	if err := contentSvc.Delete(ctx, &contentdto.DeleteReq{ProjectID: projID, ID: artSingle}); err != nil {
		t.Fatalf("Delete single: %v", err)
	}
	if isTargetEnabled(artSingle) {
		t.Fatalf("单删文章后投放仍为 enabled")
	}

	if err := contentSvc.BulkDeleteArticles(ctx, projID, []string{artBulk1, artBulk2}); err != nil {
		t.Fatalf("BulkDeleteArticles: %v", err)
	}
	if isTargetEnabled(artBulk1) || isTargetEnabled(artBulk2) {
		t.Fatalf("批删文章后仍有投放处于 enabled")
	}
}

// TestCMS006MediaReplaceRollbackOnMetaFailure 验证换图时 DB 元数据写失败能原子恢复磁盘原文件且无残留备份。
func TestCMS006MediaReplaceRollbackOnMetaFailure(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	tmpDir := t.TempDir()
	if err := upload.Init(upload.Config{Enabled: true, DefaultProvider: "local", LocalDir: tmpDir, BaseURL: "http://127.0.0.1/uploads"}); err != nil {
		t.Fatalf("upload.Init: %v", err)
	}
	relKey := "media/cms006-orig.txt"
	origPath := filepath.Join(tmpDir, relKey)
	if err := os.MkdirAll(filepath.Dir(origPath), 0o755); err != nil {
		t.Fatal(err)
	}
	origContent := []byte("ORIGINAL-CMS006-BYTES")
	if err := os.WriteFile(origPath, origContent, 0o644); err != nil {
		t.Fatal(err)
	}

	var attID uint64
	if err := db.Raw(`INSERT INTO sys_attachment (file_name, file_path, file_size, file_type, storage_type, generation, status)
		VALUES ('cms006-orig.txt', ?, ?, 'file', 'local', 1, 1) RETURNING id`, relKey, len(origContent)).Scan(&attID).Error; err != nil {
		t.Fatalf("seed attachment: %v", err)
	}

	if err := db.Exec(`
		CREATE OR REPLACE FUNCTION cms006_fail_meta_update() RETURNS trigger AS $$
		BEGIN
			RAISE EXCEPTION 'cms006 injected meta update failure';
		END;
		$$ LANGUAGE plpgsql;
		DROP TRIGGER IF EXISTS trg_cms006_fail_meta ON sys_attachment;
		CREATE TRIGGER trg_cms006_fail_meta BEFORE UPDATE ON sys_attachment
			FOR EACH ROW EXECUTE FUNCTION cms006_fail_meta_update();
	`).Error; err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec(`DROP TRIGGER IF EXISTS trg_cms006_fail_meta ON sys_attachment; DROP FUNCTION IF EXISTS cms006_fail_meta_update();`)
	})

	// 构造 multipart.FileHeader。
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", `form-data; name="file"; filename="new.txt"`)
	h.Set("Content-Type", "text/plain")
	part, err := mw.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("REPLACED-BYTES-SHOULD-ROLLBACK")); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	fh := req.MultipartForm.File["file"][0]

	svc := mediaservice.NewService(db, nil)
	if _, err := svc.Replace(ctx, attID, fh); err == nil {
		t.Fatal("元数据写入失败时 Replace 必须返回错误")
	}

	gotBytes, err := os.ReadFile(origPath)
	if err != nil {
		t.Fatalf("读回原文件失败: %v", err)
	}
	if !bytes.Equal(gotBytes, origContent) {
		t.Fatalf("磁盘原文件未回滚：got=%q want=%q", gotBytes, origContent)
	}
	if _, err := os.Stat(origPath + ".replace-bak"); !os.IsNotExist(err) {
		t.Fatalf("回滚后不应残留 .replace-bak 备份文件，stat err=%v", err)
	}
}

// TestCMS009CountriesCacheInvalidation 验证国家清单缓存可通过 OnChanged/InvalidateCountries 即时刷新。
func TestCMS009CountriesCacheInvalidation(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	var svc *sysconfigservice.Service
	svc = sysconfigservice.NewService(db, func() {
		if svc != nil {
			svc.InvalidateCountries()
		}
	})

	// 准备一个可触发 SetGroup → OnChanged 的 sys_config 组。
	groupKey := "cms009_test_" + uuid.NewString()[:6]
	if err := db.Exec(`INSERT INTO sys_config (group_key, group_name, config_data, status, version, create_time, update_time)
		VALUES (?, 'CMS009 Test', '{"k":"v1"}'::jsonb, 1, 1, now(), now())`, groupKey).Error; err != nil {
		t.Fatalf("seed sys_config: %v", err)
	}

	findCN := func() string {
		t.Helper()
		for _, c := range svc.Countries(ctx, "zh-CN") {
			if c.Code == "CN" {
				return c.Label
			}
		}
		return ""
	}

	before := findCN()
	if before == "" {
		t.Fatal("seed 数据中未找到 CN 国家选项")
	}
	const updatedLabel = "中国-CMS009-新"
	if err := db.Exec(`UPDATE sys_area SET name_zh = ? WHERE code = 'CN'`, updatedLabel).Error; err != nil {
		t.Fatalf("update sys_area: %v", err)
	}
	// 失效前应命中缓存旧值。
	if got := findCN(); got != before {
		t.Fatalf("InvalidateCountries 前应命中缓存旧值 %q，实际 %q", before, got)
	}
	// SetGroup 触发 onChanged -> InvalidateCountries() 后应读回新值。
	if _, err := svc.SetGroup(ctx, &sysconfigdto.SetGroupReq{
		GroupKey: groupKey,
		Data:     map[string]any{"k": "v2"},
		Version:  1,
	}); err != nil {
		t.Fatalf("SetGroup: %v", err)
	}
	if got := findCN(); got != updatedLabel {
		t.Fatalf("OnChanged 触发 InvalidateCountries 后应读到新值 %q，实际 %q", updatedLabel, got)
	}
}

// TestOPS004DirectBindOperatorBoundary 验证机器人通讯录直连绑定的操作者边界：
// operatorID=0 或非超管代绑他人必须被拒；非超管自助绑定与超管代绑允许。
func TestOPS004DirectBindOperatorBoundary(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	svc := imbotservice.NewService(imbotservice.ServiceDeps{DB: db})
	botID := uuid.NewString()
	if err := db.Create(&imbotmodel.BotEntity{
		ID: botID, Name: "OPS004 Bot", Platform: "feishu", Status: 1,
		AppID: "cli_test", CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}).Error; err != nil {
		t.Fatalf("seed bot: %v", err)
	}

	reqForTarget2 := &imbotdto.DirectBindReq{
		BotID: botID, AdminUserID: 2, ExternalUserID: "ou_ext_2", ExternalName: "User2",
	}
	if err := svc.DirectBindAdmin(ctx, 0, false, reqForTarget2); !errors.Is(err, imbotenums.Err(imbotenums.ErrImBindDeny)) {
		t.Fatalf("operatorID=0 应返回 ErrImBindDeny，实际 %v", err)
	}
	if err := svc.DirectBindAdmin(ctx, 1, false, reqForTarget2); !errors.Is(err, imbotenums.Err(imbotenums.ErrImBindDeny)) {
		t.Fatalf("非超管代绑他人应返回 ErrImBindDeny，实际 %v", err)
	}
	if err := svc.DirectBindAdmin(ctx, 2, false, reqForTarget2); err != nil {
		t.Fatalf("非超管自助绑定本人应成功，实际 %v", err)
	}
	reqForTarget3 := &imbotdto.DirectBindReq{
		BotID: botID, AdminUserID: 3, ExternalUserID: "ou_ext_3", ExternalName: "User3",
	}
	if err := svc.DirectBindAdmin(ctx, 1, true, reqForTarget3); err != nil {
		t.Fatalf("超管代绑其他管理员应成功，实际 %v", err)
	}
}

type fakeEmbeddingAI struct{}

func (fakeEmbeddingAI) Embed(_ context.Context, req *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error) {
	vecs := make([][]float64, len(req.Input))
	for i := range vecs {
		v := make([]float64, 1536)
		v[0] = 1
		vecs[i] = v
	}
	return &aicontract.EmbeddingResult{Vectors: vecs}, nil
}

func (fakeEmbeddingAI) ListProviders(context.Context) ([]aicontract.Provider, error) { return nil, nil }

// TestOPS001KnowledgeBuildSpaceChunkBoundaries 用真实 PG（若启用 pgvector）验证 4999/5000/5001 分块边界。
func TestOPS001KnowledgeBuildSpaceChunkBoundaries(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	var vecCount int64
	if err := db.Table("pg_extension").Where("extname = ?", "vector").Count(&vecCount).Error; err != nil || vecCount == 0 {
		t.Skipf("当前测试 PG 未启用 pgvector 扩展（count=%d err=%v），跳过真实向量重建边界测试", vecCount, err)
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
			VALUES (?, ?, 'ops001-doc', 'OPS001 Doc', now(), now())`, docID, projID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO kb_document_versions (id, project_id, document_id, version_no, content, content_sha256, is_current, create_time)
			VALUES (?, ?, ?, 1, 'body', 'h1', true, now())`, verID, projID, docID).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO kb_embedding_spaces (id, project_id, space_key, name, provider_id, provider_key, model, dimensions, distance, normalization, status, create_time, update_time)
			VALUES (?, ?, 'ops001-space', 'Space', 1, 'fake', 'm1', 1536, 'cosine', 'l2', 'inactive', now(), now())`,
			spaceID, projID).Error
	}); err != nil {
		t.Fatalf("seed knowledge fixtures: %v", err)
	}

	svc := knowledgeservice.New(db, nil)
	svc.Link(knowledgeservice.KnowledgeLinkDeps{AI: fakeEmbeddingAI{}})

	setChunks := func(target int) {
		t.Helper()
		if err := db.Transaction(func(tx *gorm.DB) error {
			if err := rls.ScopeTx(tx, projID); err != nil {
				return err
			}
			var cur int
			if err := tx.Raw(`SELECT COUNT(*) FROM kb_chunks WHERE project_id = ?`, projID).Scan(&cur).Error; err != nil {
				return err
			}
			if cur >= target {
				return nil
			}
			return tx.Exec(`INSERT INTO kb_chunks (id, project_id, document_id, document_version_id, chunk_no, content, start_offset, end_offset, create_time)
				SELECT gen_random_uuid(), ?::uuid, ?::uuid, ?::uuid, g, 'chunk', 0, 5, now()
				FROM generate_series(?::int, ?::int) AS g`, projID, docID, verID, cur, target-1).Error
		}); err != nil {
			t.Fatalf("setChunks(%d): %v", target, err)
		}
	}

	readSpaceStatus := func() (status, lastErr string) {
		t.Helper()
		_ = db.Transaction(func(tx *gorm.DB) error {
			_ = rls.ScopeTx(tx, projID)
			return tx.Raw(`SELECT status, last_error FROM kb_embedding_spaces WHERE project_id = ? AND id = ?`, projID, spaceID).
				Row().Scan(&status, &lastErr)
		})
		return
	}

	setChunks(4999)
	if err := svc.BuildSpace(ctx, projID, spaceID); err != nil {
		t.Fatalf("4999 分块应允许构建成功，实际 %v", err)
	}
	if st, _ := readSpaceStatus(); st != "active" {
		t.Fatalf("4999 分块构建后应为 active，实际 %q", st)
	}

	setChunks(5000)
	if err := svc.BuildSpace(ctx, projID, spaceID); err != nil {
		t.Fatalf("5000 分块边界应允许构建成功，实际 %v", err)
	}
	if st, _ := readSpaceStatus(); st != "active" {
		t.Fatalf("5000 分块构建后应为 active，实际 %q", st)
	}

	setChunks(5001)
	if err := svc.BuildSpace(ctx, projID, spaceID); err == nil {
		t.Fatal("5001 分块必须拒绝重建并报错")
	}
	st, lastErr := readSpaceStatus()
	if st != "inactive" || lastErr != "chunk_limit_exceeded" {
		t.Fatalf("5001 分块应置 inactive/chunk_limit_exceeded，实际 status=%q last_error=%q", st, lastErr)
	}
	var keptVectors int64
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		return tx.Raw(`SELECT COUNT(*) FROM kb_chunk_embeddings WHERE project_id = ? AND space_id = ?`, projID, spaceID).Scan(&keptVectors).Error
	}); err != nil {
		t.Fatalf("count embeddings: %v", err)
	}
	if keptVectors != 5000 {
		t.Fatalf("5001 超限拒绝后不应删除原有 5000 条向量，实际 %d 条", keptVectors)
	}
}

type slowCancelProvider struct {
	entityID string
}

func (p *slowCancelProvider) EntityType() string { return "cms005_demo" }
func (p *slowCancelProvider) VerifyOwner(_ context.Context, _ *gorm.DB, _, entityID string) error {
	if entityID != p.entityID {
		return l10n.ErrNotFound
	}
	return nil
}
func (p *slowCancelProvider) Slots(_ context.Context, _ *gorm.DB, _, entityID string) ([]l10n.SourceSlot, error) {
	if entityID != p.entityID {
		return nil, l10n.ErrNotFound
	}
	return []l10n.SourceSlot{{Path: "title", Text: "原标题", Kind: l10n.KindPlain}}, nil
}

type cancelOnCallTranslator struct {
	onCall func()
}

func (t *cancelOnCallTranslator) TranslateSlot(_ context.Context, _ l10n.TranslateInput) (l10n.TranslateOutput, error) {
	if t.onCall != nil {
		t.onCall()
	}
	return l10n.TranslateOutput{Text: "Late Draft Text", ProviderKey: "stub", Model: "m1"}, nil
}

// TestCMS005CanceledRunningJobDropsLateDraft 端到端验证：
// 翻译作业在 running 态被取消后，迟到的翻译结果不得提交草稿且作业保持 canceled。
func TestCMS005CanceledRunningJobDropsLateDraft(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projID, _, _ := seedProjectAndSite(t, db)
	entityID := uuid.NewString()

	reg := l10n.NewRegistry()
	if err := reg.RegisterProvider(&slowCancelProvider{entityID: entityID}); err != nil {
		t.Fatalf("RegisterProvider: %v", err)
	}
	var svc *l10nservice.Service
	canceled := false
	tr := &cancelOnCallTranslator{
		onCall: func() {
			if canceled {
				return
			}
			canceled = true
			if n, err := svc.CancelEntity(ctx, projID, "cms005_demo", entityID); err != nil || n == 0 {
				t.Errorf("运行中取消作业失败：n=%d err=%v", n, err)
			}
		},
	}
	svc = l10nservice.New(l10nservice.Deps{
		DB:         db,
		Registry:   reg,
		Translator: tr,
		Locales:    func(context.Context, string) ([]string, string) { return []string{"zh-CN", "en-US"}, "zh-CN" },
		ProjectIDs: func(context.Context) ([]string, error) { return []string{projID}, nil },
	})
	if _, err := svc.SaveSettings(ctx, l10nservice.SettingsInput{
		ProjectID: projID, MaxConcurrency: 1, BatchLimit: 5,
	}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	queued, err := svc.EnqueueEntity(ctx, projID, "cms005_demo", entityID, l10nservice.EnqueueOptions{
		Mode: "manual", Langs: []string{"en-US"},
	})
	if err != nil || queued != 1 {
		t.Fatalf("EnqueueEntity: queued=%d err=%v", queued, err)
	}
	if _, err := svc.RunOnce(ctx); err != nil && !strings.Contains(err.Error(), "作业已取消或租约已失效") {
		t.Fatalf("RunOnce 返回了非预期错误: %v", err)
	}
	if !canceled {
		t.Fatal("未触发运行中取消钩子")
	}

	var draftCount int64
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		return tx.Raw(`SELECT COUNT(*) FROM sys_localization WHERE project_id = ? AND entity_id = ?`, projID, entityID).Scan(&draftCount).Error
	}); err != nil {
		t.Fatalf("count drafts: %v", err)
	}
	if draftCount != 0 {
		t.Fatalf("已取消作业的迟到结果不得落草稿，实际 %d 条", draftCount)
	}

	var jobStatus string
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		return tx.Raw(`SELECT status FROM sys_l10n_job WHERE project_id = ? AND entity_id = ? LIMIT 1`, projID, entityID).Scan(&jobStatus).Error
	}); err != nil {
		t.Fatalf("query job status: %v", err)
	}
	if jobStatus != "canceled" {
		t.Fatalf("作业状态应保持 canceled，实际 %q", jobStatus)
	}
}
