package workbenchhttp

import (
	"strings"
	"testing"
)

// TestEditorRatingPolishBrowser 用真实工作台验收评分：不足半星按空星画（4.2 不再被画成 4.5），
// 同页两个实例的半星 clipPath id 互不相同且各自引用正确。
func TestEditorRatingPolishBrowser(t *testing.T) {
	requireEditorBrowser(t)
	const pageID = "rating-polish"
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[` +
		`{"id":"editable","type":"core.rating","props":{"value":4.5,"max":5}},` +
		`{"id":"halfa","type":"core.rating","props":{"value":4.5,"max":5}},` +
		`{"id":"halfb","type":"core.rating","props":{"value":3.5,"max":5}}` +
		`]}`)
	out := runBasicPolishScript(t, "rating_polish_browser.cjs", newBasicPolishServer(t, pageID, doc))
	if !strings.Contains(out, "RATING-POLISH-OK") {
		t.Fatal("浏览器未完成全部断言")
	}
}
