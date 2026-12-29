package seo

import (
	"regexp"
	"strings"
	"time"
)

// 仅接受日历日或显式带时区的时间，保持来源的精度和时区。
var articleTimestamp = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`)

func articleDate(raw string) (string, time.Time) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", time.Time{}
	}
	layout := time.DateOnly
	if articleTimestamp.MatchString(value) {
		layout = time.RFC3339Nano
	}
	t, err := time.Parse(layout, value)
	if err != nil || t.IsZero() || t.Year() == 0 {
		return "", time.Time{}
	}
	return value, t
}

// ArticleDates 返回可以公开的首次发布和修改日期。无效日期或早于首次发布的修改日期留空。
func ArticleDates(publishedAt, updatedAt string) (string, string) {
	published, p := articleDate(publishedAt)
	modified, m := articleDate(updatedAt)
	if published != "" && modified != "" {
		// 一端没有时分秒时只比较日历日，不假定午夜或服务器时区。
		earlier := m.Before(p)
		if len(published) == len(time.DateOnly) || len(modified) == len(time.DateOnly) {
			earlier = modified[:len(time.DateOnly)] < published[:len(time.DateOnly)]
		}
		if earlier {
			return published, ""
		}
	}
	return published, modified
}
