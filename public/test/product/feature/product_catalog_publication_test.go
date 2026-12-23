package feature

import (
	"context"
	"errors"
	"strings"
	"testing"

	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationservice "go_wp/internal/module/presentation/service"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/facing"
	"go_wp/pkg/publish"
	"go_wp/pkg/seo"
)

// publishForCatalog 走真实发布链路（实例 + 产物 + 语言激活行），返回实例 id。
func publishForCatalog(t *testing.T, f *detailFixture, productID, urlPath, role string) string {
	t.Helper()
	inst, err := f.pres.CreateInstance(context.Background(), &presentationdto.CreateInstanceReq{
		ProjectID: f.projectID, SiteID: f.siteID, EntityType: "product", EntityID: productID, URLPath: urlPath, InstanceRole: role,
	})
	if err != nil {
		t.Fatalf("创建发布实例失败：%v", err)
	}
	return inst.ID
}

func setPublished(t *testing.T, f *detailFixture, ids ...string) {
	t.Helper()
	status := productenums.StatusPublished
	for _, id := range ids {
		if _, err := f.products.Update(context.Background(), &productdto.UpdateReq{ID: id, Status: &status}); err != nil {
			t.Fatal(err)
		}
	}
}

func catalogOf(t *testing.T, f *detailFixture, projectID, lang string) *productdto.PublicCatalogResp {
	t.Helper()
	out, err := f.products.PublicCatalog(context.Background(), &productdto.PublicCatalogReq{
		ProjectID: projectID, Lang: lang, Page: 1, PageSize: 60,
	})
	if err != nil {
		t.Fatalf("目录查询失败：%v", err)
	}
	return out
}

// TestPublicCatalogPublicationCandidates 用真实发布夹具验证公开目录的候选资格：
// 有产物且路径非空白才进目录，同一实体多个发布实例不放大 total，工程与语言互不串味。
func TestPublicCatalogPublicationCandidates(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	defaultLang := f.projectsDefaultLang(t)

	visible := f.createProduct(t, "可见商品", "catalog-visible", "", 100, 120)
	hidden := f.createProduct(t, "草稿商品", "catalog-hidden", "", 100, 120)
	noArtifact := f.createProduct(t, "无产物商品", "catalog-noartifact", "", 100, 120)
	blankPath := f.createProduct(t, "空白路径商品", "catalog-blank", "", 100, 120)
	setPublished(t, f, visible, noArtifact, blankPath, hidden)
	if _, err := f.products.Update(ctx, &productdto.UpdateReq{ID: hidden, Status: ptrStatus(productenums.StatusDraft)}); err != nil {
		t.Fatal(err)
	}

	publishForCatalog(t, f, visible, "/catalog/visible", "detail")
	publishForCatalog(t, f, noArtifact, "/catalog/noartifact", "detail")
	publishForCatalog(t, f, blankPath, "/catalog/blank", "detail")
	publishForCatalog(t, f, hidden, "/catalog/hidden", "detail")
	// 去掉产物 = 「有实例没产物」；全空白路径含制表符与全角空格，与 TrimSpace 等价判定。
	if err := f.db.Exec("UPDATE presentation_publications SET artifact_id = NULL WHERE active_path = ?", "/catalog/noartifact").Error; err != nil {
		t.Fatalf("清理产物失败：%v", err)
	}
	if err := f.db.Exec("UPDATE presentation_publications SET active_path = ? WHERE active_path = ?", " \t\u3000\u00a0\n ", "/catalog/blank").Error; err != nil {
		t.Fatalf("改写空白路径失败：%v", err)
	}

	out := catalogOf(t, f, f.projectID, defaultLang)
	if out.Total != 1 || len(out.Items) != 1 || out.Items[0].ID != visible {
		t.Fatalf("只有可见商品应入选，实际 total=%d items=%+v", out.Total, out.Items)
	}
	if want := seo.AbsoluteSiteURL("/catalog/visible"); out.Items[0].URL != want {
		t.Fatalf("目录项应带该语言的发布路径 %s，实际 %q", want, out.Items[0].URL)
	}

	// 同一实体再发布一个 archive 实例：两条独立实例行，去重后仍只算一个商品。
	publishForCatalog(t, f, visible, "/archive/visible", "archive")
	var instanceCount int64
	if err := f.db.Raw("SELECT COUNT(*) FROM presentation_instances WHERE entity_type = ? AND entity_id = ?", "product", visible).Scan(&instanceCount).Error; err != nil {
		t.Fatalf("统计实例失败：%v", err)
	}
	if instanceCount != 2 {
		t.Fatalf("夹具应有 2 条实例（detail + archive），实际 %d", instanceCount)
	}
	again := catalogOf(t, f, f.projectID, defaultLang)
	if again.Total != 1 || len(again.Items) != 1 {
		t.Fatalf("同一实体两个发布实例时 total 不能翻倍，实际 total=%d items=%d", again.Total, len(again.Items))
	}
	// 公开目录只认 detail 角色，新增 archive 实例后 total 仍为 1 且路径仍指向 detail 路径。
	if want := seo.AbsoluteSiteURL("/catalog/visible"); again.Items[0].URL != want {
		t.Fatalf("多角色共存时应保持 detail 路径 %s，实际 %q", want, again.Items[0].URL)
	}

	// 语言隔离：只发布了默认语言，用任何别的语言查都为空。
	otherLang := "en-US"
	if otherLang == defaultLang {
		otherLang = "zh-CN"
	}
	if other := catalogOf(t, f, f.projectID, otherLang); other.Total != 0 || len(other.Items) != 0 {
		t.Fatalf("语言 %s 不该命中，实际 total=%d items=%d", otherLang, other.Total, len(other.Items))
	}

	// 工程隔离：另一个工程的目录看不到本工程商品。
	otherProject, err := f.projects.Create(ctx, &projectdto.CreateReq{Name: "另一个目录工程"})
	if err != nil {
		t.Fatal(err)
	}
	if foreign := catalogOf(t, f, otherProject.ID, defaultLang); foreign.Total != 0 || len(foreign.Items) != 0 {
		t.Fatalf("其他工程不该命中，实际 total=%d items=%d", foreign.Total, len(foreign.Items))
	}

	// 实体类型隔离：把该商品的全部发布实例都改成 article，它就不再是商品目录候选。
	if err := f.db.Exec(
		"UPDATE presentation_instances SET entity_type = ? WHERE entity_id = ?",
		"article", visible).Error; err != nil {
		t.Fatalf("改写实体类型失败：%v", err)
	}
	dropped := catalogOf(t, f, f.projectID, defaultLang)
	if dropped.Total != 0 || len(dropped.Items) != 0 {
		t.Fatalf("实体类型不是 product 的发布不该进商品目录，实际 total=%d items=%d", dropped.Total, len(dropped.Items))
	}
}

func ptrStatus(v string) *string { return &v }

func (f *detailFixture) projectsDefaultLang(t *testing.T) string {
	t.Helper()
	lang, err := f.projects.DefaultLocale(context.Background(), f.projectID)
	if err != nil || strings.TrimSpace(lang) == "" {
		t.Fatalf("取工程默认语言失败：%v %q", err, lang)
	}
	return lang
}

type productSwitchFailure struct{ calls int }

func (l *productSwitchFailure) WithPaths(paths []string, fn func() error) error {
	l.calls++
	if len(paths) == 1 && l.calls == 1 {
		return fn()
	}
	return errors.New("注入第二语言不可写")
}

// TestProductCatalogWaitsForActivation 双语详情切换中断时，目录不能把尚不可达的地址交给访客。
func TestProductCatalogWaitsForActivation(t *testing.T) {
	f := newDetailFixture(t)
	ctx := t.Context()
	if err := f.db.Exec(`INSERT INTO project_locales (project_id,lang,sort_order,is_default,enabled,create_time,update_time) VALUES (?, 'zh-CN',0,true,true,now(),now()), (?, 'en-US',1,false,true,now(),now()) ON CONFLICT (project_id,lang) DO NOTHING`, f.projectID, f.projectID).Error; err != nil {
		t.Fatal(err)
	}
	id := f.createProduct(t, "双语商品", "two-langs", "", 19, 21)
	setPublished(t, f, id)
	spaceRoot, serr := publish.SpaceRoot(publish.ActiveRoot(), f.siteID)
	if serr != nil {
		t.Fatal(serr)
	}
	fs := &publish.LocalPublicationStore{ActiveRoot: spaceRoot}
	fail := &productSwitchFailure{}
	f.pres.Link(presentationservice.PresentationLinkDeps{PathLocker: fail})
	_, err := f.pres.CreateInstance(ctx, &presentationdto.CreateInstanceReq{ProjectID: f.projectID, SiteID: f.siteID, EntityType: "product", EntityID: id, URLPath: "/two-langs"})
	if fact, ok := facing.FactOf(err); !ok || fact.Key != presentationenums.ErrAccessPending {
		t.Fatalf("未收到访问面待恢复状态：%v", err)
	}
	check := func(live bool) {
		t.Helper()
		for lang, path := range map[string]string{"zh-CN": "/two-langs", "en-US": "/en/two-langs"} {
			st, err := fs.Inspect(path)
			if err != nil || (st.Kind == publish.PublicationPage) != live {
				t.Errorf("%s 入口不一致，应上线=%v：%+v %v", path, live, st, err)
			}
			c := catalogOf(t, f, f.projectID, lang)
			if live {
				if c.Total != 1 || len(c.Items) != 1 || c.Items[0].URL != seo.AbsoluteSiteURL(path) {
					t.Errorf("目录未收敛：%+v", c)
				}
			} else if c.Total != 0 || len(c.Items) != 0 {
				t.Errorf("目录提前暴露 %s", lang)
			}
		}
	}
	check(false)
	recoverBatch := func(want int) {
		t.Helper()
		f.pres.Link(presentationservice.PresentationLinkDeps{PathLocker: publish.NewProcessPathLocker()})
		if n, err := f.pres.ConvergePendingReceipts(ctx); err != nil || n != want {
			t.Fatalf("恢复应处理 %d 条：%d %v", want, n, err)
		}
	}
	recoverBatch(2)
	check(true)
	inst, err := f.pres.GetByEntity(ctx, &presentationdto.GetByEntityReq{ProjectID: f.projectID, EntityType: "product", EntityID: id, InstanceRole: "detail"})
	if err != nil {
		t.Fatal(err)
	}
	name := "双语新品"
	if _, err := f.products.Update(ctx, &productdto.UpdateReq{ProjectID: f.projectID, ID: id, Name: &name}); err != nil {
		t.Fatal(err)
	}
	f.pres.Link(presentationservice.PresentationLinkDeps{PathLocker: &productSwitchFailure{}})
	if _, err := f.pres.Rebuild(ctx, &presentationdto.RebuildReq{ProjectID: f.projectID, EntityID: id}); err == nil {
		t.Fatal("未触发重建故障")
	}
	check(true)
	for _, path := range []string{"/two-langs", "/en/two-langs"} {
		if !strings.Contains(activeHTML(t, path), "双语商品") {
			t.Fatalf("重建失败未保留旧版 %s", path)
		}
	}
	recoverBatch(2)
	check(true)
	for _, path := range []string{"/two-langs", "/en/two-langs"} {
		if !strings.Contains(activeHTML(t, path), name) {
			t.Fatalf("恢复未发布新版 %s", path)
		}
	}
	f.pres.Link(presentationservice.PresentationLinkDeps{PathLocker: &productSwitchFailure{}})
	if err := f.pres.Delete(ctx, &presentationdto.DeleteReq{ProjectID: f.projectID, ID: inst.ID}); err == nil {
		t.Fatal("未触发下线故障")
	}
	for _, path := range []string{"/two-langs", "/en/two-langs"} {
		if st, e := fs.Inspect(path); e != nil || st.Kind != publish.PublicationPage {
			t.Fatalf("下线提前生效：%s", path)
		}
	}
	recoverBatch(1)
	check(false)
}

// TestProductCatalogCommitRecovery 分别中断账本提交和交换后结案，再由新实例恢复。
func TestProductCatalogCommitRecovery(t *testing.T) {
	f := newDetailFixture(t)
	ctx := t.Context()
	id := f.createProduct(t, "恢复商品", "recover-item", "", 12, 13)
	setPublished(t, f, id)
	req := &presentationdto.CreateInstanceReq{ProjectID: f.projectID, SiteID: f.siteID, EntityType: "product", EntityID: id, URLPath: "/recover-item"}
	exec := func(sql string) {
		t.Helper()
		if err := f.db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE FUNCTION break_commit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected commit failure'; END $$;
	CREATE CONSTRAINT TRIGGER block_first AFTER INSERT ON presentation_publications DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION break_commit()`)
	if _, err := f.pres.CreateInstance(ctx, req); err == nil {
		t.Fatal("未命中提交故障")
	}
	var n int64
	if err := f.db.Table("presentation_instances").Where("entity_id=?", id).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("首发提交失败残留实例 %d: %v", n, err)
	}
	spaceRoot, serr := publish.SpaceRoot(publish.ActiveRoot(), f.siteID)
	if serr != nil {
		t.Fatal(serr)
	}
	fs := &publish.LocalPublicationStore{ActiveRoot: spaceRoot}
	if st, err := fs.Inspect(req.URLPath); err != nil || st.Kind == publish.PublicationPage {
		t.Fatalf("提交失败残留入口：%+v %v", st, err)
	}
	exec(`DROP TRIGGER block_first ON presentation_publications;
	CREATE CONSTRAINT TRIGGER block_finish AFTER UPDATE ON publication_receipts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.receipt_state='committed' AND NEW.receipt_data->>'batchId' IS NOT NULL) EXECUTE FUNCTION break_commit()`)
	_, err := f.pres.CreateInstance(ctx, req)
	if fact, ok := facing.FactOf(err); !ok || fact.Key != presentationenums.ErrAccessPending {
		t.Fatalf("结案失败未保留回执：%v", err)
	}
	before := activeHTML(t, req.URLPath)
	lang := f.projectsDefaultLang(t)
	if !strings.Contains(before, "恢复商品") || catalogOf(t, f, f.projectID, lang).Total != 0 {
		t.Fatal("结案前目录和实际入口状态错误")
	}
	exec(`DROP TRIGGER block_finish ON publication_receipts`)
	restarted := presentationservice.NewService(f.db, f.templates, nil, f.projects, f.blocks, pubservice.NewService(f.db))
	restarted.Link(presentationservice.PresentationLinkDeps{Sites: projectservice.NewSiteService(f.db, nil)})
	for _, want := range []int{1, 0} {
		if got, err := restarted.ConvergePendingReceipts(ctx); err != nil || got != want {
			t.Fatalf("恢复数量 %d 预期 %d：%v", got, want, err)
		}
		if activeHTML(t, req.URLPath) != before || catalogOf(t, f, f.projectID, lang).Total != 1 {
			t.Fatal("结案重放未收敛或回退正文")
		}
	}
}
