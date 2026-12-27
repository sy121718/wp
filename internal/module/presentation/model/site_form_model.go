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

// ListFormSubmissions 在工程作用域内读取表单收件，支持按来源页面、表单实例与处理状态过滤。
func (m *Model) ListFormSubmissions(ctx context.Context, src FormSubmissionSource, siteID, instance, status string, resolve pagination.Range) (list []*FormSubmissionEntity, total int64, err error) {
	// 同一表单可能在运营翻页时继续收件；总数、夹页和明细共用一次只读快照。
	err = m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, src.ProjectID); err != nil {
			return err
		}
		q := tx.Model(&FormSubmissionEntity{}).Where("project_id = ?", src.ProjectID)
		if siteID != "" {
			q = q.Where("source_site_id = ?", siteID)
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
		if instance != "" {
			q = q.Where("form_node_id = ?", instance)
		}
		if status != "" {
			q = q.Where("status = ?", status)
		}
		if err := q.Count(&total).Error; err != nil {
			return err
		}
		offset, limit := resolve(total)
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

// UpdateSubmissionStatus 更新站点表单收件的处理状态。
func (m *Model) UpdateSubmissionStatus(ctx context.Context, projectID string, id int64, status string) (updated bool, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		res := tx.Model(&FormSubmissionEntity{}).Where("project_id = ? AND id = ?", projectID, id).Updates(submissionStatusUpdates(status))
		if res.Error != nil {
			return res.Error
		}
		updated = res.RowsAffected > 0
		return nil
	})
	return updated, err
}

// FormSubmissionsTx 在指定工程的事务中执行收件操作。
func (m *Model) FormSubmissionsTx(ctx context.Context, projectID string, fn func(*gorm.DB) error) error {
	return rls.InProjectScope(ctx, m.db, projectID, fn)
}

// LockSubmissionIDsTx 按固定顺序锁定已存在的目标收件。
func (m *Model) LockSubmissionIDsTx(tx *gorm.DB, projectID string, ids []int64) ([]int64, error) {
	var found []int64
	err := tx.Model(&FormSubmissionEntity{}).Where("project_id = ? AND id IN ?", projectID, ids).
		Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Pluck("id", &found).Error
	return found, err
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
