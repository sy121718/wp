package templates

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"go_wp/public/test/architecture/internal/source"
)

var jsControlCreateRe = regexp.MustCompile(`createElement\(\s*['"](input|select|textarea)['"]\s*\)`)

var jsTagBaseClasses = map[string][]string{
	"input":    {"form-input", "wbs-native"},
	"select":   {"form-select", "wbs-native"},
	"textarea": {"form-textarea", "wbs-native"},
}

var jsControlOwnerRe = regexp.MustCompile(`([a-zA-Z_$][\w$]*)\s*=\s*[\w$.]+\.createElement\(`)
var jsRichClassRe = regexp.MustCompile(`(?m)^\s*([\w$]+)\.className\s*=\s*(?:[^;\n]*\?\s*['"]sre-dialog-input(?: [^'"]*)?['"]\s*:\s*)?['"]sre-dialog-input['"]\s*;?\s*$`)

var jsTypeAssignRe = regexp.MustCompile(`type\s*=\s*['"]([a-zA-Z]+)['"]`)

// jsScanRoot 只用于报错文案；实际扫描面是复合静态资产 FS 的 js/ 子树
// （pkg 公共控件 + 应用专用脚本），搬包后仍然覆盖两侧。
const jsScanRoot = "static/js"

var jsScanExcludedDirs = map[string]string{
	"editor":    "编辑器检查器控件族的外观真源是 editor.css，不吃后台基座类",
	"workbench": "旧工作台目录已删除，保留该键只为让旧路径显式失败而不是静默放行",
}

var jsFileExemptions = map[string]string{
	"editor-app/host.js":                     "编辑器宿主适配层：预览表单字段在编辑器工作台 iframe 内创建，外观真源是 editor.css，不吃后台基座类",
	"editor-app/index.js":                    "编辑器宿主装配：导航新建等编辑器内联控件的外观真源是 editor.css，不吃后台基座类",
	"editor-app/methods/controls/product.js": "商品选品面板属编辑器检查器控件族，外观真源是 editor.css，不吃后台基座类",
	"icons.js":                               "公开站点图标选择器（.sky-ip-* 族）：外观真源是前台主题 CSS，不属于后台基座作用域",
	"ui/select.js": "WBUI.select 的自定义下拉：原生 select 在 enhance() 里被加上 wbs-native（ui/select.js:73），" +
		"实际外观走 .wbs 族（ui.css），不重复挂 form-select",
}

type jsControlHit struct {
	file      string
	line      int
	tag       string
	window    string
	richInput bool
}

const jsWindowLines = 12

func scanJSControlCreations(t *testing.T, relPath, src string) []jsControlHit {
	t.Helper()
	src, err := source.TSCode(src, nil)
	if err != nil {
		t.Fatalf("%s 解析失败: %v", relPath, err)
	}
	lines := strings.Split(src, "\n")
	var hitLines []int
	for i, ln := range lines {
		if jsControlCreateRe.MatchString(ln) {
			hitLines = append(hitLines, i)
		}
	}
	var out []jsControlHit
	for k, i := range hitLines {
		end := i + jsWindowLines
		if k+1 < len(hitLines) && hitLines[k+1] < end {
			end = hitLines[k+1]
		}
		if end > len(lines) {
			end = len(lines)
		}
		m := jsControlCreateRe.FindStringSubmatch(lines[i])
		// 富文本对话框的 input 与 textarea 分支共用同一次 className 赋值。
		richInput := false
		if strings.HasPrefix(relPath, "rich-editor/") && m[1] != "select" {
			owner := jsControlOwnerRe.FindStringSubmatch(lines[i])
			for _, assignment := range jsRichClassRe.FindAllStringSubmatch(strings.Join(lines[i:min(i+20, len(lines))], "\n"), -1) {
				if owner != nil && assignment[1] == owner[1] {
					richInput = true
					break
				}
			}
		}
		out = append(out, jsControlHit{
			richInput: richInput,
			file:      relPath,
			line:      i + 1,
			tag:       m[1],
			window:    strings.Join(lines[i:end], "\n"),
		})
	}
	return out
}

func jsControlVerdict(h jsControlHit) (bool, string) {
	for _, cls := range jsTagBaseClasses[h.tag] {
		if strings.Contains(h.window, cls) {
			return true, "基座类 " + cls
		}
	}
	for _, m := range jsTypeAssignRe.FindAllStringSubmatch(h.window, -1) {
		if adminFormSkipTypes[strings.ToLower(m[1])] {
			return true, "非录入控件 type=" + strings.ToLower(m[1])
		}
	}
	if h.richInput {
		return true, "富文本控件 sre-dialog-input"
	}
	return false, ""
}

// jsScanExcludedTree 判断 TS 源在 /static/js 下的相对路径是否落在排除目录里
// （与 jsScanExcludedDirs 同一份理由，只是扫描面从产物换成了 TS 源）。
func jsScanExcludedTree(rel string) bool {
	for dir := range jsScanExcludedDirs {
		if rel == dir || strings.HasPrefix(rel, dir+"/") {
			return true
		}
	}
	return false
}

func TestJSGeneratedControlsCarryBaseClass(t *testing.T) {
	var hits []jsControlHit
	hitFiles := map[string]int{}
	// 从去掉注释的 TS 真源识别控件，并保留原始行号。
	for _, src := range walkTSSources(t) {
		rel := strings.TrimPrefix(src.logical, "js/")
		if jsScanExcludedTree(rel) {
			continue
		}
		hs := scanJSControlCreations(t, rel, src.text)
		if len(hs) > 0 {
			hitFiles[rel] = len(hs)
			hits = append(hits, hs...)
		}
	}

	if len(hits) == 0 {
		t.Fatalf("在 %s 下没有扫到任何 createElement('input'|'select'|'textarea') —— 扫描面或正则已失效", jsScanRoot)
	}

	var bad []string
	for _, h := range hits {
		if ok, _ := jsControlVerdict(h); ok {
			continue
		}
		if reason, ok := jsFileExemptions[h.file]; ok {
			_ = reason
			continue
		}
		bad = append(bad, "  "+h.file+":"+strconv.Itoa(h.line)+" createElement('"+h.tag+"') 无基座类（期望 "+strings.Join(jsTagBaseClasses[h.tag], " / ")+"）")
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		t.Fatalf("动态生成的控件缺少对应的基座类：\n%s", strings.Join(bad, "\n"))

	}

	for f, reason := range jsFileExemptions {
		if hitFiles[f] == 0 {
			t.Errorf("jsFileExemptions 里的 %q 已不再命中动态控件（理由：%s）—— 条目应随之删除", f, reason)
		}
		if strings.TrimSpace(reason) == "" {
			t.Errorf("jsFileExemptions 里的 %q 没写理由", f)
		}
	}

	if _, ok := jsFileExemptions["media-admin.js"]; ok {
		t.Error("media-admin.js 不得登记为豁免 —— 它是本轮漏网的文件，必须每个动态控件都带基座类")
	}
}

func TestJSControlScannerBadSamples(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want bool
	}{
		{"裸写 text input（本轮漏网的原形）", "var a = document.createElement('input'); a.type = 'text';", false},
		{"裸写 textarea", "var a = document.createElement('textarea'); a.rows = 3;", false},
		{"裸写 select", "var a = document.createElement('select');", false},
		{"input 带 form-input", "var a = document.createElement('input'); a.className = 'form-input';", true},
		{"textarea 带 form-textarea", "var a = document.createElement('textarea'); a.className = 'form-textarea';", true},
		{"select 带 form-select", "var a = document.createElement('select'); a.className = 'form-select';", true},
		{"错配：input 挂 form-select 不算过", "var a = document.createElement('input'); a.className = 'form-select';", false},
		{"checkbox 不吃基座", "var a = document.createElement('input'); a.type = 'checkbox';", true},
		{"radio 不吃基座", "var a = document.createElement('input'); a.type = 'radio';", true},
		{"hidden 不吃基座", "var a = document.createElement('input'); a.type = 'hidden';", true},
		{"内联豁免缺理由 = 失败", "var a = document.createElement('input'); // js-base-skip:", false},
		{"注释附理由仍失败", "var a = document.createElement('input'); // js-base-skip: 前台控件族，外观在主题 CSS", false},
		{"注释里的基座类无效", "var a = document.createElement('input'); /* a.className = 'form-input'; */", false},
		{"其他目录不能套用富文本类", "var a = document.createElement('input');\na.className = 'sre-dialog-input';", false},
	}
	for _, c := range cases {
		hits := scanJSControlCreations(t, "probe.js", c.src)
		if len(hits) != 1 {
			t.Errorf("%s: 期望扫到 1 个命中，实际 %d", c.name, len(hits))
			continue
		}
		got, why := jsControlVerdict(hits[0])
		if got != c.want {
			t.Errorf("%s: 判定 = %v（依据 %q），期望 %v", c.name, got, why, c.want)
		}
	}
}

func TestRichEditorInputClassOwnership(t *testing.T) {
	for _, tc := range []struct {
		assignment string
		want       bool
	}{
		{"title.className = 'sre-dialog-input';", true},
		{"other.className = 'sre-dialog-input';", false},
		{"// title.className = 'sre-dialog-input';", false},
		{"/* title.className = 'sre-dialog-input'; */", false},
	} {
		hits := scanJSControlCreations(t, "rich-editor/probe.js", "var title = document.createElement('input');\n"+tc.assignment)
		if len(hits) != 1 {
			t.Fatal("输入框扫描失效")
		}
		if ok, _ := jsControlVerdict(hits[0]); ok != tc.want {
			t.Errorf("错误判定 %s", tc.assignment)
		}
	}
}
