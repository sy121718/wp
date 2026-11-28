package workbenchhttp

import (
	"strings"
	"testing"
)

// TestEditorLoaderPolishBrowser 用真实工作台 + 真实编译器验收加载指示：
// 三档尺寸（24px / 40px / 50%）在三端都必须有非零、可见的盒子，
// 百分比换算成稳定 px；aria 文案来自模板取词而不是 Go 成品句。
func TestEditorLoaderPolishBrowser(t *testing.T) {
	requireEditorBrowser(t)
	const pageID = "loader-polish"
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[` +
		`{"id":"editable","type":"core.loader","props":{"variant":"spinner","size":"32px"}},` +
		`{"id":"small","type":"core.loader","props":{"variant":"dots","size":"24px"}},` +
		`{"id":"medium","type":"core.loader","props":{"variant":"bars","size":"40px"}},` +
		`{"id":"percent","type":"core.loader","props":{"variant":"spinner","size":"50%"}}` +
		`]}`)
	out := runBasicPolishScript(t, "loader_polish_browser.cjs", newBasicPolishServer(t, pageID, doc))
	if !strings.Contains(out, "LOADER-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
