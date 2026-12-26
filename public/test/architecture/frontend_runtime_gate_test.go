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
	reManualMetaCSRF      = regexp.MustCompile(`querySelector\(\s*['"]meta\[name=\\?['"]csrf-token\\?['"]\]['"]\s*\)`)
	reLegacyXReqWith      = regexp.MustCompile(`['"]X-Requested-With['"]`)
	reBareWindowDialog    = regexp.MustCompile(`(?:^|[^.\w$])(?:(?:window|global|globalThis)\.)?(?:confirm|alert)\(`)
	reDialogDeclPrefix    = regexp.MustCompile(`\b(?:function|interface|type)\s+(?:confirm|alert)\b`)
	reSiteDataCodeZero    = regexp.MustCompile(`body\.code\s*!==\s*0\b`)
	reNewMutationObserver = regexp.MustCompile(`\bnew\s+MutationObserver\(`)
	reRawRespJSON         = regexp.MustCompile(`\.\s*json\(\s*\)`)
)

// 已收敛为统一 WBUI.writeBase.readJSON 的后台脚本，禁止再回退直接调 .json()。
var convergedReadJSONScripts = map[string]bool{
	"internal/templates/src/js/ui/ai-fab.ts":                true,
	"internal/templates/src/js/ui/customer_pick.ts":         true,
	"internal/templates/src/js/ui/datarule-editor.ts":       true,
	"internal/templates/src/js/ui/ai-models.ts":             true,
	"internal/templates/src/js/ui/product-category-tree.ts": true,
	"internal/templates/src/js/ui/product-tag-hits.ts":      true,
	"internal/templates/src/js/ui/product_variant_write.ts": true,
	"internal/templates/src/js/ui/mail-canvas.ts":           true,
	"internal/templates/src/js/ui/transfer_lines.ts":        true,
	"internal/templates/src/js/media-lib.ts":                true,
	// site-commerce.ts 服务访客静态站（request.js 仅在含 data-write 时加载），保留其严格等价分支，不纳入后台白名单。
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
		if strings.HasPrefix(rel, "internal/templates/src/js/") && reManualMetaCSRF.MatchString(line) {
			hits = append(hits, frontendGateHit{i + 1, "应用脚本禁止手工查询 meta[name=\"csrf-token\"]，请统一改用 WBUI.pageToken()"})
		}
		if reLegacyXReqWith.MatchString(line) {
			hits = append(hits, frontendGateHit{i + 1, "禁止发送已退役请求头 X-Requested-With"})
		}
		if reBareWindowDialog.MatchString(line) && !reDialogDeclPrefix.MatchString(line) {
			hits = append(hits, frontendGateHit{i + 1, "禁止裸调 confirm/alert（含 window./global./globalThis.），请统一改用 WBUI.confirm / WBUI.alert / WBUI.toast"})
		}
		if rel == "pkg/view/ui/src/js/ui/site-data.ts" && reSiteDataCodeZero.MatchString(line) {
			hits = append(hits, frontendGateHit{i + 1, "site-data.ts 禁止兼容已退役的 body.code === 0 信封，只接受 code === 200"})
		}
		if rel == "pkg/view/ui/src/js/ui/form-a11y.ts" && reNewMutationObserver.MatchString(line) {
			hits = append(hits, frontendGateHit{i + 1, "form-a11y.ts 不得自建第二套全文档 MutationObserver，请复用 WBUI.register"})
		}
		if convergedReadJSONScripts[rel] && reRawRespJSON.MatchString(line) {
			hits = append(hits, frontendGateHit{i + 1, "已收敛脚本禁止直接调用 .json()，请统一复用 WBUI.writeBase.readJSON"})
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
		{"internal/templates/src/js/media-lib.ts", `document.querySelector('meta[name="csrf-token"]')`, 1},
		{"pkg/builder/editor/src/js/editor/core.ts", `document.querySelector('meta[name="csrf-token"]')`, 0},
		{"internal/templates/src/js/a.ts", `headers: { 'X-Requested-With': 'fetch' }`, 1},
		{"internal/templates/src/js/a.ts", `if (!window.confirm('ok?')) return;`, 1},
		{"pkg/builder/editor/src/js/editor/methods/state.ts", `if (!window.confirm('ok?')) return;`, 1},
		{"internal/templates/src/js/a.ts", `if (confirm('ok?')) run();`, 1},
		{"internal/templates/src/js/a.ts", `alert('fail');`, 1},
		{"pkg/view/ui/src/js/ui/dirty_guard.ts", `if (global.confirm('ok?')) run();`, 1},
		{"pkg/view/ui/src/js/ui/site-data.ts", `if (body.code !== 0 && body.code !== 200) throw err;`, 1},
		{"internal/templates/src/js/a.ts", `window.WBUI.confirm('ok?', run);`, 0},
		{"internal/templates/src/js/a.ts", `ui.alert('fail');`, 0},
		{"internal/templates/src/js/a.ts", `function confirm(msg: string) { return msg; }`, 0},
		{"pkg/view/ui/src/js/ui/site-data.ts", `if (body.code !== 200) throw err;`, 0},
		{"pkg/view/ui/src/js/ui/form-a11y.ts", `const mo = new MutationObserver(() => {});`, 1},
		{"internal/templates/src/js/a.ts", `const tok = WBUI.pageToken();`, 0},
		{"internal/templates/src/js/ui/ai-fab.ts", `return resp.json();`, 1},
		{"internal/templates/src/js/ui/customer_pick.ts", `return res.ok ? res.json() : null;`, 1},
		{"internal/templates/src/js/ui/datarule-editor.ts", `const data = await response.json();`, 1},
		{"internal/templates/src/js/ui/ai-models.ts", `return resp.json();`, 1},
		{"internal/templates/src/js/ui/ai-models.ts", `return WBUI.writeBase!.readJSON(resp);`, 0},
		{"internal/templates/src/js/ui/product-preview.ts", `const payload = await response.json();`, 0},
		{"internal/templates/src/js/ui/site-commerce.ts", `payload = await response.json().catch(() => null);`, 0},
		{"internal/templates/src/js/login.ts", `const payload = await response.json();`, 0},
	}
	for _, tc := range cases {
		if got := len(scanFrontendRuntimeSource(tc.rel, tc.src)); got != tc.want {
			t.Errorf("%s (%s) 应命中 %d 次，实际 %d", tc.rel, tc.src, tc.want, got)
		}
	}
}
