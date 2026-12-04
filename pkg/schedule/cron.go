package schedule

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Cron 是零依赖的 5/6 段 cron 表达式：分 时 日 月 周（可选首段秒）。
//
// 只支持数字与 * , - /；不引入月名/周名别名与 @daily 一类宏 ——
// 调度表达式要能被运维一眼读出来，别名在库里不落原文时反而更难排查。
type Cron struct {
	second    uint64
	minute    uint64
	hour      uint64
	dayOfMon  uint64
	month     uint64
	dayOfWeek uint64

	hasSecond bool
	domStar   bool
	dowStar   bool
}

// ParseCron 解析 5 段（分 时 日 月 周）或 6 段（秒 分 时 日 月 周）表达式。
func ParseCron(expr string) (*Cron, error) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 && len(fields) != 6 {
		return nil, fmt.Errorf("schedule: cron 表达式需要 5 或 6 段，实际 %d 段：%q", len(fields), expr)
	}

	c := &Cron{}
	offset := 0
	if len(fields) == 6 {
		c.hasSecond = true
		bits, star, err := parseCronField(fields[0], 0, 59)
		if err != nil {
			return nil, fmt.Errorf("schedule: cron 秒字段 %q 无效: %w", fields[0], err)
		}
		c.second = bits
		_ = star
		offset = 1
	}

	var err error
	if c.minute, _, err = parseCronField(fields[offset], 0, 59); err != nil {
		return nil, fmt.Errorf("schedule: cron 分字段 %q 无效: %w", fields[offset], err)
	}
	if c.hour, _, err = parseCronField(fields[offset+1], 0, 23); err != nil {
		return nil, fmt.Errorf("schedule: cron 时字段 %q 无效: %w", fields[offset+1], err)
	}
	if c.dayOfMon, c.domStar, err = parseCronField(fields[offset+2], 1, 31); err != nil {
		return nil, fmt.Errorf("schedule: cron 日字段 %q 无效: %w", fields[offset+2], err)
	}
	if c.month, _, err = parseCronField(fields[offset+3], 1, 12); err != nil {
		return nil, fmt.Errorf("schedule: cron 月字段 %q 无效: %w", fields[offset+3], err)
	}
	if c.dayOfWeek, c.dowStar, err = parseCronField(fields[offset+4], 0, 7); err != nil {
		return nil, fmt.Errorf("schedule: cron 周字段 %q 无效: %w", fields[offset+4], err)
	}
	// 周允许 0 和 7 都表示周日。
	if bitSet(c.dayOfWeek, 7) {
		c.dayOfWeek |= 1 << 0
		c.dayOfWeek &^= 1 << 7
	}
	return c, nil
}

func parseCronField(field string, min, max int) (bits uint64, star bool, err error) {
	if field == "" {
		return 0, false, fmt.Errorf("字段为空")
	}
	parts := strings.Split(field, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return 0, false, fmt.Errorf("列表中存在空项")
		}
		step := 1
		if idx := strings.Index(part, "/"); idx >= 0 {
			stepText := part[idx+1:]
			part = part[:idx]
			if stepText == "" {
				return 0, false, fmt.Errorf("步长为空")
			}
			step, err = strconv.Atoi(stepText)
			if err != nil || step <= 0 {
				return 0, false, fmt.Errorf("步长 %q 不是正整数", stepText)
			}
		}

		lo, hi := min, max
		switch {
		case part == "*":
			star = true
		case strings.Contains(part, "-"):
			bounds := strings.SplitN(part, "-", 2)
			lo, err = strconv.Atoi(bounds[0])
			if err != nil {
				return 0, false, fmt.Errorf("范围起点 %q 不是数字", bounds[0])
			}
			hi, err = strconv.Atoi(bounds[1])
			if err != nil {
				return 0, false, fmt.Errorf("范围终点 %q 不是数字", bounds[1])
			}
		default:
			n, convErr := strconv.Atoi(part)
			if convErr != nil {
				return 0, false, fmt.Errorf("值 %q 不是数字", part)
			}
			lo, hi = n, n
			// 单值 + 步长（如 5/10）从该值起按步长延伸到上界，与标准 cron 一致。
			if step > 1 {
				hi = max
			}
		}
		if lo < min || hi > max || lo > hi {
			return 0, false, fmt.Errorf("范围 %d-%d 超出 %d-%d", lo, hi, min, max)
		}
		for v := lo; v <= hi; v += step {
			bits |= 1 << uint(v)
		}
	}
	if bits == 0 {
		return 0, false, fmt.Errorf("字段未匹配任何值")
	}
	return bits, star, nil
}

func bitSet(bits uint64, value int) bool {
	if value < 0 || value > 63 {
		return false
	}
	return bits&(1<<uint(value)) != 0
}

// Next 返回严格晚于 after 的下一个触发时刻（按 loc 的墙钟语义）。
//
// 搜索上限 5 年：再往后说明表达式本身不可能命中（如 2 月 30 日），直接报告无下一次，
// 而不是让调用方在一个永不触发的任务上空转。
func (c *Cron) Next(after time.Time, loc *time.Location) (time.Time, bool) {
	if loc == nil {
		loc = time.UTC
	}
	t := after.In(loc)
	if c.hasSecond {
		t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, loc).Add(time.Second)
	} else {
		t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, loc).Add(time.Minute)
	}

	limit := t.AddDate(5, 0, 0)
	for t.Before(limit) {
		if !bitSet(c.month, int(t.Month())) {
			t = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, 1, 0)
			continue
		}
		if !c.dayMatches(t) {
			t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
			continue
		}
		if !bitSet(c.hour, t.Hour()) {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, loc).Add(time.Hour)
			continue
		}
		if !bitSet(c.minute, t.Minute()) {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, loc).Add(time.Minute)
			continue
		}
		if c.hasSecond && !bitSet(c.second, t.Second()) {
			t = t.Add(time.Second)
			continue
		}
		return t, true
	}
	return time.Time{}, false
}

// dayMatches 复刻标准 cron 的「日与周」语义：
// 两者都受限时取并集（任一命中即可），否则取交集（未受限的那个自然恒真）。
func (c *Cron) dayMatches(t time.Time) bool {
	domOK := bitSet(c.dayOfMon, t.Day())
	dowOK := bitSet(c.dayOfWeek, int(t.Weekday()))
	if c.domStar || c.dowStar {
		return domOK && dowOK
	}
	return domOK || dowOK
}
