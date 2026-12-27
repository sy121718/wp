package feature

import (
	"context"
	"encoding/base64"
	"fmt"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/public/test/support"
)

func researchFakeServer(t *testing.T, cost float64) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := "Basic " + base64.StdEncoding.EncodeToString([]byte("login:password"))
		if r.Header.Get("Authorization") != auth {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		items := `[{"keyword":"vape","keyword_info":{"search_volume":1000,"cpc":0.5,"competition":0.4},"keyword_properties":{"keyword_difficulty":30},"search_intent_info":{"main_intent":"commercial"}}]`
		switch r.URL.Path {
		case "/v3/dataforseo_labs/google/ranked_keywords/live":
			items = `[{"keyword_data":{"keyword":"vape","keyword_info":{"search_volume":1000}},"ranked_serp_element":{"serp_item":{"rank_absolute":3,"url":"https://example.com/a"}}}]`
		case "/v3/serp/google/organic/live/advanced":
			items = `[{"type":"organic","rank_absolute":1,"title":"Example","url":"https://a:b@example.com/a?key=private#frag","domain":"example.com"}]`
		case "/v3/dataforseo_labs/google/competitors_domain/live":
			items = `[{"domain":"rival.com","intersections":50,"full_domain_metrics":{"organic":{"count":100,"etv":20}},"avg_position":4.2}]`
		case "/v3/dataforseo_labs/google/keyword_suggestions/live":
			items = `[{"keyword":"vape pen","keyword_info":{"search_volume":500,"cpc":0.3},"keyword_properties":{"keyword_difficulty":20},"search_intent_info":{"main_intent":"commercial"}}]`
		}
		_, _ = w.Write([]byte(`{"status_code":20000,"tasks_error":0,"tasks":[{"id":"task-1","status_code":20000,"cost":` +
			researchNumber(cost) + `,"result":[{"items":` + items + `}]}]}`))
	}))
}

func researchNumber(value float64) string {
	return fmt.Sprintf("%.2f", value)
}

// TestResearchActions 覆盖 5 个直接拉取动作的请求路径与解析。
func TestResearchActions(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "88888888-8888-8888-8888-888888888888"
	seedSEOProject(t, db, projectID, "研究测试站")
	server := researchFakeServer(t, 0.01)
	defer server.Close()
	svc := seoservice.NewServiceWithOptions(db, "test-secret", nil, seoservice.ServiceOptions{
		HTTPClient:        server.Client(),
		DataForSEOBaseURL: server.URL + "/",
		Now:               func() time.Time { return time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC) },
	})
	if err := svc.SaveDataForSEO(context.Background(), &seodto.DataForSEOReq{Login: "login", Password: "password"}); err != nil {
		t.Fatalf("保存 DataForSEO 凭据失败: %v", err)
	}
	cases := []struct {
		action   string
		keywords string
		target   string
		wantRows int
	}{
		{"keyword_metrics", "vape", "", 1},
		{"ranked_keywords", "", "example.com", 1},
		{"serp", "vape", "", 1},
		{"competitors", "", "example.com", 1},
		{"keyword_ideas", "vape", "", 1},
	}
	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			result, err := svc.RunResearch(context.Background(), &seodto.ResearchRunReq{ConfirmPaid: "1",
				Project: projectID, Action: tc.action, Keywords: tc.keywords, Target: tc.target,
				Country: "United States", Language: "en", Limit: 20,
			})
			if err != nil {
				t.Fatalf("拉取失败: %v", err)
			}
			if !result.CostKnown || result.Cost != "0.01" {
				t.Fatalf("费用不符: %+v", result)
			}
			if len(result.Output.Tables) != 1 || len(result.Output.Tables[0].Rows) != tc.wantRows {
				t.Fatalf("结果行数不符: %+v", result.Output.Tables)
			}
			var artifacts int64
			if err := db.Table("seo_research_artifacts").Where("task_id = ?", result.RunID).Count(&artifacts).Error; err != nil || artifacts != 1 {
				t.Fatalf("原始记录数 = %d err=%v，want 1", artifacts, err)
			}
			var raw string
			if err := db.Table("seo_research_artifacts").Select("response_raw").Where("task_id = ?", result.RunID).Scan(&raw).Error; err != nil || raw == "" {
				t.Fatalf("原始响应为空: %v", err)
			}
		})
	}
	runs, err := svc.KeywordsPage(context.Background(), projectID, 0)
	if err != nil || len(runs.Runs) != len(cases) {
		t.Fatalf("拉取历史不符: %+v %v", runs, err)
	}
}

// TestResearchCostUnknown 钉住：提供方不返回费用时显示未知，数据库不写 0。
func TestResearchCostUnknown(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "99999999-9999-9999-9999-999999999999"
	seedSEOProject(t, db, projectID, "费用未知站")
	server := researchFakeServer(t, 0)
	defer server.Close()
	svc := seoservice.NewServiceWithOptions(db, "test-secret", nil, seoservice.ServiceOptions{
		HTTPClient: server.Client(), DataForSEOBaseURL: server.URL + "/",
	})
	if err := svc.SaveDataForSEO(context.Background(), &seodto.DataForSEOReq{Login: "login", Password: "password"}); err != nil {
		t.Fatalf("保存凭据失败: %v", err)
	}
	result, err := svc.RunResearch(context.Background(), &seodto.ResearchRunReq{ConfirmPaid: "1",
		Project: projectID, Action: "keyword_metrics", Keywords: "vape", Limit: 20,
	})
	if err != nil {
		t.Fatalf("拉取失败: %v", err)
	}
	if result.CostKnown || result.Cost != "" {
		t.Fatalf("未知费用不应写成 0: %+v", result)
	}
	var cost *float64
	if err := db.Table("seo_research_tasks").Select("cost").Where("id = ?", result.RunID).Scan(&cost).Error; err != nil {
		t.Fatalf("读取费用失败: %v", err)
	}
	if cost != nil {
		t.Fatalf("费用未知时数据库应为 NULL，实际 %v", *cost)
	}
}

// TestResearchRawArtifactPerCall 钉住多关键词动作每次 HTTP 调用都保留一条原始记录。
func TestResearchRawArtifactPerCall(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := "abababab-1111-1111-1111-111111111111"
	seedSEOProject(t, db, projectID, "原始记录站")
	server := researchFakeServer(t, 0.01)
	defer server.Close()
	svc := seoservice.NewServiceWithOptions(db, "test-secret", nil, seoservice.ServiceOptions{
		HTTPClient: server.Client(), DataForSEOBaseURL: server.URL + "/",
	})
	if err := svc.SaveDataForSEO(context.Background(), &seodto.DataForSEOReq{Login: "login", Password: "password"}); err != nil {
		t.Fatalf("保存凭据失败: %v", err)
	}
	result, err := svc.RunResearch(context.Background(), &seodto.ResearchRunReq{ConfirmPaid: "1",
		Project: projectID, Action: "serp", Keywords: "vape\nvape pen", Limit: 10,
	})
	if err != nil {
		t.Fatalf("SERP 拉取失败: %v", err)
	}
	saved, err := svc.OpenAPIResearch(context.Background(), &seodto.OpenAPIResearchQuery{ProjectID: projectID, ID: &result.RunID})
	if err != nil || saved.Device != "desktop" || len(saved.Rows) != 2 || saved.Rows[0]["url"] != "https://example.com/a" || saved.Rows[1]["seed"] != "vape pen" {
		t.Fatalf("查询投影未移除 URL 敏感部分或丢失查询条件：%+v %v", saved, err)
	}
	if result.Artifacts != 2 {
		t.Fatalf("本次应产生 2 次原始调用，实际 %d", result.Artifacts)
	}
	var count int64
	if err := db.Table("seo_research_artifacts").Where("task_id = ?", result.RunID).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("原始记录 = %d err=%v，want 2", count, err)
	}
	var rows []struct {
		RequestBody string `gorm:"column:request_body"`
		ResponseRaw string `gorm:"column:response_raw"`
		HTTPStatus  int    `gorm:"column:http_status"`
	}
	if err := db.Table("seo_research_artifacts").Select("request_body::text AS request_body, response_raw, http_status").
		Where("task_id = ?", result.RunID).Order("call_index ASC").Scan(&rows).Error; err != nil {
		t.Fatalf("读取原始记录失败: %v", err)
	}
	for i, row := range rows {
		if row.RequestBody == "" || row.ResponseRaw == "" || row.HTTPStatus != 200 {
			t.Fatalf("第 %d 条原始记录不完整: %+v", i, row)
		}
	}
}

func TestResearchHistoryReuseAndScope(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	const project = "11111111-1111-4111-8111-111111111123"
	const other = "22222222-2222-4222-8222-222222222224"
	seedSEOProject(t, db, project, "研究历史")
	seedSEOProject(t, db, other, "独立历史")
	var calls atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			case <-time.After(6 * time.Second):
				return
			}
		}
		item := `{"keyword":"coffee","keyword_info":{"search_volume":42,"last_updated_time":"2026-12-12 16:13:39 +00:00"}}`
		_, _ = io.WriteString(w, `{"status_code":20000,"tasks":[{"status_code":20000,"id":"private-task","cost":0.01248,"result":[{"items":[`+strings.Repeat(item+",", 22)+item+`]}]}]}`)
	}))
	defer server.Close()
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	svc := seoservice.NewServiceWithOptions(db, "test-secret", nil, seoservice.ServiceOptions{HTTPClient: server.Client(), DataForSEOBaseURL: server.URL, Now: func() time.Time { return now }})
	ctx := context.Background()
	if err := svc.SaveDataForSEO(ctx, &seodto.DataForSEOReq{Login: "private-login", Password: "private-password"}); err != nil {
		t.Fatal(err)
	}
	req := seodto.ResearchRunReq{Project: project, Action: "keyword_metrics", Keywords: "COFFEE,Tea", Device: "desktop", Limit: 2}
	assertStatus := func(err error, want int) {
		t.Helper()
		if got, _ := facing.StatusOf(err); got != want {
			t.Fatalf("状态=%d，想要 %d，错误=%v", got, want, err)
		}
	}
	_, err := svc.RunResearch(ctx, &req)
	assertStatus(err, 400)
	if calls.Load() != 0 {
		t.Fatal("未确认已付费")
	}
	req.ConfirmPaid = "1"
	type outcome struct {
		r   *seodto.ResearchResultResp
		err error
	}
	done := make(chan outcome, 1)
	go func() { r, e := svc.RunResearch(ctx, &req); done <- outcome{r, e} }()
	select {
	case <-entered:
	case result := <-done:
		t.Fatalf("未调用供应商：%v", result.err)
	case <-time.After(5 * time.Second):
		t.Fatal("等待请求超时")
	}
	dup := req
	dup.Keywords = "tea,coffee,Tea"
	dup.Device = "mobile"
	dup.Limit = 99
	dup.Target = "irrelevant.example"
	_, err = svc.RunResearch(ctx, &dup)
	close(release)
	assertStatus(err, 409)
	first := <-done
	if first.err != nil || first.r.Reused || first.r.Device != "" {
		t.Fatalf("首批结果 %v %+v", first.err, first.r)
	}
	id := first.r.RunID
	reused, err := svc.RunResearch(ctx, &dup)
	if err != nil || !reused.Reused || reused.RunID != id || reused.Artifacts != 1 || calls.Load() != 1 {
		t.Fatalf("重复请求调用=%d 结果=%+v %v", calls.Load(), reused, err)
	}
	page, err := svc.KeywordsPage(ctx, project, id)
	if err != nil || page.Result == nil || page.Result.RunID != id || !page.Runs[0].CanView {
		t.Fatalf("历史未回显：%+v %v", page, err)
	}
	for _, selected := range []*int64{nil, &id} {
		out, err := svc.OpenAPIResearch(ctx, &seodto.OpenAPIResearchQuery{ProjectID: project, ID: selected})
		if err != nil || out.ID != id || out.Cost != "0.01248" || !out.CostKnown || out.Device != "" || len(out.Rows) != 20 || out.Total != 23 || !out.Truncated || out.Rows[0]["updated"] != "2026-12-12 16:13:39 +00:00" || out.ObservedAt != now.Format(time.RFC3339) {
			t.Fatalf("研究投影错误：%+v %v", out, err)
		}
		raw, err := json.Marshal(out)
		if err != nil || strings.Contains(string(raw), "private-") || strings.Contains(string(raw), "COFFEE") || strings.Contains(string(raw), "raw") {
			t.Fatalf("白名单投影错误：%v", err)
		}
	}
	_, err = svc.OpenAPIResearch(ctx, &seodto.OpenAPIResearchQuery{ProjectID: other, ID: &id})
	assertStatus(err, 404)
	_, err = svc.KeywordsPage(ctx, other, id)
	assertStatus(err, 404)
	_, err = svc.OpenAPIResearch(ctx, &seodto.OpenAPIResearchQuery{ProjectID: project, SiteID: other})
	assertStatus(err, 403)
	if calls.Load() != 1 {
		t.Fatal("只读查询产生额外供应商调用")
	}
	now = now.Add(25 * time.Hour)
	fresh, err := svc.RunResearch(ctx, &req)
	if err != nil || fresh.Reused || fresh.RunID == id || calls.Load() != 2 {
		t.Fatalf("过期复用有误：%+v %v", fresh, err)
	}
}
