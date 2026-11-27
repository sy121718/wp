package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 组件样式的编译顺序必须由 core.AdvancedClasses 一处决定：组件基底先、
// 作者设置后。同选择器同特异度下后写者胜，顺序反了，用户在「布局」页签里
// 设的外距 / 内距就会被组件自带的 `margin: 0; padding: 0` 静默吃掉。
//
// 所以组件不得自己调 core.CompileAdvanced，也不得再用三参旧签名。
var (
	advancedCallRe = regexp.MustCompile(`core\.CompileAdvanced\(`)
	classesCallRe  = regexp.MustCompile(`core\.AdvancedClasses\([^()]*\)`)
)

func TestComponentStylesGoThroughAdvancedClasses(t *testing.T) {
	root := repoRoot(t)
	roots := []string{
		filepath.Join(root, "pkg", "builder", "components"),
		filepath.Join(root, "internal", "builder", "extensions"),
	}

	var violations []string
	for _, dir := range roots {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			body, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil
			}
			text := string(body)
			rel, _ := filepath.Rel(root, path)
			if advancedCallRe.MatchString(text) {
				violations = append(violations, rel+": 直接调 core.CompileAdvanced，改用 core.AdvancedClasses(node, &p, ctx, CompileCSS)")
			}
			for _, m := range classesCallRe.FindAllString(text, -1) {
				if strings.Count(m, ",") < 3 {
					violations = append(violations, rel+": AdvancedClasses 用了三参旧签名（缺组件基底的编译函数）: "+m)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s 失败: %v", dir, err)
		}
	}

	if len(violations) > 0 {
		t.Fatalf("组件样式编译顺序必须由 core.AdvancedClasses 统一保证，发现 %d 处越界:\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
}
