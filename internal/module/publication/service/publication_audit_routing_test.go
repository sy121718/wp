package pubservice

import (
	"context"
	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/publish"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func routingFinding(t *testing.T, result RoutingAudit, source, code string) RoutingFinding {
	t.Helper()
	for _, finding := range result.Findings {
		if finding.Source == source && finding.Code == code {
			return finding
		}
	}
	t.Fatalf("缺少%s %s: %+v", source, code, result)
	return RoutingFinding{}
}
func TestPublishedRoutingRedirectChainsAndCanonicalConflicts(t *testing.T) {
	dir := t.TempDir()
	pages := map[string]string{
		"/en/a":        `<html lang="en-US"><head><title>A</title><link REL="canonical" href="../r1"></head></html>`,
		"/en/b":        `<html lang="en-US"><head><title>B</title><link rel="canonical" href="https://site.test/en/b"></head></html>`,
		"/zh/b":        `<html lang="zh-CN"><head><link rel="canonical" href="/zh/b"></head></html>`,
		"/multiple":    `<html lang="en-US"><head><link rel="canonical" href="/en/b"><link rel="canonical" href="/zh/b"></head></html>`,
		"/duplicate":   `<html lang="en-US"><head><link rel="canonical alternate" href="/en/b"><link rel="canonical" href="https://SITE.test/en/b"></head></html>`,
		"/language":    `<html lang="en-US"><head><link rel="canonical" href="/zh/b"></head></html>`,
		"/canonical-a": `<html><head><link rel="canonical" href="/canonical-b"></head></html>`,
		"/canonical-b": `<html><head><link rel="canonical" href="/canonical-a"></head></html>`,
		"/hidden":      `<html><head><meta name="ROBOTS" content="NONE"><link rel="canonical" href="/gone"></head></html>`,
	}
	routes := []pubmodel.AuditRoute{}
	for path, raw := range pages {
		auditWritePage(t, dir, path, raw)
		routes = append(routes, pubmodel.AuditRoute{Path: path, RouteKind: pubmodel.RouteActive})
	}
	for path, target := range map[string]string{"/r1": "/r2", "/r2": "/en/b", "/loop-a": "/loop-b", "/loop-b": "/loop-a", "/missing": "/gone", "/bad": "javascript:alert(1)"} {
		routes = append(routes, pubmodel.AuditRoute{Path: path, RouteKind: pubmodel.RouteRedirect, RedirectTarget: target, RedirectStatus: 301})
	}
	result, err := collectPublishedAudit(context.Background(), dir, "https://site.test", routes, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	chain := routingFinding(t, result.Routing, "/r1", "redirect_chain")
	if len(chain.Chain) != 2 || chain.Target != "/en/b" || chain.Chain[0].Status != 301 {
		t.Fatalf("缺少实际重定向链: %+v", chain)
	}
	canonical := routingFinding(t, result.Routing, "/en/a", "canonical_redirect")
	if len(canonical.Chain) != 3 || canonical.Lang != "en-US" || canonical.Target != "/en/b" {
		t.Fatalf("canonical来源/语言/链错误: %+v", canonical)
	}
	multiple := routingFinding(t, result.Routing, "/multiple", "canonical_conflict")
	if len(multiple.Declared) != 2 {
		t.Fatal("多canonical被覆盖")
	}
	routingFinding(t, result.Routing, "/duplicate", "canonical_duplicate")
	routingFinding(t, result.Routing, "/language", "canonical_language")
	routingFinding(t, result.Routing, "/canonical-a", "canonical_loop")
	routingFinding(t, result.Routing, "/loop-a", "redirect_loop")
	routingFinding(t, result.Routing, "/missing", "redirect_missing")
	routingFinding(t, result.Routing, "/bad", "redirect_invalid")
	for _, finding := range result.Routing.Findings {
		if finding.Source == "/hidden" {
			t.Fatal("noindex来源被当作可索引canonical来源")
		}
	}
}
func TestPublishedRoutingUnknownTargetsAndGuards(t *testing.T) {
	var calls atomic.Int32
	external := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer external.Close()
	dir := t.TempDir()
	auditWritePage(t, dir, "/a", `<html lang="en-US"><head><link rel="canonical" href="/b"></head></html>`)
	auditWritePage(t, dir, "/b", `<html lang="en-US"><head><link rel="canonical" href="/b"></head></html>`)
	auditWritePage(t, dir, "/private", `<html><head><title>PRIVATE SECRET</title></head></html>`)
	if err := os.WriteFile(filepath.Join(dir, "private", publish.GuardMetaFileName), []byte(`{"type":"members"}`), 0644); err != nil {
		t.Fatal(err)
	}
	routes := []pubmodel.AuditRoute{{Path: "/a", RouteKind: pubmodel.RouteActive}, {Path: "/b", RouteKind: pubmodel.RouteActive}, {Path: "/private", RouteKind: pubmodel.RouteActive}, {Path: "/external", RouteKind: pubmodel.RouteRedirect, RedirectTarget: external.URL + "/never", RedirectStatus: 302}, {Path: "/protected", RouteKind: pubmodel.RouteRedirect, RedirectTarget: "/private", RedirectStatus: 301}}
	partial, err := collectPublishedAudit(context.Background(), dir, "https://site.test", routes, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	finding := routingFinding(t, partial.Routing, "/a", "canonical_unscanned")
	if !finding.Unknown || partial.Routing.Complete {
		t.Fatal("未读目标被当作成功或缺失")
	}
	routingFinding(t, partial.Routing, "/external", "redirect_external")
	if calls.Load() != 0 {
		t.Fatal("审计访问了站外目标")
	}
	full, err := collectPublishedAudit(context.Background(), dir, "https://site.test", routes, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	routingFinding(t, full.Routing, "/protected", "redirect_restricted")
	for _, finding := range full.Routing.Findings {
		if finding.Source == "/private" {
			t.Fatal("受限正文进入canonical诊断")
		}
	}
	unknown, err := collectPublishedAudit(context.Background(), dir, "", routes, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if unknown.Routing.Available || unknown.Routing.Reason != "site_origin_missing" {
		t.Fatal("主域名缺失被当作正常结果")
	}
}
func TestPublishedRoutingHeadOnlyAndDeterministic(t *testing.T) {
	dir := t.TempDir()
	auditWritePage(t, dir, "/a", `<html lang="en-US"><head><link rel="canonical" href="/a"></head><body><link rel="canonical" href="/missing"><template><link rel="canonical" href="/also-missing"></template></body></html>`)
	routes := []pubmodel.AuditRoute{{Path: "/a", RouteKind: pubmodel.RouteActive}, {Path: "/bad-status", RouteKind: pubmodel.RouteRedirect, RedirectTarget: "/a", RedirectStatus: 0}}
	first, err := collectPublishedAudit(context.Background(), dir, "https://site.test", routes, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.Routing.Canonicals != 1 || len(first.Routing.Findings) != 1 {
		t.Fatalf("body/template canonical干扰head: %+v", first.Routing)
	}
	routingFinding(t, first.Routing, "/bad-status", "redirect_invalid_status")
	for range 3 {
		next, err := collectPublishedAudit(context.Background(), dir, "https://site.test", routes, 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(next.Routing.Findings) != len(first.Routing.Findings) || next.Routing.Findings[0].Source != first.Routing.Findings[0].Source || next.Routing.Findings[0].Code != first.Routing.Findings[0].Code {
			t.Fatal("相同输入结果不确定")
		}
	}
}
