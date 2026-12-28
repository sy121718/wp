package presentationmodel

import (
	"context"
	"database/sql"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
)

// FormSubmissionSource 取自激活产物的稳定归属；同一网址移交给另一页面时不能继承旧收件。
type FormSubmissionSource struct {
	ProjectID  string `gorm:"column:project_id"`
	SourceType string `gorm:"column:source_type"`
	SourceID   string `gorm:"column:source_id"`
	Locale     string `gorm:"column:locale"`
}

// FormSubmissionEntity 站点表单提交（core.form 的统一收件记录）。
// payload 是服务端按表单声明做键白名单与长度校验后的字段名→值对象，原样入库。
type FormSubmissionEntity struct {
	ID                   int64 `gorm:"column:id;primaryKey"`
	FormSubmissionSource `gorm:"embedded"`
	SourceSiteID         *string         `gorm:"column:source_site_id"`
	SourceDomain         string          `gorm:"column:source_domain"`
	PagePath             string          `gorm:"column:page_path"`
	FormNodeID           string          `gorm:"column:form_node_id"`
	Payload              json.RawMessage `gorm:"column:payload;type:jsonb"`
	VisitorIPHash        string          `gorm:"column:visitor_ip_hash"`
	CreateTime           time.Time       `gorm:"column:create_time"`
	Status               string          `gorm:"column:status;default:unread"`
	IsSpam               bool            `gorm:"column:is_spam"`
	ReadAt               *time.Time      `gorm:"column:read_at"`
}

func (FormSubmissionEntity) TableName() string { return "site_form_submissions" }

// CreateFormSubmissionTx 在调用方事务内按来源串行限流并写入收件。
func (m *Model) CreateFormSubmissionTx(ctx context.Context, tx *gorm.DB, row *FormSubmissionEntity, since time.Time, limit int64) (bool, error) {
	if row.VisitorIPHash != "" {
		if err := lockPresentationKeyTx(ctx, tx, "site-form:"+row.ProjectID+":"+row.VisitorIPHash); err != nil {
			return false, err
		}
		var count int64
		if err := tx.Model(&FormSubmissionEntity{}).Where("project_id = ? AND visitor_ip_hash = ? AND create_time >= ?", row.ProjectID, row.VisitorIPHash, since).Count(&count).Error; err != nil {
			return false, err
		}
		if count >= limit {
			return false, nil
		}
	}
	if err := tx.Create(row).Error; err != nil {
		return false, err
	}
	return true, nil
}

type FormSubmissionFilter struct {
	SpamSites                         []string
	Source                            FormSubmissionSource
	SiteID, Instance, Status, Keyword string
	IsSpam                            bool
	CheckExportBytes                  func(int64) error
}

// ListFormSubmissions 使用相同的查询条件和快照读取列表或导出。
func (m *Model) ListFormSubmissions(ctx context.Context, f FormSubmissionFilter, resolve pagination.Range) (list []*FormSubmissionEntity, total int64, err error) {
	// 同一表单可能在运营翻页时继续收件；总数、夹页和明细共用一次只读快照。
	src := f.Source
	err = m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, src.ProjectID); err != nil {
			return err
		}
		q := tx.Model(&FormSubmissionEntity{}).Where("project_id = ?", src.ProjectID)
		if f.SiteID != "" {
			q = q.Where("source_site_id = ?", f.SiteID)
		}
		if src.SourceType != "" {
			q = q.Where("source_type = ?", src.SourceType)
		}
		if src.SourceID != "" {
			q = q.Where("source_id = ?", src.SourceID)
		}
		if src.Locale != "" {
			q = q.Where("locale = ?", src.Locale)
		}
		if f.Instance != "" {
			q = q.Where("form_node_id = ?", f.Instance)
		}
		if f.Status != "" {
			q = q.Where("status = ?", f.Status)
		}
		if f.IsSpam {
			q = q.Where("source_site_id IN ?", f.SpamSites)
		}
		q = q.Where("is_spam = ?", f.IsSpam)
		if f.Keyword != "" {
			// 按原始字段值查找，避免把通配符或 JSON 转义符当作查询语法。
			q = q.Where(`(strpos(lower(page_path),lower(?)) > 0 OR strpos(lower(form_node_id),lower(?)) > 0
                OR EXISTS (SELECT 1 FROM jsonb_each_text(payload) AS answer WHERE strpos(lower(answer.value),lower(?)) > 0))`,
				f.Keyword, f.Keyword, f.Keyword)
		}
		if err := q.Count(&total).Error; err != nil {
			return err
		}
		offset, limit := resolve(total)
		if limit <= 0 || total == 0 {
			return nil
		}
		if f.CheckExportBytes != nil {
			// 先统计原始大小，避免宽表单在导出校验前整批加载到内存。
			var size int64
			if err := q.Session(&gorm.Session{}).Select("COALESCE(SUM(octet_length(payload::text)+octet_length(page_path)+octet_length(form_node_id)),0)").Scan(&size).Error; err != nil {
				return err
			}
			if err := f.CheckExportBytes(size); err != nil {
				return err
			}
		}
		return q.Omit("VisitorIPHash").Order("create_time DESC, id DESC").Limit(limit).Offset(offset).Find(&list).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return list, total, err
}

func submissionStatusUpdates(status string) map[string]any {
	updates := map[string]any{"status": status}
	if status == "read" || status == "handled" {
		updates["read_at"] = gorm.Expr("COALESCE(read_at, NOW())")
	} else if status == "unread" {
		updates["read_at"] = nil
	}
	return updates
}

// FormSubmissionsTx 在指定工程的事务中执行收件操作。
func (m *Model) FormSubmissionsTx(ctx context.Context, projectID string, fn func(*gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}

type LockedFormSubmission struct {
	SourceSiteID string `gorm:"column:source_site_id"`
	ID           int64  `gorm:"column:id"`
	IsSpam       bool   `gorm:"column:is_spam"`
}

// LockSubmissionsTx 只读写操作所需的标识与隔离标记，并按固定顺序锁定。
func (m *Model) LockSubmissionsTx(tx *gorm.DB, projectID string, ids []int64) ([]LockedFormSubmission, error) {
	var found []LockedFormSubmission
	err := tx.Model(&FormSubmissionEntity{}).Where("project_id = ? AND id IN ?", projectID, ids).
		Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "is_spam", "source_site_id").Find(&found).Error
	return found, err
}

func (m *Model) SetSubmissionsSpamTx(tx *gorm.DB, projectID string, ids []int64, spam bool) (int64, error) {
	res := tx.Model(&FormSubmissionEntity{}).Where("project_id = ? AND id IN ?", projectID, ids).Update("is_spam", spam)
	return res.RowsAffected, res.Error
}

// UpdateSubmissionStatusesTx 在已有事务内更新已锁定收件的状态。
func (m *Model) UpdateSubmissionStatusesTx(tx *gorm.DB, projectID string, ids []int64, status string) (int64, error) {
	res := tx.Model(&FormSubmissionEntity{}).Where("project_id = ? AND id IN ?", projectID, ids).Updates(submissionStatusUpdates(status))
	return res.RowsAffected, res.Error
}

// DeleteSubmissionsTx 在已有事务内删除已锁定收件。
func (m *Model) DeleteSubmissionsTx(tx *gorm.DB, projectID string, ids []int64) (int64, error) {
	res := tx.Where("project_id = ? AND id IN ?", projectID, ids).Delete(&FormSubmissionEntity{})
	return res.RowsAffected, res.Error
}
