package seoservice

import (
	"testing"

	seomodel "go_wp/internal/module/seo/model"
)

func TestCrawlRowCancellation(t *testing.T) {
	for status, want := range map[string]bool{"queued": true, "running": true, "completed": false, "failed": false, "cancelled": false, "unknown": false} {
		row := crawlRunRowOf(&seomodel.CrawlRun{Status: status})
		if row.CanCancel != want {
			t.Errorf("抓取状态 %s 取消资格 %v", status, row.CanCancel)
		}
	}
}
