package jet

import (
	"testing"
	"time"

	"go_wp/pkg/utils"
)

// TestFormatTimeKeepsLocalHourForJSONTime 回归：JSONTime 是 time.Time 的别名，
// 走字符串兜底会把它当成 UTC 再 Local() 一次，显示时间比真实时间多 8 小时。
func TestFormatTimeKeepsLocalHourForJSONTime(t *testing.T) {
	shanghai := time.FixedZone("CST", 8*3600)
	at := time.Date(2026, 12, 8, 14, 30, 0, 0, shanghai)
	want := "2026-12-08 14:30"

	if got := formatTime(utils.NewJSONTime(at)); got != want {
		t.Errorf("JSONTime 显示 %q，期望 %q", got, want)
	}
	jt := utils.NewJSONTime(at)
	if got := formatTime(&jt); got != want {
		t.Errorf("*JSONTime 显示 %q，期望 %q", got, want)
	}
	if got := formatTime(at); got != want {
		t.Errorf("time.Time 显示 %q，期望 %q", got, want)
	}
	if got := formatTime(at.UTC()); got != want {
		t.Errorf("UTC 时刻应按本地时区显示 %q，实际 %q", want, got)
	}
}

// TestFormatTimeNaiveLiteralIsLocal 无时区字面量按本地时区解释，不做二次偏移。
func TestFormatTimeNaiveLiteralIsLocal(t *testing.T) {
	want := "2026-12-08 14:30"
	for _, raw := range []string{"2026-12-08 14:30:00", "2026-12-08T14:30:00", "2026-12-08 14:30"} {
		if got := formatTime(raw); got != want {
			t.Errorf("%q 显示 %q，期望 %q", raw, got, want)
		}
	}
	if got := formatTime("2026-12-08T06:30:00Z"); got != want {
		t.Errorf("带 Z 的 RFC3339 应换算成本地 %q，实际 %q", want, got)
	}
	if got := formatTime(""); got != "" {
		t.Errorf("空值应渲染空串，实际 %q", got)
	}
}
