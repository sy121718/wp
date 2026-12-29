package templates

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 开发中的 HTML 源必须进入 jetcheck 的跨根检查。这里从脚本读取真实检查范围，
// 避免维护第二张目录清单。独立浏览器扩展和 public/mockup 是静态页面。
func TestJetStructureScanRoots(t *testing.T) {
	root := os.DirFS("../..")
	script, err := fs.ReadFile(root, "scripts/check-jetcheck.sh")
	if err != nil {
		t.Fatal(err)
	}
	loop := regexp.MustCompile(`(?m)^for dir in ([^;\n]+); do\s+run_jetcheck "\$dir" "[^"]+" -url-only -ext \.html,\.jet$`).FindSubmatch(script)
	if loop == nil {
		t.Fatal("未找到跨模板根结构检查，请核对 check-jetcheck.sh 的执行入口")
	}
	roots := strings.Fields(string(loop[1]))
	seen := make(map[string]int)
	for _, code := range []string{"cmd", "internal", "pkg"} {
		err := fs.WalkDir(root, code, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				// 金样是已渲染输出，Jet 自测包含非 HTML 和故意损坏的语法样例。
				switch path {
				case "pkg/builder/testdata/golden", "pkg/view/engine/testData", "pkg/view/engine/loaders/multi/testData":
					return fs.SkipDir
				}
				return nil
			}
			// 这两份是直接交给浏览器的静态夹具，未进入 Jet。
			switch path {
			case "internal/module/workbench/fixtures/repeater_browser.html", "pkg/captcha/testdata/turnstile_live.html":
				return nil
			}
			switch filepath.Ext(path) {
			case ".html", ".jet":
			default:
				return nil
			}
			for _, dir := range roots {
				if strings.HasPrefix(path, dir+"/") {
					seen[dir]++
					return nil
				}
			}
			t.Errorf("%s 未纳入 scripts/check-jetcheck.sh 的指令与 HTML 结构检查", path)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range roots {
		if seen[dir] == 0 {
			t.Errorf("%s 没有实际检查的模板", dir)
		}
	}
}
