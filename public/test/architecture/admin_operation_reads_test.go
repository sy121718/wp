package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"testing"
)

// 从实际入口追踪同文件辅助函数，避免把禁用操作搬进局部函数后绕过检查。
func operationReadCalls(t *testing.T, path string, src any, entry string, forbidden ...string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	funcs := map[string]*ast.FuncDecl{}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			funcs[fn.Name.Name] = fn
		}
	}
	if funcs[entry] == nil {
		t.Fatalf("%s 不存在入口 %s，请核对调用链", path, entry)
	}
	var hits []string
	seen := map[string]bool{}
	var visit func(string)
	visit = func(name string) {
		fn := funcs[name]
		if fn == nil || seen[name] {
			return
		}
		seen[name] = true
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var callee string
			switch x := call.Fun.(type) {
			case *ast.SelectorExpr:
				callee = x.Sel.Name
			case *ast.Ident:
				callee = x.Name
			default:
				return true
			}
			if slices.Contains(forbidden, callee) {
				hits = append(hits, name+" → "+callee)
			}
			visit(callee)
			return true
		})
	}
	visit(entry)
	return hits
}

func TestAdminOperationReadBoundaries(t *testing.T) {
	sample := "package sample; func Page(){s.panel()};func panel(){s.m.FailStaleCrawlRuns()};func Write(){s.m.FailStaleReportRuns()}"
	if hits := operationReadCalls(t, "sample.go", sample, "Page", "FailStaleCrawlRuns", "FailStaleReportRuns"); len(hits) != 1 || hits[0] != "panel → FailStaleCrawlRuns" {
		t.Fatalf("应拦截间接写入并忽略独立写入口，实际 %v", hits)
	}
	for _, tc := range []struct {
		path            string
		entries, banned []string
	}{
		{"seo/service/report_run.go", []string{"ReportsPage", "ReportRunDetail"}, []string{"FailStaleReportRuns", "SetReportRunStatus", "CancelReportRun"}},
		{"seo/service/seo_crawl.go", []string{"CrawlPanel"}, []string{"FailStaleCrawlRuns", "SetCrawlRunStatus", "CancelCrawlRun"}},
		{"ai/inbound/http/ai_session_handle.go", []string{"SessionsPage", "MySessionsPage"}, []string{"ListProviders", "SessionUsageOf", "SessionTrend", "attachProviderCards", "attachSessionUsage"}},
		{"ai/service/ai_session_analytics.go", []string{"SessionListPage"}, []string{"ListProviders", "SessionUsageOf", "SessionTrend"}},
		{"customer/inbound/http/customer_page_handle.go", []string{"CustomerDetailPage"}, []string{"Resolve"}},
		{"customer/service/customer_membership.go", []string{"Load"}, []string{"Resolve"}},
	} {
		path := filepath.Join(repoRoot(t), "internal/module", tc.path)
		for _, entry := range tc.entries {
			if hits := operationReadCalls(t, path, nil, entry, tc.banned...); len(hits) > 0 {
				t.Errorf("%s 的 %s 引入额外读写 %v", path, entry, hits)
			}
		}
	}
}
