package seodto

// JobRow 是任务中心列表的一行。
type JobRow struct {
	ID            string
	ProjectID     string
	Goal          string
	SkillKey      string
	State         string
	Total         int64
	Succeeded     int64
	Running       int64
	Failed        int64
	CostAmount    string
	Currency      string
	WaitingReason string
	CreatedAt     string
	CanStart      bool
	CanPause      bool
	CanResume     bool
	CanCancel     bool
}

// BudgetView 是任务中心的预算摘要。
type BudgetView struct {
	Currency string
	Limit    string
	Reserved string
	Spent    string
}

// JobNodeRow 是任务详情里的一个角色节点。
type JobNodeRow struct {
	ID         string
	Key        string
	Role       string
	Title      string
	State      string
	Attempts   int
	Worker     string
	DependsOn  string
	Result     string
	Evidence   string
	Error      string
	StartedAt  string
	FinishedAt string
}

// JobEventRow 是任务事件游标的一行。
type JobEventRow struct {
	Seq       int64
	Kind      string
	Payload   string
	CreatedAt string
}

// ToolCallRow 是任务工具调用的展示行。
type ToolCallRow struct {
	Operation string
	Target    string
	Status    string
	Attempt   int
	Readback  string
	Error     string
	CreatedAt string
}

// ToolCallResult 是工具调用核对结果。
type ToolCallResult struct {
	Status   string
	Readback string
}

// ApprovalRow 是审核页的审批行。
type ApprovalRow struct {
	ID        string
	Operation string
	Target    string
	Status    string
	Note      string
	ExpiresAt string
	CreatedAt string
	CanDecide bool
}

// VerdictRow 是审核页的复核结论行。
type VerdictRow struct {
	JobID     string
	Decision  string
	Note      string
	Writer    uint64
	Reviewer  uint64
	CreatedAt string
}

// JobDetailResp 是任务详情页的数据。
type JobDetailResp struct {
	Job       JobRow
	Nodes     []JobNodeRow
	Events    []JobEventRow
	ToolCalls []ToolCallRow
	Approvals []ApprovalRow
	Verdicts  []VerdictRow
}

// JobDetailQuery 是任务详情页的工程与任务查询串。
type JobDetailQuery struct {
	Project string `form:"project" binding:"required,uuid"`
	JobID   string `form:"job_id" binding:"required,uuid"`
}
