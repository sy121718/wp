package seodto

// TaskRow 是任务列表与审核队列的一行。
type TaskRow struct {
	ID           int64
	Title        string
	Status       string
	Severity     string
	FindingCode  string
	ReportID     string
	SourceRunID  int64
	Query        string
	URL          string
	Evidence     string
	ApprovalNote string
	CreatedAt    string
	ApprovedAt   string
	CanApprove   bool
	CanComplete  bool
}

// JobCounts 统计当前列表中的工作流，每个任务至多计入一项。
type JobCounts struct {
	Running int
	Failed  int
	Done    int
}

// TasksPageResp 是任务列表页的数据。
type TasksPageResp struct {
	Projects  []ProjectOption
	Selected  string
	Jobs      []JobRow
	JobCounts JobCounts
	Budgets   []BudgetView
	Tasks     []TaskRow
	Pending   int
}

// ReviewPageResp 是待审批队列的数据。
type ReviewPageResp struct {
	Projects  []ProjectOption
	Selected  string
	Approvals []ApprovalRow
	Verdicts  []VerdictRow
	Tasks     []TaskRow
}
