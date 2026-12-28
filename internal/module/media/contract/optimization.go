package mediacontract

import "time"

type OptimizationAttachment struct {
	ID    uint64
	Name  string
	Bytes int64
}
type OptimizationProject struct{ ID, Name string }
type OptimizationBoard struct {
	Projects    []OptimizationProject
	Attachments []OptimizationAttachment
	Jobs        []OptimizationJobInfo
	Report      *OptimizationReport
}
type OptimizationJobInfo struct {
	ProjectName            string
	ID, State, VariantType string
	Version                int
	CreateTime             time.Time
}
type OptimizationReport struct {
	Job                                    OptimizationJobInfo
	Items                                  []OptimizationItemInfo
	Total, Ready, Failed, Pending, Stale   int
	SourceBytes, OutputBytes, SavedBytes   int64
	Active, CanPause, CanResume, CanCancel bool
}
type OptimizationItemInfo struct {
	ID, State, FailureKind, OutputKey, Name              string
	AttachmentID                                         uint64
	SourceWidth, SourceHeight, OutputWidth, OutputHeight int
	SourceBytes, OutputBytes, SavedBytes                 int64
	Reused                                               bool
}

type OptimizationClaim struct {
	ScopeProjectID                                         string
	ID, JobID, Token, VariantType, SourceKey, SourceDigest string
	AttachmentID                                           uint64
	Version, SourceGeneration, SourceWidth, SourceHeight   int
	SourceBytes                                            int64
}
type OptimizationResult struct {
	Key, Mime     string
	Width, Height int
	Bytes         int64
	Reused        bool
}
