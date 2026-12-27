package pubservice_test

import (
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	pubmodel "go_wp/internal/module/publication/model"
	pubservice "go_wp/internal/module/publication/service"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/pkg/seo"
	"go_wp/public/test/support"
	"gorm.io/gorm"
)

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

func readSitemapLocs(t *testing.T, dir string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "sitemap.xml"))
	if err != nil {
		t.Fatalf("读取 %s/sitemap.xml 失败: %v", dir, err)
	}
	var set struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(raw, &set); err != nil {
		t.Fatalf("解析 sitemap.xml 失败: %v\n%s", err, string(raw))
	}
	out := make([]string, 0, len(set.URLs))
	for _, u := range set.URLs {
		out = append(out, u.Loc)
	}
	return out
}

func TestRefreshSiteFilesIsolatesSites(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID, siteA, siteB := seedDualSiteRoutes(t, db)
	ctx := context.Background()

	model := pubmodel.NewPublicationModel(db)
	if _, err := model.ListActiveRoutesBySite(ctx, projectID, "   "); err == nil {
		t.Fatalf("ListActiveRoutesBySite 空 siteID 应返回错误")
	}

	baseDir := t.TempDir()
	rootA, err := publish.SpaceRoot(baseDir, siteA)
	if err != nil {
		t.Fatalf("SpaceRoot(siteA): %v", err)
	}
	rootB, err := publish.SpaceRoot(baseDir, siteB)
	if err != nil {
		t.Fatalf("SpaceRoot(siteB): %v", err)
	}

	svc := pubservice.NewService(db)
	for _, path := range []string{"/", "/only-a"} {
		writeSitemapActiveHTML(t, rootA, path, `<html><head><title>A</title></head><body></body></html>`)
	}
	for _, path := range []string{"/", "/only-b"} {
		writeSitemapActiveHTML(t, rootB, path, `<html><head><title>B</title></head><body></body></html>`)
	}
	if err := svc.RefreshSiteFiles(ctx, projectID, "https://a.example", rootA, nil, "", "off", "single", ""); err != nil {
		t.Fatalf("RefreshSiteFiles(siteA): %v", err)
	}
	if err := svc.RefreshSiteFiles(ctx, projectID, "https://b.example", rootB, nil, "", "off", "single", ""); err != nil {
		t.Fatalf("RefreshSiteFiles(siteB): %v", err)
	}

	locsA := readSitemapLocs(t, rootA)
	wantA := []string{"https://a.example/", "https://a.example/only-a"}
	if !slices.Equal(locsA, wantA) {
		t.Fatalf("siteA sitemap 不符: got=%v want=%v", locsA, wantA)
	}
	locsB := readSitemapLocs(t, rootB)
	wantB := []string{"https://b.example/", "https://b.example/only-b"}
	if !slices.Equal(locsB, wantB) {
		t.Fatalf("siteB sitemap 不符: got=%v want=%v", locsB, wantB)
	}

	robotsA, err := os.ReadFile(filepath.Join(rootA, "robots.txt"))
	if err != nil || !strings.Contains(string(robotsA), "https://a.example/sitemap.xml") {
		t.Fatalf("siteA robots.txt 不符: err=%v body=%q", err, string(robotsA))
	}
	robotsB, err := os.ReadFile(filepath.Join(rootB, "robots.txt"))
	if err != nil || !strings.Contains(string(robotsB), "https://b.example/sitemap.xml") {
		t.Fatalf("siteB robots.txt 不符: err=%v body=%q", err, string(robotsB))
	}
}

func TestScheduleRefreshSiteFilesIsolatesSites(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID, siteA, siteB := seedDualSiteRoutes(t, db)
	ctx := context.Background()

	baseDir := t.TempDir()
	rootA, err := publish.SpaceRoot(baseDir, siteA)
	if err != nil {
		t.Fatalf("SpaceRoot(siteA): %v", err)
	}
	rootB, err := publish.SpaceRoot(baseDir, siteB)
	if err != nil {
		t.Fatalf("SpaceRoot(siteB): %v", err)
	}

	svc := pubservice.NewService(db)
	for _, path := range []string{"/", "/only-a"} {
		writeSitemapActiveHTML(t, rootA, path, `<html><head><title>A</title></head><body></body></html>`)
	}
	for _, path := range []string{"/", "/only-b"} {
		writeSitemapActiveHTML(t, rootB, path, `<html><head><title>B</title></head><body></body></html>`)
	}
	// 同时调度 A、B 两站，验证去抖 key 隔离不会互相吞掉。
	svc.ScheduleRefreshSiteFiles(ctx, projectID, "https://a.example", rootA, nil, "", "off", "single", "")
	svc.ScheduleRefreshSiteFiles(ctx, projectID, "https://b.example", rootB, nil, "", "off", "single", "")

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_, errA := os.Stat(filepath.Join(rootA, "sitemap.xml"))
		_, errB := os.Stat(filepath.Join(rootB, "sitemap.xml"))
		_, feedErrA := os.Stat(filepath.Join(rootA, seo.FeedFileName))
		_, feedErrB := os.Stat(filepath.Join(rootB, seo.FeedFileName))
		if errA == nil && errB == nil && (!seo.FeedEnabled() || (feedErrA == nil && feedErrB == nil)) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	locsA := readSitemapLocs(t, rootA)
	wantA := []string{"https://a.example/", "https://a.example/only-a"}
	if !slices.Equal(locsA, wantA) {
		t.Fatalf("异步刷新 siteA sitemap 不符: got=%v want=%v", locsA, wantA)
	}
	locsB := readSitemapLocs(t, rootB)
	wantB := []string{"https://b.example/", "https://b.example/only-b"}
	if !slices.Equal(locsB, wantB) {
		t.Fatalf("异步刷新 siteB sitemap 不符: got=%v want=%v", locsB, wantB)
	}
}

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
