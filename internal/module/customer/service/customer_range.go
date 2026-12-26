package customerservice

import (
	"time"

	customerdto "go_wp/internal/module/customer/dto"
	"go_wp/pkg/utils"
)

const customerOverviewDefaultPreset = "month"

const customerOverviewRangeMaxDays = 366

func CustomerOverviewRange(key, fromQ, toQ string, now time.Time) customerdto.CustomerOverviewRangeResp {
	if r, ok := customerOverviewExplicitRange(fromQ, toQ, now); ok {
		return r
	}

	today := customerOverviewDayStart(now)
	end := today
	switch key {
	case "today":
		key = "today"
	case "yesterday":
		key = "yesterday"
		today = today.AddDate(0, 0, -1)
		end = today
	case "week":
		today = today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	case "year":
		today = time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	case "lastMonth":
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		today = first.AddDate(0, -1, 0)
		end = first.AddDate(0, 0, -1)
	case "days7":
		today = today.AddDate(0, 0, -6)
	case "days30":
		today = today.AddDate(0, 0, -29)
	case "month":
		today = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	default:
		key = customerOverviewDefaultPreset
		today = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	}

	return customerdto.CustomerOverviewRangeResp{
		Key:  key,
		From: today.Format(utils.LayoutDay),
		To:   end.Format(utils.LayoutDay),
	}
}

func customerOverviewExplicitRange(fromQ, toQ string, now time.Time) (customerdto.CustomerOverviewRangeResp, bool) {
	if fromQ == "" && toQ == "" {
		return customerdto.CustomerOverviewRangeResp{}, false
	}
	today := customerOverviewDayStart(now)

	from, fromOK := customerOverviewParseDay(fromQ)
	to, toOK := customerOverviewParseDay(toQ)
	if !fromOK && !toOK {

		return customerdto.CustomerOverviewRangeResp{}, false
	}
	if !fromOK {
		from = today
	}
	if !toOK {
		to = today
	}
	if from.After(to) {
		from, to = to, from
	}
	if to.After(today) {
		to = today
	}
	if from.After(to) {

		from = to
	}
	if maxFrom := to.AddDate(0, 0, -(customerOverviewRangeMaxDays - 1)); from.Before(maxFrom) {
		from = maxFrom
	}
	return customerdto.CustomerOverviewRangeResp{
		Key:  "custom",
		From: from.Format(utils.LayoutDay),
		To:   to.Format(utils.LayoutDay),
	}, true
}

func customerOverviewParseDay(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	d, err := time.Parse(utils.LayoutDay, s)
	if err != nil {
		return time.Time{}, false
	}
	return d.UTC(), true
}

func customerOverviewDayStart(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

// CustomerPreviousRange 返回与当前区间等长、紧邻的上一周期（YYYY-MM-DD，含两端）。
func CustomerPreviousRange(rng customerdto.CustomerOverviewRangeResp) (from, to string, ok bool) {
	fromDay, okFrom := customerOverviewParseDay(rng.From)
	toDay, okTo := customerOverviewParseDay(rng.To)
	if !okFrom || !okTo || toDay.Before(fromDay) {
		return "", "", false
	}
	days := int(toDay.Sub(fromDay)/(24*time.Hour)) + 1
	prevTo := fromDay.AddDate(0, 0, -1)
	prevFrom := prevTo.AddDate(0, 0, -(days - 1))
	return prevFrom.Format(utils.LayoutDay), prevTo.Format(utils.LayoutDay), true
}

// CustomerChangeOf 比较本期与上一周期：上一周期基数为 0 时不给环比。
func CustomerChangeOf(cur, prev int64) customerdto.CustomerChange {
	if prev == 0 {
		return customerdto.CustomerChange{}
	}
	return customerdto.CustomerChange{HasPrev: true, Pct: float64(cur-prev) * 100 / float64(prev)}
}
