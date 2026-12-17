package feature

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsdto "go_wp/internal/module/analytics/dto"
)

// Summary 的多次 model 查询必须落在同一个工程作用域事务里：
// set_config 只设一次，全部查询的 ConnPool 都是同一个 *sql.Tx。
func TestAnalyticsSummaryReusesSingleTransaction(t *testing.T) {
	f := newAnalyticsFixture(t)
	f.postCollect(t, url.Values{
		"projectId": {f.projectID},
		"path":      {"/a"},
		"lang":      {"zh-CN"},
		"session":   {"s-tx-1"},
		"visitor":   {"v-tx-1"},
		"referrer":  {"https://ref.example.com/x"},
	}, testUA)
	f.postCollect(t, url.Values{
		"projectId": {f.projectID},
		"path":      {"/b"},
		"lang":      {"en-US"},
		"session":   {"s-tx-2"},
		"visitor":   {"v-tx-2"},
	}, testUA)
	if rows := f.rows(t); len(rows) != 2 {
		t.Fatalf("夹具应写入 2 条浏览记录，实际 %d", len(rows))
	}

	var (
		tracking  bool
		queries   int
		nonTx     int
		setConfig int
		txPtrs    = map[*sql.Tx]struct{}{}
	)
	recordQuery := func(db *gorm.DB) {
		if !tracking {
			return
		}
		queries++
		tx, ok := db.Statement.ConnPool.(*sql.Tx)
		if !ok {
			nonTx++
			return
		}
		txPtrs[tx] = struct{}{}
	}
	// Count/Find 走 Query 回调，Scan 走 Row 回调，两者都要计入。
	if err := f.db.Callback().Query().After("gorm:query").Register("test:summary_tx_query", recordQuery); err != nil {
		t.Fatalf("注册 Query 计数回调失败: %v", err)
	}
	if err := f.db.Callback().Row().After("gorm:row").Register("test:summary_tx_row", recordQuery); err != nil {
		t.Fatalf("注册 Row 计数回调失败: %v", err)
	}
	if err := f.db.Callback().Raw().After("gorm:raw").Register("test:summary_tx_raw", func(db *gorm.DB) {
		if tracking && strings.Contains(db.Statement.SQL.String(), "set_config") {
			setConfig++
		}
	}); err != nil {
		t.Fatalf("注册 Raw 计数回调失败: %v", err)
	}

	tracking = true
	res, err := f.svc.Summary(context.Background(), &analyticscontract.SummaryReq{ProjectID: f.projectID})
	tracking = false
	if err != nil {
		t.Fatalf("Summary 失败: %v", err)
	}
	if res.Source != analyticsdto.SourceDetail {
		t.Fatalf("含当天窗口应走明细口径，实际 %q", res.Source)
	}
	if res.Total != 2 || len(res.Paths) != 2 || len(res.Daily) == 0 {
		t.Fatalf("聚合结果异常: total=%d paths=%d daily=%d", res.Total, len(res.Paths), len(res.Daily))
	}
	if setConfig != 1 {
		t.Fatalf("Summary 应只开启一次工程作用域（1 次 set_config），实际 %d", setConfig)
	}
	if nonTx != 0 {
		t.Fatalf("Summary 内所有查询都应跑在事务连接上，事务外查询数 %d / 总 %d", nonTx, queries)
	}
	if len(txPtrs) != 1 {
		t.Fatalf("Summary 内所有查询应复用同一个 *sql.Tx，实际 %d 个", len(txPtrs))
	}
	if queries < 9 {
		t.Fatalf("明细口径加 3 个维度至少 9 条查询，实际 %d", queries)
	}
}
