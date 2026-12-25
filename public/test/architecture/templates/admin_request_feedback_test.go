package templates

import (
	"strings"
	"testing"
)

// 进度条只计数，按钮锁和失败提示由原生请求基座处理。
func TestRequestProgressOwnedBySharedControl(t *testing.T) {
	progress := sourceTextOf(t, "js/ui/request-progress.js")
	request := sourceTextOf(t, "js/ui/request.js")
	admin := sourceTextOf(t, "js/admin.js")
	for _, event := range []string{"wb:request-start", "wb:request-end"} {
		listener := "document.addEventListener('" + event + "'"
		if strings.Count(progress, listener) != 1 || strings.Contains(admin, listener) {
			t.Errorf("%s 应仅由公共进度控件监听一次", event)
		}
		if strings.Count(request, "document.dispatchEvent(new Event('"+event+"'))") != 1 {
			t.Errorf("原生请求应向 document 派发一次 %s，避免发起元素移除导致进度无法收尾", event)
		}
	}
	for _, old := range []string{"htmx:", "WBUI.toast(", "WBUI.busy(", "aria-busy"} {
		if strings.Contains(progress, old) {
			t.Errorf("进度控件不应重复处理请求的忙碌态或失败反馈 %q", old)
		}
	}
}

func TestRequestProgressLoadedFromSharedEntry(t *testing.T) {
	entry := layeredTemplateSource(t, "partials/ui_scripts.html")
	if !strings.Contains(string(entry), "/static/js/ui/admin-ui.bundle.min.js") {
		t.Fatal("公共入口必须加载合并后的 admin-ui.bundle.min.js")
	}
	bundle, err := AssetFile("js/ui/admin-ui.bundle.min.js")
	if err != nil {
		t.Fatalf("读取 admin-ui bundle 失败: %v", err)
	}
	for _, event := range []string{"wb:request-start", "wb:request-end"} {
		if !strings.Contains(string(bundle), `addEventListener("`+event+`"`) {
			t.Errorf("admin-ui bundle 缺少公共进度监听 %q", event)
		}
	}
	if strings.Contains(string(bundle), "htmx:") {
		t.Fatal("admin-ui bundle 仍依赖旧传输事件")
	}
}
