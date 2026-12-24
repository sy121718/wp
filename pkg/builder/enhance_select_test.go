package builder

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func enhanceSrcForTest(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../internal/templates/static/js/enhance.js")
	if err != nil {
		t.Fatalf("读取增强脚本失败: %v", err)
	}
	return string(b)
}

func TestEnhanceScriptForPlainPage(t *testing.T) {
	src := enhanceSrcForTest(t)
	got := mustEnhanceScript(t, collectHTMLFeatures(`<section><h1>纯内容</h1></section>`), src)
	if got != "" {
		t.Errorf("纯内容页不应输出增强，got %d 字节", len(got))
	}
}

func TestEnhanceScriptForSlidePage(t *testing.T) {
	src := enhanceSrcForTest(t)
	html := "<div class=\"sky-cardstack\" data-cardstack-slide=\"\"><div data-cardstack-track></div></div>"
	got := mustEnhanceScript(t, collectHTMLFeatures(html), src)
	if !strings.Contains(got, "function initSlideStacks") {
		t.Errorf("slide 页缺少 initSlideStacks")
	}
	for _, fn := range []string{"function initSliders", "function initCardDecks", "function initCounters"} {
		if strings.Contains(got, fn) {
			t.Errorf("slide 页不该注入 %s", fn)
		}
	}

	if !strings.Contains(got, `[[initSlideStacks,"[data-cardstack-slide]"]]`) {
		t.Errorf("onReady 调用列表应只含 initSlideStacks")
	}
	if strings.Contains(got, "initCardDecks,") {
		t.Errorf("onReady 调用列表残留了未注入的函数（会 ReferenceError）")
	}
}

func TestEnhanceScriptIgnoresSelfReference(t *testing.T) {
	src := enhanceSrcForTest(t)
	html := "<h1>纯内容</h1><script>" + src + "</script>"
	got := mustEnhanceScript(t, collectHTMLFeatures(html), src)
	if strings.Contains(got, "function initSliders") {
		t.Errorf("script 块内的源码把自己检测出来了，裁剪失效")
	}
}

func TestEnhanceScriptMulti(t *testing.T) {
	src := enhanceSrcForTest(t)
	html := "<div data-slider data-cardstack-deck data-counter></div>"
	got := mustEnhanceScript(t, collectHTMLFeatures(html), src)
	for _, fn := range []string{"initSliders", "initCardDecks", "initCounters"} {
		if !strings.Contains(got, fn) {
			t.Errorf("多组件页缺少 %s", fn)
		}
	}
	if strings.Contains(got, "function initSlideStacks") {
		t.Errorf("未用到的 slide 不该注入")
	}
}

func TestEnhanceOwnedBlockFromComponent(t *testing.T) {
	src := enhanceSrcForTest(t)
	out := mustEnhanceScript(t, collectHTMLFeatures(`<div data-counter></div>`), src)
	if !strings.Contains(out, "function initCounters") {
		t.Errorf("命中 data-counter 应内联组件自带的 initCounters")
	}
	if strings.Contains(out, "function initSliders") {
		t.Errorf("未命中 data-slider 不该内联 initSliders")
	}
}

func TestEnhanceStartupRunsOnlySelectedFeatures(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("GOWP_REQUIRE_NODE") == "1" {
			t.Fatal("缺少 Node，无法执行增强产物")
		}
		t.Skip("缺少 Node，未执行增强产物")
	}
	// 执行真实转译产物：首个增强故意失败，其余仍启动，未出现的轮播不启动。
	script := mustEnhanceScript(t, collectHTMLFeatures(`<div data-counter></div><div data-countdown></div>`), enhanceSrcForTest(t))
	const probe = `
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const script = fs.readFileSync(0, 'utf8');
const want = ['[data-countdown]', '[data-counter]'];
for (const readyState of ['loading', 'complete']) {
    const calls = [];
    let onReady;
    const scope = vm.createContext({document: {
        readyState,
        addEventListener(name, fn, options) {
            assert.equal(name, 'DOMContentLoaded');
            assert.equal(options.once, true);
            assert.equal(onReady, undefined);
            onReady = fn;
        },
        querySelectorAll(selector) {
            calls.push(selector);
            if (calls.length === 1) throw new Error('测试增强失败');
            return [];
        }
    }});
    vm.runInContext(script, scope);
    if (readyState === 'loading') {
        assert.deepEqual(calls, []);
        onReady();
    } else {
        assert.equal(onReady, undefined);
    }
    assert.deepEqual(calls.sort(), want);
    assert.equal(scope.initCounters, undefined);
    assert.equal(scope.runSiteEnhancements, undefined);
}
`
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "-e", probe)
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("执行增强脚本失败：%v\n%s", err, out)
	}
}

func TestRenderDocumentSkipsEmptyAndExampleEnhancements(t *testing.T) {
	for _, content := range []string{
		`<h1>纯内容</h1>`,
		`<p>data-slider 与 data-counter 是示例</p>`,
		`<!-- <div data-countdown></div> -->`,
		`<div title="data-lightbox" data-counter-example></div>`,
		`<style>.demo::before{content:'data-slider'}</style>`,
	} {
		out, err := RenderDocument(&CompiledPage{HTML: content, EnhanceSource: enhanceSrcForTest(t)})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "<script") {
			t.Errorf("没有真实增强能力的内容不应输出脚本：%s", content)
		}
	}
}

func TestEnhanceAttributesIgnoreEmbeddedMarkupAndMatchCase(t *testing.T) {
	src := enhanceSrcForTest(t)
	out := mustEnhanceScript(t, collectHTMLFeatures(`<SCRIPT>const sample='<div data-slider></div>'</SCRIPT><textarea><div data-lightbox></div></textarea><DIV DATA-COUNTER></DIV>`), src)
	if !strings.Contains(out, "function initCounters") {
		t.Fatal("应识别 HTML 大写属性名")
	}
	for _, unwanted := range []string{"function initSliders", "function initLightboxes"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("脚本和原始文本示例不能触发 %s", unwanted)
		}
	}
}

func mustEnhanceScript(t testing.TB, attrs htmlFeatures, src string) string {
	t.Helper()
	script, err := enhanceScriptFor(attrs, src, true)
	if err != nil {
		t.Fatal(err)
	}
	return script
}
