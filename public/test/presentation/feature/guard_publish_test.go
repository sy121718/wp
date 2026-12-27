package feature

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pagedto "go_wp/internal/module/page/dto"
	pageservice "go_wp/internal/module/page/service"
	projectservice "go_wp/internal/module/project/service"
	"golang.org/x/crypto/bcrypt"

	"go_wp/internal/middleware/builtin"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/builder"
	"go_wp/pkg/publish"
	"go_wp/pkg/web"
)

// TestPresentationPublishPackagesGuardFiles 验收 W1-04 ①：
// 带密码守卫的实例发布后，产物必须包含 guard.json / guard.html，且匿名访问被 AccessGuard 拦截。
func TestPresentationPublishPackagesGuardFiles(t *testing.T) {
	f := newMenuFenceFixture(t)
	ctx := context.Background()
	hash, err := bcrypt.GenerateFromPassword([]byte("s3cret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	doc := fmt.Sprintf(`{"settings":{"layout":{"mode":"full"},"access":{"type":"password","passwordHash":%q}},"root":[{"id":"h","type":"core.heading","props":{"text":"SECRET-GUARDED-CONTENT"}}]}`, string(hash))
	inst, err := f.pres.SaveOverrideDocument(ctx, &presentationdto.SaveOverrideReq{
		ProjectID: f.projectID, InstanceID: f.instance, Document: []byte(doc), ConfirmDetach: true,
	})
	if err != nil {
		t.Fatalf("发布带守卫的实例失败: %v", err)
	}
	if len(inst.Publications) == 0 {
		t.Fatal("发布后没有任何语言账本")
	}

	store := &publish.LocalStore{Root: publish.DefaultArtifactRoot()}
	fs := sitePublicationStore(t, f.siteID)
	var firstPath string
	for _, p := range inst.Publications {
		artifact, _, aerr := fs.ActiveArtifact(store, p.ActivePath)
		if aerr != nil || artifact == nil {
			t.Fatalf("读取 %s 激活产物失败: %v", p.ActivePath, aerr)
		}
		if _, ok := artifact.Manifest.Files[publish.GuardMetaFileName]; !ok {
			t.Fatalf("%s 产物清单缺少 guard.json：%v", p.ActivePath, artifact.Manifest.Files)
		}
		if _, ok := artifact.Manifest.Files[publish.GuardPageFileName]; !ok {
			t.Fatalf("%s 产物清单缺少 guard.html：%v", p.ActivePath, artifact.Manifest.Files)
		}
		if artifact.Manifest.Access == nil || artifact.Manifest.Access.Type != builder.AccessPassword {
			t.Fatalf("%s 产物 manifest 未记录密码访问级别: %+v", p.ActivePath, artifact.Manifest.Access)
		}
		artifactDir := filepath.Join(publish.DefaultArtifactRoot(), "artifacts", p.ArtifactHash)
		guardMeta, gerr := publish.ReadGuardMeta(artifactDir)
		if gerr != nil || guardMeta == nil || guardMeta.Type != builder.AccessPassword {
			t.Fatalf("%s 产物目录缺少可读的 guard.json: %+v (%v)", p.ActivePath, guardMeta, gerr)
		}
		if _, serr := os.Stat(filepath.Join(artifactDir, publish.GuardPageFileName)); serr != nil {
			t.Fatalf("%s 产物目录缺少 guard.html: %v", p.ActivePath, serr)
		}
		if firstPath == "" {
			firstPath = p.ActivePath
		}
	}

	router := web.New(nil)
	router.Use(func(c *web.Ctx) {
		c.Set(builtin.SiteSpaceRootKey, fs.ActiveRoot)
		c.Set(builtin.SiteIDKey, f.siteID)
		c.Set(builtin.SiteProjectIDKey, f.projectID)
		c.Next()
	})
	router.Use(builtin.AccessGuardMiddleware(""))
	router.NoRoute(func(c *web.Ctx) { c.String(http.StatusOK, "CONTENT") })
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, firstPath, nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("匿名访问受保护页面应被拦截（403），实际 %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "SECRET-GUARDED-CONTENT") {
		t.Fatal("受保护页面的正文泄漏给了匿名访客")
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("受保护页面响应头必须 private, no-store，实际 %q", cc)
	}
}

// TestPublishRouteConflictDoesNotSwitchFirstLang 验收 W1-04 ③：
// 双语种批次中第二语种路由冲突时，第一语种磁盘软链绝不被提前切换。
func TestPublishRouteConflictDoesNotSwitchFirstLang(t *testing.T) {
	f := newMenuFenceFixture(t)
	enableDetailLocales(t, f)
	ctx := context.Background()

	baseDoc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h","type":"core.heading","props":{"text":"第一版"}}]}`
	if _, err := f.pres.SaveOverrideDocument(ctx, &presentationdto.SaveOverrideReq{
		ProjectID: f.projectID, InstanceID: f.instance, Document: []byte(baseDoc), ConfirmDetach: true,
	}); err != nil {
		t.Fatalf("首次双发布失败: %v", err)
	}
	pubs, err := f.model.ListPublications(ctx, f.instance)
	if err != nil || len(pubs) < 2 {
		t.Fatalf("需要双语发布记录，实际 %v (%v)", pubs, err)
	}

	fs := sitePublicationStore(t, f.siteID)
	oldHash := map[string]string{}
	var enPath string
	for _, p := range pubs {
		oldHash[p.Lang] = p.ArtifactHash
		if p.Lang == "en-US" {
			enPath = p.ActivePath
		}
	}
	if enPath == "" {
		t.Fatalf("缺少 en-US 发布记录: %+v", pubs)
	}

	// 模拟第二语种路径被其它页面接管：改归属为外来 page，保留同一条路由行。
	pages := pageservice.NewService(f.db, nil, nil, projectservice.NewService(f.db), nil, nil, nil, nil)
	pages.Link(pageservice.PageLinkDeps{Sites: projectservice.NewSiteService(f.db, nil)})
	other, err := pages.Create(ctx, &pagedto.CreateReq{ProjectID: f.projectID, SiteID: f.siteID, Kind: "home", ContentTargetType: "none", DraftPath: "/conflict", DraftDocument: []byte(baseDoc)})
	if err != nil {
		t.Fatal(err)
	}
	if uerr := f.db.Exec(
		"UPDATE page_routes SET page_id = ?, presentation_id = NULL WHERE project_id = ? AND site_id = ? AND path = ?",
		other.ID, f.projectID, f.siteID, enPath,
	).Error; uerr != nil {
		t.Fatalf("改写第二语种路由归属失败: %v", uerr)
	}

	modifiedDoc := `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"h","type":"core.heading","props":{"text":"第二版"}}]}`
	if _, err := f.pres.SaveOverrideDocument(ctx, &presentationdto.SaveOverrideReq{
		ProjectID: f.projectID, InstanceID: f.instance, Document: []byte(modifiedDoc), ConfirmDetach: true,
	}); err == nil {
		t.Fatal("第二语种路由冲突时整批发布必须失败")
	}

	for _, p := range pubs {
		state, ierr := fs.Inspect(p.ActivePath)
		if ierr != nil || state == nil || state.Locator == nil {
			t.Fatalf("检查 %s 磁盘软链失败: %+v (%v)", p.ActivePath, state, ierr)
		}
		got := strings.TrimPrefix(state.Locator.Key, "artifacts/")
		if got != oldHash[p.Lang] {
			t.Fatalf("%s 磁盘软链被提前切换：旧 %s → 新 %s", p.Lang, oldHash[p.Lang], got)
		}
	}
}
