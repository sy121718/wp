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

// TestTemplateStaticAssetsCarryVersion 断言生产模板的 /static/ 引用都必须带动态资产版本：
// 直接 `?v=%s` 由 jsVer（AssetVersion）填充，或由 `sprintf("%s?v=%s", ..., "/static/...")`
// 拼接；裸路径与硬编码版本都失败——静态缓存中间件只对版本等于当前资产摘要的请求
// 下发 immutable，硬编码值会被判为未知版本而退回 no-cache。
func TestTemplateStaticAssetsCarryVersion(t *testing.T) {
	root := repoRoot(t)
	base := filepath.Join(root, "internal/templates")

	var problems []string
	checked := 0

	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, werr error) error {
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

		// testdata/html-ui 是原始 HTML 交互夹具，不是生产模板：由测试以文件或测试路由直接渲染，
		// 不经过 StaticCacheMiddleware，且浏览器断言写死不带查询串的 href（admin-drawers.cjs:123）。
		// 夹具里也没有 Jet 执行环境，不能写 {{ safeURL(sprintf(...)) }}。
		if strings.Contains(relSlash, "/testdata/") {
			return nil
		}

		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		src := string(raw)
		for _, loc := range staticRefLiteralRe.FindAllStringSubmatchIndex(src, -1) {
			lit := src[loc[2]:loc[3]]
			checked++

			if strings.Contains(lit, "?v=%s") {
				continue
			}
			if strings.Contains(lit, "?v=") {
				problems = append(problems, fmt.Sprintf("%s:%d 硬编码静态资产版本 %q —— 改用 jsVer（AssetVersion）动态拼接",
					relSlash, staticLineOf(src, loc[0]), lit))
				continue
			}
			if strings.Contains(enclosingTemplateExpr(src, loc[0]), `sprintf("%s?v=%s"`) {
				continue
			}
			problems = append(problems, fmt.Sprintf("%s:%d 静态引用缺少 ?v= 版本参数：%q",
				relSlash, staticLineOf(src, loc[0]), lit))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 internal/templates 失败: %v", err)
	}
	if checked == 0 {
		t.Fatal("未扫到任何 /static/ 引用：判据失效（模板搬家或扫描规则失效？）")
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		t.Fatalf("模板静态资产版本参数门禁未通过（检查 %d 处，%d 处违规）:\n  %s\n"+
			"  修复：用 {{ safeURL(sprintf(\"/static/...?v=%%s\", (.[\"jsVer\"]))) }}（工作台用 (.jsVer)），不要写死版本",
			checked, len(problems), strings.Join(problems, "\n  "))
	}
}

func staticLineOf(src string, offset int) int {
	return strings.Count(src[:offset], "\n") + 1
}

// enclosingTemplateExpr 返回 offset 所在的 Jet {{ ... }} 表达式（找不到则返回空串）。
func enclosingTemplateExpr(src string, offset int) string {
	start := strings.LastIndex(src[:offset], "{{")
	if start < 0 {
		return ""
	}
	end := strings.Index(src[offset:], "}}")
	if end < 0 {
		return ""
	}
	return src[start : offset+end+2]
}
