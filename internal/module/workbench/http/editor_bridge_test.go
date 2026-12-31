package workbenchhttp

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

// 源码门禁覆盖入口与桥接模块，行为门禁使用实际打包后的脚本。
func editorBridgeAuthorSource(t *testing.T) string {
	t.Helper()
	modules, err := filepath.Glob(filepath.Join("scripts", "bridge", "*.ts"))
	if err != nil || len(modules) == 0 {
		t.Fatalf("桥接模块缺失: %v", err)
	}
	var source strings.Builder
	for _, file := range append(modules, filepath.Join("scripts", "editor_bridge.ts")) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		source.Write(data)
		source.WriteByte('\n')
	}
	return source.String()
}

func TestEditorBridgeStripsNodeClassPrefixByLength(t *testing.T) {
	prefix := strings.TrimSuffix(core.NodeClass("x"), "x")
	if prefix != "sky-c-" {
		t.Fatalf("NodeClass 前缀已变为 %q：桥接脚本的还原逻辑必须同步", prefix)
	}
	if got := len(prefix); got != 6 {
		t.Fatalf("前缀长度 %d（预期 6）：写死数字的还原逻辑会重新踩坑", got)
	}
	src := editorBridgeAuthorSource(t)
	if strings.Contains(src, "cls.slice(5)") {
		t.Fatal("桥接源码里仍有写死的 cls.slice(5)：'sky-c-' 是 6 个字符，会还原出带前导 '-' 的 id")
	}
	if !strings.Contains(src, "cls.slice(WB_SKY_PREFIX.length)") {
		t.Fatal("桥接源码未按 WB_SKY_PREFIX.length 截断节点类名")
	}
	if !strings.Contains(src, "const WB_SKY_PREFIX = 'sky-c-'") {
		t.Fatal("桥接源码未声明 WB_SKY_PREFIX（前缀真源）")
	}
}

// 画布点击是 capture 阶段拦截的：交互控件不在放行名单里，组件脚本永远收不到
// 点击（编辑器里「点了没反应」）。名单必须按语义元素泛化，不能逐组件登记。
func TestEditorBridgePassesSemanticControls(t *testing.T) {
	src := editorBridgeAuthorSource(t)
	for _, want := range []string{
		"button,summary,label,input,select,textarea",
		`[role="switch"]`,
		`[role="slider"]`,
		"document.addEventListener('submit'",
		// 局部刷新后必须重跑增强初始化，否则被替换的节点失去全部交互绑定。
		"__WB_REINIT_ENHANCE__",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("画布桥接缺少语义交互放行/提交拦截：%q", want)
		}
	}
}

func TestEditorBridgeTextKeysAreClosed(t *testing.T) {
	// 桥脚本用 bridgeText('key', fallback) 读 JSON 文案；TS 里出现的每个 key
	// 必须在 editorBridgeTexts 登记，登记项也必须被脚本用到。
	inScript := map[string]bool{}
	for _, m := range regexp.MustCompile(`bridgeText\(\s*['"](bridge\.[A-Za-z0-9_.]+)['"]`).FindAllStringSubmatch(editorBridgeJSSource, -1) {
		inScript[m[1]] = true
	}
	if len(inScript) == 0 {
		t.Fatal("产物里一个 bridgeText 文案键都没有：判据已退化为空转")
	}
	registered := map[string]bool{}
	shortKey := regexp.MustCompile(`^wbBr[A-Z][A-Za-z0-9]{0,10}$`)
	for _, it := range editorBridgeTexts {
		if it.Key == "" || it.Fallback == "" {
			t.Fatalf("桥接文案登记项缺 key 或中文兜底：%+v", it)
		}
		if !shortKey.MatchString(it.Key) {
			t.Fatalf("桥接文案 key 不符合桥接短键规范：%q", it.Key)
		}
		registered[it.Name] = true
	}
	for name := range registered {
		if !inScript[name] {
			t.Errorf("登记了 %q 但脚本里没有对应的 bridgeText 调用（多余条目）", name)
		}
	}
	for name := range inScript {
		if !registered[name] {
			t.Errorf("脚本里的文案键 %q 没登记：运行期会退回中文兜底", name)
		}
	}
	data := editorBridgeData(func(_, fallback string) string { return fallback })
	if !strings.Contains(data.I18nJSON, "插入组件") {
		t.Errorf("注入的 JSON 数据块缺少中文兜底文案：%s", data.I18nJSON)
	}
	en := editorBridgeData(func(_, _ string) string { return "EN-TEXT" })
	if !strings.Contains(en.I18nJSON, "EN-TEXT") {
		t.Errorf("注入的 JSON 数据块未使用传入译文：%s", en.I18nJSON)
	}
	if strings.Contains(data.ScriptURL, "editor_bridge.js") == false {
		t.Errorf("桥脚本外链 URL 缺失：%q", data.ScriptURL)
	}
}

func TestJsSingleQuotedEscapesQuotes(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Insert component", "Insert component"},
		{`Don't`, `Don\'t`},
		{`a\b`, `a\\b`},
		{"line1\nline2", `line1\nline2`},
		{"</script>", `<\/script>`},
	}
	for _, tc := range cases {
		if got := jsSingleQuoted(tc.in); got != tc.want {
			t.Errorf("jsSingleQuoted(%q) = %q，预期 %q", tc.in, got, tc.want)
		}
	}
}

func TestEditorBridgeIsValidJavaScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("没有 node：跳过桥接脚本语法检查")
	}

	src := editorBridgeJSSource
	dir := t.TempDir()
	file := filepath.Join(dir, "editor_bridge.js")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatalf("写临时脚本失败: %v", err)
	}
	out, err := exec.Command(node, "--check", file).CombinedOutput()
	if err != nil {
		t.Fatalf("桥接脚本语法错误（node --check）：%v\n%s", err, out)
	}
}

func TestEditorBridgeSourceFileExists(t *testing.T) {
	info, err := os.Stat(editorBridgeStaticRel)
	if err != nil {
		t.Fatalf("桥接脚本源文件缺失: %v", err)
	}
	if info.Size() < 1000 {
		t.Fatalf("桥接脚本只有 %d 字节，不像完整实现（空文件能编译通过，画布会静默失去交互）", info.Size())
	}
	if !strings.Contains(editorBridgeJSSource, "WB_SKY_PREFIX") {
		t.Error("嵌入的源码里没有 WB_SKY_PREFIX：go:embed 可能指错了文件")
	}
}

// canvasChromeCSSSource 读取画布辅助层统一样式真源。
func canvasChromeCSSSource(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "pkg", "builder", "editor", "assets", "css", "canvas-chrome.css"))
	if err != nil {
		t.Fatalf("读取 canvas-chrome.css 失败: %v", err)
	}
	return string(data)
}

// cssRuleBody 取出一条 CSS 规则的声明体（兼容压缩与多行排版）。
// 断言规则内容而不是整段样式文本：同名字符串可能出现在无关规则里。
func cssRuleBody(src, rule string) (string, bool) {
	re := regexp.MustCompile(`(?s)` + regexp.QuoteMeta(rule) + `\s*\{([^}]*)\}`)
	m := re.FindStringSubmatch(src)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func compactCSSDecls(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), "\n", ""), "\t", "")
}

// TestEditorCanvasStatesAreDrawnOutsideTheBox 守画布编辑器状态的视觉契约。
//
// 用户报告：给「间隔」组件设 border-width 0，画布上仍有一圈黑色细线；改成 89px 蓝边框后
// 外圈那条黑线还在。根因不是组件边框，而是选中态轮廓用了 outline-offset:-2px ——
// 轮廓压住元素边界，与 border 同形同宽，作者无法用边框属性关掉它。
//
// 判据：编辑器状态（选中 / 悬停 / 槽位 / 拖放）一律画在盒模型外侧（正的 outline-offset），
// 样式统一落在 canvas-chrome.css，TS 桥脚本内不再拼接动态 <style>。
func TestEditorCanvasStatesAreDrawnOutsideTheBox(t *testing.T) {
	src := editorBridgeAuthorSource(t)
	css := canvasChromeCSSSource(t)

	for _, bad := range []string{"outline-offset:-", "outline-offset: -"} {
		if i := strings.Index(css, bad); i >= 0 {
			end := i + 40
			if end > len(css) {
				end = len(css)
			}
			t.Fatalf("canvas-chrome.css 仍有贴边的负 outline-offset（%q）：与组件 border 同形，用户会读成「边框设 0 还在」", css[i:end])
		}
	}

	cases := []struct {
		rule string
		want string
		why  string
	}{
		{"[data-sky-id].wb-hover", "dashed", "悬停轮廓必须是点线，才不会被读成边框"},
		{"[data-sky-id].wb-hover", "outline-offset:2px", "悬停轮廓画在元素外侧"},
		{"[data-sky-id].wb-drop-inside", "outline-offset:2px", "拖放 inside 标记画在元素外侧"},
	}
	for _, c := range cases {
		body, ok := cssRuleBody(css, c.rule)
		if !ok {
			t.Fatalf("canvas-chrome.css 找不到规则 %s：%s", c.rule, c.why)
		}
		if !strings.Contains(compactCSSDecls(body), c.want) {
			t.Fatalf("%s 的声明体 %q 里没有 %q：%s", c.rule, body, c.want, c.why)
		}
	}

	// 纯 CSS :hover 会把整条祖先链一起描边，视觉上等于「每层都有边框」。
	if strings.Contains(compactCSSDecls(css), "[data-sky-id]:hover{outline") {
		t.Fatal("悬停轮廓必须由 JS 只落在最内层节点（mouseover + closest），CSS :hover 会让所有祖先同时描边")
	}
	for _, want := range []string{"addEventListener('mouseover'", "classList.add('wb-hover')"} {
		if !strings.Contains(src, want) {
			t.Fatalf("桥接脚本缺少 %q：悬停态没有最内层判定", want)
		}
	}

	for _, retired := range []string{"className = 'wb-sel-ring'", "function positionSelRing", "[data-sky-id].wb-selected{outline", "querySelectorAll('[id]:not(dialog[data-dialog])')", "var stateStyle = document.createElement('style')", "var directStyle = document.createElement('style')", "var style = document.createElement('style')", "const toolStyle = document.createElement('style')"} {
		if strings.Contains(src, retired) {
			t.Fatalf("旧选框、内部 [id] 自动打标或动态 <style> 仍存在: %s", retired)
		}
	}
	for _, want := range []string{"function clearStaleFocus(", "clearStaleFocus("} {
		if !strings.Contains(src, want) {
			t.Fatalf("桥接脚本缺少编辑态滞留焦点清理 %q", want)
		}
	}
	if !strings.Contains(compactCSSDecls(css), ":focus:not(:focus-visible){outline:none;}") {
		t.Fatal("canvas-chrome.css 缺少编辑态非键盘焦点抑制规则")
	}
	if !strings.Contains(css, ".wb-drop-indicator") {
		t.Fatal("canvas-chrome.css 缺少独立拖放指示线 .wb-drop-indicator")
	}
	data := editorBridgeData(func(_, fallback string) string { return fallback })
	if !strings.Contains(data.StyleURL, "canvas-chrome.css") {
		t.Fatalf("桥接注入数据缺少 canvas-chrome.css 外链: %q", data.StyleURL)
	}
}

func TestCanvasChromeNoStaticCSSTextInGeometryModules(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "pkg", "builder", "editor", "src", "js", "editor")
	for _, name := range []string{"geometry-columns.ts", "geometry-handles.ts", "geometry-batch.ts", "geometry-spacing.ts", "geometry-marquee.ts"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if strings.Contains(text, "style.cssText") {
			t.Errorf("%s 仍含静态 style.cssText，应迁入 canvas-chrome.css", name)
		}
		if strings.Contains(text, "createElement('style')") || strings.Contains(text, `createElement("style")`) {
			t.Errorf("%s 仍含动态 createElement('style')，应迁入 canvas-chrome.css", name)
		}
	}
}

// 仅显式播放时采集 CSS 动画副本。原动画保留自己的时钟，避免重播破坏组件交互。
func TestCanvasReplaysEntranceAnimation(t *testing.T) {
	src := editorBridgeAuthorSource(t)
	css := canvasChromeCSSSource(t)
	if strings.Count(src, "replayAnimations(") != 2 || !strings.Contains(src, "d.type === 'wb-replay-anim'") {
		t.Fatal("应仅通过显式消息进入重播")
	}
	for _, want := range []string{
		"getAnimations({ subtree: true })", "new KeyframeEffect(source.effect)", "new Animation(effect, document.timeline)",
		"copy.cancel()", "prefers-reduced-motion: reduce", "root.classList.remove('wb-anim-replay')",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("缺少画布播放或清理逻辑 %s", want)
		}
	}
	for _, retired := range []string{"el.style.animation =", "REPLAY_MS", "void el.offsetWidth;"} {
		if strings.Contains(src, retired) {
			t.Errorf("重播不得改写原动画或依赖固定截止时间 %s", retired)
		}
	}
	if !strings.Contains(src, "wb-motion-state") {
		t.Fatal("缺少播放状态回传")
	}
	body, ok := cssRuleBody(css, ".wb-anim-replay,\n.wb-anim-replay *")
	if !ok || !strings.Contains(compactCSSDecls(body), "animation-fill-mode:both!important") {
		t.Fatal("canvas-chrome.css 缺少已结束动画采集规则")
	}
}

func TestEditorBridgeEmptyContainerPreservesGeometryPosition(t *testing.T) {
	src := editorBridgeAuthorSource(t)
	for _, rule := range strings.Split(src, "\n") {
		if strings.Contains(rule, "wb-empty-container") && strings.Contains(rule, "position:relative") {
			t.Fatal("空容器辅助样式覆盖了公共几何定位", rule)
		}
	}
}

func TestEditorBridgeContextMenuFitAndAlign(t *testing.T) {
	for _, want := range []string{"适应内容", "适应全宽", "对齐", "靠左", "居中", "靠右"} {
		if !strings.Contains(editorBridgeJSSource, want) {
			t.Fatalf("桥接构建产物缺少右键菜单项 %q", want)
		}
	}
}
