package feature

import (
	"net/http"
	"strings"
	"testing"
)

func TestPublishedRoutingReportUsesScopedRoutesAndRealHTML(t *testing.T) {
	chain := newSEOAuditChain(t)
	if err := chain.DB.Exec(`INSERT INTO domain_claims(domain,purpose,project_id,verify_status,verified_at,cert_status,apply_state,applied_revision)VALUES('routing.test','storefront',?,'verified',now(),'external','applied',1)`, seoAuditProjectA).Error; err != nil {
		t.Fatal(err)
	}
	if err := chain.DB.Exec(`INSERT INTO site_domains(domain,project_id,site_id,is_primary)VALUES('routing.test',?,?,true)`, seoAuditProjectA, seoAuditSiteA).Error; err != nil {
		t.Fatal(err)
	}
	if err := seedSeoAuditRoutes(t, chain.DB, seoAuditProjectA, seoAuditSiteA, "/a", "/b", "/conflict", "/hidden"); err != nil {
		t.Fatal(err)
	}
	if err := seedSeoAuditRoutes(t, chain.DB, seoAuditProjectA, seoAuditSiteC, "/other-site"); err != nil {
		t.Fatal(err)
	}
	if err := seedSeoAuditRoutes(t, chain.DB, seoAuditProjectB, seoAuditSiteB, "/other-project"); err != nil {
		t.Fatal(err)
	}
	for _, row := range [][3]string{{"/old", "/middle", "301"}, {"/middle", "/b", "302"}, {"/loop-a", "/loop-b", "301"}, {"/loop-b", "/loop-a", "301"}, {"/missing", "/other-site", "301"}, {"/missing-project", "/other-project", "301"}} {
		if err := chain.DB.Exec(`INSERT INTO page_routes(project_id,site_id,path,route_kind,redirect_target,redirect_status,update_time)VALUES(?,?,?,'redirect',?,?,now())`, seoAuditProjectA, seoAuditSiteA, row[0], row[1], row[2]).Error; err != nil {
			t.Fatal(err)
		}
	}
	writePublishedAuditHTML(t, chain, seoAuditSiteA, seoAuditAPathAbout, `<html lang="en-US"><head><title>About</title><link rel="canonical" href="/a"></head></html>`)
	writePublishedAuditHTML(t, chain, seoAuditSiteA, "/a", `<html lang="en-US"><head><title>A</title><link rel="canonical" href="/old"></head></html>`)
	writePublishedAuditHTML(t, chain, seoAuditSiteA, "/b", `<html lang="zh-CN"><head><title>B</title><link rel="canonical" href="/b"></head></html>`)
	writePublishedAuditHTML(t, chain, seoAuditSiteA, "/conflict", `<html lang="en-US"><head><title>C</title><link rel="canonical" href="/a"><link rel="canonical" href="/b"></head></html>`)
	writePublishedAuditHTML(t, chain, seoAuditSiteA, "/hidden", `<html lang="en-US"><head><meta name="robots" content="NONE"><link rel="canonical" href="/missing"></head></html>`)
	run := func(extra string) seoAuditRawResponse {
		return doSeoAudit(t, chain.Engine, seoAuditRequest{ContentType: "application/x-www-form-urlencoded", Body: "project=" + seoAuditProjectA + "&siteId=" + seoAuditSiteA + extra, Cookie: chain.Super.Cookie, CSRF: chain.Super.CSRFToken})
	}
	response := run("")
	assertSeoAuditHTML(t, "路由诊断", response, http.StatusOK)
	for _, want := range []string{`data-audit-routing`, `data-routing-code="redirect_chain"`, `data-routing-code="redirect_loop"`, `data-routing-code="redirect_missing"`, `data-routing-code="canonical_redirect"`, `data-routing-code="canonical_conflict"`, `data-routing-code="canonical_language"`, `(301)`, `(302)`, `en-US`} {
		if !strings.Contains(response.Body, want) {
			t.Fatalf("真实报告缺少%s", want)
		}
	}
	rows := publishedAuditRows(t, response.Body, "data-routing-code")
	if !strings.Contains(rows["redirect_missing"], "目标未发布") {
		t.Fatalf("跨站/工程实体存在被当作本站发布: %v", rows)
	}
	partial := run("&maxPages=1")
	assertSeoAuditHTML(t, "部分读取", partial, http.StatusOK)
	if !strings.Contains(partial.Body, `data-routing-code="canonical_unscanned"`) || !strings.Contains(partial.Body, "未知") {
		t.Fatal("未读目标被当作正常/缺失")
	}
	// 原有无权/CSRF守卫仍在本真实入口生效。
	denied := doSeoAudit(t, chain.Engine, seoAuditRequest{ContentType: "application/x-www-form-urlencoded", Body: "project=" + seoAuditProjectA + "&siteId=" + seoAuditSiteA, Cookie: chain.Plain.Cookie, CSRF: chain.Plain.CSRFToken})
	assertSeoAuditHTML(t, "无权", denied, http.StatusForbidden)
}
