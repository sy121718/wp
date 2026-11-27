package workbenchhttp

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestContentPanelsHoistedBeforeFields 守「内容」页签的字段顺序：
//
// 服务端先按 ct tag 渲染一屏参数（一次切换几张 / 自动播放间隔 / 间距…），
// 内容面板（图片列表、列表项、表格数据、菜单项）是之后 append 的 —— 不搬就永远
// 排在参数下面，作者点开图片轮播看到的第一屏全是参数，真正要改的图集在最底下。
//
// 三件事必须同时成立，缺一条用户就又看到「参数在上」：
//  1. 内容面板整体提到字段区之前（hoistContentPanels 以 into 之前的字段区末尾为界）；
//  2. 参数控件延后到搬完之后再渲染（每屏显示数、首图优先加载不是内容数据）；
//  3. 轮播屏列表压在内容面板之上（它自己 insertBefore 到 summary 之后）。
func TestContentPanelsHoistedBeforeFields(t *testing.T) {
	text, body := hoistSource(t)

	// 切片的界必须是「字段区末尾之后」，否则搬的是整段字段。
	if !strings.Contains(body, "fieldMark.nextSibling") {
		t.Errorf("hoistContentPanels 没有以字段区末尾为界：\n%s", body)
	}
	if !strings.Contains(body, "group.insertBefore(el, anchor)") {
		t.Errorf("hoistContentPanels 没有把节点搬到锚点之前：\n%s", body)
	}

	// content 分支内：先把字段区节点渲染完，再搬，再渲染参数控件，最后插屏列表。
	atContent := strings.Index(text, "ctx.self.tab === 'content'")
	if atContent < 0 {
		t.Fatalf("找不到 content 分支")
	}
	atInto := strings.Index(text[atContent:], "into(ctx, contentGroup, function () {")
	atHoist := indexOfCodeLine(text[atContent:], "hoistContentPanels(contentGroup, fieldMark)")
	atParam := indexOfCodeLine(text[atContent:], "if (perViewParams) sliderPanel(ctx);")
	atEager := indexOfCodeLine(text[atContent:], "if (eagerParams) carouselFirstEagerControl(ctx);")
	atSlides := indexOfCodeLine(text[atContent:], "slideListPanel(ctx, contentGroup, sliderHost)")
	for name, idx := range map[string]int{
		"into(contentGroup)":     atInto,
		"hoistContentPanels":     atHoist,
		"sliderPanel(参数)":        atParam,
		"carouselFirstEager(参数)": atEager,
		"slideListPanel":         atSlides,
	} {
		if idx < 0 {
			t.Fatalf("content 分支缺少 %s（被注释掉也算缺）", name)
		}
	}
	if !(atInto < atHoist) {
		t.Errorf("内容面板必须在字段渲染之后才搬：into=%d hoist=%d", atInto, atHoist)
	}
	if !(atHoist < atParam) {
		t.Errorf("「每屏显示数」是参数，必须延后到搬完之后渲染：hoist=%d param=%d", atHoist, atParam)
	}
	if !(atHoist < atEager) {
		t.Errorf("「首图优先加载」是参数，必须延后到搬完之后渲染：hoist=%d eager=%d", atHoist, atEager)
	}
	if !(atHoist < atSlides) {
		t.Errorf("轮播屏列表要在内容面板之上，必须在搬完之后插入：hoist=%d slides=%d", atHoist, atSlides)
	}

	// 两个参数控件不能再留在字段渲染段里（否则会跟着内容面板一起上移）。
	first := text[atContent : atContent+atHoist]
	if strings.Contains(first, "if (ctx.node.type === 'core.slider') sliderPanel(ctx);") {
		t.Errorf("sliderPanel 仍在字段渲染段里，会跟着内容面板上移")
	}
	if strings.Contains(first, "carouselFirstEagerControl(ctx);") {
		t.Errorf("carouselFirstEagerControl 仍在字段渲染段里，会跟着内容面板上移")
	}
}

// TestHoistContentPanelsReordersDom 真跑一遍 hoistContentPanels：把 misc.ts 里的
// 函数源码取出来，在 Chromium 里对真实 DOM 调一次，断言新内容面板落在 schema
// 字段之前、且两者各自的相对顺序不变。
func TestHoistContentPanelsReordersDom(t *testing.T) {
	chrome, err := exec.LookPath("google-chrome")
	if err != nil {
		chromium, err2 := exec.LookPath("chromium")
		if err2 != nil {
			t.Skip("缺少 Chromium，跳过面板排序行为测试")
		}
		chrome = chromium
	}
	_, body := hoistSource(t)
	page := "<!doctype html><meta charset=\"utf-8\">" +
		"<details id=\"g\"><summary>内容</summary>" +
		"<div id=\"f1\">字段一</div><div id=\"f2\">字段二</div></details>" +
		"<script>" + stripTSAnnotations(body) + "</script>" +
		"<script>" +
		"var g = document.getElementById('g');" +
		"var mark = g.lastElementChild;" +
		"['p1','p2'].forEach(function (id) { var d = document.createElement('div'); d.id = id; g.appendChild(d); });" +
		"try { hoistContentPanels(g, mark); document.title = Array.prototype.map.call(g.children, function (c) { return c.id || c.tagName.toLowerCase(); }).join(','); }" +
		"catch (e) { document.title = 'ERR:' + e.message; }" +
		"</script>"
	dir := t.TempDir()
	file := filepath.Join(dir, "hoist.html")
	if err := os.WriteFile(file, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-sandbox",
		"--virtual-time-budget=3000", "--dump-dom", "file://"+file)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("跑 Chromium: %v", err)
	}
	m := regexp.MustCompile("(?is)<title>([^<]*)</title>").FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("页面没有回填 title：\n%s", string(out))
	}
	// summary 在最前，然后是两块新内容面板，最后才是两个 schema 字段。
	const want = "summary,p1,p2,f1,f2"
	if got := strings.TrimSpace(m[1]); got != want {
		t.Fatalf("内容面板没有排到字段之前：got=%q want=%q", got, want)
	}
}

// indexOfCodeLine 找以 code 开头（去掉缩进与注释符后）的那一行：被注释掉的调用不算存在。
func indexOfCodeLine(text, code string) int {
	for off := 0; ; {
		at := strings.Index(text[off:], code)
		if at < 0 {
			return -1
		}
		at += off
		lineStart := strings.LastIndex(text[:at], "\n") + 1
		if !strings.HasPrefix(strings.TrimSpace(text[lineStart:at]), "//") {
			return at
		}
		off = at + len(code)
	}
}

// hoistSource 取 misc.ts 里 hoistContentPanels 的源码与函数体。
func hoistSource(t *testing.T) (string, string) {
	t.Helper()
	const src = "../../../../../pkg/builder/editor/src/js/editor/methods/controls/misc.ts"
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("读取 %s: %v", src, err)
	}
	text := string(data)
	at := strings.Index(text, "function hoistContentPanels(")
	if at < 0 {
		t.Fatalf("misc.ts 里找不到 hoistContentPanels")
	}
	end := strings.Index(text[at:], "\n}\n")
	if end < 0 {
		t.Fatalf("hoistContentPanels 函数体没有闭合")
	}
	// end 指向结尾 } 前那个换行，切片要把它和 } 一起带上，否则函数没有闭合括号。
	return text, text[at : at+end+2]
}

// stripTSAnnotations 去掉函数源码里的类型注解：misc.ts 是 TS，浏览器只认 JS。
// 只覆盖 hoistContentPanels 实际用到的几种写法，函数改写后这里会先报错。
func stripTSAnnotations(src string) string {
	// 参数与变量上的 Element / Node 注解（可带 [] 与 | null），浏览器只认 JS。
	src = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*:\s*(Element|Node)(\[\])?(\s*\|\s*null)?`).ReplaceAllString(src, "$1")
	src = strings.ReplaceAll(src, ": void", "")
	return strings.ReplaceAll(src, "node as Element", "node")
}
