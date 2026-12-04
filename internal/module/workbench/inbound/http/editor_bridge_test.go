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

// editorBridgeAuthorSource 取桥接脚本的**作者代码**文本。
//
// 为什么读 .ts 而不是 embed 的产物：产物是 esbuild 重新排版的（单引号统一成
// 双引号、语句换行），对作者写法的断言在产物上会成片误报。判据按任务书分两类：
// 检查作者代码的门禁读 TS，检查发布行为的门禁读 JS/HTTP。
//
// 读不到 .ts 时退回产物：这样在只拿到构建产物的环境里，断言至少还会执行，
// 不会静默通过。
func editorBridgeAuthorSource(t *testing.T) string {
	t.Helper()
	tsPath := filepath.Join("scripts", "editor_bridge.ts")
	data, err := os.ReadFile(tsPath)
	if err != nil {
		return editorBridgeJSSource
	}
	return string(data)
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
	if !strings.Contains(src, "var WB_SKY_PREFIX = 'sky-c-'") {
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

func TestEditorBridgePlaceholdersAreClosed(t *testing.T) {
	inScript := map[string]bool{}
	for _, m := range regexp.MustCompile(`\{\{(bridge\.[A-Za-z0-9_.]+)\}\}`).FindAllStringSubmatch(editorBridgeJSSource, -1) {
		inScript[m[1]] = true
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
			t.Errorf("登记了 %q 但脚本里没有这个占位符（多余条目）", name)
		}
	}
	for name := range inScript {
		if !registered[name] {
			t.Errorf("脚本里的占位符 %q 没登记：注入后按钮上会原样显示花括号", name)
		}
	}

	if len(inScript) == 0 {
		t.Fatal("脚本里一个 bridge 占位符都没有：判据已退化为空转")
	}

	if zh := editorBridgeScriptFor(func(_, fallback string) string { return fallback }); strings.Contains(zh, "{{bridge.") {
		t.Error("中文兜底路径下仍有未替换的占位符")
	}
	occurrences := len(regexp.MustCompile(`\{\{bridge\.[A-Za-z0-9_.]+\}\}`).FindAllString(editorBridgeJSSource, -1))
	en := editorBridgeScriptFor(func(_, _ string) string { return "EN-TEXT" })
	if got := strings.Count(en, "EN-TEXT"); got != occurrences {
		t.Errorf("译文替换次数 %d，脚本里占位符出现 %d 次：有占位符没被替换", got, occurrences)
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

	src := regexp.MustCompile(`\{\{bridge\.[A-Za-z0-9_.]+\}\}`).ReplaceAllString(editorBridgeJSSource, "PLACEHOLDER")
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
	info, err := os.Stat(filepath.Join("scripts", "assets", "editor_bridge.js"))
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

// cssRuleBody 取出一条 CSS 规则的声明体（rule 必须以 "{" 结束）。
// 断言规则内容而不是整段样式文本：同名字符串可能出现在无关规则里。
func cssRuleBody(src, rule string) (string, bool) {
	head := rule + "{"
	start := strings.Index(src, head)
	if start < 0 {
		return "", false
	}
	rest := src[start+len(head):]
	end := strings.Index(rest, "}")
	if end < 0 {
		return "", false
	}
	return rest[:end], true
}

// TestEditorCanvasStatesAreDrawnOutsideTheBox 守画布编辑器状态的视觉契约。
//
// 用户报告：给「间隔」组件设 border-width 0，画布上仍有一圈黑色细线；改成 89px 蓝边框后
// 外圈那条黑线还在。根因不是组件边框，而是选中态轮廓用了 outline-offset:-2px ——
// 轮廓压住元素边界，与 border 同形同宽，作者无法用边框属性关掉它。
//
// 判据：编辑器状态（选中 / 悬停 / 槽位 / 拖放）一律画在盒模型外侧（正的 outline-offset），
// 颜色用编辑器自己的主色，且悬停只落在最内层节点。
func TestEditorCanvasStatesAreDrawnOutsideTheBox(t *testing.T) {
	src := editorBridgeAuthorSource(t)

	// 只在 CSS 字符串字面量里查负 offset：注释里提到旧写法不算违规。
	for _, bad := range []string{"'outline-offset:-", "\"outline-offset:-"} {
		if i := strings.Index(src, bad); i >= 0 {
			end := i + 40
			if end > len(src) {
				end = len(src)
			}
			t.Fatalf("桥接样式里仍有贴边的负 outline-offset（%q）：与组件 border 同形，用户会读成「边框设 0 还在」", src[i:end])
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
		body, ok := cssRuleBody(src, c.rule)
		if !ok {
			t.Fatalf("样式里找不到规则 %s：%s", c.rule, c.why)
		}
		if !strings.Contains(body, c.want) {
			t.Fatalf("%s 的声明体 %q 里没有 %q：%s", c.rule, body, c.want, c.why)
		}
	}

	// 纯 CSS :hover 会把整条祖先链一起描边，视觉上等于「每层都有边框」。
	if strings.Contains(src, "[data-sky-id]:hover{outline") {
		t.Fatal("悬停轮廓必须由 JS 只落在最内层节点（mouseover + closest），CSS :hover 会让所有祖先同时描边")
	}
	for _, want := range []string{"addEventListener('mouseover'", "classList.add('wb-hover')"} {
		if !strings.Contains(src, want) {
			t.Fatalf("桥接脚本缺少 %q：悬停态没有最内层判定", want)
		}
	}

	for _, retired := range []string{"className = 'wb-sel-ring'", "function positionSelRing", "[data-sky-id].wb-selected{outline"} {
		if strings.Contains(src, retired) {
			t.Fatalf("旧选框仍存在: %s", retired)
		}
	}
}

// TestCanvasReplaysEntranceAnimation 守「画布内动效看得见」的契约。
//
// 入场动画绑上 animation-timeline: view() 之后进度只由滚动位置决定：元素在画布里一进
// 视口就落在末帧，作者选「淡入-下」看不到任何过程，只会判成「动效设置不生效」。
// 只有显式重播动作临时换回文档时间线，普通选中与几何接管保持当前视觉。
func TestCanvasReplaysEntranceAnimation(t *testing.T) {
	src := editorBridgeAuthorSource(t)

	body, ok := cssRuleBody(src, ".wb-anim-replay")
	if !ok {
		t.Fatal("缺少 .wb-anim-replay 规则：画布没有能脱离滚动时间线重播的临时态")
	}
	for _, want := range []string{"animation-timeline:auto!important", "animation-range:normal!important"} {
		if !strings.Contains(body, want) {
			t.Fatalf(".wb-anim-replay 的声明体 %q 里没有 %q：重播需要同时摘掉时间线与范围", body, want)
		}
	}

	if !strings.Contains(src, "function replayAnimations") {
		t.Fatal("缺少 replayAnimations：作者看不到入场动画播一遍")
	}
	// 定义与显式消息入口各一处；普通选中和局部刷新不得自动重播。
	if got := strings.Count(src, "replayAnimations("); got != 2 {
		t.Fatalf("replayAnimations 只被引用 %d 次：仅显式入口应触发重播", got)
	}
	for _, want := range []string{
		"if (!el || editorState.preview || el.hasAttribute('data-sky-slot')) return;",
		"el.style.animation = 'none'",
		"void el.offsetWidth;",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("重播实现缺少 %q：没有重排的话浏览器会合并两次赋值，动画不会重新计时", want)
		}
	}

	// 切换「动效」页签时父窗口发 wb-replay-anim：不接这条消息，改完设置还得重新点一次元素才看得到。
	if !strings.Contains(src, "ev.data.type === 'wb-replay-anim'") {
		t.Fatal("桥接没有处理 wb-replay-anim：切换动效页签时无法重播")
	}

	// 产物必须与源同步（assetbuild -check 是主门禁，这里挡「忘记重新生成」）。
	if !strings.Contains(editorBridgeJSSource, ".wb-anim-replay{animation-timeline:auto!important") {
		t.Fatal("嵌入的产物里没有重播规则：修改 .ts 后要跑 go run ./cmd/assetbuild")
	}
	// 这个类只活在桥接样式里：发布产物不能带上「画布里才需要的」时间线覆盖。
	if strings.Contains(editorBridgeJSSource, "wb-anim-replay{animation-timeline:auto!important;animation-range:normal!important;},") {
		t.Fatal("样式数组拼接异常：重播规则后面多了一个逗号")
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
	for _, want := range []string{"适应内容大小", "适应全宽", "对齐", "靠左", "水平居中", "靠右"} {
		if !strings.Contains(editorBridgeJSSource, want) {
			t.Fatalf("桥接构建产物缺少右键菜单项 %q", want)
		}
	}
}
