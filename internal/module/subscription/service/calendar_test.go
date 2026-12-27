package subscriptionservice

import (
	"testing"
	"time"
)

func TestNextCycleRestoresMonthAnchor(t *testing.T) {
	at := time.Date(2024, 1, 31, 10, 20, 0, 0, time.UTC)
	feb := NextCycle(at, "month", 1, 31)
	march := NextCycle(feb, "month", 1, 31)
	if feb.Day() != 29 || march.Day() != 31 || march.Month() != time.March {
		t.Fatalf("月末锚点漂移 %v %v", feb, march)
	}
	if NextCycle(at, "week", 2, 31).Sub(at) != 14*24*time.Hour {
		t.Fatal("双周周期错误")
	}
}
