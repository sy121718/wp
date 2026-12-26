package aiservice

import (
	"testing"
	"time"
)

func TestNextScheduleBeijing(t *testing.T) {
	// 2026-01-02 是周五；同一时刻的服务器日历不一定在中国时区。
	now := time.Date(2026, 1, 2, 1, 30, 0, 0, time.UTC)
	for _, tc := range []struct {
		freq, clock string
		day         int
		want        string
	}{
		{"daily", "09:31", 0, "2026-01-02T01:31:00Z"},
		{"daily", "09:30", 0, "2026-01-03T01:30:00Z"},
		{"daily", "00:01", 0, "2026-01-02T16:01:00Z"},
		{"workdays", "09:30", 0, "2026-01-05T01:30:00Z"},
		{"weekly", "09:30", 5, "2026-01-09T01:30:00Z"},
		{"weekly", "09:30", 7, "2026-01-04T01:30:00Z"},
		{"weekly", "09:30", 0, ""}, {"weekly", "08:30", 8, ""}, {"daily", "25:00", 1, ""}, {"daily", "7:00", 1, ""}, {"hourly", "07:00", 1, ""},
	} {
		got, err := nextSchedule(tc.clock, tc.freq, tc.day, now)
		if tc.want == "" {
			if err == nil {
				t.Errorf("接受非法排期 %+v", tc)
			}
			continue
		}
		if err != nil || got.Format(time.RFC3339) != tc.want {
			t.Errorf("排期 %+v 得到 %s %v", tc, got, err)
		}
	}
}
