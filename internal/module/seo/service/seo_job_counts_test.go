package seoservice

import (
	"testing"

	seodto "go_wp/internal/module/seo/dto"
)

func TestTaskJobCountsUseVisibleJobsOnce(t *testing.T) {
	got := countJobs([]seodto.JobRow{
		{Running: 2, Failed: 1}, {State: "succeeded", Failed: 3}, {State: "done"}, {State: "succeeded"}, {State: "ready"},
	})
	if got != (seodto.JobCounts{Running: 1, Failed: 1, Done: 2}) {
		t.Fatalf("工作流计数错误：%+v", got)
	}
}
