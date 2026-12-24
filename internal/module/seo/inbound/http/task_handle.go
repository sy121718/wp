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
func (h *TaskHandle) Page(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.TaskPageQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.TasksPage(c.Request().Context(), query.Project)
	if err != nil {
		return nil, err
	}
	return c.View("admin/ai/tasks.html", data), nil
}

// ReviewPage 渲染待审批任务。
func (h *TaskHandle) ReviewPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.TaskPageQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.ReviewPage(c.Request().Context(), query.Project)
	if err != nil {
		return nil, err
	}
	return c.View("admin/ai/review.html", data), nil
}

// CreateFromReport 把报告 finding 转成待审批任务。
func (h *TaskHandle) CreateFromReport(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.ReportTaskCreateReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.CreateTasksFromReport(c.Request().Context(), req, builtin.CurrentUserID(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// Done 完成已通过任务。
func (h *TaskHandle) Done(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.TaskDoneReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.CompleteTask(c.Request().Context(), req.Project, req.TaskID); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// Verdict 通过或打回任务。
func (h *TaskHandle) Verdict(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.TaskVerdictReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DecideTask(c.Request().Context(), req, builtin.CurrentUserID(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// JobDetail 渲染任务详情。
func (h *TaskHandle) JobDetail(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[seodto.JobDetailQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.JobDetailPage(c.Request().Context(), query.Project, query.JobID)
	if err != nil {
		return nil, err
	}
	return c.View("admin/ai/task_detail.html", data), nil
}

// CreateJob 创建只读 AI 任务。
func (h *TaskHandle) CreateJob(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.JobCreateReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.CreateJob(c.Request().Context(), req, builtin.CurrentUserID(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// ControlJob 开始、暂停、恢复或取消任务。
func (h *TaskHandle) ControlJob(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.JobControlReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.ControlJob(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// SaveBudget 保存工程预算上限。
func (h *TaskHandle) SaveBudget(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.JobBudgetReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SaveBudget(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// DecideApproval 审核页批准或拒绝写动作审批。
func (h *TaskHandle) DecideApproval(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[seodto.JobApprovalDecisionReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DecideJobApproval(c.Request().Context(), req, builtin.CurrentUserID(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
