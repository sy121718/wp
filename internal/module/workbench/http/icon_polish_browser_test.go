package workbenchhttp

import (
	"strings"
	"testing"
)

// TestEditorIconPolishBrowser 用真实工作台验收图标：删掉永不命中的后代 svg 规则后，
// 尺寸只剩几何层一个来源，三端 computed 尺寸与文档一致。
func TestEditorIconPolishBrowser(t *testing.T) {
	requireEditorBrowser(t)
	const pageID = "icon-polish"
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[` +
		`{"id":"editable","type":"core.icon","props":{"iconName":"star","advanced":{"width":{"desktop":"24px"},"height":{"desktop":"24px"}}}},` +
		`{"id":"custom","type":"core.icon","props":{"iconName":"heart","advanced":{"width":{"desktop":"40px"},"height":{"desktop":"40px"}}}}` +
		`]}`)
	out := runBasicPolishScript(t, "icon_polish_browser.cjs", newBasicPolishServer(t, pageID, doc))
	if !strings.Contains(out, "ICON-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
