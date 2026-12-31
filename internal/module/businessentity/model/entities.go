package businessentitymodel

import "time"

type Audit struct {
	CreateBy   int64
	UpdateBy   int64
	Reason     string
	CreateTime time.Time
	UpdateTime time.Time
}
type Subject struct {
	ID                 string `gorm:"primaryKey"`
	Code, Name, Status string
	AuthRevision       int64
	Audit
}

func (Subject) TableName() string { return "business_entities" }

type Member struct {
	SubjectID string `gorm:"primaryKey"`
	AdminID   uint64 `gorm:"primaryKey"`
	Status    string
	Audit
}

func (Member) TableName() string { return "business_entity_members" }

type Project struct {
	ProjectID string `gorm:"primaryKey"`
	SubjectID string
	Audit
}

func (Project) TableName() string { return "business_entity_projects" }

type ResourceGrant struct {
	SubjectID    string `gorm:"primaryKey"`
	AdminID      uint64 `gorm:"primaryKey"`
	ResourceKind string `gorm:"primaryKey"`
	ResourceKey  string `gorm:"primaryKey"`
	Capability   string `gorm:"primaryKey"`
	Status       string
	Revision     int64
	Audit
}

func (ResourceGrant) TableName() string { return "business_entity_resource_grants" }

type SiteGrant struct {
	SubjectID  string `gorm:"primaryKey"`
	AdminID    uint64 `gorm:"primaryKey"`
	ProjectID  string
	SiteID     string `gorm:"primaryKey"`
	Capability string `gorm:"primaryKey"`
	Status     string
	Revision   int64
	Audit
}

func (SiteGrant) TableName() string { return "business_entity_site_grants" }
