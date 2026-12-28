package membershipservice

import (
	"testing"
	"time"

	membershipmodel "go_wp/internal/module/membership/model"
)

func TestContentAccessWindows(t *testing.T) {
	now := time.Date(2026, 5, 8, 9, 0, 0, 0, time.UTC)
	row := membershipmodel.Content{DelayDays: 2, ValidDays: 7, Body: "不可泄露"}
	early := now.Add(-24 * time.Hour)
	valid := now.Add(-48 * time.Hour)
	expired := now.Add(-9 * 24 * time.Hour)
	soon := now.Add(time.Hour)
	for _, tc := range []struct {
		name      string
		purchases []time.Time
		tierEnd   *time.Time
		canRead   bool
		scheduled bool
	}{
		{"无资格", nil, nil, false, false},
		{"等待开放", []time.Time{early}, nil, false, true},
		{"资格早于开放终止", []time.Time{early}, &soon, false, false},
		{"开放整点", []time.Time{valid}, nil, true, false},
		{"到期整点", []time.Time{expired}, nil, false, false},
		{"等级已过期", []time.Time{valid}, &now, false, false},
		{"有效期内再购", []time.Time{early, valid, expired}, nil, true, false},
		{"失效后重购", []time.Time{expired, early}, nil, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := contentWindow(row, tc.purchases, tc.tierEnd, now)
			if item.CanRead != tc.canRead || (item.OpensAt != nil) != tc.scheduled || item.Body != "" {
				t.Fatalf("资格或正文隔离异常 %+v", item)
			}
		})
	}
}
