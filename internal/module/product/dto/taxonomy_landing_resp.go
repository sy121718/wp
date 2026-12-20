package productdto

import "time"

// TaxonomyTemplateResp 描述可选的落地页内容模板。
type TaxonomyTemplateResp struct {
	ID           string
	Name         string
	DraftVersion int
	UpdatedAt    time.Time
}

// TaxonomyLandingResp 为分类/品牌/标签提供统一的落地页模板与可视化画布事实。
type TaxonomyLandingResp struct {
	Available         bool
	EntityType        string
	EntityID          string
	Kind              string
	ArchivePath       string
	InstanceID        string
	TemplateID        string
	Templates         []TaxonomyTemplateResp
	DefaultTemplateID string
	HasCustomLanding  bool
	Published         bool
	PublicURL         string
	PreviewURL        string
	WorkbenchURL      string
	ApplyURL          string
	PublishURL        string
	VisualURL         string
	ResetURL          string
	SelectedSiteID    string
}

// TaxonomyVisualResp 是进入可视化画布后的直达链接视图。
type TaxonomyVisualResp struct {
	WorkbenchURL string
}
