package templates

import (
	"strings"
	"testing"
)

func TestProductCreateFormUsesSharedScan(t *testing.T) {
	// 检查作者代码：断言具体写法，读 TS 源（产物引号/换行由 esbuild 决定）。
	js := sourceTextOf(t, "js/product-create-form.js")
	for _, want := range []string{"WBUI.register(scan)", "WBUI.ready(", "input.dataset.skuEnhanced === '1'"} {
		if !strings.Contains(js, want) {
			t.Errorf("商品新建控件缺少 %q", want)
		}
	}
	for _, gone := range []string{"DOMContentLoaded", "wbui:drawer-open", "htmx:", "previewContainerSKU", "toUpperCase", "fetch("} {
		if strings.Contains(js, gone) {
			t.Errorf("控件不应重复接线、命名业务规则或提交请求：%q", gone)
		}
	}
}
