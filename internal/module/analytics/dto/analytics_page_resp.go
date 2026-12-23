package analyticsdto

import (
	projectcontract "go_wp/internal/module/project/contract"
)

type SEOOverview struct {
	Sites           []projectcontract.SiteResp
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Paths           []PathCount
	HasPaths        bool
}
