package buildcontract

import (
	"context"

	builddto "go_wp/internal/module/build/dto"
)

type (
	Job            = builddto.Job
	EnqueueReq     = builddto.EnqueueReq
	ListReq        = builddto.ListReq
	QueueStatsResp = builddto.QueueStatsResp
)

func MenuStaleSourceID(projectID, kind string) (sourceID string, ok bool) {
	return builddto.MenuStaleSourceID(projectID, kind)
}

func SplitMenuStaleSourceID(sourceID string) (projectID, kind string, ok bool) {
	return builddto.SplitMenuStaleSourceID(sourceID)
}

const (
	StatusPending    = "pending"
	StatusRunning    = "running"
	StatusSuperseded = "superseded"
	StatusFailed     = "failed"
	StatusSucceeded  = "succeeded"
)

type Executor func(ctx context.Context, job *builddto.Job) error
