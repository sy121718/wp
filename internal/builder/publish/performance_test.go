package pipeline

import (
	"context"
	"errors"
	"testing"

	"go_wp/pkg/pageaudit"
)

func TestArtifactAuditValidatesReport(t *testing.T) {
	html := []byte("<main>ok</main>")
	var audit ArtifactAudit
	if _, err := audit.Inspect(t.Context(), "/", html); err == nil {
		t.Fatal("未配置检查器")
	}
	valid := pageaudit.Report{Passed: true, Checks: 1, HTMLBytes: len(html), Issues: []pageaudit.Issue{}}
	current := valid
	audit = func(context.Context, string, []byte) (pageaudit.Report, error) { return current, nil }
	if _, err := audit.Inspect(t.Context(), "/", html); err != nil {
		t.Fatal(err)
	}
	if _, err := audit.Inspect(t.Context(), "", html); err == nil {
		t.Fatal("空路径未拒绝")
	}
	for name, change := range map[string]func(*pageaudit.Report){
		"无检查":    func(r *pageaudit.Report) { r.Checks = 0 },
		"成品不一致":  func(r *pageaudit.Report) { r.HTMLBytes++ },
		"资源量":    func(r *pageaudit.Report) { r.ResourceBytes = -1 },
		"资源数":    func(r *pageaudit.Report) { r.Resources = -1 },
		"范围":     func(r *pageaudit.Report) { r.GEO = 101 },
		"空明细":    func(r *pageaudit.Report) { r.Issues = nil },
		"无阻断项":   func(r *pageaudit.Report) { r.Passed = false },
		"阻断项被忽略": func(r *pageaudit.Report) { r.Issues = []pageaudit.Issue{{Blocking: true}} },
	} {
		current = valid
		change(&current)
		if _, err := audit.Inspect(t.Context(), "/", html); err == nil {
			t.Errorf("错误报告未拒绝 %s", name)
		}
	}
	current = valid
	current.Passed = false
	current.Issues = []pageaudit.Issue{{Kind: "network", Blocking: true}}
	if report, err := audit.Inspect(t.Context(), "/", html); err != nil || report.Passed {
		t.Fatalf("缺失资源应返回阻断报告 %v %v", report, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	audit = func(context.Context, string, []byte) (pageaudit.Report, error) { calls++; cancel(); return valid, nil }
	for range 2 {
		if _, err := audit.Inspect(ctx, "/", html); !errors.Is(err, context.Canceled) {
			t.Fatal("取消未传播", err)
		}
	}
	if calls != 1 {
		t.Fatal("已取消仍执行检查", calls)
	}
}
