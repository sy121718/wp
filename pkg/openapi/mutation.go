package openapi

// Mutation 是同一业务操作在预演和落地时的结果。预演返回经过校验的变更事实，落地后携带真实记录标识。
type Mutation struct {
	DryRun           bool   `json:"dryRun"`
	Summary          string `json:"summary"`
	WouldAffectCount int    `json:"wouldAffectCount"`
	DiffPreview      any    `json:"diffPreview,omitempty"`
	ID               string `json:"id,omitempty"`
}
