package workbenchhttp

import (
	"strings"
	"testing"
)

// TestEditorProgressPolishBrowser 用真实工作台 + 真实编译器验收进度条：
// 轨道底色取主题令牌（两套变量对照）、超长标签不得把轨道挤到容器的 40% 以下，
// 并走完逐笔历史、保存重开与发布静态回读。
func TestEditorProgressPolishBrowser(t *testing.T) {
	requireEditorBrowser(t)
	const pageID = "progress-polish"
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[` +
		`{"id":"editable","type":"core.progress","props":{"value":60,"max":100,"label":"完成度"}},` +
		`{"id":"long","type":"core.progress","props":{"value":25,"max":100,"label":"LONGLABEL0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789abcdefghijklmnopqrstuvwxyz"}}` +
		`]}`)
	out := runBasicPolishScript(t, "progress_polish_browser.cjs", newBasicPolishServer(t, pageID, doc))
	if !strings.Contains(out, "PROGRESS-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
