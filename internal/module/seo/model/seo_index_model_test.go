package seomodel

import (
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func dryRunSeoDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.New(postgres.Config{DriverName: "pgx", DSN: "dry-run"}), &gorm.Config{
		DryRun:               true,
		DisableAutomaticPing: true,
	})
	if err != nil {
		t.Fatalf("构造 DryRun 句柄失败: %v", err)
	}
	return db
}

func TestSitemapQueriesIsolateBySiteID(t *testing.T) {
	const (
		projectID = "00000000-0000-0000-0000-000000000001"
		siteA     = "11111111-1111-1111-1111-111111111111"
	)
	db := dryRunSeoDB(t)

	t.Run("带 siteID 时精确过滤 site_id", func(t *testing.T) {
		syncSQL := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
			var row SitemapSync
			return latestSitemapSyncStmt(tx, projectID, optionalSiteID([]string{" " + siteA + " "})).First(&row)
		})
		urlsSQL := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
			var rows []SitemapURL
			return sitemapURLsStmt(tx, projectID, 100, optionalSiteID([]string{siteA})).Find(&rows)
		})
		countSQL := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
			var n int64
			return sitemapURLCountStmt(tx, projectID, optionalSiteID([]string{siteA})).Count(&n)
		})
		for name, raw := range map[string]string{
			"LatestSitemapSync": syncSQL,
			"SitemapURLs":       urlsSQL,
			"SitemapURLCount":   countSQL,
		} {
			norm := strings.Join(strings.Fields(raw), " ")
			if !strings.Contains(norm, `project_id = '`+projectID+`'`) {
				t.Errorf("%s 缺少 project_id 过滤：%s", name, norm)
			}
			if !strings.Contains(norm, `site_id = '`+siteA+`'`) {
				t.Errorf("%s 缺少 site_id 过滤：%s", name, norm)
			}
		}
	})

	t.Run("未传或空白 siteID 时保持工程级查询", func(t *testing.T) {
		syncSQL := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
			var row SitemapSync
			return latestSitemapSyncStmt(tx, projectID, optionalSiteID(nil)).First(&row)
		})
		urlsSQL := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
			var rows []SitemapURL
			return sitemapURLsStmt(tx, projectID, 50, optionalSiteID([]string{"   "})).Find(&rows)
		})
		countSQL := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
			var n int64
			return sitemapURLCountStmt(tx, projectID, optionalSiteID([]string{""})).Count(&n)
		})
		for name, raw := range map[string]string{
			"LatestSitemapSync": syncSQL,
			"SitemapURLs":       urlsSQL,
			"SitemapURLCount":   countSQL,
		} {
			norm := strings.Join(strings.Fields(raw), " ")
			if !strings.Contains(norm, `project_id = '`+projectID+`'`) {
				t.Errorf("%s 缺少 project_id 过滤：%s", name, norm)
			}
			if strings.Contains(norm, `site_id =`) {
				t.Errorf("%s 空 siteID 不应拼 site_id 过滤：%s", name, norm)
			}
		}
	})
}
