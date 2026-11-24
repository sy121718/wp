package seohttp

import (
	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	seodto "go_wp/internal/module/seo/dto"
	seoservice "go_wp/internal/module/seo/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/view"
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
func (h *TaskHandle) Page(c *gin.Context) {
	query, err := binding.ParseQuery[seodto.TaskPageQuery](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	data, err := h.svc.TasksPage(c.Request.Context(), query.Project)
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, "admin/ai/tasks.html", data)
}

// ReviewPage 渲染待审批任务。
func (h *TaskHandle) ReviewPage(c *gin.Context) {
	query, err := binding.ParseQuery[seodto.TaskPageQuery](c)
	if err != nil {
		view.FailParam(c, "seo")
		return
	}
	data, err := h.svc.ReviewPage(c.Request.Context(), query.Project)
	if err != nil {
		view.FailScene(c, "seo", err)
		return
	}
	view.RenderPage(c, "admin/ai/review.html", data)
}

// CreateFromReport 把报告 finding 转成待审批任务。
func (h *TaskHandle) CreateFromReport(c *gin.Context) {
	req, err := binding.ParseForm[seodto.ReportTaskCreateReq](c)
	if err != nil {
		view.FailParam(c, "seo.write")
		return
	}
	if _, err := h.svc.CreateTasksFromReport(c.Request.Context(), req, builtin.CurrentUserID(c)); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// Done 完成已通过任务。
func (h *TaskHandle) Done(c *gin.Context) {
	req, err := binding.ParseForm[seodto.TaskDoneReq](c)
	if err != nil {
		view.FailParam(c, "seo.write")
		return
	}
	if err := h.svc.CompleteTask(c.Request.Context(), req.Project, req.TaskID); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}

// Verdict 通过或打回任务。
func (h *TaskHandle) Verdict(c *gin.Context) {
	req, err := binding.ParseForm[seodto.TaskVerdictReq](c)
	if err != nil {
		view.FailParam(c, "seo.write")
		return
	}
	if err := h.svc.DecideTask(c.Request.Context(), req, builtin.CurrentUserID(c)); err != nil {
		view.FailScene(c, "seo.write", err)
		return
	}
	view.Success(c)
}
