package feature

import (
	"context"
	"crypto/rand"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	pagemodel "go_wp/internal/module/page/model"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	"go_wp/pkg/web"
	"go_wp/public/test/support"
)

func TestFeatureScopePG(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := t.Context()
	svc := projectservice.NewService(db)
	create := func(name string) string {
		p, err := svc.Create(ctx, &projectdto.CreateReq{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	p := create("开关测试")
	other := create("另一个工程")
	a := support.ActivateBrowserSite(t, db, p, "alpha.example.test")
	b := support.ActivateBrowserSite(t, db, other, "other.example.test")
	if err := svc.ReloadFeatures(ctx); err != nil {
		t.Fatal(err)
	}
	if svc.Features(p, a) != 0 || svc.ActiveFeatures() != 0 {
		t.Fatal("新站点应默认关闭")
	}
	q := &projectdto.FeatureSaveReq{ProjectID: p, SiteID: a, Revision: 1, SiteBits: []uint64{1}}
	if svc.SaveFeatures(ctx, q) == nil {
		t.Fatal("站点不能越过工程开关")
	}
	q.ProjectBits = []uint64{1, 2}
	q.SiteID = b
	if svc.SaveFeatures(ctx, q) == nil {
		t.Fatal("不允许写入其它工程站点")
	}
	q.SiteID = a
	var states []bool
	off := svc.WatchFeatures(projectcontract.FeatureGiftCard, func(on bool) {
		if on != svc.Features(p, a).Has(projectcontract.FeatureGiftCard) {
			t.Error("订阅与快照不一致")
		}
		states = append(states, on)
	})
	defer off()
	if err := svc.SaveFeatures(ctx, q); err != nil {
		t.Fatal(err)
	}
	if svc.SaveFeatures(ctx, q) == nil {
		t.Fatal("旧版本应冲突")
	}
	if svc.Features(p, "") != 3 || svc.Features(p, a) != 1 || svc.Features(other, b) != 0 || svc.Features(p, b) != 0 || len(svc.FeatureSites(p, 1)) != 1 {
		t.Fatal("站点或工程隔离错误")
	}
	if err := svc.ReloadFeatures(ctx); err != nil {
		t.Fatal(err)
	}
	info, err := svc.FeatureSettings(ctx, &projectdto.FeatureQueryReq{ProjectID: p, SiteID: a})
	if err != nil || info.Revision != 2 || info.Effective != 1 || len(info.Options) != 24 {
		t.Fatalf("设置读取 %v %+v", err, info)
	}
	for _, s := range info.Sites {
		if s.ID != a && svc.Features(p, s.ID) != 0 {
			t.Fatal("同工程其他站点串用")
		}
	}
	q.Revision = 2
	q.ProjectBits = nil
	if err := svc.SaveFeatures(ctx, q); err != nil {
		t.Fatal(err)
	}
	if svc.Features(p, a) != 0 || len(svc.FeatureProjects(1)) != 0 {
		t.Fatal("工程停用后仍然可用")
	}
	q.Revision = 3
	q.ProjectBits = []uint64{1}
	if err := svc.SaveFeatures(ctx, q); err != nil {
		t.Fatal(err)
	}
	sites := projectservice.NewSiteService(db, nil)
	sites.Link(projectservice.SiteLinkDeps{ReloadHook: svc.ReloadFeatures})
	if err := sites.DisableSite(ctx, p, a); err != nil {
		t.Fatal(err)
	}
	if svc.Features(p, a) != 0 {
		t.Fatal("站点停用后能力残留")
	}
	if err := sites.ActivateSite(ctx, p, a); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(states, []bool{false, true, false, true, false, true}) {
		t.Fatalf("订阅状态 %v", states)
	}
	q.Revision = 4
	q.ProjectBits = []uint64{uint64(projectcontract.FeatureCouponBatch)}
	q.SiteBits = q.ProjectBits
	if svc.SaveFeatures(ctx, q) == nil {
		t.Fatal("站点不允许授权工程专属功能")
	}
	q.SiteBits = nil
	if err := svc.SaveFeatures(ctx, q); err != nil {
		t.Fatal(err)
	}
	if !svc.ActiveFeatures().Has(projectcontract.FeatureCouponBatch) || svc.Features(p, a) != 0 || len(svc.FeatureSites(p, projectcontract.FeatureCouponBatch)) != 0 {
		t.Fatal("批量发券应仅在工程可用")
	}
	unavailable, cancel := context.WithCancel(ctx)
	cancel()
	if svc.ReloadFeatures(unavailable) == nil || svc.ActiveFeatures() != 0 {
		t.Fatal("刷新失败后仍保留可能已撤销的功能")
	}
	if err := svc.ReloadFeatures(ctx); err != nil || !svc.ActiveFeatures().Has(projectcontract.FeatureCouponBatch) {
		t.Fatal("重新加载未恢复已保存的工程能力", err)
	}
	// 批量关闭同工程的功能，一次标记该工程的两站，不触碰其他工程。
	var sibling string
	for _, site := range info.Sites {
		if site.ID != a {
			sibling = site.ID
			break
		}
	}
	if sibling == "" {
		t.Fatal("缺少同工程第二站点")
	}
	for _, site := range []string{a, sibling} {
		support.EnableFeatures(t, db, p, site, projectcontract.FeatureWishlist)
	}
	support.EnableFeatures(t, db, other, b, projectcontract.FeatureWishlist)
	if err := svc.ReloadFeatures(ctx); err != nil {
		t.Fatal(err)
	}
	var batches int
	svc.Link(projectservice.ProjectLinkDeps{OnFeaturesChanged: func(ctx context.Context, project string, changed []string) error {
		batches++
		if project != p || len(changed) != 2 || !slices.Contains(changed, a) || !slices.Contains(changed, sibling) {
			t.Errorf("批量标记范围不正确 %s/%v", project, changed)
		}
		if _, err := pagemodel.NewPageModel(db).MarkStaleForSites(ctx, project, changed); err != nil {
			return err
		}
		_, err := presentationmodel.NewModel(db).MarkStaleForSites(ctx, project, changed)
		return err
	}})
	q.Revision = 5
	q.SiteBits = []uint64{uint64(projectcontract.FeatureWishlist)}
	if err := svc.SaveFeatures(ctx, q); err != nil {
		t.Fatal(err)
	}
	if batches != 1 || svc.Features(p, a) != 0 || svc.Features(p, sibling) != 0 || !svc.Features(other, b).Has(projectcontract.FeatureWishlist) {
		t.Fatal("多站标记批次或工程隔离错误")
	}
	q.Revision = 6
	q.SiteBits = nil
	if err := svc.SaveFeatures(ctx, q); err != nil || batches != 1 {
		t.Fatal("清除未启用的选择不应触发重建", err)
	}
	t.Log("跨工程、跨站点、并发版本与启停通知通过")
}

func TestFeatureAdminBrowser(t *testing.T) {
	if os.Getenv("GOWP_FEATURE_BROWSER") != "1" {
		t.Skip("设置 GOWP_FEATURE_BROWSER=1，使用隔离测试 Redis 与 Chrome 验收功能面板")
	}
	t.Setenv("GOWP_ENV", "test")
	t.Setenv("GOWP_SERVER_MODE", "debug")
	t.Setenv("GOWP_APP_SECRET", rand.Text()+rand.Text())
	t.Setenv("GOWP_REQUIRE_PG", "1")
	t.Setenv("GOWP_REQUIRE_REDIS", "1")
	t.Setenv("GO_WP_ARTIFACT_ROOT", t.TempDir())
	cfg := support.NewComponentTestConfig(t)
	script, err := filepath.Abs("testdata/feature_admin.py")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs("../../../../internal/templates")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = os.Mkdir(filepath.Join(dir, "internal"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(root, filepath.Join(dir, "internal/templates")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	router, cleanup, err := support.SetupTestBootstrap(support.BootstrapOptions{
		ConfigPath: cfg, InitComponents: true, RouteRegistrar: func(router *web.Router) {
			assembly, e := routers.BuildAssembly(t.Context(), router, nil)
			if e != nil {
				t.Fatal(e)
			}
			assembly.Stop()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := cleanup(); e != nil {
			t.Error(e)
		}
	})
	db, err := database.GetDB()
	if err != nil {
		t.Fatal(err)
	}
	p, err := projectservice.NewService(db).Create(t.Context(), &projectdto.CreateReq{Name: "课程与商品商城"})
	if err != nil {
		t.Fatal(err)
	}
	site := support.ActivateBrowserSite(t, db, p.ID, "shop.example.test")
	if err = support.SeedTestAdmin(t, db, support.TestAdminUsername, support.TestAdminPassword); err != nil {
		t.Fatal(err)
	}
	session, err := support.LoginAdminSession(t, router, support.TestAdminUsername, support.TestAdminPassword)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script, server.URL, p.ID, site, session.Cookie)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("功能面板验收失败 %v\n%s", err, out)
	}
	t.Logf("%s", out)
}
