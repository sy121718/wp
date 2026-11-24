package feature

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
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
			items = `[{"type":"organic","rank_absolute":1,"title":"Example","url":"https://example.com/a","domain":"example.com"}]`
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
			result, err := svc.RunResearch(context.Background(), &seodto.ResearchRunReq{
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
		})
	}
	runs, err := svc.KeywordsPage(context.Background(), projectID)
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
	result, err := svc.RunResearch(context.Background(), &seodto.ResearchRunReq{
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
