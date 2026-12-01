package analyticsdto

import (
	projectcontract "go_wp/internal/module/project/contract"
)

type SEOPageResp struct {
	Projects        []projectcontract.ProjectResp
	SelectedProject string
	Paths           []PathCount
	HasPaths        bool
}
