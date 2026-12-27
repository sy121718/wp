package funnelmodel

import (
	"context"
	"errors"
	"go_wp/pkg/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type Campaign struct {
	ID, ProjectID, SiteID, Name string
	Enabled                     bool
	Version                     int
	CreateTime, UpdateTime      time.Time
}

func (Campaign) TableName() string { return "funnel_campaigns" }

type Version struct {
	ID, ProjectID, CampaignID, Name, MainVariantID, MainName string
	BumpVariantID, PostVariantID                             *string
	BumpName, PostName                                       string
	Version                                                  int
	CreateTime                                               time.Time
}

func (Version) TableName() string { return "funnel_versions" }

type Run struct {
	PaymentInstructions                            string
	PostPaymentInstructions                        *string
	Currency                                       string
	MainPaid, MainRefunded, PostPaid, PostRefunded bool
	MainNet, PostNet                               int64
	FactsAt                                        *time.Time
	ID, ProjectID, SiteID, CampaignID, VersionID   string
	UserID                                         uint64
	State                                          string
	BumpAccepted                                   bool
	OrderID                                        *uint64
	OrderNo                                        string
	PostOrderID                                    *uint64
	PostOrderNo, OrderRequest, CheckoutQuote       string
	PostRequest, PostQuote                         *string
	ExpiresAt                                      time.Time
	PostExpiresAt                                  *time.Time
	CreateTime, UpdateTime                         time.Time
}

func (Run) TableName() string { return "funnel_runs" }

type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }
func (m *Model) CampaignTx(tx *gorm.DB, project, id string) (*Campaign, error) {
	var row Campaign
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND id = ?", project, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) CreateCampaignTx(tx *gorm.DB, row *Campaign) error { return tx.Create(row).Error }
func (m *Model) ReplaceCampaignTx(tx *gorm.DB, row *Campaign) error {
	return tx.Model(&Campaign{}).Where("project_id = ? AND id = ?", row.ProjectID, row.ID).Select("name", "enabled", "version", "update_time").Updates(row).Error
}
func (m *Model) CreateVersionTx(tx *gorm.DB, row *Version) error { return tx.Create(row).Error }
func (m *Model) VersionTx(tx *gorm.DB, project, campaign string, n int) (*Version, error) {
	var row Version
	err := tx.Where("project_id = ? AND campaign_id = ? AND version = ?", project, campaign, n).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) RunVersionTx(tx *gorm.DB, project, id string) (*Version, error) {
	var row Version
	err := tx.Where("project_id = ? AND id = ?", project, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) CreateRunTx(tx *gorm.DB, row *Run) error { return tx.Create(row).Error }
func (m *Model) RunTx(tx *gorm.DB, project, id string) (*Run, error) {
	var row Run
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("project_id = ? AND id = ?", project, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}
func (m *Model) ReplaceRunTx(tx *gorm.DB, row *Run) error {
	return tx.Model(&Run{}).Where("project_id = ? AND id = ?", row.ProjectID, row.ID).Select("state", "order_id", "order_no", "post_order_id", "post_order_no", "post_request", "post_quote", "payment_instructions", "post_payment_instructions", "post_expires_at", "update_time").Updates(row).Error
}
func (m *Model) Campaigns(ctx context.Context, project, site string) ([]Campaign, error) {
	var rows []Campaign
	q := database.DB(ctx, m.db).Where("project_id = ?", project)
	if site != "" {
		q = q.Where("site_id = ?", site)
	}
	err := q.Order("create_time DESC,id").Limit(200).Find(&rows).Error
	return rows, err
}
func (m *Model) Runs(ctx context.Context, project, site string, user uint64) ([]Run, error) {
	var rows []Run
	q := database.DB(ctx, m.db).Where("project_id = ?", project)
	if site != "" {
		q = q.Where("site_id = ?", site)
	}
	if user > 0 {
		q = q.Where("user_id = ?", user)
	}
	err := q.Order("create_time DESC,id").Limit(200).Find(&rows).Error
	return rows, err
}

// Statistics按完整工程/站点/不可变版本聚合，不以当前页200条代替总体。
type Statistics struct {
	Currency                                                                                                    string
	SiteID, VersionID, Name                                                                                     string
	Version                                                                                                     int
	Quoted, Orders, MainPaid, BumpOrders, BumpPaid, PostOrders, PostPaid, MainRefunded, PostRefunded, Unchecked int64
	MainNet, PostNet                                                                                            int64
	FactsAt                                                                                                     *time.Time
}

func (m *Model) Statistics(ctx context.Context, project, site string) ([]Statistics, error) {
	rows := []Statistics{}
	q := database.DB(ctx, m.db).Table("funnel_runs AS r").Joins("JOIN funnel_versions AS v ON v.id = r.version_id AND v.project_id = r.project_id").Where("r.project_id = ?", project)
	if site != "" {
		q = q.Where("r.site_id = ?", site)
	}
	err := q.Select("r.site_id,r.version_id,v.name,v.version,r.currency,COUNT(*) AS quoted,COUNT(r.order_id) AS orders,COUNT(*) FILTER (WHERE r.main_paid AND NOT r.main_refunded) AS main_paid,COUNT(*) FILTER (WHERE r.bump_accepted AND r.order_id IS NOT NULL) AS bump_orders,COUNT(*) FILTER (WHERE r.bump_accepted AND r.main_paid AND NOT r.main_refunded) AS bump_paid,COUNT(r.post_order_id) AS post_orders,COUNT(*) FILTER (WHERE r.post_paid AND NOT r.post_refunded) AS post_paid,COUNT(*) FILTER (WHERE r.main_refunded) AS main_refunded,COUNT(*) FILTER (WHERE r.post_refunded) AS post_refunded,COUNT(*) FILTER (WHERE r.order_id IS NOT NULL AND (r.facts_at IS NULL OR r.facts_at < r.update_time)) AS unchecked,COALESCE(SUM(r.main_net),0) AS main_net,COALESCE(SUM(r.post_net),0) AS post_net,MIN(r.facts_at) AS facts_at").Group("r.site_id,r.version_id,v.name,v.version,r.currency").Order("v.name,v.version DESC").Scan(&rows).Error
	return rows, err
}
func (m *Model) ReconcileCandidates(ctx context.Context, project string, before time.Time) ([]Run, error) {
	var rows []Run
	err := database.DB(ctx, m.db).Where("project_id = ? AND order_id IS NOT NULL AND (facts_at IS NULL OR facts_at < ?)", project, before).Order("facts_at ASC NULLS FIRST,id").Limit(100).Find(&rows).Error
	return rows, err
}
func (m *Model) ReplaceFactsTx(tx *gorm.DB, row *Run) error {
	return tx.Model(&Run{}).Where("project_id = ? AND id = ?", row.ProjectID, row.ID).Select("state", "main_paid", "main_refunded", "post_paid", "post_refunded", "main_net", "post_net", "facts_at").Updates(row).Error
}
func (m *Model) CurrentVersions(ctx context.Context, project, site string) ([]Version, error) {
	var rows []Version
	q := database.DB(ctx, m.db).Table("funnel_versions AS v").Joins("JOIN funnel_campaigns AS c ON c.id = v.campaign_id AND c.project_id = v.project_id AND c.version = v.version").Where("v.project_id = ?", project)
	if site != "" {
		q = q.Where("c.site_id = ?", site)
	}
	err := q.Select("v.*").Order("c.create_time DESC,c.id").Limit(200).Scan(&rows).Error
	return rows, err
}
