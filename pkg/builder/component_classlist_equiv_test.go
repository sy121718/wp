package builder

import (
	"strings"
	"testing"
)

// 本文件固定「classList / isLast 改造后 class 集合严格等价」：
// 断言改造前模板逐字产出的 class 属性，任何多一个或少一个类名都会红。
func compileClassFixture(t *testing.T, root string, opts ...CompileOption) string {
	t.Helper()
	page := frontendPage(t, root)
	all := append([]CompileOption{WithComponentSet(frontendComponentSet(t))}, opts...)
	compiled, err := Compile(page, all...)
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	return compiled.HTML
}

func countOf(html, sub string) int { return strings.Count(html, sub) }

// TestClasslistEquivStepper 同时固定三件事：is-done/is-current 类集合、
// 圆点状态，以及 isLast 判定下连线只出现在非尾项（3 步 = 2 条线）。
func TestClasslistEquivStepper(t *testing.T) {
	html := compileClassFixture(t, `[{"id":"s1","type":"core.stepper","props":{"current":2,"steps":[{"label":"A"},{"label":"B"},{"label":"C"}]}}]`)
	for _, want := range []string{
		`class="sky-step is-done"`,
		`class="sky-step is-current"`,
		`class="sky-step"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("缺少 %q：\n%s", want, html)
		}
	}
	if got := countOf(html, "sky-step-line"); got != 2 {
		t.Fatalf("尾项不该有连线：3 步应有 2 条，实际 %d\n%s", got, html)
	}
	if got := countOf(html, `class="sky-step"`); got != 1 {
		t.Fatalf("无状态步骤应恰好 1 个，实际 %d\n%s", got, html)
	}
}

// TestClasslistEquivBreadcrumb 固定当前项 is-current 只出现在最后一项。
func TestClasslistEquivBreadcrumb(t *testing.T) {
	html := compileClassFixture(t, `[{"id":"b1","type":"core.breadcrumb","props":{}}]`, WithCurrentPath("/products/pods"))
	if got := countOf(html, `class="sky-breadcrumb-item is-current"`); got != 1 {
		t.Fatalf("当前项应恰好 1 个，实际 %d\n%s", got, html)
	}
	if got := countOf(html, `class="sky-breadcrumb-item"`); got != 2 {
		t.Fatalf("非当前项应恰好 2 个，实际 %d\n%s", got, html)
	}
}

// TestClasslistEquivTabs 固定竖向修饰类只在 vertical 时出现。
func TestClasslistEquivTabs(t *testing.T) {
	const panels = `[{"id":"t1c1","type":"core.text","props":{"text":"A"}},{"id":"t1c2","type":"core.text","props":{"text":"B"}}]`
	vertical := compileClassFixture(t, `[{"id":"t1","type":"core.tabs","props":{"vertical":true,"tabs":[{"label":"A"},{"label":"B"}]},"children":`+panels+`}]`)
	if !strings.Contains(vertical, ` sky-tabs sky-tabs-vertical"`) {
		t.Fatalf("竖向页签缺少修饰类:\n%s", vertical)
	}
	horizontal := compileClassFixture(t, `[{"id":"t2","type":"core.tabs","props":{"tabs":[{"label":"A"},{"label":"B"}]},"children":`+panels+`}]`)
	if strings.Contains(horizontal, "sky-tabs-vertical") {
		t.Fatalf("横向页签不该有竖向修饰类:\n%s", horizontal)
	}
	if !strings.Contains(horizontal, ` sky-tabs"`) {
		t.Fatalf("横向页签缺少基础类:\n%s", horizontal)
	}
}

// TestClasslistEquivTreemenu 固定 has-active 与叶子项 is-active 的对齐。
func TestClasslistEquivTreemenu(t *testing.T) {
	html := compileClassFixture(t, `[{"id":"m1","type":"core.treemenu","props":{"activeText":"手机","items":[{"label":"产品","children":[{"label":"手机","url":"/p"}]},{"label":"关于","url":"/a"}]}}]`)
	if !strings.Contains(html, ` sky-tm has-active"`) {
		t.Fatalf("有激活项时容器缺 has-active:\n%s", html)
	}
	if got := countOf(html, `class="sky-tm-label is-active"`); got != 1 {
		t.Fatalf("只有被点亮的叶子项带 is-active，实际 %d\n%s", got, html)
	}
	if got := countOf(html, `class="sky-tm-label"`); got != 2 {
		t.Fatalf("未激活的分支标题与叶子链接共 2 个，实际 %d\n%s", got, html)
	}
}

// TestClasslistEquivHamburger 固定全屏修饰类只在 panelMode=fullscreen 时出现。
func TestClasslistEquivHamburger(t *testing.T) {
	html := compileClassFixture(t, `[{"id":"h1","type":"core.hamburger","props":{"panelMode":"fullscreen","items":[{"label":"a","url":"/a"}]}}]`)
	if !strings.Contains(html, ` sky-hb sky-hb-full"`) {
		t.Fatalf("全屏模式缺修饰类:\n%s", html)
	}
	inline := compileClassFixture(t, `[{"id":"h2","type":"core.hamburger","props":{"items":[{"label":"a","url":"/a"}]}}]`)
	if strings.Contains(inline, "sky-hb-full") {
		t.Fatalf("非全屏模式不该有修饰类:\n%s", inline)
	}
}

// TestClasslistEquivTimeline 固定树状时间线的 is-active / is-alt 顺序与去重：
// 第二项同时激活且隔行，改造前写字面量 "sky-tl-item is-active is-alt"。
func TestClasslistEquivTimeline(t *testing.T) {
	html := compileClassFixture(t, `[{"id":"tl1","type":"core.timeline","props":{"mode":"tree","activeIndex":2,"items":[{"tag":"01","title":"灵感"},{"tag":"02","title":"上线"},{"tag":"03","title":"增长"}]}}]`)
	if got := countOf(html, `class="sky-tl-item is-active is-alt"`); got != 1 {
		t.Fatalf("第二项应同时带 is-active 与 is-alt，实际 %d\n%s", got, html)
	}
	if got := countOf(html, `class="sky-tl-item"`); got != 2 {
		t.Fatalf("另两项应恰好是无修饰项，实际 %d\n%s", got, html)
	}
}

// TestClasslistEquivGallery 固定图片骨架类只作为 "gi" 的后缀追加，空值不产出多余空格。
func TestClasslistEquivGallery(t *testing.T) {
	html := compileClassFixture(t, `[{"id":"gl1","type":"core.gallery","props":{"mode":"grid","items":[{"url":"https://example.test/a.jpg","alt":"A"},{"url":"https://example.test/b.jpg","alt":"B"}]}}]`)
	if got := countOf(html, `class="gi"`); got != 2 {
		t.Fatalf("两张图都应是裸 gi 类，实际 %d\n%s", got, html)
	}
	if strings.Contains(html, `class="gi "`) {
		t.Fatalf("空骨架类不该留尾随空格:\n%s", html)
	}
}

// TestClasslistEquivButton 固定图标类：bt-icon 恒在，hoverShift 才追加 bt-icon-shift。
func TestClasslistEquivButton(t *testing.T) {
	shifted := compileClassFixture(t, `[{"id":"bt1","type":"core.button","props":{"text":"按钮","icon":{"source":"builtin","name":"arrow-right","position":"suffix","hoverShift":"4px"}}}]`)
	if !strings.Contains(shifted, `class="bt-icon bt-icon-shift"`) {
		t.Fatalf("位移图标缺 bt-icon-shift:\n%s", shifted)
	}
	plain := compileClassFixture(t, `[{"id":"bt2","type":"core.button","props":{"text":"按钮","icon":{"source":"builtin","name":"arrow-left","position":"prefix"}}}]`)
	if strings.Contains(plain, "bt-icon-shift") {
		t.Fatalf("未开位移时不该有 bt-icon-shift:\n%s", plain)
	}
	if !strings.Contains(plain, `class="bt-icon"`) {
		t.Fatalf("图标缺基础类 bt-icon:\n%s", plain)
	}
}

// TestClasslistEquivPricingToggle 固定根容器三类顺序（sky-pt → is-yearly → sky-pt-plans）
// 与两个周期按钮的 is-active 互斥。
func TestClasslistEquivPricingToggle(t *testing.T) {
	const plans = `[{"name":"Pro","monthlyPrice":"99","yearlyPrice":"79","features":"无限站点;优先支持","featured":true,"badge":"推荐","ctaText":"开通","ctaUrl":"/buy"}]`
	monthly := compileClassFixture(t, `[{"id":"pt1","type":"core.pricingtoggle","props":{"plans":`+plans+`}}]`)
	if !strings.Contains(monthly, ` sky-pt sky-pt-plans"`) {
		t.Fatalf("月付默认态应是 sky-pt sky-pt-plans:\n%s", monthly)
	}
	if got := countOf(monthly, `class="sky-pt-card is-featured"`); got != 1 {
		t.Fatalf("推荐档应恰好 1 个，实际 %d\n%s", got, monthly)
	}
	if got := countOf(monthly, `class="sky-pt-btn is-active"`); got != 1 {
		t.Fatalf("激活的周期按钮应恰好 1 个，实际 %d\n%s", got, monthly)
	}
	if got := countOf(monthly, `class="sky-pt-btn"`); got != 1 {
		t.Fatalf("未激活的周期按钮应恰好 1 个，实际 %d\n%s", got, monthly)
	}
	yearly := compileClassFixture(t, `[{"id":"pt2","type":"core.pricingtoggle","props":{"defaultPeriod":"yearly","plans":`+plans+`}}]`)
	if !strings.Contains(yearly, ` sky-pt is-yearly sky-pt-plans"`) {
		t.Fatalf("年付态应是 sky-pt is-yearly sky-pt-plans:\n%s", yearly)
	}
}

// TestClasslistEquivInfoboxCarousel 固定背景卡 is-bg 与圆点 has-icon 的成对关系。
func TestClasslistEquivInfoboxCarousel(t *testing.T) {
	html := compileClassFixture(t, `[{"id":"if1","type":"core.infoboxcarousel","props":{"showDots":true,"dotIcon":"chevron-right","items":[{"visualType":"background","image":"https://example.test/b.png","overlay":50,"title":"背景卡"},{"visualType":"number","iconText":"01.","title":"编号卡"}]}}]`)
	if got := countOf(html, `class="sky-ifc-card is-bg"`); got != 1 {
		t.Fatalf("背景卡应恰好 1 个，实际 %d\n%s", got, html)
	}
	if got := countOf(html, `class="sky-ifc-card"`); got != 1 {
		t.Fatalf("普通卡应恰好 1 个，实际 %d\n%s", got, html)
	}
	if !strings.Contains(html, `class="sky-slider-dot has-icon"`) {
		t.Fatalf("配了圆点图标就该带 has-icon:\n%s", html)
	}
}

// TestClasslistEquivSidebarCollapse 固定当前项的 is-active 只出现在 active 项上。
func TestClasslistEquivSidebarCollapse(t *testing.T) {
	html := compileClassFixture(t, `[{"id":"c1","type":"core.sidebarcollapse","props":{"items":[{"label":"A","url":"/a","active":true},{"label":"B","url":"/b"}]}}]`)
	if got := countOf(html, `class="sky-sbc-item is-active"`); got != 1 {
		t.Fatalf("当前项应恰好 1 个，实际 %d\n%s", got, html)
	}
	if got := countOf(html, `class="sky-sbc-item"`); got != 1 {
		t.Fatalf("非当前项应恰好 1 个，实际 %d\n%s", got, html)
	}
}
