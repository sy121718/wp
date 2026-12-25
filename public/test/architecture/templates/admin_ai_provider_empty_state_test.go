package templates

import (
	"strings"
	"testing"
)

// TestListCardHiddenRuleBeatsFlexDisplay 断言 theme.css 里有能真正压住 display: flex 的
// [hidden] 守卫，且位置在 .list-card 基础规则之后（.list-card[hidden] 与 .list-card 特异性
// 不同，但同类守卫一律写在基础规则后面才不会被后续声明覆盖）。
func TestListCardHiddenRuleBeatsFlexDisplay(t *testing.T) {
	css := readAdminThemeCSS(t)
	base, _ := splitCSSMedia(css)

	if body := ruleBody(base, ".list-card {"); !strings.Contains(body, "display: flex") {
		t.Fatalf(".list-card 不再声明 display: flex（本用例前提已变，需重新判断空态问题是否还存在）")
	}

	iBase := strings.Index(base, ".list-card {")
	iGuard := strings.Index(base, ".list-card[hidden]")
	if iGuard < 0 {
		t.Fatal("theme.css 缺少 .list-card[hidden] 规则：UA 的 [hidden]{display:none} 会被 .list-card 的 " +
			"display:flex 压掉，带 hidden 的列表卡（AI 供应商空态）照样显示")
	}
	if iGuard < iBase {
		t.Error(".list-card[hidden] 写在 .list-card 之前：后续基础规则会把它覆盖掉，等于没写")
	}

	guard := base[iGuard:]
	if end := strings.Index(guard, "}"); end < 0 || !strings.Contains(guard[:end], "display: none") {
		t.Fatalf(".list-card[hidden] 未声明 display: none，实际：%s", strings.SplitN(guard, "}", 2)[0])
	}
}
