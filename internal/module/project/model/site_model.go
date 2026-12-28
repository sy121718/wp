package projectmodel

import (
	"context"
	"go_wp/pkg/database"
	json "go_wp/pkg/jsonx"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	tableNameSites        = "sites"
	tableNameSiteDomains  = "site_domains"
	tableNameDomainClaims = "domain_claims"
)

type SiteEntity struct {
	ID            string             `gorm:"column:id;primaryKey"`
	ProjectID     string             `gorm:"column:project_id;not null"`
	Code          string             `gorm:"column:code;not null"`
	Name          string             `gorm:"column:name;not null"`
	Status        string             `gorm:"column:status;not null"`
	IsDefault     bool               `gorm:"column:is_default;not null"`
	Appearance    json.RawMessage    `gorm:"column:appearance;not null"`
	Settings      json.RawMessage    `gorm:"column:settings;not null"`
	DefaultLang   string             `gorm:"column:default_lang;not null"`
	EnabledLangs  database.TextArray `gorm:"column:enabled_langs;not null"`
	ConfigVersion int64              `gorm:"column:config_version;not null"`
	CreatedAt     time.Time          `gorm:"column:create_time;not null"`
	UpdatedAt     time.Time          `gorm:"column:update_time;not null"`
}

func (SiteEntity) TableName() string { return tableNameSites }

type SiteDomainEntity struct {
	Domain        string    `gorm:"column:domain;primaryKey"`
	ProjectID     string    `gorm:"column:project_id;not null"`
	SiteID        string    `gorm:"column:site_id;not null"`
	Purpose       string    `gorm:"column:purpose;not null"`
	IsPrimary     bool      `gorm:"column:is_primary;not null"`
	ClaimRevision int64     `gorm:"column:claim_revision;not null"`
	CreatedAt     time.Time `gorm:"column:create_time;not null"`
	UpdatedAt     time.Time `gorm:"column:update_time;not null"`
}

func (SiteDomainEntity) TableName() string { return tableNameSiteDomains }

type DomainClaimEntity struct {
	Domain          string     `gorm:"column:domain;primaryKey"`
	Purpose         string     `gorm:"column:purpose;not null"`
	ProjectID       *string    `gorm:"column:project_id"`
	ClaimRevision   int64      `gorm:"column:claim_revision;not null"`
	VerifyStatus    string     `gorm:"column:verify_status;not null"`
	VerifyToken     string     `gorm:"column:verify_token;not null"`
	VerifiedAt      *time.Time `gorm:"column:verified_at"`
	CertStatus      string     `gorm:"column:cert_status;not null"`
	CertExpiresAt   *time.Time `gorm:"column:cert_expires_at"`
	ApplyState      string     `gorm:"column:apply_state;not null"`
	AppliedRevision int64      `gorm:"column:applied_revision;not null"`
	LastError       string     `gorm:"column:last_error;not null"`
	NextRetryAt     *time.Time `gorm:"column:next_retry_at"`
	RevokedAt       *time.Time `gorm:"column:revoked_at"`
	CreatedAt       time.Time  `gorm:"column:create_time;not null"`
	UpdatedAt       time.Time  `gorm:"column:update_time;not null"`
}

func (DomainClaimEntity) TableName() string { return tableNameDomainClaims }

type SiteModel struct {
	db *gorm.DB
}

func NewSiteModel(db *gorm.DB) *SiteModel {
	return &SiteModel{db: db}
}

func (m *SiteModel) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

func (m *SiteModel) CreateSiteTx(ctx context.Context, tx *gorm.DB, e *SiteEntity) error {
	return tx.WithContext(ctx).Create(e).Error
}

func (m *SiteModel) GetSiteByID(ctx context.Context, projectID, siteID string) (*SiteEntity, error) {
	var e SiteEntity
	err := database.DB(ctx, m.db).
		Where("project_id = ? AND id = ?", projectID, siteID).
		First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// LockSiteTx 将站点启用与主域变更串行化。
func (m *SiteModel) LockSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string) (*SiteEntity, error) {
	var site SiteEntity
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND id = ?", projectID, siteID).First(&site).Error; err != nil {
		return nil, err
	}
	return &site, nil
}

func (m *SiteModel) GetDefaultSite(ctx context.Context, projectID string) (*SiteEntity, error) {
	var e SiteEntity
	err := database.DB(ctx, m.db).
		Where("project_id = ? AND is_default = true", projectID).
		First(&e).Error
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (m *SiteModel) ListSitesByProject(ctx context.Context, projectID string) ([]SiteEntity, error) {
	var list []SiteEntity
	err := database.DB(ctx, m.db).
		Where("project_id = ?", projectID).
		Order("is_default DESC, create_time ASC").
		Find(&list).Error
	return list, err
}

func (m *SiteModel) ListActiveSitesByProject(ctx context.Context, projectID string) ([]SiteEntity, error) {
	var list []SiteEntity
	err := database.DB(ctx, m.db).
		Where("project_id = ? AND status = 'active'", projectID).
		Order("create_time ASC").
		Find(&list).Error
	return list, err
}

func (m *SiteModel) UpdateSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, expectedVersion int64, fields map[string]any) (int64, error) {
	q := tx.WithContext(ctx).Model(&SiteEntity{}).
		Where("project_id = ? AND id = ?", projectID, siteID)
	if expectedVersion > 0 {
		q = q.Where("config_version = ?", expectedVersion)
	}
	res := q.Updates(fields)
	return res.RowsAffected, res.Error
}

// ClearDefaultSiteTx 清除工程下现有默认站标记（在同一串行事务中配合 SetDefaultSiteTx 使用）。
func (m *SiteModel) ClearDefaultSiteTx(ctx context.Context, tx *gorm.DB, projectID string, now time.Time) error {
	return tx.WithContext(ctx).Model(&SiteEntity{}).
		Where("project_id = ? AND is_default = true", projectID).
		Updates(map[string]any{"is_default": false, "update_time": now}).Error
}

func (m *SiteModel) SetDefaultSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, now time.Time) (int64, error) {
	res := tx.WithContext(ctx).Model(&SiteEntity{}).
		Where("project_id = ? AND id = ?", projectID, siteID).
		Updates(map[string]any{"is_default": true, "update_time": now})
	return res.RowsAffected, res.Error
}

// DeleteDraftSiteTx 仅允许删除非默认的草稿站。
func (m *SiteModel) DeleteDraftSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string) (int64, error) {
	res := tx.WithContext(ctx).
		Where("project_id = ? AND id = ? AND status = 'draft' AND is_default = false", projectID, siteID).
		Delete(&SiteEntity{})
	return res.RowsAffected, res.Error
}

// LockProjectForSiteTx 串行化同工程的默认站切换与站点生命周期变更。
func (m *SiteModel) LockProjectForSiteTx(ctx context.Context, tx *gorm.DB, projectID string) error {
	var id string
	return tx.WithContext(ctx).Table(tableNameProjects).
		Select("id").
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", projectID).
		Scan(&id).Error
}

func (m *SiteModel) CreateDomainClaimTx(ctx context.Context, tx *gorm.DB, claim *DomainClaimEntity) error {
	return tx.WithContext(ctx).Create(claim).Error
}

func (m *SiteModel) CreateSiteDomainTx(ctx context.Context, tx *gorm.DB, d *SiteDomainEntity) error {
	return tx.WithContext(ctx).Create(d).Error
}

func (m *SiteModel) ClearPrimaryDomainTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, now time.Time) error {
	return tx.WithContext(ctx).Model(&SiteDomainEntity{}).
		Where("project_id = ? AND site_id = ? AND is_primary = true", projectID, siteID).
		Updates(map[string]any{"is_primary": false, "update_time": now}).Error
}

const siteDomainClaimJoin = "JOIN " + tableNameDomainClaims + " AS dc ON dc.domain = sd.domain AND dc.purpose = sd.purpose AND dc.project_id = sd.project_id AND dc.claim_revision = sd.claim_revision"

type SiteDomainClaim struct {
	ClaimRevision int64
	VerifyToken   string
	IsPrimary     bool
	VerifyStatus  string
	ApplyState    string
}

// LockSiteDomainClaimTx 同时锁住绑定和当前代次的归属，防止验权后、提升前归属状态变化。
func (m *SiteModel) LockSiteDomainClaimTx(ctx context.Context, tx *gorm.DB, projectID, siteID, domain string) (*SiteDomainClaim, error) {
	var row SiteDomainClaim
	err := tx.WithContext(ctx).Table(tableNameSiteDomains+" AS sd").Select("sd.is_primary, dc.claim_revision, dc.verify_token, dc.verify_status, dc.apply_state").Joins(siteDomainClaimJoin).
		Where("sd.project_id = ? AND sd.site_id = ? AND sd.domain = ?", projectID, siteID, domain).
		Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (m *SiteModel) SetPrimaryDomainTx(ctx context.Context, tx *gorm.DB, projectID, siteID, domain string, now time.Time) error {
	result := tx.WithContext(ctx).Model(&SiteDomainEntity{}).Where("project_id = ? AND site_id = ? AND domain = ?", projectID, siteID, domain).Updates(map[string]any{"is_primary": true, "update_time": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (m *SiteModel) ListSiteDomains(ctx context.Context, projectID, siteID string) ([]SiteDomainEntity, error) {
	var list []SiteDomainEntity
	q := database.DB(ctx, m.db).Where("project_id = ?", projectID)
	if siteID != "" {
		q = q.Where("site_id = ?", siteID)
	}
	err := q.Order("is_primary DESC, domain ASC").Find(&list).Error
	return list, err
}

func (m *SiteModel) ListSiteDomainsWithClaims(ctx context.Context, projectID, siteID string) ([]struct {
	SiteDomainEntity
	VerifyStatus  string     `gorm:"column:verify_status"`
	VerifyToken   string     `gorm:"column:verify_token"`
	CertStatus    string     `gorm:"column:cert_status"`
	CertExpiresAt *time.Time `gorm:"column:cert_expires_at"`
	ApplyState    string     `gorm:"column:apply_state"`
	LastError     string     `gorm:"column:last_error"`
}, error) {
	type row struct {
		SiteDomainEntity
		VerifyStatus  string     `gorm:"column:verify_status"`
		VerifyToken   string     `gorm:"column:verify_token"`
		CertStatus    string     `gorm:"column:cert_status"`
		CertExpiresAt *time.Time `gorm:"column:cert_expires_at"`
		ApplyState    string     `gorm:"column:apply_state"`
		LastError     string     `gorm:"column:last_error"`
	}
	var rows []row
	q := database.DB(ctx, m.db).
		Table(tableNameSiteDomains+" AS sd").
		Select("sd.*, dc.verify_status, dc.verify_token, dc.cert_status, dc.cert_expires_at, dc.apply_state, dc.last_error").
		Joins(siteDomainClaimJoin).
		Where("sd.project_id = ?", projectID)
	if siteID != "" {
		q = q.Where("sd.site_id = ?", siteID)
	}
	err := q.Order("sd.is_primary DESC, sd.domain ASC").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]struct {
		SiteDomainEntity
		VerifyStatus  string     `gorm:"column:verify_status"`
		VerifyToken   string     `gorm:"column:verify_token"`
		CertStatus    string     `gorm:"column:cert_status"`
		CertExpiresAt *time.Time `gorm:"column:cert_expires_at"`
		ApplyState    string     `gorm:"column:apply_state"`
		LastError     string     `gorm:"column:last_error"`
	}, len(rows))
	for i := range rows {
		out[i] = struct {
			SiteDomainEntity
			VerifyStatus  string     `gorm:"column:verify_status"`
			VerifyToken   string     `gorm:"column:verify_token"`
			CertStatus    string     `gorm:"column:cert_status"`
			CertExpiresAt *time.Time `gorm:"column:cert_expires_at"`
			ApplyState    string     `gorm:"column:apply_state"`
			LastError     string     `gorm:"column:last_error"`
		}(rows[i])
	}
	return out, nil
}

func (m *SiteModel) DeleteSiteDomainTx(ctx context.Context, tx *gorm.DB, projectID, siteID, domain string) (int64, error) {
	res := tx.WithContext(ctx).
		Where("project_id = ? AND site_id = ? AND domain = ?", projectID, siteID, domain).
		Delete(&SiteDomainEntity{})
	return res.RowsAffected, res.Error
}

func (m *SiteModel) DeleteDomainClaimTx(ctx context.Context, tx *gorm.DB, projectID, domain, purpose string) error {
	res := tx.WithContext(ctx).Where("domain = ? AND purpose = ? AND project_id = ?", domain, purpose, projectID).Delete(&DomainClaimEntity{})
	if res.Error == nil && res.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}

func (m *SiteModel) MarkDomainVerifiedTx(ctx context.Context, tx *gorm.DB, projectID, domain string, claimRevision int64, verifiedAt time.Time) (int64, error) {
	res := tx.WithContext(ctx).Model(&DomainClaimEntity{}).
		Where("domain = ? AND project_id = ? AND claim_revision = ? AND verify_status = ? AND apply_state <> ?", domain, projectID, claimRevision, "pending", "revoked").
		Updates(map[string]any{
			"verify_status":    "verified",
			"verified_at":      verifiedAt,
			"apply_state":      "applied",
			"applied_revision": claimRevision,
			"last_error":       "",
			"next_retry_at":    nil,
			"update_time":      verifiedAt,
		})
	return res.RowsAffected, res.Error
}

func (m *SiteModel) MarkDomainVerificationRetryTx(ctx context.Context, tx *gorm.DB, projectID, domain string, claimRevision int64, lastErr string, now time.Time) error {
	return tx.WithContext(ctx).Model(&DomainClaimEntity{}).
		Where("domain = ? AND project_id = ? AND claim_revision = ? AND verify_status = ? AND apply_state <> ?", domain, projectID, claimRevision, "pending", "revoked").
		Updates(map[string]any{
			"apply_state":      "retry",
			"applied_revision": claimRevision,
			"last_error":       lastErr,
			"update_time":      now,
		}).Error
}

// ListCertEligibleDomains 查询已验证且未撤销的域名（包含 admin 与 storefront 用途）。
func (m *SiteModel) ListCertEligibleDomains(ctx context.Context) ([]DomainClaimEntity, error) {
	var claims []DomainClaimEntity
	err := m.db.WithContext(ctx).
		Select("domain").
		Where("verify_status = ? AND apply_state <> ?", "verified", "revoked").
		Order("domain ASC").
		Find(&claims).Error
	return claims, err
}

// ListActiveDomainCertClaims 查询未撤销域名的证书同步所需字段。
func (m *SiteModel) ListActiveDomainCertClaims(ctx context.Context) ([]DomainClaimEntity, error) {
	var claims []DomainClaimEntity
	err := m.db.WithContext(ctx).
		Select("domain, purpose, claim_revision, verify_token, verify_status, cert_status, cert_expires_at, last_error, update_time").
		Where("revoked_at IS NULL").
		Find(&claims).Error
	return claims, err
}

// UpdateDomainCertStatus 只写扫描时读取的那一次绑定，不覆盖重绑、吊销或新验证结果。
func (m *SiteModel) UpdateDomainCertStatus(ctx context.Context, claim DomainClaimEntity, certStatus string, certExpiresAt *time.Time, lastError string, now time.Time) (bool, error) {
	res := m.db.WithContext(ctx).Model(&DomainClaimEntity{}).
		Where("domain = ? AND purpose = ? AND claim_revision = ? AND verify_token = ?", claim.Domain, claim.Purpose, claim.ClaimRevision, claim.VerifyToken).
		Where("update_time = ? AND revoked_at IS NULL AND apply_state <> ?", claim.UpdatedAt, "revoked").
		Updates(map[string]any{
			"cert_status": certStatus, "cert_expires_at": certExpiresAt,
			"last_error": lastError, "update_time": now,
		})
	return res.RowsAffected == 1, res.Error
}
