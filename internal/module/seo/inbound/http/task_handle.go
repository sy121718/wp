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

	ctx := c.Request().Context()

	data, err := h.svc.TasksPage(ctx, query.Project)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// ReviewPage 渲染待审批任务。
func (h *TaskHandle) ReviewPage(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.TaskPageQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.ReviewPage(ctx, query.Project)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// CreateFromReport 把报告 finding 转成待审批任务。
func (h *TaskHandle) CreateFromReport(c *web.Ctx) error {
	req, err := binding.Form[seodto.ReportTaskCreateReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	_, err = h.svc.CreateTasksFromReport(ctx, req, builtin.CurrentUserID(c))
	if err != nil {
		return err
	}

	return nil
}

// Done 完成已通过任务。
func (h *TaskHandle) Done(c *web.Ctx) error {
	req, err := binding.Form[seodto.TaskDoneReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.CompleteTask(ctx, req.Project, req.TaskID)
	if err != nil {
		return err
	}

	return nil
}

// Verdict 通过或打回任务。
func (h *TaskHandle) Verdict(c *web.Ctx) error {
	req, err := binding.Form[seodto.TaskVerdictReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.DecideTask(ctx, req, builtin.CurrentUserID(c))
	if err != nil {
		return err
	}

	return nil
}

// JobDetail 渲染任务详情。
func (h *TaskHandle) JobDetail(c *web.Ctx) (any, error) {
	query, err := binding.Query[seodto.JobDetailQuery](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	data, err := h.svc.JobDetailPage(ctx, query.Project, query.JobID)
	if err != nil {
		return nil, err
	}

	return data, nil
}

// CreateJob 创建只读 AI 任务。
func (h *TaskHandle) CreateJob(c *web.Ctx) error {
	req, err := binding.Form[seodto.JobCreateReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	_, err = h.svc.CreateJob(ctx, req, builtin.CurrentUserID(c))
	if err != nil {
		return err
	}

	return nil
}

// ControlJob 开始、暂停、恢复或取消任务。
func (h *TaskHandle) ControlJob(c *web.Ctx) error {
	req, err := binding.Form[seodto.JobControlReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.ControlJob(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// SaveBudget 保存工程预算上限。
func (h *TaskHandle) SaveBudget(c *web.Ctx) error {
	req, err := binding.Form[seodto.JobBudgetReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.SaveBudget(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

// DecideApproval 审核页批准或拒绝写动作审批。
func (h *TaskHandle) DecideApproval(c *web.Ctx) error {
	req, err := binding.Form[seodto.JobApprovalDecisionReq](c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	err = h.svc.DecideJobApproval(ctx, req, builtin.CurrentUserID(c))
	if err != nil {
		return err
	}

	return nil
}
