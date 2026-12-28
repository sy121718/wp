package seoservice

import (
	seomodel "go_wp/internal/module/seo/model"
	"testing"
)

func TestResearchResultEligibility(t *testing.T) {
	for _, tc := range []struct {
		project string
		id      int64
		state   string
		want    bool
	}{
		{"project", 1, "completed", true},
		{"project", 1, "partial", true},
		{"project", 1, "failed", false},
		{"project", 1, "running", false},
		{"project", 0, "completed", false},
		{"", 2, "partial", false},
	} {
		task := &seomodel.ResearchTask{ProjectID: tc.project, ID: tc.id, Status: tc.state}
		if row := researchRunRowOf(task); row.CanView != tc.want {
			t.Errorf("批次 %+v 的可读性为 %v", tc, row.CanView)
		}
	}
}
