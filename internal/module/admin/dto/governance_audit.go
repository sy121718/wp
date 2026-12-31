package admindto

// GovernanceAudit 是主体治理的单目标变更事实，摘要超预算时整笔拒绝。
type GovernanceAudit struct {
	SubjectID      string
	TargetKind     string
	TargetKey      string
	Action         string
	Capability     string
	BeforeRevision int64
	AfterRevision  int64
	Reason         string
}
