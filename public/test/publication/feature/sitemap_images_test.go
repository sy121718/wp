package feature

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	projectcontract "go_wp/internal/module/project/contract"
	projectservice "go_wp/internal/module/project/service"
	pubservice "go_wp/internal/module/publication/service"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

func writeSitemapActiveHTML(t *testing.T, dir, path, body string) {
	t.Helper()
	rel := strings.Trim(path, "/")
	if rel == "" {
		rel = "index"
	}
	parent := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "index.html"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshSiteFilesUsesActiveImagesAndPreservesSitemapOnMissingArtifact(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID, siteA, siteB := seedDualSiteRoutes(t, db)
	ctx := context.Background()
	baseDir := t.TempDir()
	rootA, err := publish.SpaceRoot(baseDir, siteA)
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := publish.SpaceRoot(baseDir, siteB)
	if err != nil {
		t.Fatal(err)
	}
	writeSitemapActiveHTML(t, rootA, "/", `<html><head><title>A</title></head><body><img src="/only-a.jpg"></body></html>`)
	writeSitemapActiveHTML(t, rootA, "/only-a", `<html><head><title>Private A</title><meta name="robots" content="noindex"></head><body><img src="/private-a.jpg"></body></html>`)
	writeSitemapActiveHTML(t, rootB, "/", `<html><head><title>B</title></head><body><img src="/only-b.jpg"></body></html>`)
	writeSitemapActiveHTML(t, rootB, "/only-b", `<html><head><title>B page</title></head><body></body></html>`)
	svc := pubservice.NewService(db)
	projects := projectservice.NewService(db)
	support.EnableFeatures(t, db, projectID, siteA, projectcontract.FeatureMediaSitemap)
	if err := projects.ReloadFeatures(ctx); err != nil {
		t.Fatal(err)
	}
	svc.Link(pubservice.PublicationLinkDeps{Features: projects})
	if err := svc.RefreshSiteFiles(ctx, projectID, "https://b.example", rootB, nil, "", "off", "single", ""); err != nil {
		t.Fatal(err)
	}
	basic, err := os.ReadFile(filepath.Join(rootB, "sitemap.xml"))
	if err != nil || strings.Contains(string(basic), "only-b.jpg") || !strings.Contains(string(basic), "<loc>https://b.example/only-b</loc>") {
		t.Fatalf("本站关闭时应保留基础地图且不解析图片 %s %v", basic, err)
	}
	if err := svc.RefreshSiteFiles(ctx, projectID, "https://a.example", rootA, nil, "", "off", "single", ""); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(rootA, "sitemap.xml")
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(before), `<image:loc>https://a.example/only-a.jpg</image:loc>`) || strings.Contains(string(before), "private-a.jpg") || strings.Contains(string(before), "only-b") || strings.Contains(string(before), "<loc>https://a.example/only-a</loc>") {
		t.Fatalf("当前站点激活图片与 noindex 过滤不符: %s", before)
	}
	if err := os.Remove(filepath.Join(rootA, "index", "index.html")); err != nil {
		t.Fatal(err)
	}
	if err := svc.RefreshSiteFiles(ctx, projectID, "https://a.example", rootA, nil, "", "off", "single", ""); err == nil {
		t.Fatal("缺失激活 HTML 应刷新失败")
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(before) {
		t.Fatalf("失败刷新不得替换旧 Sitemap: %s %v", after, err)
	}
	if err := os.Mkdir(filepath.Join(rootA, "index", "index.html"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := svc.RefreshSiteFiles(ctx, projectID, "https://a.example", rootA, nil, "", "off", "single", ""); err == nil {
		t.Fatal("HTML 读取错误应刷新失败")
	}
	after, err = os.ReadFile(file)
	if err != nil || string(after) != string(before) {
		t.Fatalf("读取错误不得替换旧 Sitemap: %s %v", after, err)
	}
}

func seedDualSiteRoutes(t *testing.T, db *gorm.DB) (projectID, siteA, siteB string) {
	t.Helper()
	projectID = "95555555-5555-4555-8555-555555555555"
	siteA = "96666666-6666-4666-8666-666666666661"
	siteB = "96666666-6666-4666-8666-666666666662"
	pageA := "97777777-7777-4777-8777-777777777771"
	pageB := "97777777-7777-4777-8777-777777777772"

	if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time)
		VALUES (?, 'sitemap-dual-site', '{}'::jsonb, NOW(), NOW())`, projectID).Error; err != nil {
		t.Fatalf("造工程失败: %v", err)
	}
	for _, s := range []struct {
		id, code string
		def      bool
	}{
		{siteA, "site-a", true},
		{siteB, "site-b", false},
	} {
		if err := db.Exec(`INSERT INTO sites (id, project_id, code, name, status, is_default)
			VALUES (?, ?, ?, ?, 'draft', ?)`, s.id, projectID, s.code, s.code, s.def).Error; err != nil {
			t.Fatalf("造站点 %s 失败: %v", s.code, err)
		}
	}
	for _, p := range []struct {
		id, siteID string
	}{
		{pageA, siteA},
		{pageB, siteB},
	} {
		if err := db.Exec(`INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document,
			draft_version, stale, create_time, update_time)
			VALUES (?, ?, ?, 'home', 'none', '/', '{"root":[]}'::jsonb, 1, false, NOW(), NOW())`,
			p.id, projectID, p.siteID).Error; err != nil {
			t.Fatalf("造页面 %s 失败: %v", p.id, err)
		}
	}

	now := time.Now().UTC()
	ctx := context.Background()
	err := rls.InProjectScope(ctx, db, projectID, func(tx *gorm.DB) error {
		rows := []struct {
			siteID, pageID, path, kind string
		}{
			{siteA, pageA, "/", "active"},
			{siteA, pageA, "/only-a", "active"},
			{siteA, pageA, "/reserved-a", "reserved"},
			{siteB, pageB, "/", "active"},
			{siteB, pageB, "/only-b", "active"},
			{siteB, pageB, "/redirect-b", "redirect"},
		}
		for _, r := range rows {
			if err := tx.Exec(`INSERT INTO page_routes (project_id, site_id, path, page_id, route_kind, update_time)
				VALUES (?, ?, ?, ?, ?, ?)`,
				projectID, r.siteID, r.path, r.pageID, r.kind, now).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("造双站路由失败: %v", err)
	}
	return projectID, siteA, siteB
}

func TestRefreshSiteFilesScopedVideoAndResponsiveImages(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	project, siteA, siteB := seedDualSiteRoutes(t, db)
	svc := pubservice.NewService(db)
	projects := projectservice.NewService(db)
	support.EnableFeatures(t, db, project, siteA, projectcontract.FeatureMediaSitemap)
	if err := projects.ReloadFeatures(t.Context()); err != nil {
		t.Fatal(err)
	}
	svc.Link(pubservice.PublicationLinkDeps{Features: projects})
	ctx := t.Context()
	dir := t.TempDir()
	root := func(site string) string {
		t.Helper()
		r, err := publish.SpaceRoot(dir, site)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b := root(siteA), root(siteB)
	media := func(name string) string {
		return `<body><picture><source srcset="/` + name + `.jpg 2x"></picture><video title="视频" aria-description="说明" poster="/` + name + `.png"><source src="/` + name + `.mp4"></video></body>`
	}
	writeSitemapActiveHTML(t, a, "/", `<meta name="robots" content="noindex">`+media("private"))
	writeSitemapActiveHTML(t, a, "/only-a", media("released"))
	writeSitemapActiveHTML(t, a, "/reserved-a", media("reserved"))
	writeSitemapActiveHTML(t, b, "/", media("other"))
	writeSitemapActiveHTML(t, b, "/only-b", `<body>其他</body>`)
	refresh := func() error {
		return svc.RefreshSiteFiles(ctx, project, "https://a.example", a, nil, "", "off", "split", "")
	}
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	shard := filepath.Join(a, "sitemap-pages.xml")
	data, err := os.ReadFile(shard)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"<video:content_loc>https://a.example/released.mp4", "<image:loc>https://a.example/released.jpg", "<video:thumbnail_loc>https://a.example/released.png"} {
		if !strings.Contains(string(data), part) {
			t.Fatalf("缺少 %s，实际 %s", part, data)
		}
	}
	for _, part := range []string{"private", "reserved", "other", "only-b"} {
		if strings.Contains(string(data), part) {
			t.Fatalf("错误收录 %s，实际 %s", part, data)
		}
	}
	if err := os.Remove(filepath.Join(a, "only-a", "index.html")); err != nil {
		t.Fatal(err)
	}
	if err := refresh(); err == nil {
		t.Fatal("激活页缺失时应刷新失败")
	}
	if after, err := os.ReadFile(shard); err != nil || string(after) != string(data) {
		t.Fatalf("读取出错不得替换已有分组 %v", err)
	}
	writeSitemapActiveHTML(t, a, "/only-a", media("released"))
	if err := rls.InProjectScope(ctx, db, project, func(tx *gorm.DB) error {
		return tx.Exec("DELETE FROM page_routes WHERE site_id = ? AND path = ?", siteA, "/only-a").Error
	}); err != nil {
		t.Fatal(err)
	}
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shard); !os.IsNotExist(err) {
		t.Fatalf("已下线但磁盘残留的页面仍生成视频分组 %v", err)
	}
}
