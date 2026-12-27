package feature

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/crypto"
	json "go_wp/pkg/jsonx"
	"go_wp/public/test/support"
)

func TestWave4C_ReplaceCollectionConcurrentAndSyncErrorStatus(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projectID := "a1000000-0000-4000-8000-000000000001"
	seedSEOProject(t, db, projectID, "并发采集站")

	m := seomodel.New(db)
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)
	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			q := "kw"
			err := m.ReplaceCollection(ctx, projectID, &seomodel.Collection{
				Provider: seoenums.ProviderGSC, Kind: "query", Source: "google", Status: "complete",
				RangeStart: start, RangeEnd: end,
				Dimensions: seomodel.RawJSON(`["query"]`), Warnings: seomodel.RawJSON(`[]`),
				ObservedAt: time.Now(), RowCount: 1,
			}, []seomodel.GSCRow{{
				RowIndex: 0, SearchType: "web", DataState: "final", Query: &q,
				Dimensions: seomodel.RawJSON(`["query"]`), Keys: seomodel.RawJSON(`["kw"]`),
			}}, nil, []byte(`{"rows":[]}`))
			if err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("并发 ReplaceCollection 不应撞唯一约束失败: %v", err)
	}

	var count int64
	if err := db.Table("seo_collections").Where("project_id = ?", projectID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("并发覆盖后应只保留 1 条批次，实际 %d err=%v", count, err)
	}
}

func TestWave4C_SearchOverviewDualPeriodAndAuditFailed(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	projectID := "a2000000-0000-4000-8000-000000000001"
	seedSEOProject(t, db, projectID, "双周期报告站")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/token"):
			_, _ = w.Write([]byte(`{"access_token":"access","expires_in":3600}`))
		case strings.HasSuffix(r.URL.Path, "/searchAnalytics/query"):
			_, _ = w.Write([]byte(`{"rows":[
				{"keys":["2026-11-10"],"clicks":10,"impressions":100,"ctr":0.1,"position":5},
				{"keys":["2026-11-17"],"clicks":25,"impressions":200,"ctr":0.125,"position":4}
			]}`))
		case strings.HasSuffix(r.URL.Path, "/robots.txt"):
			_, _ = w.Write([]byte("User-agent: *\nDisallow: /\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := seoservice.NewServiceWithOptions(db, "test-cipher-secret", nil, seoservice.ServiceOptions{
		HTTPClient:   server.Client(),
		TokenURL:     server.URL + "/token",
		GSCSearchURL: server.URL + "/gsc",
		TargetGuard:  func(context.Context, string) error { return nil },
		CrawlDelay:   0,
		Now:          func() time.Time { return now },
	})
	if err := svc.SaveBindings(ctx, projectID, "sc-domain:example.com", ""); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveGoogleClient(ctx, &seodto.GoogleClientReq{ClientID: "cid", ClientSecret: "secret"}); err != nil {
		t.Fatal(err)
	}
	seedGoogleRefreshToken(t, db, "test-cipher-secret", "refresh")

	if err := svc.SyncProject(ctx, projectID, 7); err != nil {
		t.Fatalf("同步失败: %v", err)
	}

	overviewID, err := svc.StartReport(ctx, &seodto.ReportRunReq{Project: projectID, Report: "search-performance-overview"})
	if err != nil {
		t.Fatal(err)
	}
	overview := waitReportRun(t, svc, projectID, overviewID)
	if overview.Status != "completed" {
		t.Fatalf("双周期齐全时总览报告应 completed，实际 %q (%+v)", overview.Status, overview.Output.Caveats)
	}
	if len(overview.Output.Tables) == 0 || len(overview.Output.Tables[0].Rows) == 0 {
		t.Fatalf("总览报告缺少指标表: %+v", overview.Output)
	}
	clicksRow := overview.Output.Tables[0].Rows[0]
	if clicksRow.Cells[1].Text != "25" || clicksRow.Cells[2].Text != "10" {
		t.Fatalf("当前/上一窗口点击应为 25/10，实际 %q/%q", clicksRow.Cells[1].Text, clicksRow.Cells[2].Text)
	}

	// BUG-417：单页体检被 robots 拦截时报告终态必须为 failed。
	auditID, err := svc.StartReport(ctx, &seodto.ReportRunReq{
		Project: projectID, Report: "audit-page", URL: server.URL + "/blocked",
	})
	if err != nil {
		t.Fatal(err)
	}
	audit := waitReportRun(t, svc, projectID, auditID)
	if audit.Status != "failed" {
		t.Fatalf("被拦截的单页体检报告终态应为 failed，实际 %q", audit.Status)
	}
}

func TestWave4C_SaveBudgetChecksRangeAndFloor(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projectID := "a3000000-0000-4000-8000-000000000001"
	seedSEOProject(t, db, projectID, "预算约束站")
	svc := seoservice.NewService(db, "test-secret", nil)

	if err := svc.SaveBudget(ctx, &seodto.JobBudgetReq{Project: projectID, Currency: "USD", Limit: "1000000000000"}); !errors.Is(err, seoenums.Err(seoenums.ErrBudgetAmount)) {
		t.Fatalf("超 numeric(18,6) 应返回 ErrBudgetAmount，实际 %v", err)
	}
	if err := svc.SaveBudget(ctx, &seodto.JobBudgetReq{Project: projectID, Currency: "USD", Limit: "100"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReserveBudget(ctx, projectID, "USD", "60"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveBudget(ctx, &seodto.JobBudgetReq{Project: projectID, Currency: "USD", Limit: "50"}); !errors.Is(err, seoenums.Err(seoenums.ErrBudgetAmount)) {
		t.Fatalf("低于已占用额度应返回 ErrBudgetAmount 而非 500，实际 %v", err)
	}
	if err := svc.SaveBudget(ctx, &seodto.JobBudgetReq{Project: projectID, Currency: "USD", Limit: "60"}); err != nil {
		t.Fatalf("等于已占用额度应允许保存: %v", err)
	}
}

func TestWave4C_CrawlConcurrencyAndCancelGuard(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	projectID := "a4000000-0000-4000-8000-000000000001"
	seedSEOProject(t, db, projectID, "抓取并发站")

	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("User-agent: *\nAllow: /\n"))
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	svc := seoservice.NewServiceWithOptions(db, "test-secret", nil, seoservice.ServiceOptions{
		HTTPClient:  server.Client(),
		TargetGuard: func(context.Context, string) error { return nil },
		CrawlDelay:  0,
	})
	stop := svc.BindLifecycle(context.Background())

	var wg sync.WaitGroup
	var okCount, busyCount int
	var mu sync.Mutex
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.StartCrawl(ctx, projectID, server.URL+"/slow", 1, 0)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				okCount++
			} else if errors.Is(err, seoenums.Err(seoenums.ErrCrawlRunning)) {
				busyCount++
			} else {
				t.Errorf("意外错误: %v", err)
			}
		}()
	}
	wg.Wait()
	if okCount != 1 || busyCount != 5 {
		t.Fatalf("并发 StartCrawl 应仅 1 个成功、5 个返回 ErrCrawlRunning，实际 ok=%d busy=%d", okCount, busyCount)
	}

	// 验证停机管理（BUG-429）：stop() 取消并等待退出，之后拒绝新任务。
	stop()
	if _, err := svc.StartCrawl(ctx, projectID, server.URL+"/slow", 1, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("停机后 StartCrawl 应返回 context.Canceled，实际 %v", err)
	}

	// 验证已取消批次不被 SaveCrawlResult / SetCrawlRunStatus 覆盖（BUG-419）。
	m := seomodel.New(db)
	run := &seomodel.CrawlRun{
		StartURL: server.URL + "/", Status: "cancelled", MaxPages: 1, MaxDepth: 0,
		StartedAt: time.Now(), Evidence: seomodel.RawJSON(`{}`),
	}
	if err := m.CreateCrawlRun(ctx, projectID, run); err != nil {
		t.Fatal(err)
	}
	if updated, err := m.SetCrawlRunStatus(ctx, projectID, run.ID, "running", ""); err != nil || updated {
		t.Fatalf("cancelled 不应被改回 running: updated=%v err=%v", updated, err)
	}
	run.Status = "completed"
	if err := m.SaveCrawlResult(ctx, projectID, run, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	got, err := m.CrawlRunByID(ctx, projectID, run.ID)
	if err != nil || got.Status != "cancelled" {
		t.Fatalf("SaveCrawlResult 不应覆盖 cancelled: got=%+v err=%v", got, err)
	}
}

func TestWave4C_ResearchCancelPersistsTerminalAndReportCapNoOrphan(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "a5000000-0000-4000-8000-000000000001"
	seedSEOProject(t, db, projectID, "研究取消与报告上限站")

	reqCtx, cancelReq := context.WithCancel(context.Background())
	serverRelease := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancelReq()
		select {
		case <-r.Context().Done():
		case <-serverRelease:
		}
	}))
	defer func() {
		close(serverRelease)
		server.Close()
	}()

	svc := seoservice.NewServiceWithOptions(db, "test-cipher-secret", nil, seoservice.ServiceOptions{
		HTTPClient:        server.Client(),
		DataForSEOBaseURL: server.URL + "/",
	})
	if err := svc.SaveDataForSEO(context.Background(), &seodto.DataForSEOReq{Login: "u", Password: "p"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunResearch(reqCtx, &seodto.ResearchRunReq{ConfirmPaid: "1",
		Project: projectID, Action: "keyword_metrics", Keywords: "go", Limit: 10,
	}); err == nil {
		t.Fatal("取消的 RunResearch 应返回错误")
	}
	var status, errText string
	if err := db.Raw(`SELECT status, error FROM seo_research_tasks WHERE project_id = ? ORDER BY id DESC LIMIT 1`, projectID).
		Row().Scan(&status, &errText); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || errText != "cancelled" {
		t.Fatalf("取消后的研究批次应落库 failed/cancelled，实际 %s/%s", status, errText)
	}

	// BUG-421：并发达上限时不遗留孤儿 queued 报告记录。
	blockRelease := make(chan struct{})
	blockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-blockRelease:
		}
	}))
	defer func() {
		close(blockRelease)
		blockServer.Close()
	}()
	rsvc := seoservice.NewServiceWithOptions(db, "test-secret", nil, seoservice.ServiceOptions{
		HTTPClient:  blockServer.Client(),
		TargetGuard: func(context.Context, string) error { return nil },
		CrawlDelay:  0,
	})
	stop := rsvc.BindLifecycle(context.Background())
	defer stop()
	for i := 0; i < 8; i++ {
		if _, err := rsvc.StartReport(context.Background(), &seodto.ReportRunReq{
			Project: projectID, Report: "audit-page", URL: blockServer.URL + "/slow",
		}); err != nil {
			t.Fatalf("第 %d 个报告启动失败: %v", i+1, err)
		}
	}
	if _, err := rsvc.StartReport(context.Background(), &seodto.ReportRunReq{
		Project: projectID, Report: "audit-page", URL: blockServer.URL + "/overflow",
	}); !errors.Is(err, seoenums.Err(seoenums.ErrReportInvalid)) {
		t.Fatalf("超过 8 个并发报告应拒绝，实际 %v", err)
	}
	var totalReports int64
	if err := db.Table("seo_report_runs").Where("project_id = ?", projectID).Count(&totalReports).Error; err != nil {
		t.Fatal(err)
	}
	if totalReports != 8 {
		t.Fatalf("超限请求不得遗留孤儿 queued 记录，期望 8 条，实际 %d 条", totalReports)
	}
	// 验证 FinishReportRun / SetReportRunStatus 不覆盖 cancelled（BUG-419）。
	rm := seomodel.New(db)
	canceledRun := &seomodel.ReportRun{ReportID: "quick-wins", Status: "cancelled", StartedAt: time.Now()}
	if err := rm.CreateReportRun(context.Background(), projectID, canceledRun); err != nil {
		t.Fatal(err)
	}
	if updated, err := rm.SetReportRunStatus(context.Background(), projectID, canceledRun.ID, "running", ""); err != nil || updated {
		t.Fatalf("cancelled 报告不应被改回 running: updated=%v err=%v", updated, err)
	}
	canceledRun.Status = "completed"
	if err := rm.FinishReportRun(context.Background(), projectID, canceledRun); err != nil {
		t.Fatal(err)
	}
	gotReport, err := rm.ReportRunByID(context.Background(), projectID, canceledRun.ID)
	if err != nil || gotReport.Status != "cancelled" {
		t.Fatalf("FinishReportRun 不应覆盖 cancelled: got=%+v err=%v", gotReport, err)
	}
}

func TestWave4C_ConnectionCASDoesNotResurrectDisconnectedToken(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	svc := seoservice.NewService(db, "test-cipher-secret", nil)
	if err := svc.SaveGoogleClient(ctx, &seodto.GoogleClientReq{ClientID: "cid", ClientSecret: "sec"}); err != nil {
		t.Fatal(err)
	}
	seedGoogleRefreshToken(t, db, "test-cipher-secret", "refresh-old")

	m := seomodel.New(db)
	stale, err := m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil || stale == nil {
		t.Fatalf("读取连接失败: %+v %v", stale, err)
	}
	if err := svc.DisconnectGoogle(ctx); err != nil {
		t.Fatalf("断开授权失败: %v", err)
	}
	updated, err := m.UpdateConnectionCAS(ctx, &seomodel.Connection{
		ID: stale.ID, Provider: seoenums.ProviderGoogle,
		PublicConfig:         stale.PublicConfig,
		CredentialCiphertext: stale.CredentialCiphertext,
		Status:               seoenums.StatusConnected,
		Version:              stale.Version,
	})
	if err != nil {
		t.Fatalf("CAS 更新返回意外错误: %v", err)
	}
	if updated {
		t.Fatal("旧版本 CAS 更新不应成功覆盖已断开的连接")
	}
	after, err := m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil || after.Status != seoenums.StatusConfigured {
		t.Fatalf("断开后状态被覆盖复活: %+v %v", after, err)
	}
}

func seedGoogleRefreshToken(t *testing.T, db *gorm.DB, secret, refreshToken string) {
	t.Helper()
	var row struct {
		CredentialCiphertext string `gorm:"column:credential_ciphertext"`
	}
	if err := db.Table("seo_provider_connections").Select("credential_ciphertext").
		Where("provider = ?", seoenums.ProviderGoogle).Take(&row).Error; err != nil {
		t.Fatalf("读连接失败: %v", err)
	}
	plain, err := crypto.Decrypt(row.CredentialCiphertext, secret)
	if err != nil {
		t.Fatalf("解密凭据失败: %v", err)
	}
	var creds map[string]any
	if err := json.Unmarshal([]byte(plain), &creds); err != nil {
		t.Fatalf("解析凭据失败: %v", err)
	}
	creds["refresh_token"] = refreshToken
	raw, _ := json.Marshal(creds)
	encrypted, err := crypto.Encrypt(string(raw), secret)
	if err != nil {
		t.Fatalf("加密凭据失败: %v", err)
	}
	if err := db.Table("seo_provider_connections").Where("provider = ?", seoenums.ProviderGoogle).
		Updates(map[string]any{"credential_ciphertext": encrypted, "status": seoenums.StatusConnected}).Error; err != nil {
		t.Fatalf("写回令牌失败: %v", err)
	}
}
