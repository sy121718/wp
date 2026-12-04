package schedule

import (
	"testing"
	"time"
)

func mustCron(t *testing.T, expr string) *Cron {
	t.Helper()
	c, err := ParseCron(expr)
	if err != nil {
		t.Fatalf("解析 %q 失败：%v", expr, err)
	}
	return c
}

func TestParseCronRejectsInvalid(t *testing.T) {
	invalid := []string{
		"",
		"* * * *",
		"* * * * * * *",
		"*/0 * * * *",
		"60 * * * *",
		"* 24 * * *",
		"* * 0 * *",
		"* * * 13 *",
		"* * * * 8",
		"a * * * *",
		"5-1 * * * *",
		"* * * * ",
	}
	for _, expr := range invalid {
		if _, err := ParseCron(expr); err == nil {
			t.Fatalf("应拒绝非法表达式 %q", expr)
		}
	}
}

func TestCronNextByMinute(t *testing.T) {
	c := mustCron(t, "*/5 * * * *")
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if got, ok := c.Next(base, time.UTC); !ok || !got.Equal(base.Add(5*time.Minute)) {
		t.Fatalf("应为 00:05，实际 %v ok=%v", got, ok)
	}
	if got, ok := c.Next(base.Add(5*time.Minute), time.UTC); !ok || !got.Equal(base.Add(10*time.Minute)) {
		t.Fatalf("应为 00:10，实际 %v ok=%v", got, ok)
	}
}

func TestCronNextWithSeconds(t *testing.T) {
	c := mustCron(t, "*/10 * * * * *")
	base := time.Date(2026, 1, 1, 0, 0, 3, 0, time.UTC)
	if got, ok := c.Next(base, time.UTC); !ok || !got.Equal(time.Date(2026, 1, 1, 0, 0, 10, 0, time.UTC)) {
		t.Fatalf("应为 00:00:10，实际 %v ok=%v", got, ok)
	}
	if got, ok := c.Next(time.Date(2026, 1, 1, 0, 0, 59, 0, time.UTC), time.UTC); !ok ||
		!got.Equal(time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC)) {
		t.Fatalf("跨分应为 00:01:00，实际 %v ok=%v", got, ok)
	}
}

func TestCronDayOfMonthAndWeekUnion(t *testing.T) {
	// 每月 1 日或每周一 00:00。
	c := mustCron(t, "0 0 1 * 1")
	// 2026-01-02 是周五，下一次应是 01-05（周一）。
	got, ok := c.Next(time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC), time.UTC)
	if !ok || !got.Equal(time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("应为 01-05 00:00，实际 %v ok=%v", got, ok)
	}
	// 2026-01-05 之后：01-12（下周一），而 02-01 才是下个 1 日。
	got, ok = c.Next(time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), time.UTC)
	if !ok || !got.Equal(time.Date(2026, 1, 12, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("应为 01-12 00:00，实际 %v ok=%v", got, ok)
	}
}

func TestCronDayOfMonthOnly(t *testing.T) {
	c := mustCron(t, "0 0 15 * *")
	got, ok := c.Next(time.Date(2026, 1, 16, 0, 0, 0, 0, time.UTC), time.UTC)
	if !ok || !got.Equal(time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("应为 02-15，实际 %v ok=%v", got, ok)
	}
}

func TestCronNextInLocation(t *testing.T) {
	c := mustCron(t, "0 9 * * *")
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatalf("加载时区失败：%v", err)
	}
	after := time.Date(2026, 1, 1, 0, 30, 0, 0, time.UTC) // 上海 08:30
	got, ok := c.Next(after, loc)
	if !ok {
		t.Fatal("应有下一次触发")
	}
	if !got.Equal(time.Date(2026, 1, 1, 9, 0, 0, 0, loc)) {
		t.Fatalf("应为上海 09:00，实际 %v", got.In(loc))
	}
	if !got.UTC().Equal(time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)) {
		t.Fatalf("UTC 应为 01:00，实际 %v", got.UTC())
	}
}

func TestCronNextImpossibleReturnsFalse(t *testing.T) {
	c := mustCron(t, "0 0 30 2 *")
	if got, ok := c.Next(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.UTC); ok {
		t.Fatalf("2 月 30 日不应有触发，实际 %v", got)
	}
}

func TestCronSundayAlias(t *testing.T) {
	zero := mustCron(t, "0 0 * * 0")
	seven := mustCron(t, "0 0 * * 7")
	after := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC) // 周五
	g0, ok0 := zero.Next(after, time.UTC)
	g7, ok7 := seven.Next(after, time.UTC)
	if !ok0 || !ok7 || !g0.Equal(g7) {
		t.Fatalf("0 与 7 都应表示周日：%v(%v) vs %v(%v)", g0, ok0, g7, ok7)
	}
}
