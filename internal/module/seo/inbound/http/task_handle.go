package seohttp

import (
	"go_wp/internal/middleware/builtin"
	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// TaskHandle 是报告任务与审批队列。
type TaskHandle struct {
	svc *seoservice.Service
}

// NewTaskHandle 构造任务页句柄。
func NewTaskHandle(svc *seoservice.Service) *TaskHandle {
	return &TaskHandle{svc: svc}
}

// Page 渲染任务列表。
func (h *TaskHandle) Page(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.TaskPageQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.TasksPage(c.Context(), query.Project)
}

// ReviewPage 渲染待审批任务。
func (h *TaskHandle) ReviewPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.TaskPageQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.ReviewPage(c.Context(), query.Project)
}

// CreateFromReport 把报告 finding 转成待审批任务。
func (h *TaskHandle) CreateFromReport(c *web.Ctx) error {
	req, err := binding.Form[seodto.ReportTaskCreateReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.CreateTasksFromReport(c.Context(), req, builtin.CurrentUserID(c))
	return err
}

// Done 完成已通过任务。
func (h *TaskHandle) Done(c *web.Ctx) error {
	req, err := binding.Form[seodto.TaskDoneReq](c)
	if err != nil {
		return err
	}

	return h.svc.CompleteTask(c.Context(), req.Project, req.TaskID)
}

// Verdict 通过或打回任务。
func (h *TaskHandle) Verdict(c *web.Ctx) error {
	req, err := binding.Form[seodto.TaskVerdictReq](c)
	if err != nil {
		return err
	}

	return h.svc.DecideTask(c.Context(), req, builtin.CurrentUserID(c))
}

// JobDetail 渲染任务详情。
func (h *TaskHandle) JobDetail(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.JobDetailQuery](c)
	if err != nil {
		return nil, err
	}

	return h.svc.JobDetailPage(c.Context(), query.Project, query.JobID)
}

// CreateJob 创建只读 AI 任务。
func (h *TaskHandle) CreateJob(c *web.Ctx) error {
	req, err := binding.Form[seodto.JobCreateReq](c)
	if err != nil {
		return err
	}

	_, err = h.svc.CreateJob(c.Context(), req, builtin.CurrentUserID(c))
	return err
}

// ControlJob 开始、暂停、恢复或取消任务。
func (h *TaskHandle) ControlJob(c *web.Ctx) error {
	req, err := binding.Form[seodto.JobControlReq](c)
	if err != nil {
		return err
	}

	return h.svc.ControlJob(c.Context(), req)
}

// SaveBudget 保存工程预算上限。
func (h *TaskHandle) SaveBudget(c *web.Ctx) error {
	req, err := binding.Form[seodto.JobBudgetReq](c)
	if err != nil {
		return err
	}

	return h.svc.SaveBudget(c.Context(), req)
}

// DecideApproval 审核页批准或拒绝写动作审批。
func (h *TaskHandle) DecideApproval(c *web.Ctx) error {
	req, err := binding.Form[seodto.JobApprovalDecisionReq](c)
	if err != nil {
		return err
	}

	return h.svc.DecideJobApproval(c.Context(), req, builtin.CurrentUserID(c))
}
