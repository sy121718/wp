package builder

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"go_wp/pkg/view/engine"
)

// 组件的显示文案通过 t 或原生取词指令声明，渲染期由 Jet 注入译文。
var (
	cjkRe         = regexp.MustCompile(`[\p{Han}]`)
	jetCommentRe  = regexp.MustCompile(`(?s)\{\*.*?\*\}`)
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	applyI18nRe   = regexp.MustCompile(`func \([^)]*\) ApplyI18n\(`)
	// tCallRe 命中模板里的完整取词调用，tplKeyRe 只取 key 做形状校验。
	tCallRe    = regexp.MustCompile(`\bt\(\s*"[^"]*"\s*,\s*"[^"]*"(?:\s*,[^)]*)?\)`)
	tplKeyRe   = regexp.MustCompile(`\bt\(\s*"([^"]*)"`)
	keyShapeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,14}$`)
)

func visibleText(tpl string) string {
	tpl = jetCommentRe.ReplaceAllString(tpl, "")
	return htmlCommentRe.ReplaceAllString(tpl, "")
}

func hasVisibleCJK(tpl string) bool {
	return cjkRe.MatchString(visibleText(tpl))
}

func TestComponentI18nScanLogic(t *testing.T) {
	cases := []struct {
		name string
		tpl  string
		want bool
	}{
		{"可见中文命中", "<button class=\"btn\">提交</button>", true},
		{"中文属性值也命中", "<input placeholder=\"请输入关键词\">", true},
		{"纯英文不命中", "<button class=\"btn\">Submit</button>", false},
		{"Jet 注释里的中文不命中", "{* 提交按钮：说明 *}<span>Submit</span>", false},
		{"HTML 注释里的中文不命中", "<!-- 提交按钮 --><span>Submit</span>", false},
		{"多行 Jet 注释里的中文不命中", "{*\n第一行说明\n第二行说明\n*}<p>ok</p>", false},
		{"注释之外有中文则命中", "{* 注释 *}<p>确定</p>", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasVisibleCJK(tc.tpl); got != tc.want {
				t.Fatalf("hasVisibleCJK(%q) = %v，期望 %v", tc.tpl, got, tc.want)
			}
		})
	}
}

// 先经过与生产相同的指令展开，普通中文属性和取词属性不能相互掩盖。
func TestComponentTranslatedAttributes(t *testing.T) {
	for _, tc := range []struct {
		src     string
		missing bool
	}{
		{`<button t:aria-label="siteBack|返回" t="siteGo">前往</button>`, false},
		{`<button t:aria-label="siteBack|返回" title="未取词"></button>`, true},
	} {
		body, err := engine.ExpandSugar("component.html", tc.src, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := hasVisibleCJK(tCallRe.ReplaceAllString(body, "")); got != tc.missing {
			t.Errorf("取词检测结果错误：%s", body)
		}
	}
}

// 校验展开后的取词调用和词条名，禁止在 Go 侧为组件拼界面文案。
func TestComponentTextGoesThroughTemplateT(t *testing.T) {
	var dirs []string
	for _, root := range componentRoots {
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatalf("读取组件目录 %s 失败: %v", root, err)
		}
		for _, e := range entries {
			if e.IsDir() {
				dirs = append(dirs, filepath.Join(root, e.Name()))
			}
		}
	}
	if len(dirs) == 0 {
		t.Fatal("组件扫描覆盖面为零：组件目录路径变了，这道门禁已失效")
	}

	var withText, viaTemplate int
	var gaps, legacy, badKeys []string
	for _, dir := range dirs {
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		name := filepath.Base(dir)
		hasText := false
		applies := false
		var keys []string
		for _, f := range files {
			if f.IsDir() {
				continue
			}
			data, rerr := os.ReadFile(filepath.Join(dir, f.Name()))
			if rerr != nil {
				continue
			}
			switch {
			case strings.HasSuffix(f.Name(), ".html"):
				expanded, err := engine.ExpandSugar(filepath.Join(dir, f.Name()), string(data), nil)
				if err != nil {
					t.Fatal(err)
				}
				tpl := visibleText(expanded)
				if cjkRe.MatchString(tpl) {
					hasText = true
				}
				// 去掉取词调用的兜底文案后仍有中文，说明中文没走 t。
				if cjkRe.MatchString(tCallRe.ReplaceAllString(tpl, "")) {
					gaps = append(gaps, name+"/"+f.Name())
				}
				for _, m := range tplKeyRe.FindAllStringSubmatch(tpl, -1) {
					keys = append(keys, m[1])
					if !keyShapeRe.MatchString(m[1]) {
						badKeys = append(badKeys, name+"/"+f.Name()+": "+m[1])
					}
				}
			case strings.HasSuffix(f.Name(), ".go"):
				if applyI18nRe.MatchString(string(data)) {
					applies = true
				}
			}
		}
		if !hasText {
			continue
		}
		withText++
		if len(keys) > 0 {
			viaTemplate++
		}
		if applies {
			legacy = append(legacy, name)
		}
	}

	sort.Strings(gaps)
	sort.Strings(legacy)
	sort.Strings(badKeys)
	if len(gaps) > 0 {
		t.Errorf("以下模板有未走 t(...) 的可见中文：\n  %s", strings.Join(gaps, "\n  "))
	}
	if len(legacy) > 0 {
		t.Errorf("以下组件模板已改走 t(...)，Go 侧仍保留 ApplyI18n（双轨）：\n  %s", strings.Join(legacy, "\n  "))
	}
	if len(badKeys) > 0 {
		t.Errorf("词条 key 必须是 ≤15 字符的 ASCII 字母数字、首字符为字母：\n  %s", strings.Join(badKeys, "\n  "))
	}
	if withText == 0 || viaTemplate == 0 {
		t.Fatalf("扫描到含中文的组件 %d 个、走模板 t 的 %d 个 —— 判据已失效", withText, viaTemplate)
	}
	t.Logf("含可见中文的组件 %d 个，全部经模板 t(...) 取词", withText)
}
