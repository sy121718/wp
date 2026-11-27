package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

// 用户现场：检查器里的时间字段是多行文本框，多打一个尾空格就整页预览 422 ——
// 报错原文是 无效的目标时间: "2030-01-01 00:00:00 "（%q 把那个空格照出来了）。
// 这条用例走真实页面校验入口（错误里那句「节点 countdown-1:」就是它打出来的），
// 钉死「空白可容忍、真写错仍拒绝」，保证修复不会把校验放宽成静默接受任意值。
func countdownPage(t *testing.T, targetDate string) *Page {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"targetDate": targetDate, "showDays": true})
	if err != nil {
		t.Fatal(err)
	}
	return &Page{
		Settings: PageSettings{Layout: PageLayout{Mode: LayoutFull}},
		Root:     []*core.Node{{ID: "countdown-1", Type: "core.countdown", Props: raw}},
	}
}

func TestCountdownTargetDateToleratesTrailingSpaceAtValidate(t *testing.T) {
	if err := ValidatePage(countdownPage(t, "2030-01-01 00:00:00 ")); err != nil {
		t.Fatalf("带尾空格的目标时间应通过页面校验（422 的根因），实际: %v", err)
	}
	if err := ValidatePage(countdownPage(t, "\n2030-01-01 00:00:00\n")); err != nil {
		t.Fatalf("换行包裹的目标时间应通过页面校验，实际: %v", err)
	}
}

func TestCountdownTargetDateStillRejectsGarbage(t *testing.T) {
	err := ValidatePage(countdownPage(t, "2030-01-01 00:00:00  extra"))
	if err == nil {
		t.Fatal("真写错的值必须继续报错，否则校验形同虚设")
	}
	if !strings.Contains(err.Error(), "无效的目标时间") {
		t.Fatalf("错误文案不符: %v", err)
	}
}
