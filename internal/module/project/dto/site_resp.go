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

// ActiveSiteName 只用于从已验证站点快照发现候选，不能代替工程内的授权查询。
type ActiveSiteName struct{ ProjectID, ID, Name string }

// HostBinding 是 Host Registry 快照中的不可变站点解析条目。
type HostBinding struct {
	SiteName         string `json:"-"`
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
	CanActivate    bool `json:"-"`
	CanDisable     bool `json:"-"`
	CanSetDefault  bool `json:"-"`
	CanDeleteDraft bool `json:"-"`

	ID            string           `json:"id"`
	ProjectID     string           `json:"projectId"`
	Code          string           `json:"code"`
	Name          string           `json:"name"`
	SiteDesc      string           `json:"siteDesc,omitempty"`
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
	CanVerify     bool       `json:"-"`
	Domain        string     `json:"domain"`
	ProjectID     string     `json:"projectId"`
	SiteID        string     `json:"siteId"`
	IsPrimary     bool       `json:"isPrimary"`
	ClaimRevision int64      `json:"claimRevision"`
	VerifyStatus  string     `json:"verifyStatus"`
	VerifyToken   string     `json:"verifyToken,omitempty"`
	CertStatus    string     `json:"certStatus"`
	CertExpiresAt *time.Time `json:"certExpiresAt,omitempty"`
	ApplyState    string     `json:"applyState"`
	LastError     string     `json:"lastError,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

// SiteDomainCheckResp 是「检测解析与指向」的实时诊断结果。
type SiteDomainCheckResp struct {
	Domain        string     `json:"domain"`
	CNAME         string     `json:"cname,omitempty"`
	ResolvedIPs   []string   `json:"resolvedIps,omitempty"`
	ServerIPs     []string   `json:"serverIps,omitempty"`
	MatchedServer bool       `json:"matchedServer"`
	IsLoopback    bool       `json:"isLoopback"`
	TXTHost       string     `json:"txtHost"`
	TXTRecords    []string   `json:"txtRecords,omitempty"`
	TXTMatched    bool       `json:"txtMatched"`
	VerifyStatus  string     `json:"verifyStatus"`
	CertStatus    string     `json:"certStatus"`
	CertExpiresAt *time.Time `json:"certExpiresAt,omitempty"`
	LookupErr     string     `json:"lookupErr,omitempty"`
	TXTErr        string     `json:"txtErr,omitempty"`
	CheckedAt     time.Time  `json:"checkedAt"`
}
