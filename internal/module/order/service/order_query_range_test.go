package orderservice

import (
	"testing"
	"time"
)

func TestNormalizeOptionalRange(t *testing.T) {
	t.Run("两端都空表示不按时间筛", func(t *testing.T) {
		from, to, err := normalizeOptionalRange("", "  ")
		if err != nil || from != nil || to != nil {
			t.Fatalf("from=%v to=%v err=%v，期望全空", from, to, err)
		}
	})

	t.Run("只给起始日", func(t *testing.T) {
		from, to, err := normalizeOptionalRange("2026-10-01", "")
		if err != nil || from == nil || to != nil {
			t.Fatalf("from=%v to=%v err=%v", from, to, err)
		}
		if got := from.Format("2006-01-02"); got != "2026-10-01" {
			t.Fatalf("起始日 = %s", got)
		}
	})

	t.Run("只给结束日", func(t *testing.T) {
		from, to, err := normalizeOptionalRange("", "2026-10-05")
		if err != nil || from != nil || to == nil {
			t.Fatalf("from=%v to=%v err=%v", from, to, err)
		}
		// 结束日含当天：上界取次日零点。
		if got := to.Format("2006-01-02"); got != "2026-10-06" {
			t.Fatalf("结束上界 = %s", got)
		}
	})

	t.Run("同一天是合法区间", func(t *testing.T) {
		from, to, err := normalizeOptionalRange("2026-10-01", "2026-10-01")
		if err != nil || from == nil || to == nil {
			t.Fatalf("from=%v to=%v err=%v", from, to, err)
		}
		if to.Sub(*from) != 24*time.Hour {
			t.Fatalf("单日区间 = %v", to.Sub(*from))
		}
	})

	t.Run("非法日期", func(t *testing.T) {
		if _, _, err := normalizeOptionalRange("2026-13-01", ""); err == nil {
			t.Fatal("非法起始日没有报错")
		}
		if _, _, err := normalizeOptionalRange("", "10/05/2026"); err == nil {
			t.Fatal("非法结束日没有报错")
		}
	})

	t.Run("起始日晚于结束日", func(t *testing.T) {
		if _, _, err := normalizeOptionalRange("2026-10-06", "2026-10-05"); err == nil {
			t.Fatal("起止颠倒没有报错")
		}
	})
}
