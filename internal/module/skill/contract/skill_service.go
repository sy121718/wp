package skillcontract

import "context"

// RunRequest 是任务内核发起技能运行的请求。
type RunRequest struct {
	ProjectID string
	SkillKey  string
	Params    string
	ActorID   uint64
}

// RunResult 是技能运行的稳定结果事实。
type RunResult struct {
	RunID  string
	Status string
	Result []byte
}

// RunService 是任务内核消费技能运行的端口。
type RunService interface {
	RunForJob(ctx context.Context, req RunRequest) (*RunResult, error)
}
