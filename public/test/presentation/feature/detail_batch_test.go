package feature

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contentservice "go_wp/internal/module/content/service"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationservice "go_wp/internal/module/presentation/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/internal/templates"
	"go_wp/pkg/facing"
	"go_wp/pkg/publish"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type interruptedDetailSwitch struct {
	cancel context.CancelFunc
	calls  int
}

func (l *interruptedDetailSwitch) WithPaths(_ []string, fn func() error) error {
	l.calls++
	if l.calls == 1 {
		l.cancel()
		return fn()
	}
	return errors.New("第二种语言切换失败")
}

// TestArticleDetailBatchForeignTarget 即便本工程路由仍指向原实例，也不能覆盖或撤掉邻工程的页面。
func TestArticleDetailBatchForeignTarget(t *testing.T) {
	f := newMenuFenceFixture(t)
	ctx := t.Context()
	other, err := f.model.GetPublication(ctx, newMenuFenceProject(t, f), "zh-CN")
	if err != nil {
		t.Fatal(err)
	}
	own, err := f.model.GetPublication(ctx, f.instance, "zh-CN")
	if err != nil {
		t.Fatal(err)
	}
	fs := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}
	foreign := publish.ArtifactLocator(other.ArtifactHash)
	if err := fs.Activate(own.ActivePath, foreign); err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		state, inspectErr := fs.Inspect(own.ActivePath)
		if err == nil || inspectErr != nil || state.Locator == nil || *state.Locator != foreign {
			t.Fatalf("批次不能接管外来产物：%v %+v %v", err, state, inspectErr)
		}
	}
	check(f.pres.PublishDetails(ctx, f.projectID, "article", []presentationcontract.DetailTarget{{EntityID: f.entity}}))
	check(f.pres.UnpublishDetails(ctx, f.projectID, "article", []string{f.entity}))
	_, _ = f.pres.ConvergePendingReceipts(ctx)
	if state, err := fs.Inspect(own.ActivePath); err != nil || state.Locator == nil || *state.Locator != foreign {
		t.Fatalf("重放不应改变邻工程产物：%+v %v", state, err)
	}
}

// TestArticleDetailBatchPartialActivation 验证请求取消不会打断已提交的首条激活，剩余语种可单独重放。
func TestArticleDetailBatchPartialActivation(t *testing.T) {
	f := newMenuFenceFixture(t)
	if err := f.db.Exec(`INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time)
		VALUES (?, 'zh-CN', 0, true, true, now(), now()), (?, 'en-US', 1, false, true, now(), now()) ON CONFLICT (project_id,lang) DO NOTHING`, f.projectID, f.projectID).Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	locker := &interruptedDetailSwitch{cancel: cancel}
	f.pres.Link(presentationservice.PresentationLinkDeps{PathLocker: locker})
	err := f.pres.PublishDetails(ctx, f.projectID, "article", []presentationcontract.DetailTarget{{EntityID: f.entity}})
	if fact, ok := facing.FactOf(err); !ok || fact.Key != presentationenums.ErrAccessPending || locker.calls != 2 || ctx.Err() == nil {
		t.Fatalf("应在第二次切换留下回执：%v，切换次数=%d", err, locker.calls)
	}
	f.pres.Link(presentationservice.PresentationLinkDeps{PathLocker: publish.NewProcessPathLocker()})
	if n, err := f.pres.ConvergePendingReceipts(t.Context()); err != nil || n != 1 {
		t.Fatalf("仅第二种语言需要重放：%d %v", n, err)
	}
	fs := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}
	for _, lang := range []string{"zh-CN", "en-US"} {
		row, err := f.model.GetPublication(t.Context(), f.instance, lang)
		if err != nil {
			t.Fatal(err)
		}
		art, _, err := fs.ActiveArtifact(&publish.LocalStore{Root: publish.DefaultArtifactRoot()}, row.ActivePath)
		if err != nil || art == nil || art.Hash != row.ArtifactHash || art.Manifest.Lang != lang || art.Manifest.SourceID != f.instance {
			t.Fatalf("%s 访问面未收敛：%v", lang, err)
		}
	}
}

// TestArticleDetailBatchAccessReplay 切断路径锁模拟提交后访问面不可写，用新服务重放，不能依赖进程内状态。
func TestArticleDetailBatchAccessReplay(t *testing.T) {
	f := newMenuFenceFixture(t)
	ctx := t.Context()
	second, err := contentservice.NewService(f.db, nil, nil).Create(ctx, &contentdto.CreateReq{
		ProjectID: f.projectID, EntityType: "article", Slug: "access-second", Data: map[string]any{"title": "第二篇"},
	})
	if err != nil {
		t.Fatal(err)
	}
	targets := []presentationcontract.DetailTarget{{EntityID: f.entity}, {EntityID: second.ID, DefaultPath: "/access-second"}}
	pending := func(err error) {
		t.Helper()
		if fact, ok := facing.FactOf(err); !ok || fact.Key != presentationenums.ErrAccessPending {
			t.Fatalf("必须区分已提交待同步和未提交：%v", err)
		}
	}
	replay := func(want int) {
		t.Helper()
		svc := presentationservice.NewService(f.db, nil, nil, nil, nil, pubservice.NewService(f.db))
		svc.Link(presentationservice.PresentationLinkDeps{PathLocker: publish.NewProcessPathLocker()})
		for _, n := range []int{want, 0} {
			if got, err := svc.ConvergePendingReceipts(ctx); err != nil || got != n {
				t.Fatalf("重放应处理 %d 条，实际 %d：%v", n, got, err)
			}
		}
	}
	fs := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	f.pres.Link(presentationservice.PresentationLinkDeps{ClearPathLocker: true})
	pending(f.pres.PublishDetails(ctx, f.projectID, "article", targets))
	inst, err := f.model.GetInstanceByEntity(ctx, f.projectID, "article", second.ID)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := f.model.GetPublication(ctx, inst.ID, "zh-CN")
	if err != nil {
		t.Fatal(err)
	}
	if st, err := fs.Inspect(ledger.ActivePath); err != nil || st.Kind != publish.PublicationNone {
		t.Fatalf("首次切换失败时不得已有入口：%+v %v", st, err)
	}
	replay(2)
	art, _, err := fs.ActiveArtifact(store, ledger.ActivePath)
	if err != nil || art == nil || art.Hash != ledger.ArtifactHash || len(art.Entries["index.html"]) == 0 {
		t.Fatalf("重放后访客产物与账本不符：%v", err)
	}
	// 旧回执到达前又发布一次，恢复不能把后来成功的独立文档换回旧版。
	pending(f.pres.PublishDetails(ctx, f.projectID, "article", targets[:1]))
	f.pres.Link(presentationservice.PresentationLinkDeps{PathLocker: publish.NewProcessPathLocker()})
	later := publishRollbackVersion(t, f, "更新版本")
	replay(1)
	assertRollbackState(t, f, later, *later.ReceiptID, later.ArtifactHash)
	f.pres.Link(presentationservice.PresentationLinkDeps{ClearPathLocker: true})
	pending(f.pres.UnpublishDetails(ctx, f.projectID, "article", []string{second.ID, f.entity}))
	if _, err := f.model.GetInstance(ctx, f.projectID, inst.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("下线已提交时不应残留实例：%v", err)
	}
	replay(2)
	for _, path := range []string{ledger.ActivePath, later.ActivePath} {
		if state, err := fs.Inspect(path); err != nil || state.Kind != publish.PublicationNone {
			t.Fatalf("下线重放后仍可访问：%s %+v %v", path, state, err)
		}
	}
}

// TestArticleDetailBatchCommitFailure 从后台入口混合重建和首次发布，在提交阶段拒绝第二篇。
func TestArticleDetailBatchCommitFailure(t *testing.T) {
	f := newMenuFenceFixture(t)
	ctx := t.Context()
	svc := contentservice.NewService(f.db, nil, nil)
	second, err := svc.Create(ctx, &contentdto.CreateReq{ProjectID: f.projectID, EntityType: "article", Slug: "batch-second", Data: map[string]any{"title": "第二篇"}})
	if err != nil {
		t.Fatal(err)
	}
	old := publishRollbackVersion(t, f, "旧版文章")
	h := contenthttp.NewHandle(svc, nil, contenthttp.ArticlePagePorts{PublishInstances: f.pres})
	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	e.Use(pageview.FailureMiddleware(pageview.RenderFailure))
	e.Use(pageview.UseSuccess(pageview.NewSuccessWriter()))
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	e.Group("").Fragment().POST("/publish", h.ArticlesBulkPublish)
	e.Group("").Fragment().POST("/unpublish", h.ArticlesBulkUnpublish)
	post := func(path string, success bool) {
		t.Helper()
		form := url.Values{"projectId": {f.projectID}, "ids": {f.entity, second.ID}}
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if success && rec.Code != 200 || !success && rec.Code < 400 || strings.Contains(rec.Body.String(), "injected batch failure") {
			t.Fatalf("%s 返回 %d，预期成功=%v 或响应泄漏内部错误", path, rec.Code, success)
		}
	}
	exec := func(query string) {
		t.Helper()
		if err := f.db.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE FUNCTION reject_batch() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'injected batch failure'; END $$;
		CREATE CONSTRAINT TRIGGER reject_batch AFTER INSERT ON presentation_publications
		DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.active_path LIKE '%batch-second%') EXECUTE FUNCTION reject_batch()`)
	post("/publish", false)
	if _, err := f.model.GetInstanceByEntity(ctx, f.projectID, "article", second.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("失败批次残留新实例：%v", err)
	}
	assertRollbackState(t, f, old, *old.ReceiptID, old.ArtifactHash)
	exec(`DROP TRIGGER reject_batch ON presentation_publications`)
	post("/publish", true)
	inst, err := f.model.GetInstanceByEntity(ctx, f.projectID, "article", second.ID)
	if err != nil {
		t.Fatal(err)
	}
	attempts, err := f.model.ListPublishAttempts(ctx, f.projectID, "article", second.ID, 1)
	if err != nil || len(attempts) != 1 || attempts[0].InstanceID != inst.ID || attempts[0].ArtifactHash == "" {
		t.Fatalf("批量新建未出现在发布历史中：%+v %v", attempts, err)
	}
	first, err := f.model.GetPublication(ctx, f.instance, old.Lang)
	if err != nil || first.ReceiptID == nil || *first.ReceiptID == *old.ReceiptID {
		t.Fatalf("独立文档重建未保留原内容或未推进回执：%+v %v", first, err)
	}
	// 重新编译时依赖清单可以改变，访客实际读到的独立文档内容不能丢失。
	fs := &publish.LocalPublicationStore{ActiveRoot: publish.ActiveRoot()}
	art, _, err := fs.ActiveArtifact(&publish.LocalStore{Root: publish.DefaultArtifactRoot()}, first.ActivePath)
	if err != nil || art == nil || art.Hash != first.ArtifactHash || !strings.Contains(string(art.Entries["index.html"]), "旧版文章") {
		t.Fatalf("独立文档正文未在访问面生效：%v", err)
	}
	other := *f
	other.instance = inst.ID
	last, err := f.model.GetPublication(ctx, inst.ID, old.Lang)
	if err != nil || last.ReceiptID == nil {
		t.Fatalf("第二篇缺少发布记录：%v", err)
	}
	exec(`CREATE CONSTRAINT TRIGGER reject_batch AFTER DELETE ON presentation_instances
		DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (OLD.url_path LIKE '%batch-second%') EXECUTE FUNCTION reject_batch()`)
	post("/unpublish", false)
	assertRollbackState(t, f, first, *first.ReceiptID, first.ArtifactHash)
	assertRollbackState(t, &other, last, *last.ReceiptID, last.ArtifactHash)
	exec(`DROP TRIGGER reject_batch ON presentation_instances`)
	post("/unpublish", true)
	for id, path := range map[string]string{f.instance: first.ActivePath, inst.ID: last.ActivePath} {
		if _, err := f.model.GetInstance(ctx, f.projectID, id); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("下线后仍有实例：%s %v", id, err)
		}
		if state, err := fs.Inspect(path); err != nil || state.Locator != nil {
			t.Fatalf("下线后仍可访问：%s %+v %v", path, state, err)
		}
	}
}
