package builder

import (
	"strings"
	"testing"
)

func TestPublishEnhanceClosure(t *testing.T) {
	src := enhanceSrcForTest(t)
	attrs := htmlFeatures{"data-countdown": {}}
	inline, err := enhanceScriptFor(attrs, src, false)
	if err != nil {
		t.Fatal(err)
	}
	selected := mustEnhanceScript(t, attrs, src)
	if !strings.Contains(inline, src) || !strings.Contains(selected, "function initCountdowns(") || !strings.Contains(selected, "function skySyncStickyScrollPadding(") {
		t.Fatal("预览源码或已选组件及其依赖丢失")
	}
	for _, name := range []string{"skyLightboxDialog", "skyCarouselAutoplay", "skyBindCarouselSwipe"} {
		if !strings.Contains(inline, name) || strings.Contains(selected, name) {
			t.Errorf("倒计时不应包含 %s", name)
		}
	}
	t.Logf("倒计时增强 %d→%d 字节，gzip %d→%d 字节", len(inline), len(selected), gzipLen(inline), gzipLen(selected))
	if selected != mustEnhanceScript(t, attrs, src) {
		t.Fatal("相同源码与组件组合需要复用相同结果")
	}
	changed := mustEnhanceScript(t, attrs, src+"\nwindow.afterStartup=1;")
	if !strings.Contains(changed, "afterStartup") || strings.Contains(selected, "afterStartup") {
		t.Fatal("源变更没有隔离")
	}
	if out, err := enhanceScriptFor(attrs, src+"\nfunction broken(){", true); err == nil || out != "" {
		t.Fatal("语法错误不得产出脚本")
	}
}

func BenchmarkPublishEnhance(b *testing.B) {
	src := crosscheckEnhanceSource(b)
	attrs := htmlFeatures{"data-cart-icon": {}}
	for _, mode := range []string{"inline", "cold", "reuse"} {
		b.Run(mode, func(b *testing.B) {
			if mode == "reuse" {
				mustEnhanceScript(b, attrs, src)
			}
			b.ReportAllocs()
			var n int
			for b.Loop() {
				if mode == "cold" {
					enhancePrograms.Clear()
				}
				js, err := enhanceScriptFor(attrs, src, mode != "inline")
				if err != nil {
					b.Fatal(err)
				}
				n = len(js)
			}
			b.ReportMetric(float64(n), "js-B")
		})
	}
}
