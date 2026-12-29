package feature

import (
	"context"
	"errors"
	"fmt"
	contentenums "go_wp/internal/module/content/enums"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"gorm.io/gorm"

	contentdto "go_wp/internal/module/content/dto"
	contenthttp "go_wp/internal/module/content/http"
	contentservice "go_wp/internal/module/content/service"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationservice "go_wp/internal/module/presentation/service"
	projectservice "go_wp/internal/module/project/service"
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

func (l *interruptedDetailSwitch) WithPaths(paths []string, fn func() error) error {
	l.calls++
	l.cancel()
	if len(paths) == 1 && l.calls == 1 {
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
	fs := sitePublicationStore(t, f.siteID)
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
	check(f.pres.PublishDetails(ctx, f.projectID, "article", []presentationcontract.DetailTarget{{SiteID: f.siteID, EntityID: f.entity}}))
	check(f.pres.UnpublishDetails(ctx, f.projectID, "article", []string{f.entity}))
	_, _ = f.pres.ConvergePendingReceipts(ctx)
	if state, err := fs.Inspect(own.ActivePath); err != nil || state.Locator == nil || *state.Locator != foreign {
		t.Fatalf("重放不应改变邻工程产物：%+v %v", state, err)
	}
}

// TestArticleDetailBatchPartialActivation 在第二个入口处中断，任何语言都不应提前生效。
func TestArticleDetailBatchPartialActivation(t *testing.T) {
	f := newMenuFenceFixture(t)
	enableDetailLocales(t, f)
	article, err := contentservice.NewService(f.db, nil, nil).Create(t.Context(), &contentdto.CreateReq{
		ProjectID: f.projectID, EntityType: "article", Slug: "atomic", Data: map[string]any{"title": "原子切换"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	locker := &interruptedDetailSwitch{cancel: cancel}
	f.pres.Link(presentationservice.PresentationLinkDeps{PathLocker: locker})
	err = f.pres.PublishDetails(ctx, f.projectID, "article", []presentationcontract.DetailTarget{{SiteID: f.siteID, EntityID: article.ID, DefaultPath: "/atomic"}})
	if fact, ok := facing.FactOf(err); !ok || fact.Key != presentationenums.ErrAccessPending || ctx.Err() == nil {
		t.Fatalf("应留下整批待同步回执：%v", err)
	}
	inst, err := f.model.GetInstanceBySiteEntityRole(t.Context(), f.projectID, f.siteID, "article", article.ID, "detail")
	if err != nil {
		t.Fatal(err)
	}
	fs := sitePublicationStore(t, f.siteID)
	rows, err := f.model.ListPublications(t.Context(), inst.ID)
	if err != nil || len(rows) != 2 {
		t.Fatalf("语言账本缺失：%v %v", rows, err)
	}
	for _, row := range rows {
		if state, err := fs.Inspect(row.ActivePath); err != nil || state.Kind != publish.PublicationNone {
			t.Fatalf("整批切换失败却提前暴露 %s：%+v %v", row.Lang, state, err)
		}
	}
	if locker.calls != 1 {
		t.Fatalf("整批只应取得一次路径锁，实际 %d 次", locker.calls)
	}
	f.pres.Link(presentationservice.PresentationLinkDeps{PathLocker: publish.NewProcessPathLocker()})
	if n, err := f.pres.ConvergePendingReceipts(t.Context()); err != nil || n != 2 {
		t.Fatalf("两个语种需要整批重放：%d %v", n, err)
	}
	for _, lang := range []string{"zh-CN", "en-US"} {
		row, err := f.model.GetPublication(t.Context(), inst.ID, lang)
		if err != nil {
			t.Fatal(err)
		}
		art, _, err := fs.ActiveArtifact(&publish.LocalStore{Root: publish.DefaultArtifactRoot()}, row.ActivePath)
		if err != nil || art == nil || art.Hash != row.ArtifactHash || art.Manifest.Lang != lang || art.Manifest.SourceID != inst.ID {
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
	targets := []presentationcontract.DetailTarget{{SiteID: f.siteID, EntityID: f.entity}, {SiteID: f.siteID, EntityID: second.ID, DefaultPath: "/access-second"}}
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
	fs := sitePublicationStore(t, f.siteID)
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	f.pres.Link(presentationservice.PresentationLinkDeps{ClearPathLocker: true})
	pending(f.pres.PublishDetails(ctx, f.projectID, "article", targets))
	inst, err := f.model.GetInstanceBySiteEntityRole(ctx, f.projectID, f.siteID, "article", second.ID, "detail")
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
	pending(f.pres.PublishDetails(ctx, f.projectID, "article", targets))
	f.pres.Link(presentationservice.PresentationLinkDeps{PathLocker: publish.NewProcessPathLocker()})
	later := publishRollbackVersion(t, f, "更新版本")
	replay(2)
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
	h := contenthttp.NewHandle(svc, nil, contenthttp.ArticlePagePorts{PublishInstances: f.pres, Sites: projectservice.NewSiteService(f.db, nil)})
	e := web.New(nil)
	e.SetRenderer(templates.NewJetHTMLRender("../../../../internal/templates", true))
	pageview.InstallOnRouter(e)
	e.Use(func(c *web.Ctx) { text.AttachScope(c); c.Next() })
	e.SuccessFragment().POST("/publish", h.ArticlesBulkPublish).OnSuccess(contentenums.PublishOkPublished, "已发布。")
	e.SuccessFragment().POST("/unpublish", h.ArticlesBulkUnpublish).OnSuccess(contentenums.PublishOkUnpublished, "已转为草稿并下线。")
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
	inst, err := f.model.GetInstanceBySiteEntityRole(ctx, f.projectID, f.siteID, "article", second.ID, "detail")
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
	fs := sitePublicationStore(t, f.siteID)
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

type detailBarrier func([]string, func() error) error

func (b detailBarrier) WithPaths(paths []string, fn func() error) error { return b(paths, fn) }

// TestArticleDetailBatchBeyondClaimPage 在交换前后固定观察窗口，22 条回执不能按领取页拆开。
func TestArticleDetailBatchBeyondClaimPage(t *testing.T) {
	f := newMenuFenceFixture(t)
	enableDetailLocales(t, f)
	ctx := t.Context()
	content := contentservice.NewService(f.db, nil, nil)
	var targets []presentationcontract.DetailTarget
	var ids []string
	for i := range 11 {
		slug := fmt.Sprintf("batch-switch-%d", i)
		row, err := content.Create(ctx, &contentdto.CreateReq{ProjectID: f.projectID, EntityType: "article", Slug: slug, Data: map[string]any{"title": slug}})
		if err != nil {
			t.Fatal(err)
		}
		targets = append(targets, presentationcontract.DetailTarget{SiteID: f.siteID, EntityID: row.ID, DefaultPath: "/" + slug})
		ids = append(ids, row.ID)
	}
	pending := func(err error) {
		t.Helper()
		if fact, ok := facing.FactOf(err); !ok || fact.Key != presentationenums.ErrAccessPending {
			t.Fatalf("未保留整批待处理状态：%v", err)
		}
	}
	conflict := append([]presentationcontract.DetailTarget(nil), targets[:2]...)
	conflict[1].DefaultPath = conflict[0].DefaultPath
	if err := f.pres.PublishDetails(ctx, f.projectID, "article", conflict); err == nil {
		t.Fatal("同批重复路径必须在账本提交前拒绝")
	}
	for _, target := range conflict {
		if _, err := f.model.GetInstanceByEntity(ctx, f.projectID, "article", target.EntityID); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("冲突批次不应创建实例：%v", err)
		}
	}
	// 验证多语种父子入口在同一批次内一起激活、一起撤销。
	targets[1].DefaultPath = targets[0].DefaultPath + "/child"
	f.pres.Link(presentationservice.PresentationLinkDeps{ClearPathLocker: true})
	pending(f.pres.PublishDetails(ctx, f.projectID, "article", targets))
	want := map[string]string{}
	for _, id := range ids {
		inst, err := f.model.GetInstanceBySiteEntityRole(ctx, f.projectID, f.siteID, "article", id, "detail")
		if err != nil {
			t.Fatal(err)
		}
		for _, lang := range []string{"zh-CN", "en-US"} {
			row, err := f.model.GetPublication(ctx, inst.ID, lang)
			if err != nil {
				t.Fatal(err)
			}
			want[row.ActivePath] = row.ArtifactHash
		}
	}
	if len(want) != 22 {
		t.Fatalf("预期 22 个独立入口，得到 %d", len(want))
	}
	fs := sitePublicationStore(t, f.siteID)
	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	check := func(live bool) {
		t.Helper()
		for path, hash := range want {
			state, err := fs.Inspect(path)
			if err != nil || (!live && state.Kind != publish.PublicationNone) {
				t.Fatalf("%s 存在未预期的入口：%+v %v", path, state, err)
			}
			if live {
				art, _, err := fs.ActiveArtifact(store, path)
				if err != nil || art == nil || art.Hash != hash || len(art.Entries["index.html"]) == 0 {
					t.Fatalf("%s 未提供账本对应的正文：%v", path, err)
				}
			}
		}
	}
	check(false)
	// 模拟部分回执异常结案；宁可保留整批待重试，也不能切换剩余的 21 条。
	var id int64
	if err := f.db.Raw(`SELECT min(id) FROM publication_receipts WHERE receipt_data->>'batchId' IS NOT NULL`).Scan(&id).Error; err != nil || id == 0 {
		t.Fatalf("未持久化批次身份：%d %v", id, err)
	}
	setState := func(state string) {
		t.Helper()
		if err := f.db.Exec(`UPDATE publication_receipts SET receipt_state=? WHERE id=?`, state, id).Error; err != nil {
			t.Fatal(err)
		}
	}
	setState("committed")
	svc := presentationservice.NewService(f.db, nil, nil, nil, nil, pubservice.NewService(f.db))
	if n, err := svc.ConvergePendingReceipts(ctx); err == nil || n != 0 {
		t.Fatalf("不完整的批次不应生效：%d %v", n, err)
	}
	check(false)
	setState("pending")
	for _, live := range []bool{true, false} {
		if !live {
			pending(f.pres.UnpublishDetails(ctx, f.projectID, "article", ids))
		}
		calls := 0
		barrier := detailBarrier(func(paths []string, fn func() error) error {
			calls++
			if len(paths) != len(want) {
				t.Fatalf("交换被拆成 %d 个入口", len(paths))
			}
			check(!live)
			if err := fn(); err != nil {
				return err
			}
			check(live)
			return nil
		})
		svc.Link(presentationservice.PresentationLinkDeps{PathLocker: barrier})
		n, rolled, err := svc.RecoverPendingPublications(ctx)
		count := len(ids)
		if live {
			count = len(want)
		}
		if err != nil || calls != 1 || n != count || rolled != 0 {
			t.Fatalf("冷启动应一次切换 %d 条回执，实际 %d 次、%d 条、退回 %d：%v", count, calls, n, rolled, err)
		}
		check(live)
	}
}

// TestArticleDetailBatchFinishFailure 文件已交换而数据库结案失败，两个新服务竞争重放也只能结案一次。
func TestArticleDetailBatchFinishFailure(t *testing.T) {
	f := newMenuFenceFixture(t)
	enableDetailLocales(t, f)
	ctx := t.Context()
	if err := f.db.Exec(`CREATE FUNCTION fail_finish() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'injected finish failure'; END $$;
		CREATE CONSTRAINT TRIGGER fail_finish AFTER UPDATE ON publication_receipts DEFERRABLE INITIALLY DEFERRED
		FOR EACH ROW WHEN (NEW.receipt_state = 'committed' AND NEW.receipt_data->>'batchId' IS NOT NULL) EXECUTE FUNCTION fail_finish()`).Error; err != nil {
		t.Fatal(err)
	}
	err := f.pres.PublishDetails(ctx, f.projectID, "article", []presentationcontract.DetailTarget{{SiteID: f.siteID, EntityID: f.entity}})
	if fact, ok := facing.FactOf(err); !ok || fact.Key != presentationenums.ErrAccessPending {
		t.Fatalf("预期交换后结案失败：%v", err)
	}
	rows, err := f.model.ListPublications(ctx, f.instance)
	if err != nil || len(rows) != 2 {
		t.Fatalf("语言账本不完整：%v %v", rows, err)
	}
	fs := sitePublicationStore(t, f.siteID)
	for _, row := range rows {
		art, _, err := fs.ActiveArtifact(&publish.LocalStore{Root: publish.DefaultArtifactRoot()}, row.ActivePath)
		if err != nil || art == nil || art.Hash != row.ArtifactHash || len(art.Entries["index.html"]) == 0 {
			t.Fatalf("结案失败不应撤回已交换的正文：%s %v", row.ActivePath, err)
		}
	}
	before, err := os.Stat(fs.ActiveRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec(`DROP TRIGGER fail_finish ON publication_receipts`).Error; err != nil {
		t.Fatal(err)
	}
	type result struct {
		n   int
		err error
	}
	done := make(chan result, 2)
	start := make(chan struct{})
	for range 2 {
		svc := presentationservice.NewService(f.db, nil, nil, nil, nil, pubservice.NewService(f.db))
		go func() {
			<-start
			n, err := svc.ConvergePendingReceipts(ctx)
			done <- result{n, err}
		}()
	}
	close(start)
	a, b := <-done, <-done
	if a.err != nil || b.err != nil || a.n+b.n != 2 || a.n*b.n != 0 {
		t.Fatalf("并发重放必须由一方完成整批：%+v %+v", a, b)
	}
	if after, err := os.Stat(fs.ActiveRoot); err != nil || !os.SameFile(before, after) {
		t.Fatalf("已生效的批次不应再次交换：%v", err)
	}

	// 下线也可能已交换未结案。若原地址已重新发布，旧批次只能确认旧目标已撤销。
	if err := f.db.Exec(`CREATE CONSTRAINT TRIGGER fail_finish AFTER UPDATE ON publication_receipts DEFERRABLE INITIALLY DEFERRED
		FOR EACH ROW WHEN (NEW.receipt_state = 'committed' AND NEW.receipt_data->>'batchId' IS NOT NULL) EXECUTE FUNCTION fail_finish()`).Error; err != nil {
		t.Fatal(err)
	}
	err = f.pres.UnpublishDetails(ctx, f.projectID, "article", []string{f.entity})
	if fact, ok := facing.FactOf(err); !ok || fact.Key != presentationenums.ErrAccessPending {
		t.Fatalf("预期下线交换后结案失败：%v", err)
	}
	for _, row := range rows {
		if st, err := fs.Inspect(row.ActivePath); err != nil || st.Kind != publish.PublicationNone {
			t.Fatalf("下线结案失败不应恢复旧入口：%s %v", row.ActivePath, err)
		}
	}
	if err := f.db.Exec(`DROP TRIGGER fail_finish ON publication_receipts`).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.pres.PublishDetails(ctx, f.projectID, "article", []presentationcontract.DetailTarget{{SiteID: f.siteID, EntityID: f.entity, DefaultPath: "/menu-fence"}}); err != nil {
		t.Fatal(err)
	}
	if n, err := f.pres.ConvergePendingReceipts(ctx); n != 1 || err != nil {
		t.Fatalf("旧下线应识别已重新发布的入口：%d %v", n, err)
	}
	for _, row := range rows {
		art, _, err := fs.ActiveArtifact(&publish.LocalStore{Root: publish.DefaultArtifactRoot()}, row.ActivePath)
		if err != nil || art == nil || art.Manifest.SourceID == f.instance || art.Manifest.Lang != row.Lang {
			t.Fatalf("旧下线回执影响了新实例：%s %v", row.ActivePath, err)
		}
	}
}

func enableDetailLocales(t *testing.T, f *menuFenceFixture) {
	t.Helper()
	if err := f.db.Exec(`INSERT INTO project_locales (project_id, lang, sort_order, is_default, enabled, create_time, update_time)
		VALUES (?, 'zh-CN', 0, true, true, now(), now()), (?, 'en-US', 1, false, true, now(), now()) ON CONFLICT (project_id,lang) DO NOTHING`, f.projectID, f.projectID).Error; err != nil {
		t.Fatal(err)
	}
}
