package builder

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 组件取词契约：模板只写 t("key", "中文兜底")，译文由 pkg/builder/jetview.go 在渲染期
// 注入的 t 提供；Go 侧不再为界面文案产出成品句。
//
// 历史机制 I18nAware（Go 侧 ApplyI18n 换译文）只剩 internal/builder/extensions 的迁移项，
// 台账见 tasks/todo.md「组件取词迁到模板 t」。组件目录里出现硬编码中文，必须走模板 t。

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

// extensionsPendingI18n 是站内业务片段的迁移台账（只减不增）。
//
// 条目成立有两种状态，二者都必须仍有 Go 侧 ApplyI18n：
//  1. 模板里还有没走 t(...) 的可见中文（未迁）；
//  2. 模板中文已全部走 t(...)，但 ApplyI18n 只用 site.fragment.* 这类与运行期片段
//     共用的点分 key——它们不是组件自己的界面文案，改名要连 internal/templates 与
//     internal/module 一起迁，属独立批次。
//
// carticon 属第二种：组件自身文案（图标名、加载态、降级提示、无脚本提示）已走模板 t，
// 仍由 ApplyI18n 填的只有 12 条 site.fragment.cart.* / site.fragment.stock.*。
var extensionsPendingI18n = map[string]string{
	"carticon": "购物车片段文案走 site.fragment.cart.* 点分 key（与运行期片段共用），随词库改名批次迁",
}

// applyI18nSharedOnly 判断 ApplyI18n 取用的是不是「与运行期片段共用」的 site.fragment.*
// 词条。出现任何组件自有 key 都算双轨，必须删掉。
func applyI18nSharedOnly(src string) bool {
	start := strings.Index(src, "ApplyI18n(")
	if start < 0 {
		return false
	}
	body := src[start:]
	if end := strings.Index(body, "\n}\n"); end > 0 {
		body = body[:end]
	}
	found := false
	for _, lit := range quotedLiterals(body) {
		if !strings.Contains(lit, ".") || lit[0] < 'a' || lit[0] > 'z' {
			continue
		}
		found = true
		if !strings.HasPrefix(lit, "site.fragment.") {
			return false
		}
	}
	return found
}

// quotedLiterals 抓出源码里的双引号字面量，够用即可（此处只判定 key 前缀）。
func quotedLiterals(src string) []string {
	var out []string
	for i := 0; i < len(src); i++ {
		if src[i] != '"' {
			continue
		}
		j := i + 1
		for j < len(src) && src[j] != '"' {
			j++
		}
		if j >= len(src) {
			break
		}
		out = append(out, src[i+1:j])
		i = j
	}
	return out
}

func TestApplyI18nSharedOnlyRecognizesFragmentKeys(t *testing.T) {
	shared := "func (v *View) ApplyI18n(text func(key, fallback string) string) {\n" +
		"\tv.CartLabels.Empty = text(\"site.fragment.cart.empty\", v.CartLabels.Empty)\n}\n"
	if !applyI18nSharedOnly(shared) {
		t.Fatal("只用 site.fragment.* 的 ApplyI18n 应算共享词条")
	}
	own := "func (v *View) ApplyI18n(text func(key, fallback string) string) {\n" +
		"\tv.Label = text(\"site.component.addToCart.button\", v.Label)\n}\n"
	if applyI18nSharedOnly(own) {
		t.Fatal("组件自有 key 必须判成双轨，不能靠台账放行")
	}
	if applyI18nSharedOnly("func (v *View) ApplyI18n(t func(string, string) string) {\n}\n") {
		t.Fatal("没有取词字面量的 ApplyI18n 不该被当成共享词条")
	}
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

// TestComponentTextGoesThroughTemplateT 是组件层唯一的取词判据：
// 模板里的可见中文必须全部写在 t("key", "兜底") 里，且不再保留 Go 侧 ApplyI18n。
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
	fragmentOnly := map[string]bool{}
	for _, dir := range dirs {
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		name := filepath.Base(dir)
		hasText := false
		applies := false
		var applySrcs []string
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
			case strings.HasSuffix(f.Name(), ".jet"):
				tpl := visibleText(string(data))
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
					applySrcs = append(applySrcs, string(data))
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
			shared := true
			for _, s := range applySrcs {
				if !applyI18nSharedOnly(s) {
					shared = false
				}
			}
			fragmentOnly[name] = shared
		}
	}

	// 台账双向登记：条目必须仍用 ApplyI18n，且要么还有未走 t 的中文，要么只剩与运行期
	// 片段共用的 site.fragment.* 词条。
	var stale []string
	for gone := range extensionsPendingI18n {
		found := false
		for _, g := range gaps {
			if strings.HasPrefix(g, gone+"/") {
				found = true
			}
		}
		stillLegacy := false
		for _, l := range legacy {
			if l == gone {
				stillLegacy = true
			}
		}
		if !stillLegacy || (!found && !fragmentOnly[gone]) {
			stale = append(stale, gone)
		}
	}
	kept := func(list []string) []string {
		var out []string
		for _, item := range list {
			name := strings.SplitN(item, "/", 2)[0]
			if _, ok := extensionsPendingI18n[name]; ok {
				continue
			}
			out = append(out, item)
		}
		return out
	}
	gaps, legacy = kept(gaps), kept(legacy)

	sort.Strings(gaps)
	sort.Strings(legacy)
	sort.Strings(badKeys)
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("extensionsPendingI18n 里的 %s 已不再匹配现状（迁完了就删条目），请核对台账",
			strings.Join(stale, "、"))
	}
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
