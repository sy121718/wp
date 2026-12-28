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

// staticRefLiteralRe 抓模板里以引号包裹的 /static/ 引用字面量。
var staticRefLiteralRe = regexp.MustCompile(`["'](/static/[^"']*)["']`)

// 只认可属性绑定中的 assetURL 参数，普通 HTML 属性、旧版 sprintf 或相邻的无关调用均不能替代。
var assetBindingRe = regexp.MustCompile(`(?:^|\s):(?:href|src|data-[a-z0-9-]+-src)\s*=\s*'\s*assetURL\s*\([^']*"/static/[^"']*"\s*\)+\s*'`)

func assetVersionProblems(src, file string) (int, []string) {
	var problems []string
	literals := staticRefLiteralRe.FindAllStringSubmatchIndex(src, -1)
	bindings := assetBindingRe.FindAllStringIndex(src, -1)
	for _, loc := range literals {
		path := src[loc[2]:loc[3]]
		bound := false
		for _, span := range bindings {
			if span[0] <= loc[0] && loc[1] <= span[1] {
				bound = true
				break
			}
		}
		if !bound || strings.ContainsAny(path, "?#") {
			problems = append(problems, fmt.Sprintf("%s:%d 静态资产应以无版本路径交给 assetURL 绑定：%q", file, strings.Count(src[:loc[0]], "\n")+1, path))
		}
	}
	return len(literals), problems
}

func TestTemplateStaticAssetsRejectUnversionedReferences(t *testing.T) {
	for _, tc := range []struct {
		body string
		bad  int
	}{
		{`<link :href='assetURL("/static/theme.css")'>`, 0},
		{`<script :src='assetURL(textOr(.editorEntry ?? "", "/static/app.js"))'></script>`, 0},
		{`<section :data-map-src='assetURL("/static/data/map.svg")'>`, 0},
		{`<section data-map-src="/static/data/map.svg">`, 1},
		{`<section data-map-src='assetURL("/static/data/map.svg")'>`, 1},
		{`<section :data-map-src='assetURL("/static/data/map.svg?v=1")'>`, 1},
		{`<section :data-caption='assetURL("/static/data/map.svg")'>`, 1},
		{`<link href="/static/theme.css">`, 1},
		{`<script src="{{safeURL(sprintf("/static/ui.js?v=%s", .jsVer))}}"></script>`, 1},
		{`<script :src='assetURL("/static/ui.js?v=1")'></script>`, 1},
		{`<script src='assetURL("/static/ui.js")'></script>`, 1},
		{`<link :href='assetURL("/static/theme.css")'><script src="/static/ui.js"></script>`, 1},
	} {
		n, problems := assetVersionProblems(tc.body, "case.html")
		if n == 0 || len(problems) != tc.bad {
			t.Errorf("静态资源判定 %q，违规应为 %d，实际 %v", tc.body, tc.bad, problems)
		}
	}
}

// 对后台、公共错误页、工作台和展示页使用同一版本来源。
func TestTemplateStaticAssetsCarryVersion(t *testing.T) {
	root := repoRoot(t)

	var problems []string
	checked := 0

	for _, dir := range []string{"internal/templates", "pkg/view/ui/templates", "cmd/ui-showcase/templates", "pkg/builder", "internal/builder"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(path, ".html") {
				return nil
			}
			rel, rerr := filepath.Rel(root, path)
			if rerr != nil {
				rel = path
			}
			relSlash := filepath.ToSlash(rel)

			// testdata/html-ui 是原始 HTML 交互夹具，不是生产模板：由测试以文件或测试路由直接渲染，
			// 不经过 StaticCacheMiddleware，且浏览器断言写死不带查询串的 href（admin-drawers.cjs:123）。
			// 夹具里也没有 Jet 执行环境，不能绑定 assetURL。
			if strings.Contains(relSlash, "/testdata/") {
				return nil
			}

			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			n, failures := assetVersionProblems(string(raw), relSlash)
			checked += n
			problems = append(problems, failures...)
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s 失败: %v", dir, err)
		}
	}
	if checked == 0 {
		t.Fatal("未扫到任何 /static/ 引用：判据失效（模板搬家或扫描规则失效？）")
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		t.Fatalf("静态资产门禁未通过（检查 %d 处，%d 处违规）:\n  %s", checked, len(problems), strings.Join(problems, "\n  "))
	}
}
