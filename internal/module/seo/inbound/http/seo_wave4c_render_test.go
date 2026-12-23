package seohttp

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	seodto "go_wp/internal/module/seo/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

func TestWave4C_TemplatesRenderRowsAndBalanceAndSitemapHint(t *testing.T) {
	t.Run("BUG-201 report_run.html 与 research_result.html 有数据行不越界", func(t *testing.T) {
		output := seodto.ReportOutput{
			Status: "complete",
			Tables: []seodto.ReportTable{
				{
					TitleKey: "rptTblQuickWins", TitleFallback: "首页 CTR 机会",
					Columns: []seodto.ReportColumn{
						{LabelKey: "rptColQuery", LabelFallback: "查询"},
						{LabelKey: "rptColURL", LabelFallback: "URL"},
					},
					Rows: []seodto.ReportRow{
						{Cells: []seodto.ReportCell{{Text: "go wp"}, {Text: "https://example.com/"}}},
					},
				},
			},
		}
		reportBody := renderTrafficTemplate(t, "/admin/traffic/report-runs", "admin/traffic/components/report_run.html", false, &seodto.ReportRunDetailResp{
			ProjectID: "00000000-0000-4000-8000-000000000001", ID: 1, Status: "completed",
			TitleKey: "rptQuickWins", TitleFallback: "首页 CTR 机会",
			HasResult: true, Output: output,
		})
		for _, want := range []string{`data-label="查询"`, `data-label="URL"`, `go wp`, `https://example.com/`} {
			if !strings.Contains(reportBody, want) {
				t.Errorf("report_run.html 缺少 %q：%s", want, reportBody)
			}
		}

		researchBody := renderTrafficTemplate(t, "/admin/traffic/keywords/run", "admin/traffic/components/research_result.html", false, &seodto.ResearchResultResp{
			RunID: 2, Status: "completed", TitleKey: "kwMetrics", TitleFallback: "关键词指标",
			Output: output,
		})
		for _, want := range []string{`data-label="查询"`, `data-label="URL"`, `go wp`, `https://example.com/`} {
			if !strings.Contains(researchBody, want) {
				t.Errorf("research_result.html 缺少 %q：%s", want, researchBody)
			}
		}
	})

	t.Run("BUG-203 conn_test_result.html 美元浮点余额不 panic 且不缩小 100 倍", func(t *testing.T) {
		for _, tc := range []struct {
			balance float64
			want    string
		}{
			{12.34, "USD12.34"},
			{10, "USD10.00"},
			{0, "USD0.00"},
		} {
			body := renderTrafficTemplate(t, "/admin/system/dataforseo/test", "admin/system/components/conn_test_result.html", false, map[string]any{
				"Failed": false,
				"ErrKey": "",
				"Result": &seodto.ConnTestResp{Provider: "dataforseo", OK: true, Balance: tc.balance},
			})
			if !strings.Contains(body, tc.want) {
				t.Fatalf("balance=%v 期望包含 %q，实际：%s", tc.balance, tc.want, body)
			}
		}
	})

	t.Run("BUG-204 sitemap.html 未选站点时提示并禁用输入", func(t *testing.T) {
		view.SetAdminPort(view.AdminPort{
			CanAccess: func(_ *web.Ctx, path, method string) bool {
				return path == "/admin/traffic/index/sitemap/sync" && method == http.MethodPost
			},
		})
		t.Cleanup(func() { view.SetAdminPort(view.AdminPort{}) })
		body := renderTrafficTemplate(t, "/admin/traffic/index/sitemap", "admin/traffic/components/sitemap.html", false, &seodto.SitemapPanelResp{
			ProjectID: "00000000-0000-4000-8000-000000000001",
		})
		if !strings.Contains(body, "请先在上方筛选栏选择具体站点") {
			t.Errorf("未选站点时应提示先选择站点：%s", body)
		}
		if !strings.Contains(body, "disabled") {
			t.Errorf("未选站点时 URL 输入框应禁用：%s", body)
		}
	})
}

func TestWave4C_DTORejectsMalformedProjectUUID(t *testing.T) {
	checkForm := func(name string, form url.Values, bind func(*web.Ctx) error) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			engine := web.New(nil)
			engine.POST("/t", func(c *web.Ctx) {
				if err := bind(c); err != nil {
					c.String(http.StatusBadRequest, "bad")
					return
				}
				c.String(http.StatusOK, "ok")
			})
			req := httptest.NewRequest(http.MethodPost, "/t", bytes.NewBufferString(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s 非法 project UUID 应返回 400，实际 %d (%s)", name, rec.Code, rec.Body.String())
			}
		})
	}

	const validSite = "11111111-1111-4111-8111-111111111111"
	const validJob = "22222222-2222-4222-8222-222222222222"

	checkForm("SitemapSyncReq", url.Values{"project": {"bad"}, "siteId": {validSite}, "url": {"https://example.com/sitemap.xml"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.SitemapSyncReq](c)
		return err
	})
	checkForm("SitemapSyncReq_MissingSite", url.Values{"project": {validJob}, "url": {"https://example.com/sitemap.xml"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.SitemapSyncReq](c)
		return err
	})
	checkForm("CrawlStartReq", url.Values{"project": {"bad"}, "url": {"https://example.com/"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.CrawlStartReq](c)
		return err
	})
	checkForm("CrawlCancelReq", url.Values{"project": {"bad"}, "run_id": {"1"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.CrawlCancelReq](c)
		return err
	})
	checkForm("ReportRunReq", url.Values{"project": {"bad"}, "report": {"quick-wins"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.ReportRunReq](c)
		return err
	})
	checkForm("ResearchRunReq", url.Values{"project": {"bad"}, "action": {"keyword_metrics"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.ResearchRunReq](c)
		return err
	})
	checkForm("JobCreateReq", url.Values{"project": {"bad"}, "goal": {"check"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.JobCreateReq](c)
		return err
	})
	checkForm("JobControlReq", url.Values{"project": {"bad"}, "job_id": {validJob}, "action": {"start"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.JobControlReq](c)
		return err
	})
	checkForm("JobBudgetReq", url.Values{"project": {"bad"}, "currency": {"USD"}, "limit": {"100"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.JobBudgetReq](c)
		return err
	})
	checkForm("JobApprovalDecisionReq", url.Values{"project": {"bad"}, "approval_id": {validJob}, "decision": {"approved"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.JobApprovalDecisionReq](c)
		return err
	})
	checkForm("IndexSnapshotReq", url.Values{"project": {"bad"}, "report_date": {"2026-11-22"}, "indexed": {"1"}, "not_indexed": {"0"}, "reasons": {"[]"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.IndexSnapshotReq](c)
		return err
	})
	checkForm("ReportTaskCreateReq", url.Values{"project": {"bad"}, "run_id": {"1"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.ReportTaskCreateReq](c)
		return err
	})
	checkForm("TaskDoneReq", url.Values{"project": {"bad"}, "task_id": {"1"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.TaskDoneReq](c)
		return err
	})
	checkForm("TaskVerdictReq", url.Values{"project": {"bad"}, "task_id": {"1"}, "decision": {"approved"}}, func(c *web.Ctx) error {
		_, err := binding.ParseForm[seodto.TaskVerdictReq](c)
		return err
	})
}
