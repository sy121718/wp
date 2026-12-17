package templates

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 后台与工作台模板已无内联脚本白名单：所有页面脚本都在
// internal/templates/src/js/**（assetbuild 转译产物）。新增脚本请写到
// src/js/ui/ 并在模板中用 <script src> 引入；必须内联时在此登记处数与理由。
var inlineScriptAllowance = map[string]struct {
	Count  int
	Reason string
}{}

var (
	scriptTagRe  = regexp.MustCompile(`(?is)<script\b([^>]*)>`)
	jetCommentRe = regexp.MustCompile(`(?s)\{\*.*?\*\}`)
	attrsRe      = regexp.MustCompile(`(?i)\b(src|type)\s*=\s*("[^"]*"|'[^']*')`)
)

func inlineScripts(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取模板失败 %s: %v", path, err)
	}
	text := jetCommentRe.ReplaceAllString(string(raw), "")
	count := 0
	for _, m := range scriptTagRe.FindAllStringSubmatch(text, -1) {
		attrs := m[1]
		hasSrc := false
		isJSON := false
		for _, a := range attrsRe.FindAllStringSubmatch(attrs, -1) {
			value := strings.Trim(strings.TrimSpace(a[2]), `"'`)
			switch strings.ToLower(a[1]) {
			case "src":
				hasSrc = true
			case "type":
				isJSON = strings.Contains(strings.ToLower(value), "json")
			}
		}
		if hasSrc || isJSON {
			continue
		}
		count++
	}
	return count
}

func TestAdminTemplatesHaveNoNewInlineScripts(t *testing.T) {
	seen := map[string]int{}
	var unexpected []string

	for _, root := range []string{"admin", "workbench"} {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".html") {
				return nil
			}
			rel := filepath.ToSlash(path)
			n := inlineScripts(t, path)
			if n == 0 {
				return nil
			}
			seen[rel] = n
			allowance, ok := inlineScriptAllowance[rel]
			if !ok {
				unexpected = append(unexpected, rel)
				return nil
			}
			if allowance.Count != n {
				t.Errorf("%s 的内联脚本处数变了：登记 %d 处，实际 %d 处 —— 新增的那一处请抽到 internal/templates/src/js/ui/ 下（并在模板里用 <script src> 引入）",
					rel, allowance.Count, n)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("遍历模板目录 %s 失败: %v", root, err)
		}
	}

	sort.Strings(unexpected)
	for _, rel := range unexpected {
		t.Errorf("%s 出现未登记的内联业务脚本：抽到 internal/templates/src/js/ui/ 下（形态见 src/js/ui/login.ts），"+
			"确实必须内联时在 inlineScriptAllowance 里登记处数与理由", rel)
	}

	var stale []string
	for rel := range inlineScriptAllowance {
		if seen[rel] == 0 {
			stale = append(stale, rel)
		}
	}
	sort.Strings(stale)
	for _, rel := range stale {
		t.Errorf("inlineScriptAllowance 里的 %s 已不再有内联脚本：删掉这一条", rel)
	}
}
