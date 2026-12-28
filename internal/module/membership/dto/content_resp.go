package membershipdto

import (
	"time"

	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
)

type ContentSummary struct {
	ID, Title, TierName, ProductName string
	DelayDays, ValidDays             int
	Enabled                          bool
}

// ContentAudience 是保存和回显共用的阅读资格标识及其对应业务资料。
type ContentAudience struct {
	Audience, Name, SKUCode string
}

type ContentCatalog struct {
	ProjectID, SiteID string
	Projects          []projectcontract.ProjectResp
	Sites             []projectcontract.SiteResp
	Tiers, Products   []ContentAudience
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
