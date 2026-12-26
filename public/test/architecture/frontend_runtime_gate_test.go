package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	reLegacySessionCSRF   = regexp.MustCompile(`sessionStorage\.getItem\(\s*['"]csrf_token['"]\s*\)`)
	reLegacyXReqWith      = regexp.MustCompile(`['"]X-Requested-With['"]`)
	reBareWindowDialog    = regexp.MustCompile(`\bwindow\.(confirm|alert)\(`)
	reNewMutationObserver = regexp.MustCompile(`\bnew\s+MutationObserver\(`)
)

// frontendDialogFallbackAllowlist 仅允许在 WBUI.confirm 缺失时的显式兜底分支保留原生弹窗。
var frontendDialogFallbackAllowlist = map[string]bool{
	"pkg/builder/editor/src/js/editor/methods/state.ts":   true,
	"internal/templates/src/js/media-admin.ts":            true,
	"internal/templates/src/js/editor-app/instance-actions.ts": true,
}

type frontendGateHit struct {
	line int
	msg  string
}

func scanFrontendRuntimeSource(rel, content string) []frontendGateHit {
	var hits []frontendGateHit
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "//") || strings.HasPrefix(trim, "*") {
			continue
		}
		if reLegacySessionCSRF.MatchString(line) {
			hits = append(hits, frontendGateHit{i + 1, "禁止从 sessionStorage 读取 csrf_token，请统一改用 WBUI.pageToken()"})
		}
		if reLegacyXReqWith.MatchString(line) {
			hits = append(hits, frontendGateHit{i + 1, "禁止发送已退役请求头 X-Requested-With"})
		}
		if reBareWindowDialog.MatchString(line) && !frontendDialogFallbackAllowlist[rel] {
			hits = append(hits, frontendGateHit{i + 1, "禁止裸调 window.confirm/window.alert，请改用 WBUI.confirm / WBUI.alert / WBUI.toast"})
		}
		if rel == "pkg/view/ui/src/js/ui/form-a11y.ts" && reNewMutationObserver.MatchString(line) {
			hits = append(hits, frontendGateHit{i + 1, "form-a11y.ts 不得自建第二套全文档 MutationObserver，请复用 WBUI.register"})
		}
	}
	return hits
}

func TestFrontendRuntimeGate(t *testing.T) {
	root := repoRoot(t)
	roots := []string{
		"internal/templates/src/js",
		"pkg/view/ui/src/js",
		"pkg/builder/editor/src/js",
	}
	for _, sub := range roots {
		abs := filepath.Join(root, sub)
		err := filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".d.ts") || strings.Contains(path, ".test.") {
				return nil
			}
			data, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			for _, h := range scanFrontendRuntimeSource(rel, string(data)) {
				t.Errorf("%s:%d：%s", rel, h.line, h.msg)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("遍历 %s 失败: %v", sub, err)
		}
	}
}

func TestFrontendRuntimeGateProbes(t *testing.T) {
	cases := []struct {
		rel  string
		src  string
		want int
	}{
		{"internal/templates/src/js/a.ts", `sessionStorage.getItem('csrf_token')`, 1},
		{"internal/templates/src/js/a.ts", `headers: { 'X-Requested-With': 'fetch' }`, 1},
		{"internal/templates/src/js/a.ts", `if (!window.confirm('ok?')) return;`, 1},
		{"pkg/builder/editor/src/js/editor/methods/state.ts", `if (!window.confirm('ok?')) return;`, 0},
		{"pkg/view/ui/src/js/ui/form-a11y.ts", `const mo = new MutationObserver(() => {});`, 1},
		{"internal/templates/src/js/a.ts", `const tok = WBUI.pageToken();`, 0},
	}
	for _, tc := range cases {
		if got := len(scanFrontendRuntimeSource(tc.rel, tc.src)); got != tc.want {
			t.Errorf("%s (%s) 应命中 %d 次，实际 %d", tc.rel, tc.src, tc.want, got)
		}
	}
}
