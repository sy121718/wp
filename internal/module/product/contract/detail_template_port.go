package productcontract

import "time"

type DetailTemplateCandidateView struct {
	ID           string
	Name         string
	DraftVersion int64
	UpdatedAt    time.Time
}

type BoundTemplateView struct {
	RequiresSite bool
	Exists       bool

	TemplateID string

	Status string

	URLPath                 string
	InstanceID              string
	SiteID                  string
	RenderMode              string
	SourceTemplateVersionID string
}

type DetailTemplatePanelFacts struct {
	Available                bool
	Bound                    BoundTemplateView
	CurrentTemplateVersionID string
	AffectedTemplateCount    int64
	HasAffectedTemplateCount bool
	Snapshots                []DetailTemplateSnapshotFacts
}

type DetailTemplateSnapshotFacts struct {
	ID        string
	CreatedAt string
}
