package seoservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	skillcontract "go_wp/internal/module/skill/contract"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
)

const (
	jobListLimit     = 50
	jobEventLimit    = 200
	jobToolCallLimit = 100
	jobApprovalLimit = 100
	jobVerdictLimit  = 50
	jobRunnerName    = "seo-job-runner"
	jobDefaultSkill  = "knowledge_search"
	jobSystemWriter  = uint64(0)
	jobActiveLimit   = 20
)

var (
	// numeric(18,6) 最大允许 12 位整数 + 6 位小数。
	jobAmountPattern   = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,6})?$`)
	jobCurrencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

type jobRun struct {
	token  string
	cancel context.CancelFunc
}

// TasksPage 返回任务列表、预算、报告任务与待审核数量。
func (s *Service) TasksPage(ctx context.Context, projectID string) (*seodto.TasksPageResp, error) {
	if err := validateOptionalProject(projectID); err != nil {
		return nil, err
	}
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := pickProjectOption(projectID, projects)
	resp := &seodto.TasksPageResp{
		Projects: projects, Selected: selected,
		Jobs: []seodto.JobRow{}, Budgets: []seodto.BudgetView{}, Tasks: []seodto.TaskRow{},
	}
	if selected == "" {
		return resp, nil
	}
	jobs, err := s.m.ListJobs(ctx, selected, jobListLimit)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(jobs))
	for i := range jobs {
		ids = append(ids, jobs[i].ID)
	}
	progress, err := s.m.JobProgress(ctx, selected, ids)
	if err != nil {
		return nil, err
	}
	for i := range jobs {
		resp.Jobs = append(resp.Jobs, jobRowOf(&jobs[i], progress[jobs[i].ID]))
	}
	resp.JobCounts = countJobs(resp.Jobs)
	budgets, err := s.m.ListBudgets(ctx, selected)
	if err != nil {
		return nil, err
	}
	for _, budget := range budgets {
		resp.Budgets = append(resp.Budgets, seodto.BudgetView{
			Currency: budget.Currency, Limit: trimAmount(budget.LimitAmount),
			Reserved: trimAmount(budget.ReservedAmount), Spent: trimAmount(budget.SpentAmount),
		})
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

// ReviewPage 返回待审批与最近复核结论，并保留报告任务审批队列。
func (s *Service) ReviewPage(ctx context.Context, projectID string) (*seodto.ReviewPageResp, error) {
	if err := validateOptionalProject(projectID); err != nil {
		return nil, err
	}
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := pickProjectOption(projectID, projects)
	resp := &seodto.ReviewPageResp{
		Projects: projects, Selected: selected,
		Approvals: []seodto.ApprovalRow{}, Verdicts: []seodto.VerdictRow{}, Tasks: []seodto.TaskRow{},
	}
	if selected == "" {
		return resp, nil
	}
	approvals, err := s.m.ListApprovals(ctx, selected, "pending", jobApprovalLimit)
	if err != nil {
		return nil, err
	}
	for i := range approvals {
		resp.Approvals = append(resp.Approvals, approvalRowOf(&approvals[i], s.now().UTC()))
	}
	verdicts, err := s.m.ListRecentVerdicts(ctx, selected, jobVerdictLimit)
	if err != nil {
		return nil, err
	}
	for i := range verdicts {
		resp.Verdicts = append(resp.Verdicts, verdictRowOf(&verdicts[i]))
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

// JobDetailPage 返回一条任务的节点、事件、工具调用、审批与复核结论。
func (s *Service) JobDetailPage(ctx context.Context, projectID, jobID string) (*seodto.JobDetailResp, error) {
	projectID = strings.TrimSpace(projectID)
	jobID = strings.TrimSpace(jobID)
	if !isValidUUID(projectID) || !isValidUUID(jobID) {
		return nil, seoenums.Err(seoenums.ErrJobInvalid)
	}
	job, err := s.m.JobByID(ctx, projectID, jobID)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, seoenums.Err(seoenums.ErrJobMissing)
	}
	progress, err := s.m.JobProgress(ctx, projectID, []string{job.ID})
	if err != nil {
		return nil, err
	}
	resp := &seodto.JobDetailResp{
		Job: jobRowOf(job, progress[job.ID]), Nodes: []seodto.JobNodeRow{},
		Events: []seodto.JobEventRow{}, ToolCalls: []seodto.ToolCallRow{},
		Approvals: []seodto.ApprovalRow{}, Verdicts: []seodto.VerdictRow{},
	}
	nodes, err := s.m.ListJobNodes(ctx, projectID, jobID)
	if err != nil {
		return nil, err
	}
	for i := range nodes {
		resp.Nodes = append(resp.Nodes, jobNodeRowOf(&nodes[i]))
	}
	events, err := s.m.ListJobEvents(ctx, projectID, jobID, jobEventLimit)
	if err != nil {
		return nil, err
	}
	for i := range events {
		resp.Events = append(resp.Events, seodto.JobEventRow{
			Seq: events[i].Seq, Kind: events[i].Kind,
			Payload:   truncateText(string(events[i].Payload), 500),
			CreatedAt: events[i].CreateTime.Format("2006-01-02 15:04:05"),
		})
	}
	calls, err := s.m.ListToolCalls(ctx, projectID, jobID, jobToolCallLimit)
	if err != nil {
		return nil, err
	}
	for i := range calls {
		resp.ToolCalls = append(resp.ToolCalls, toolCallRowOf(&calls[i]))
	}
	approvals, err := s.m.ListApprovals(ctx, projectID, "", jobApprovalLimit)
	if err != nil {
		return nil, err
	}
	for i := range approvals {
		if approvals[i].JobID != nil && *approvals[i].JobID == jobID {
			resp.Approvals = append(resp.Approvals, approvalRowOf(&approvals[i], s.now().UTC()))
		}
	}
	verdicts, err := s.m.ListVerdicts(ctx, projectID, jobID, jobVerdictLimit)
	if err != nil {
		return nil, err
	}
	for i := range verdicts {
		resp.Verdicts = append(resp.Verdicts, verdictRowOf(&verdicts[i]))
	}
	return resp, nil
}

// CreateJob 创建一个只读分析任务与角色链。
func (s *Service) CreateJob(ctx context.Context, req *seodto.JobCreateReq, actorID uint64) (string, error) {
	if req == nil {
		return "", seoenums.Err(seoenums.ErrJobInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	goal := strings.TrimSpace(req.Goal)
	skillKey := strings.TrimSpace(req.Skill)
	if skillKey == "" {
		skillKey = jobDefaultSkill
	}
	if !isValidUUID(projectID) || goal == "" {
		return "", seoenums.Err(seoenums.ErrJobInvalid)
	}
	active, err := s.m.CountActiveJobs(ctx, projectID)
	if err != nil {
		return "", err
	}
	if active >= jobActiveLimit {
		return "", seoenums.Err(seoenums.ErrJobQuota)
	}
	workerInput, _ := json.Marshal(map[string]any{"query": goal, "limit": 10})
	job := &seomodel.Job{
		Goal: goal, SkillKey: skillKey, State: "ready",
		CreatedBy: actorID, Currency: "USD",
	}
	nodes := []seomodel.JobNode{
		{NodeKey: "coordinator", Role: "coordinator", Title: "协调", Input: seomodel.RawJSON(`{}`)},
		{NodeKey: "planner", Role: "planner", Title: "规划", DependsOn: "coordinator"},
		{NodeKey: "worker", Role: "worker", Title: "执行", DependsOn: "planner", Input: workerInput},
		{NodeKey: "reviewer", Role: "reviewer", Title: "复核", DependsOn: "worker"},
	}
	if err := s.m.CreateJob(ctx, projectID, job, nodes); err != nil {
		return "", err
	}
	return job.ID, nil
}

// ControlJob 开始、暂停、恢复或取消任务。
func (s *Service) ControlJob(ctx context.Context, req *seodto.JobControlReq) error {
	if req == nil {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	jobID := strings.TrimSpace(req.JobID)
	action := strings.TrimSpace(req.Action)
	if !isValidUUID(projectID) || !isValidUUID(jobID) || action == "" {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	job, err := s.m.JobByID(ctx, projectID, jobID)
	if err != nil {
		return err
	}
	if job == nil {
		return seoenums.Err(seoenums.ErrJobMissing)
	}
	switch action {
	case "start":
		if job.State != "ready" && job.State != "running" {
			return seoenums.Err(seoenums.ErrJobState)
		}
		s.launchJob(projectID, jobID)
		return nil
	case "pause":
		_, err := s.m.TransitionJob(ctx, projectID, jobID, job.Version,
			[]string{"ready", "running"}, "paused", "paused")
		return err
	case "resume":
		if _, err := s.m.TransitionJob(ctx, projectID, jobID, job.Version,
			[]string{"paused"}, "ready", ""); err != nil {
			return err
		}
		s.launchJob(projectID, jobID)
		return nil
	case "cancel":
		if _, err := s.m.TransitionJob(ctx, projectID, jobID, job.Version,
			[]string{"ready", "running", "paused"}, "cancelled", "cancelled"); err != nil {
			return err
		}
		s.cancelJobRun(projectID, jobID)
		return s.m.CancelNodes(ctx, projectID, jobID)
	default:
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
}

// SaveBudget 保存工程币种预算上限。
func (s *Service) SaveBudget(ctx context.Context, req *seodto.JobBudgetReq) error {
	if req == nil {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	limit := strings.TrimSpace(req.Limit)
	if !isValidUUID(projectID) {
		return seoenums.Err(seoenums.ErrProjectBad)
	}
	if !jobCurrencyPattern.MatchString(currency) || !validJobAmount(limit, false) {
		return seoenums.Err(seoenums.ErrBudgetAmount)
	}
	return s.m.SaveBudget(ctx, projectID, currency, limit)
}

// ReserveBudget 预留额度；超出余额或未配置时拒绝。
func (s *Service) ReserveBudget(ctx context.Context, projectID, currency, amount string) (string, error) {
	projectID = strings.TrimSpace(projectID)
	currency = strings.ToUpper(strings.TrimSpace(currency))
	amount = strings.TrimSpace(amount)
	if !isValidUUID(projectID) {
		return "", seoenums.Err(seoenums.ErrProjectBad)
	}
	if !jobCurrencyPattern.MatchString(currency) || !validJobAmount(amount, true) {
		return "", seoenums.Err(seoenums.ErrBudgetAmount)
	}
	return s.m.ReserveBudget(ctx, projectID, currency, amount)
}

// SettleBudget 结算预留，实际费用不超过预留。
func (s *Service) SettleBudget(ctx context.Context, projectID, reservationID, actual string) error {
	projectID = strings.TrimSpace(projectID)
	reservationID = strings.TrimSpace(reservationID)
	actual = strings.TrimSpace(actual)
	if !isValidUUID(projectID) || !isValidUUID(reservationID) {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	if !validJobAmount(actual, false) {
		return seoenums.Err(seoenums.ErrBudgetAmount)
	}
	return s.m.SettleBudget(ctx, projectID, reservationID, actual)
}

// CreateWriteApproval 创建写动作审批；第一版只读任务不会创建。
func (s *Service) CreateWriteApproval(ctx context.Context, projectID, operation, target, params string, ttl time.Duration) (string, error) {
	projectID = strings.TrimSpace(projectID)
	operation = strings.TrimSpace(operation)
	params = strings.TrimSpace(params)
	if !isValidUUID(projectID) || operation == "" {
		return "", seoenums.Err(seoenums.ErrJobInvalid)
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	hash, err := hashJobParams(params)
	if err != nil {
		return "", seoenums.Err(seoenums.ErrJobInvalid)
	}
	if target = strings.TrimSpace(target); target == "" {
		target = approvalTarget(params)
	}
	approval := &seomodel.Approval{
		Operation: operation, Target: target, Params: seomodel.RawJSON(normalizedParams(params)),
		ParamsHash: hash, Status: "pending", ExpiresAt: s.now().UTC().Add(ttl),
	}
	if err := s.m.CreateApproval(ctx, projectID, approval); err != nil {
		return "", err
	}
	return approval.ID, nil
}

// DecideJobApproval 审核页批准或拒绝写动作审批。
func (s *Service) DecideJobApproval(ctx context.Context, req *seodto.JobApprovalDecisionReq, actorID uint64) error {
	if req == nil {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	projectID := strings.TrimSpace(req.Project)
	decision := strings.TrimSpace(req.Decision)
	note := strings.TrimSpace(req.Note)
	if !isValidUUID(projectID) || !isValidUUID(req.ApprovalID) ||
		(decision != "approved" && decision != "rejected") {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	if decision == "rejected" && note == "" {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return s.m.DecideApproval(ctx, projectID, strings.TrimSpace(req.ApprovalID), decision, note, actorID, s.now().UTC())
}

// CheckWriteApproval 校验操作、对象、参数哈希与有效期。
func (s *Service) CheckWriteApproval(ctx context.Context, projectID, operation, target, params, approvalID string) error {
	projectID = strings.TrimSpace(projectID)
	approvalID = strings.TrimSpace(approvalID)
	if !isValidUUID(projectID) {
		return seoenums.Err(seoenums.ErrProjectBad)
	}
	if approvalID == "" {
		return seoenums.Err(seoenums.ErrApprovalRequired)
	}
	if !isValidUUID(approvalID) {
		return seoenums.Err(seoenums.ErrApprovalMismatch)
	}
	hash, err := hashJobParams(params)
	if err != nil {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	if target = strings.TrimSpace(target); target == "" {
		target = approvalTarget(params)
	}
	approval, err := s.m.ApprovalByID(ctx, projectID, approvalID)
	if err != nil {
		return err
	}
	if approval == nil || approval.Status != "approved" {
		return seoenums.Err(seoenums.ErrApprovalMismatch)
	}
	if !s.now().UTC().Before(approval.ExpiresAt) {
		return seoenums.Err(seoenums.ErrApprovalExpired)
	}
	if approval.Operation != strings.TrimSpace(operation) ||
		approval.Target != target || approval.ParamsHash != hash {
		return seoenums.Err(seoenums.ErrApprovalMismatch)
	}
	return nil
}

// StartToolCall 记录一次工具调用开始。
func (s *Service) StartToolCall(ctx context.Context, projectID, jobID, nodeID, operation, target, params string) (string, error) {
	projectID = strings.TrimSpace(projectID)
	jobID = strings.TrimSpace(jobID)
	nodeID = strings.TrimSpace(nodeID)
	operation = strings.TrimSpace(operation)
	params = strings.TrimSpace(params)
	if !isValidUUID(projectID) || !isValidUUID(jobID) || !isValidUUID(nodeID) || operation == "" {
		return "", seoenums.Err(seoenums.ErrJobInvalid)
	}
	hash, err := hashJobParams(params)
	if err != nil {
		return "", seoenums.Err(seoenums.ErrJobInvalid)
	}
	call := &seomodel.ToolCall{
		JobID: jobID, NodeID: nodeID, Operation: operation, Target: strings.TrimSpace(target),
		Params: seomodel.RawJSON(normalizedParams(params)), ParamsHash: hash,
		Status: "started", Attempt: 1,
	}
	if err := s.m.CreateToolCall(ctx, projectID, call); err != nil {
		return "", err
	}
	return call.ID, nil
}

// FinishToolCall 记录工具调用终态。
func (s *Service) FinishToolCall(ctx context.Context, projectID, callID, status, readback, errText string) error {
	projectID = strings.TrimSpace(projectID)
	callID = strings.TrimSpace(callID)
	if !isValidUUID(projectID) || !isValidUUID(callID) {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return s.m.FinishToolCall(ctx, projectID, callID,
		strings.TrimSpace(status), []byte(readback), strings.TrimSpace(errText))
}

// ReconcileToolCall 读取调用结果；unknown 只要求核对，不重试。
func (s *Service) ReconcileToolCall(ctx context.Context, projectID, callID string) (*seodto.ToolCallResult, error) {
	projectID = strings.TrimSpace(projectID)
	callID = strings.TrimSpace(callID)
	if !isValidUUID(projectID) || !isValidUUID(callID) {
		return nil, seoenums.Err(seoenums.ErrJobInvalid)
	}
	call, err := s.m.ToolCallByID(ctx, projectID, callID)
	if err != nil {
		return nil, err
	}
	if call == nil {
		return nil, seoenums.Err(seoenums.ErrJobMissing)
	}
	status := call.Status
	if status == "unknown" {
		status = "requires_readback"
	}
	return &seodto.ToolCallResult{Status: status, Readback: string(call.Readback)}, nil
}

// RetryToolCall 拒绝结果未知的盲目重试。
func (s *Service) RetryToolCall(ctx context.Context, projectID, callID string) error {
	projectID = strings.TrimSpace(projectID)
	callID = strings.TrimSpace(callID)
	if !isValidUUID(projectID) || !isValidUUID(callID) {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return s.m.RetryToolCall(ctx, projectID, callID)
}

// RecordVerdict 写入复核结论；writer 不能给自己出 verdict。
func (s *Service) RecordVerdict(ctx context.Context, projectID, jobID string, writer, reviewer uint64, decision, note string) error {
	projectID = strings.TrimSpace(projectID)
	jobID = strings.TrimSpace(jobID)
	decision = strings.TrimSpace(decision)
	if !isValidUUID(projectID) || !isValidUUID(jobID) ||
		(decision != "pass" && decision != "revise" && decision != "reject") {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	if writer == reviewer {
		return seoenums.Err(seoenums.ErrWriterCannotAudit)
	}
	if decision != "pass" && strings.TrimSpace(note) == "" {
		return seoenums.Err(seoenums.ErrJobInvalid)
	}
	return s.m.CreateVerdict(ctx, projectID, &seomodel.ReviewVerdict{
		JobID: jobID, WriterActor: writer, ReviewerActor: reviewer,
		Decision: decision, Note: strings.TrimSpace(note), Findings: seomodel.RawJSON(`[]`),
	})
}

// ResumeRunningJobs 续跑运行中的任务；进程重启后由后台循环调用。
func (s *Service) ResumeRunningJobs(ctx context.Context) {
	if s == nil || s.projects == nil {
		return
	}
	list, err := s.projects.List(ctx)
	if err != nil {
		logger.Scene("seo.job").Error(err, "读取工程列表失败，跳过任务续跑")
		return
	}
	for _, project := range list {
		// 超时回收归后台任务，页面和轮询只读。额外一分钟留给运行超时后的结果落库。
		before := s.now().Add(-runStaleAfter)
		if err := s.m.FailStaleReportRuns(ctx, project.ID, before); err != nil {
			logger.Scene("seo.job").With("project", project.ID).Error(err, "回收超时报告失败")
		}
		if err := s.m.FailStaleCrawlRuns(ctx, project.ID, before); err != nil {
			logger.Scene("seo.job").With("project", project.ID).Error(err, "回收超时抓取失败")
		}
		jobs, err := s.m.ListJobs(ctx, project.ID, taskListLimit)
		if err != nil {
			logger.Scene("seo.job").With("project", project.ID).Error(err, "读取任务失败，跳过续跑")
			continue
		}
		for i := range jobs {
			if jobs[i].State == "running" {
				s.launchJob(project.ID, jobs[i].ID)
			}
		}
	}
}

func (s *Service) launchJob(projectID, jobID string) {
	baseCtx, ok := s.beginBackgroundTask()
	if !ok {
		return
	}
	key := projectID + "/" + jobID
	token := uuid.NewString()
	ctx, cancel := context.WithTimeout(baseCtx, 30*time.Minute)
	s.jobMu.Lock()
	if _, running := s.jobRuns[key]; running {
		s.jobMu.Unlock()
		cancel()
		s.bgWg.Done()
		return
	}
	s.jobRuns[key] = &jobRun{token: token, cancel: cancel}
	s.jobMu.Unlock()
	go func() {
		defer s.bgWg.Done()
		defer func() {
			if r := recover(); r != nil {
				logger.Scene("seo.job").With("job", jobID).With("panic", r).Error(nil, "SEO 任务执行 panic")
			}
			s.jobMu.Lock()
			if run := s.jobRuns[key]; run != nil && run.token == token {
				delete(s.jobRuns, key)
			}
			s.jobMu.Unlock()
			cancel()
		}()
		if err := s.runJob(ctx, projectID, jobID); err != nil && !errors.Is(err, context.Canceled) {
			logger.Scene("seo.job").With("job", jobID).Error(err, "任务执行失败")
		}
	}()
}

func (s *Service) cancelJobRun(projectID, jobID string) {
	key := projectID + "/" + jobID
	s.jobMu.Lock()
	run := s.jobRuns[key]
	delete(s.jobRuns, key)
	s.jobMu.Unlock()
	if run != nil {
		run.cancel()
	}
}

func (s *Service) runJob(ctx context.Context, projectID, jobID string) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		job, err := s.m.JobByID(ctx, projectID, jobID)
		if err != nil {
			return err
		}
		if job == nil || (job.State != "ready" && job.State != "running") {
			return nil
		}
		runner := s.runnerID
		if runner == "" {
			runner = jobRunnerName
		}
		node, err := s.m.ClaimNode(ctx, projectID, jobID, runner)
		if err != nil {
			if errors.Is(err, seoenums.Err(seoenums.ErrJobNoClaim)) {
				return nil
			}
			return err
		}
		result, evidence, runErr := s.executeJobNode(ctx, projectID, job, node)
		if runErr != nil {
			if errors.Is(runErr, context.Canceled) || ctx.Err() != nil {
				return ctx.Err()
			}
			errText := jobErrorText(runErr)
			if finishErr := s.m.FinishNode(ctx, projectID, jobID, node.ID, node.Version,
				"failed", result, evidence, errText); finishErr != nil {
				return finishErr
			}
			return runErr
		}
		if err := s.m.FinishNode(ctx, projectID, jobID, node.ID, node.Version,
			"succeeded", result, evidence, ""); err != nil {
			return err
		}
	}
}

func (s *Service) executeJobNode(ctx context.Context, projectID string, job *seomodel.Job, node *seomodel.JobNode) ([]byte, []byte, error) {
	switch node.Role {
	case "coordinator":
		evidence, _ := json.Marshal(map[string]any{"goal": job.Goal, "state": "accepted"})
		return []byte(`{"accepted":true}`), evidence, nil
	case "planner":
		evidence, _ := json.Marshal(map[string]any{
			"skill": job.SkillKey, "plan": []string{"coordinator", "planner", "worker", "reviewer"},
		})
		return []byte(`{"plan":["coordinator","planner","worker","reviewer"]}`), evidence, nil
	case "worker":
		return s.executeJobWorker(ctx, projectID, job, node)
	case "reviewer":
		return s.executeJobReviewer(ctx, projectID, job, node)
	default:
		return nil, nil, seoenums.Err(seoenums.ErrJobInvalid)
	}
}

func (s *Service) executeJobWorker(ctx context.Context, projectID string, job *seomodel.Job, node *seomodel.JobNode) ([]byte, []byte, error) {
	if s.skills == nil {
		return nil, nil, seoenums.Err(seoenums.ErrJobDependency)
	}
	params := map[string]any{"query": job.Goal, "limit": 10}
	rawParams, _ := json.Marshal(params)
	callID, err := s.StartToolCall(ctx, projectID, job.ID, node.ID, "skill.run", job.SkillKey, string(rawParams))
	if err != nil {
		return nil, nil, err
	}
	res, err := s.skills.RunForJob(ctx, skillcontract.RunRequest{
		ProjectID: projectID, SkillKey: job.SkillKey, Params: string(rawParams), ActorID: job.CreatedBy,
	})
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if ferr := s.FinishToolCall(cleanupCtx, projectID, callID, "failed", "", jobErrorText(err)); ferr != nil {
			logger.Scene("seo.job").With("job", job.ID).With("call", callID).Error(ferr, "技能调用失败后回写工具调用记录失败")
		}
		return nil, nil, err
	}
	if res == nil || len(res.Result) == 0 {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if ferr := s.FinishToolCall(cleanupCtx, projectID, callID, "failed", "", "empty_result"); ferr != nil {
			logger.Scene("seo.job").With("job", job.ID).With("call", callID).Error(ferr, "技能返回空结果后回写工具调用记录失败")
		}
		return nil, nil, seoenums.Err(seoenums.ErrJobDependency)
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if ferr := s.FinishToolCall(cleanupCtx, projectID, callID, "succeeded", string(res.Result), ""); ferr != nil {
		logger.Scene("seo.job").With("job", job.ID).With("call", callID).Error(ferr, "技能调用成功后回写工具调用记录失败")
	}
	evidence, _ := json.Marshal(map[string]any{
		"skill": job.SkillKey, "skillRunId": res.RunID, "status": res.Status,
	})
	return res.Result, evidence, nil
}

func (s *Service) executeJobReviewer(ctx context.Context, projectID string, job *seomodel.Job, _ *seomodel.JobNode) ([]byte, []byte, error) {
	worker, err := s.m.NodeByKey(ctx, projectID, job.ID, "worker")
	if err != nil {
		return nil, nil, err
	}
	reviewer := jobSystemWriter
	if job.CreatedBy == jobSystemWriter {
		reviewer = 1
	}
	evidence, _ := json.Marshal(map[string]any{"writer": job.CreatedBy, "reviewer": reviewer})
	var payload struct {
		Hits []any `json:"hits"`
	}
	if worker != nil && len(worker.Result) > 0 {
		_ = json.Unmarshal(worker.Result, &payload)
	}
	if worker == nil || worker.State != "succeeded" || len(payload.Hits) == 0 {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if verr := s.RecordVerdict(cleanupCtx, projectID, job.ID, job.CreatedBy, reviewer, "revise", "worker_missing_evidence"); verr != nil {
			logger.Scene("seo.job").With("job", job.ID).Error(verr, "审核退回时记录评审结论失败")
		}
		return nil, evidence, seoenums.Err(seoenums.ErrJobState)
	}
	if err := s.RecordVerdict(ctx, projectID, job.ID, job.CreatedBy, reviewer, "pass", ""); err != nil {
		return nil, evidence, err
	}
	return []byte(`{"verdict":"pass"}`), evidence, nil
}

func countJobs(rows []seodto.JobRow) (counts seodto.JobCounts) {
	for _, row := range rows {
		switch {
		case row.Running > 0:
			counts.Running++
		case row.Failed > 0:
			counts.Failed++
		case row.State == "succeeded" || row.State == "done":
			counts.Done++
		}
	}
	return counts
}

func jobRowOf(job *seomodel.Job, progress seomodel.JobNodeCounts) seodto.JobRow {
	row := seodto.JobRow{
		ID: job.ID, ProjectID: job.ProjectID, Goal: job.Goal, SkillKey: job.SkillKey, State: job.State,
		Total: progress.Total, Succeeded: progress.Succeeded, Running: progress.Running,
		Failed: progress.Failed, CostAmount: strconv.FormatFloat(job.CostAmount, 'f', 2, 64),
		Currency: job.Currency, WaitingReason: job.WaitingReason,
		CreatedAt: job.CreateTime.Format("2006-01-02 15:04"),
	}
	row.CanStart = job.State == "ready"
	row.CanPause = job.State == "ready" || job.State == "running"
	row.CanResume = job.State == "paused"
	row.CanCancel = job.State == "ready" || job.State == "running" || job.State == "paused"
	return row
}

func jobNodeRowOf(node *seomodel.JobNode) seodto.JobNodeRow {
	row := seodto.JobNodeRow{
		ID: node.ID, Key: node.NodeKey, Role: node.Role, Title: node.Title, State: node.State,
		Attempts: node.Attempts, Worker: node.Worker, DependsOn: node.DependsOn,
		Result: truncateText(string(node.Result), 1200), Evidence: truncateText(string(node.Evidence), 1200),
		Error: node.Error,
	}
	if node.StartedAt != nil {
		row.StartedAt = node.StartedAt.Format("2006-01-02 15:04:05")
	}
	if node.FinishedAt != nil {
		row.FinishedAt = node.FinishedAt.Format("2006-01-02 15:04:05")
	}
	return row
}

func toolCallRowOf(call *seomodel.ToolCall) seodto.ToolCallRow {
	return seodto.ToolCallRow{
		Operation: call.Operation, Target: call.Target, Status: call.Status,
		Attempt: call.Attempt, Readback: truncateText(string(call.Readback), 800),
		Error: call.Error, CreatedAt: call.CreateTime.Format("2006-01-02 15:04:05"),
	}
}

func approvalRowOf(approval *seomodel.Approval, now time.Time) seodto.ApprovalRow {
	return seodto.ApprovalRow{
		ID: approval.ID, Operation: approval.Operation, Target: approval.Target,
		Status: approval.Status, Note: approval.Note,
		ExpiresAt: approval.ExpiresAt.Format("2006-01-02 15:04:05"),
		CreatedAt: approval.CreateTime.Format("2006-01-02 15:04:05"),
		CanDecide: approval.Status == "pending" && now.Before(approval.ExpiresAt),
	}
}

func verdictRowOf(verdict *seomodel.ReviewVerdict) seodto.VerdictRow {
	return seodto.VerdictRow{
		JobID: verdict.JobID, Decision: verdict.Decision, Note: verdict.Note,
		Writer: verdict.WriterActor, Reviewer: verdict.ReviewerActor,
		CreatedAt: verdict.CreateTime.Format("2006-01-02 15:04:05"),
	}
}

func hashJobParams(raw string) (string, error) {
	normalized := normalizedParams(raw)
	var value any
	if err := json.Unmarshal(normalized, &value); err != nil {
		return "", err
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

func normalizedParams(raw string) []byte {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []byte(`{}`)
	}
	return []byte(raw)
}

func approvalTarget(raw string) string {
	var obj map[string]any
	if err := json.Unmarshal(normalizedParams(raw), &obj); err != nil {
		return ""
	}
	for _, key := range []string{"target", "url", "site", "domain"} {
		if value, ok := obj[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func validJobAmount(value string, positive bool) bool {
	if !jobAmountPattern.MatchString(value) {
		return false
	}
	rat, ok := new(big.Rat).SetString(value)
	if !ok {
		return false
	}
	return !positive || rat.Sign() > 0
}

func trimAmount(value string) string {
	value = strings.TrimRight(strings.TrimRight(value, "0"), ".")
	if value == "" || value == "-" {
		return "0"
	}
	return value
}

func truncateText(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

func jobErrorText(err error) string {
	if fact, ok := facing.FactOf(err); ok {
		return fact.Key
	}
	return "job_failed"
}
