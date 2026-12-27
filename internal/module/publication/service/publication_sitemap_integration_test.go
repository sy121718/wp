package pubservice_test

import (
	"context"
	"database/sql/driver"
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"
	"time"

	pubservice "go_wp/internal/module/publication/service"
	"go_wp/public/test/support"
)

type groupedSitemapIndex struct {
	Sitemaps []struct {
		Loc string `xml:"loc"`
	} `xml:"sitemap"`
}

type groupedURLSet struct {
	URLs []struct {
		Loc string `xml:"loc"`
	} `xml:"url"`
}

type jsonbRaw []byte

func (j jsonbRaw) Value() (driver.Value, error) { return []byte(j), nil }

func (j *jsonbRaw) Scan(value any) error {
	switch v := value.(type) {
	case []byte:
		*j = append((*j)[:0], v...)
	case string:
		*j = append((*j)[:0], v...)
	}
	return nil
}

type pageKindsStub map[string]string

func (s pageKindsStub) KindsOfPaths(context.Context, string, []string) (map[string]string, error) {
	return s, nil
}

func groupTestStrPtr(value string) *string { return &value }

// TestRefreshSiteFilesWritesGroupedSitemap 走真实发布刷新链路：
// 页面类型查询与分组写出必须落到站点目录，且索引指向各组文件。
func TestRefreshSiteFilesWritesGroupedSitemap(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projectID := "44444444-4444-4444-4444-444444444444"
	if err := db.Table("projects").Create(&struct {
		ID        string    `gorm:"column:id;primaryKey"`
		Name      string    `gorm:"column:name"`
		Settings  jsonbRaw  `gorm:"column:settings;type:jsonb"`
		CreatedAt time.Time `gorm:"column:create_time;autoCreateTime"`
		UpdatedAt time.Time `gorm:"column:update_time;autoUpdateTime"`
	}{ID: projectID, Name: "sitemap 分组站", Settings: jsonbRaw(`{}`)}).Error; err != nil {
		t.Fatalf("造工程失败: %v", err)
	}
	siteID := "f0000000-0000-4000-8000-" + projectID[len(projectID)-12:]
	if err := db.Exec(`INSERT INTO sites (id, project_id, code, name, status, is_default)
		VALUES (?, ?, 'default', 'sitemap 测试站', 'draft', true)
		ON CONFLICT (id) DO NOTHING`, siteID, projectID).Error; err != nil {
		t.Fatalf("造站点失败: %v", err)
	}
	pageID := "11111111-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	if err := db.Exec(`INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document,
		draft_version, stale, create_time, update_time)
		VALUES (?, ?, ?, 'home', 'none', '/', '{"root":[]}'::jsonb, 1, false, NOW(), NOW())
		ON CONFLICT (id) DO NOTHING`, pageID, projectID, siteID).Error; err != nil {
		t.Fatalf("造页面失败: %v", err)
	}
	now := time.Now().UTC()
	for _, path := range []string{"/", "/blog/a"} {
		if err := db.Table("page_routes").Create(&struct {
			ProjectID  string    `gorm:"column:project_id"`
			SiteID     string    `gorm:"column:site_id;primaryKey"`
			Path       string    `gorm:"column:path;primaryKey"`
			PageID     *string   `gorm:"column:page_id"`
			RouteKind  string    `gorm:"column:route_kind"`
			UpdateTime time.Time `gorm:"column:update_time"`
		}{ProjectID: projectID, SiteID: siteID, Path: path, PageID: groupTestStrPtr(pageID),
			RouteKind: "active", UpdateTime: now}).Error; err != nil {
			t.Fatalf("造路由失败: %v", err)
		}
	}

	dir := t.TempDir()
	for _, path := range []string{"/", "/blog/a"} {
		writeSitemapActiveHTML(t, dir, path, `<html><head><title>Published</title></head><body></body></html>`)
	}
	svc := pubservice.NewService(db)
	svc.Link(pubservice.PublicationLinkDeps{PagePathKinds: pageKindsStub{"/": "home", "/blog/a": "article"}})
	if err := svc.RefreshSiteFiles(ctx, projectID, "https://e.com", dir, nil, "", "off", "split", ""); err != nil {
		t.Fatalf("RefreshSiteFiles: %v", err)
	}
	var index groupedSitemapIndex
	raw, err := os.ReadFile(filepath.Join(dir, "sitemap.xml"))
	if err != nil {
		t.Fatalf("读索引失败: %v", err)
	}
	if err := xml.Unmarshal(raw, &index); err != nil {
		t.Fatalf("索引解析失败: %v", err)
	}
	if len(index.Sitemaps) != 2 {
		t.Fatalf("应生成页面/文章两组，实际 %+v", index.Sitemaps)
	}
	if index.Sitemaps[0].Loc != "https://e.com/sitemap-pages.xml" ||
		index.Sitemaps[1].Loc != "https://e.com/sitemap-articles.xml" {
		t.Fatalf("索引分组不符: %+v", index.Sitemaps)
	}
	var pages groupedURLSet
	raw, err = os.ReadFile(filepath.Join(dir, "sitemap-pages.xml"))
	if err != nil {
		t.Fatalf("读 pages 组失败: %v", err)
	}
	if err := xml.Unmarshal(raw, &pages); err != nil || len(pages.URLs) != 1 || pages.URLs[0].Loc != "https://e.com/" {
		t.Fatalf("pages 组不符: %+v %v", pages, err)
	}
	var articles groupedURLSet
	raw, err = os.ReadFile(filepath.Join(dir, "sitemap-articles.xml"))
	if err != nil {
		t.Fatalf("读 articles 组失败: %v", err)
	}
	if err := xml.Unmarshal(raw, &articles); err != nil || len(articles.URLs) != 1 ||
		articles.URLs[0].Loc != "https://e.com/blog/a" {
		t.Fatalf("articles 组不符: %+v %v", articles, err)
	}
}

func TestRefreshSiteFilesExcludesRedirectsAndNonActive(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projectID := "55555555-5555-5555-5555-555555555555"
	if err := db.Table("projects").Create(&struct {
		ID        string    `gorm:"column:id;primaryKey"`
		Name      string    `gorm:"column:name"`
		Settings  jsonbRaw  `gorm:"column:settings;type:jsonb"`
		CreatedAt time.Time `gorm:"column:create_time;autoCreateTime"`
		UpdatedAt time.Time `gorm:"column:update_time;autoUpdateTime"`
	}{ID: projectID, Name: "sitemap 过滤站", Settings: jsonbRaw(`{}`)}).Error; err != nil {
		t.Fatalf("造工程失败: %v", err)
	}
	siteID := "f0000000-0000-4000-8000-" + projectID[len(projectID)-12:]
	if err := db.Exec(`INSERT INTO sites (id, project_id, code, name, status, is_default)
		VALUES (?, ?, 'default', 'sitemap 过滤测试站', 'draft', true)
		ON CONFLICT (id) DO NOTHING`, siteID, projectID).Error; err != nil {
		t.Fatalf("造站点失败: %v", err)
	}
	pageID := "11111111-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	if err := db.Exec(`INSERT INTO pages (id, project_id, site_id, kind, content_target_type, draft_path, draft_document,
		draft_version, stale, create_time, update_time)
		VALUES (?, ?, ?, 'home', 'none', '/live-page', '{"root":[]}'::jsonb, 1, false, NOW(), NOW())
		ON CONFLICT (id) DO NOTHING`, pageID, projectID, siteID).Error; err != nil {
		t.Fatalf("造页面失败: %v", err)
	}
	now := time.Now().UTC()
	for _, r := range []struct {
		path string
		kind string
	}{
		{"/live-page", "active"},
		{"/old-redirect", "redirect"},
		{"/draft-reserved", "reserved"},
	} {
		if err := db.Table("page_routes").Create(&struct {
			ProjectID  string    `gorm:"column:project_id"`
			SiteID     string    `gorm:"column:site_id;primaryKey"`
			Path       string    `gorm:"column:path;primaryKey"`
			PageID     *string   `gorm:"column:page_id"`
			RouteKind  string    `gorm:"column:route_kind"`
			UpdateTime time.Time `gorm:"column:update_time"`
		}{ProjectID: projectID, SiteID: siteID, Path: r.path, PageID: groupTestStrPtr(pageID),
			RouteKind: r.kind, UpdateTime: now}).Error; err != nil {
			t.Fatalf("造路由失败: %v", err)
		}
	}

	dir := t.TempDir()
	writeSitemapActiveHTML(t, dir, "/live-page", `<html><head><title>Published</title></head><body></body></html>`)
	svc := pubservice.NewService(db)
	if err := svc.RefreshSiteFiles(ctx, projectID, "https://e.com", dir, nil, "", "off", "single", ""); err != nil {
		t.Fatalf("RefreshSiteFiles: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "sitemap.xml"))
	if err != nil {
		t.Fatalf("读 sitemap.xml 失败: %v", err)
	}
	var set groupedURLSet
	if err := xml.Unmarshal(raw, &set); err != nil {
		t.Fatalf("解析 sitemap.xml 失败: %v\n%s", err, string(raw))
	}
	if len(set.URLs) != 1 || set.URLs[0].Loc != "https://e.com/live-page" {
		t.Fatalf("sitemap 必须仅包含 200 active 路由，排除 redirect/reserved；实际 %+v", set.URLs)
	}
}
