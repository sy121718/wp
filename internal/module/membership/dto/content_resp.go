package membershipdto

import (
	"time"

	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
)

type ContentSummary struct {
	ID, Title, TierName, ProductName string
	DelayDays, ValidDays             int
	Enabled                          bool
}

type ContentCatalog struct {
	ProjectID, SiteID string
	Projects          []projectcontract.ProjectResp
	Sites             []projectcontract.SiteResp
	Tiers             []*TierResp
	Products          []*productcontract.ProductBasic
	Current           ContentSaveReq
	Contents          []ContentSummary
	Pagination        pagination.Page
}

type LibraryEntry struct {
	ID, Title, Body    string
	CanRead            bool
	OpensAt, ExpiresAt *time.Time
}

type Library struct {
	Entries    []LibraryEntry
	Pagination pagination.Page
}
