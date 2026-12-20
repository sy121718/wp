package projectdto

import (
	json "go_wp/pkg/jsonx"
	"time"
)

const (
	SiteStatusDraft    = "draft"
	SiteStatusActive   = "active"
	SiteStatusDisabled = "disabled"

	DomainPurposeAdmin      = "admin"
	DomainPurposeStorefront = "storefront"

	DomainVerifyPending  = "pending"
	DomainVerifyVerified = "verified"
	DomainVerifyDisabled = "disabled"

	CertStatusUnmanaged = "unmanaged"
	CertStatusPending   = "pending"
	CertStatusReady     = "ready"
	CertStatusError     = "error"
	CertStatusExternal  = "external"

	DomainApplyPending = "pending"
	DomainApplyApplied = "applied"
	DomainApplyRetry   = "retry"
	DomainApplyRevoked = "revoked"
)

// HostBinding 是 Host Registry 快照中的不可变站点解析条目。
type HostBinding struct {
	ProjectID        string
	SiteID           string
	PrimaryHost      string
	BaseURL          string
	SalesMode        string
	ConfigVersion    int64
	PublicationSpace string
}

// SiteResp 是站点对外/后台只读响应。
type SiteResp struct {
	ID            string           `json:"id"`
	ProjectID     string           `json:"projectId"`
	Code          string           `json:"code"`
	Name          string           `json:"name"`
	Status        string           `json:"status"`
	IsDefault     bool             `json:"isDefault"`
	Appearance    json.RawMessage  `json:"appearance"`
	Settings      json.RawMessage  `json:"settings"`
	DefaultLang   string           `json:"defaultLang"`
	EnabledLangs  []string         `json:"enabledLangs"`
	ConfigVersion int64            `json:"configVersion"`
	PrimaryDomain string           `json:"primaryDomain,omitempty"`
	Domains       []SiteDomainResp `json:"domains,omitempty"`
	CreatedAt     time.Time        `json:"createdAt"`
	UpdatedAt     time.Time        `json:"updatedAt"`
}

// SiteDomainResp 是站点域名只读响应（附带 domain_claims 实时状态）。
type SiteDomainResp struct {
	Domain        string     `json:"domain"`
	ProjectID     string     `json:"projectId"`
	SiteID        string     `json:"siteId"`
	IsPrimary     bool       `json:"isPrimary"`
	ClaimRevision int64      `json:"claimRevision"`
	VerifyStatus  string     `json:"verifyStatus"`
	CertStatus    string     `json:"certStatus"`
	CertExpiresAt *time.Time `json:"certExpiresAt,omitempty"`
	ApplyState    string     `json:"applyState"`
	LastError     string     `json:"lastError,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}
