package productdto

import (
	"time"
)

type PublishRecordRowResp struct {
	ProductID   string
	ProductName string
	ProductSlug string

	HasInstance bool

	Online bool

	Stale bool

	PublishedAt time.Time

	ArtifactVersion int64
	ArtifactHash    string

	Langs       []PublishRecordLangResp
	DetailSites []PublishRecordSiteResp
}

type PublishRecordSiteResp struct {
	ID   string
	Name string
	Code string
}

type PublishRecordLangResp struct {
	SiteID       string
	InstanceRole string
	Lang         string

	OnlinePath string

	Online bool

	Stale bool

	PublishedAt time.Time

	ArtifactVersion int64
	ArtifactHash    string
}
