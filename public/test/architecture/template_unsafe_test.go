package architecture

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	reScriptBlock = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	rePipeUnsafe  = regexp.MustCompile(`\|\s*unsafe\b`)
)

// TestTemplateNoUnapprovedUnsafe 禁止在模板 <script> 块内使用 `| unsafe`（须用 `| jsonScript`），
// 并把其余 `| unsafe` 严格限制在经审计的白名单（只减不增）内。
func TestTemplateNoUnapprovedUnsafe(t *testing.T) {
	root := repoRoot(t)

	// 已审计通过的 | unsafe 最大允许次数（均为邮件 HTML/纯文本模板、受控 CSS Keyframes、工作台预览桥或纯文本说明）：
	// 新增模板或新增 | unsafe 一律禁止。
	allowedCounts := map[string]int{
		"internal/templates/admin/layout.html":                      1,  // KeyframesCSS
		"internal/templates/fragments/inventory_reason_name.jet":    1,  // 纯文本/CSV 导出标签
		"internal/templates/fragments/mail_template_block.jet":      4,  // 受控邮件块组装 HTML
		"internal/templates/fragments/mail_template_document.jet":   1,  // 受控邮件外框 HTML
		"internal/templates/fragments/mail_template_node_inner.jet": 4,  // 受控邮件节点 HTML
		"internal/templates/fragments/mail_test_message.jet":        3,  // 邮件配置测试纯文本/HTML
		"internal/templates/fragments/media_export_readme.jet":      10, // ZIP 内纯文本 README
		"internal/templates/fragments/workbench_editor_bridge.jet":  1,  // 服务端转义后 JS 编辑器桥片段
	}

	// 允许在 <script> 中出现 | unsafe 的极少数非 JSON 桥接模板（严格限此 1 处）。
	allowedScriptUnsafe := map[string]bool{
		"internal/templates/fragments/workbench_editor_bridge.jet": true,
	}

	seen := map[string]int{}
	var problems []string

	for _, relBase := range []string{"internal/templates", "pkg/view/ui/templates"} {
		absBase := filepath.Join(root, filepath.FromSlash(relBase))
		err := filepath.WalkDir(absBase, func(path string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(path, ".html") && !strings.HasSuffix(path, ".jet") {
				return nil
			}
			rel, rerr := filepath.Rel(root, path)
			if rerr != nil {
				rel = path
			}
			relSlash := filepath.ToSlash(rel)
			// testdata 与静态 js/css fixture 不属于运行期模板。
			if strings.Contains(relSlash, "/testdata/") {
				return nil
			}
			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			src := string(raw)
			if !allowedScriptUnsafe[relSlash] {
				for _, block := range reScriptBlock.FindAllString(src, -1) {
					if rePipeUnsafe.MatchString(block) {
						problems = append(problems, fmt.Sprintf("%s: <script> 内禁止使用 | unsafe，请改用 | jsonScript", relSlash))
						break
					}
				}
			}
			if n := len(rePipeUnsafe.FindAllStringIndex(src, -1)); n > 0 {
				seen[relSlash] = n
				limit, ok := allowedCounts[relSlash]
				if !ok {
					problems = append(problems, fmt.Sprintf("%s: 发现未登记的 | unsafe（共 %d 处）", relSlash, n))
				} else if n > limit {
					problems = append(problems, fmt.Sprintf("%s: | unsafe 数量超过白名单上限（实际 %d > 上限 %d）", relSlash, n, limit))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描模板目录 %s 失败: %v", relBase, err)
		}
	}

	for file, limit := range allowedCounts {
		if seen[file] == 0 {
			problems = append(problems, fmt.Sprintf("白名单条目已清零可移除：%s（原上限 %d）", file, limit))
		}
	}

	if len(problems) > 0 {
		sort.Strings(problems)
		t.Fatalf("模板 | unsafe 安全审计未通过:\n  %s", strings.Join(problems, "\n  "))
	}
}
