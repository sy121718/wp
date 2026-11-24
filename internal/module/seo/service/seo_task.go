package seoservice

import (
	"context"
	"fmt"
	"strings"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	json "go_wp/pkg/jsonx"
)

const taskListLimit = 200

// TasksPage 返回任务列表与待审核数量。
func (s *Service) TasksPage(ctx context.Context, projectID string) (*seodto.TasksPageResp, error) {
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := strings.TrimSpace(projectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	resp := &seodto.TasksPageResp{Projects: projects, Selected: selected, Tasks: []seodto.TaskRow{}}
	if selected == "" {
		return resp, nil
	}
	rows, err := s.m.ListTasks(ctx, selected, nil, taskListLimit)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		row := taskRowOf(&rows[i])
		if row.Status == "pending_approval" {
			resp.Pending++
		}
		resp.Tasks = append(resp.Tasks, row)
	}
	return resp, nil
}

// ReviewPage 返回当前工程的待审批任务。
func (s *Service) ReviewPage(ctx context.Context, projectID string) (*seodto.ReviewPageResp, error) {
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := strings.TrimSpace(projectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	resp := &seodto.ReviewPageResp{Projects: projects, Selected: selected, Tasks: []seodto.TaskRow{}}
	if selected == "" {
		return resp, nil
	}
	rows, err := s.m.ListTasks(ctx, selected, []string{"pending_approval"}, taskListLimit)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		resp.Tasks = append(resp.Tasks, taskRowOf(&rows[i]))
	}
	return resp, nil
}

// CreateTasksFromReport 把报告 findings 转成待审批任务；重复调用幂等。
func (s *Service) CreateTasksFromReport(ctx context.Context, req *seodto.ReportTaskCreateReq, actorID uint64) (int64, error) {
	if req == nil {
		return 0, seoenums.Err(seoenums.ErrTaskInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	if projectID == "" || req.RunID <= 0 {
		return 0, seoenums.Err(seoenums.ErrTaskInvalid)
	}
	run, err := s.m.ReportRunByID(ctx, projectID, req.RunID)
	if err != nil {
		return 0, err
	}
	if run == nil {
		return 0, seoenums.Err(seoenums.ErrReportMissing)
	}
	if run.Status != "completed" && run.Status != "partial" {
		return 0, seoenums.Err(seoenums.ErrTaskState)
	}
	var findings []seodto.ReportFinding
	if len(run.Findings) > 0 {
		if err := json.Unmarshal(run.Findings, &findings); err != nil {
			return 0, err
		}
	}
	if len(findings) == 0 {
		return 0, seoenums.Err(seoenums.ErrTaskEmpty)
	}
	if len(findings) > 100 {
		findings = findings[:100]
	}
	tasks := make([]seomodel.Task, 0, len(findings))
	for i := range findings {
		finding := findings[i]
		severity := finding.Severity
		if severity == "" {
			severity = "low"
		}
		tasks = append(tasks, seomodel.Task{
			Title:          taskTitleOf(run.ReportID, finding),
			TaskType:       "report_finding",
			Status:         "pending_approval",
			Priority:       taskPriorityOf(severity),
			SourceType:     "report_run",
			SourceID:       run.ID,
			SourceReportID: run.ReportID,
			SourceKey:      fmt.Sprintf("report:%d:%d", run.ID, i),
			FindingCode:    finding.Code,
			Severity:       severity,
			Query:          finding.Query,
			URL:            finding.URL,
			Evidence:       finding.Evidence,
			CreatedBy:      actorID,
		})
	}
	return s.m.CreateTasks(ctx, projectID, tasks)
}

// DecideTask 记录审批结论并更新任务状态。
func (s *Service) DecideTask(ctx context.Context, req *seodto.TaskVerdictReq, actorID uint64) error {
	if req == nil {
		return seoenums.Err(seoenums.ErrTaskInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	decision := strings.TrimSpace(req.Decision)
	note := strings.TrimSpace(req.Note)
	if projectID == "" || req.TaskID <= 0 || (decision != "approved" && decision != "rejected") {
		return seoenums.Err(seoenums.ErrTaskInvalid)
	}
	if decision == "rejected" && note == "" {
		return seoenums.Err(seoenums.ErrTaskInvalid)
	}
	return s.m.DecideTask(ctx, projectID, req.TaskID, decision, note, actorID, s.now().UTC())
}

// CompleteTask 把已通过任务标记完成。
func (s *Service) CompleteTask(ctx context.Context, projectID string, taskID int64) error {
	if strings.TrimSpace(projectID) == "" || taskID <= 0 {
		return seoenums.Err(seoenums.ErrTaskInvalid)
	}
	return s.m.CompleteTask(ctx, strings.TrimSpace(projectID), taskID)
}

func (s *Service) reportTaskCount(ctx context.Context, projectID string, runID int64) int64 {
	count, err := s.m.CountTasksForSource(ctx, projectID, runID)
	if err != nil {
		return 0
	}
	return count
}

func taskRowOf(task *seomodel.Task) seodto.TaskRow {
	row := seodto.TaskRow{
		ID: task.ID, Title: task.Title, Status: task.Status, Severity: task.Severity,
		FindingCode: task.FindingCode, ReportID: task.SourceReportID, SourceRunID: task.SourceID,
		Query: task.Query, URL: task.URL, Evidence: task.Evidence, ApprovalNote: task.ApprovalNote,
		CreatedAt:   task.CreateTime.Format("2006-01-02 15:04"),
		CanApprove:  task.Status == "pending_approval",
		CanComplete: task.Status == "approved",
	}
	if task.ApprovedAt != nil {
		row.ApprovedAt = task.ApprovedAt.Format("2006-01-02 15:04")
	}
	return row
}

func taskTitleOf(reportID string, finding seodto.ReportFinding) string {
	parts := []string{reportID}
	if finding.Code != "" {
		parts = append(parts, finding.Code)
	}
	if finding.Query != "" {
		parts = append(parts, finding.Query)
	}
	if finding.URL != "" {
		parts = append(parts, finding.URL)
	}
	return truncateTaskTitle(strings.Join(parts, " · "))
}

func truncateTaskTitle(value string) string {
	runes := []rune(value)
	if len(runes) <= 500 {
		return value
	}
	return string(runes[:500])
}

func taskPriorityOf(severity string) int {
	switch severity {
	case "high":
		return 90
	case "medium":
		return 60
	default:
		return 30
	}
}
