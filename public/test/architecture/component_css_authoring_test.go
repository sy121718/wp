package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 组件样式的唯一写法是随组件嵌入的 .css 源（ApplyComponentCSS*）。
// Go 侧 compileCSS 只允许计算变量并调用 DSL；直接往 CSSBuckets 写声明
// 会绕过 ApplyComponentCSSTmpl 的属性/值/选择器白名单，因此这里把入口收死。
var (
	componentCSSRoots = []string{
		filepath.Join("pkg", "builder", "components"),
		filepath.Join("internal", "builder", "extensions"),
	}
	directCSSDeclRe = regexp.MustCompile(`\bb\.(Add|AddHover|AddHoverNone|AddActive|AddContainer|AddThemeQuery|AddStyleQuery|AddKeyframes|AddKeyframesDecls|AddPropertyDecls)\s*\(`)
	// 引擎级例外：目前没有。新增例外必须在这里登记理由，并说明为何不能走 DSL。
	directCSSDeclAllowlist = map[string]string{}
)

func TestComponentStylesGoThroughCSSDSL(t *testing.T) {
	root := repoRoot(t)
	scanned := 0
	usedAllow := map[string]bool{}
	for _, relRoot := range componentCSSRoots {
		base := filepath.Join(root, relRoot)
		err := filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				if info.Name() == "testdata" || info.Name() == "vendor" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			scanned++
			rel, rerr := filepath.Rel(root, path)
			if rerr != nil {
				return rerr
			}
			rel = filepath.ToSlash(rel)
			body, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			src := stripGoComments(string(body))
			for _, loc := range directCSSDeclRe.FindAllStringIndex(src, -1) {
				line := strings.Count(src[:loc[0]], "\n") + 1
				if reason, ok := directCSSDeclAllowlist[rel]; ok && reason != "" {
					usedAllow[rel] = true
					continue
				}
				t.Errorf("%s:%d 直接向 CSSBuckets 写声明：组件样式必须写在组件的 .css 源里，"+
					"Go 侧只计算变量并调用 ApplyComponentCSS*（否则绕过属性/值/选择器白名单）", rel, line)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("遍历 %s 失败: %v", relRoot, err)
		}
	}
	if scanned < 40 {
		t.Fatalf("只扫描到 %d 个组件 Go 文件：目录结构变了或扫描器空转", scanned)
	}
	for file := range directCSSDeclAllowlist {
		// 例外清单只减不增：已不再命中时必须删掉登记，防止清单变成永久放行。
		if !usedAllow[file] {
			t.Errorf("%s 的直写例外已不再命中，请从 directCSSDeclAllowlist 删除", file)
		}
	}
}

// stripGoComments 去掉行注释与块注释，避免注释里的示例被当成真实调用。
func stripGoComments(src string) string {
	var out strings.Builder
	for i := 0; i < len(src); {
		switch {
		case strings.HasPrefix(src[i:], "//"):
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return out.String()
			}
			i += end + 4
		default:
			out.WriteByte(src[i])
			i++
		}
	}
	return out.String()
}
