package pagedto

import projectcontract "go_wp/internal/module/project/contract"

type RedirectProjectOptionResp struct {
	ID   string
	Name string
}

type RedirectItemResp struct {
	SiteID      string
	NextEnabled string
	SourcePath  string
	TargetPath  string
	StatusCode  int
	Effective   bool
	Enabled     bool
	External    bool

	MultiHop bool

	Loop bool

	FinalPath string

	OwnerKind string
	OwnerID   string

	OwnerTitle string
	UpdatedAt  string
}

type RedirectListResp struct {
	Sites          []projectcontract.SiteResp
	SelectedSiteID string
	DefaultSiteID  string
	ProjectID      string
	Projects       []RedirectProjectOptionResp
	Items          []RedirectItemResp
	Total          int
	EffectiveCount int
	MultiHopCount  int
	LoopCount      int
}
