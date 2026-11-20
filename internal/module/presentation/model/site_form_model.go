package presentationmodel

import (
	"context"
	"database/sql"
	"time"

	"gorm.io/gorm"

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
	PagePath             string          `gorm:"column:page_path"`
	FormNodeID           string          `gorm:"column:form_node_id"`
	Payload              json.RawMessage `gorm:"column:payload;type:jsonb"`
	VisitorIPHash        string          `gorm:"column:visitor_ip_hash"`
	CreateTime           time.Time       `gorm:"column:create_time"`
}

func (FormSubmissionEntity) TableName() string { return "site_form_submissions" }

// InsertFormSubmission 在同一工程作用域、同一来源锁内计数并写入；满额时不写。
func (m *Model) InsertFormSubmission(ctx context.Context, row *FormSubmissionEntity, since time.Time, limit int64) (inserted bool, err error) {
	err = rls.InProjectScope(ctx, m.db, row.ProjectID, func(tx *gorm.DB) error {
		if row.VisitorIPHash != "" {
			if err := lockPresentationKeyTx(ctx, tx, "site-form:"+row.ProjectID+":"+row.VisitorIPHash); err != nil {
				return err
			}
			var count int64
			if err := tx.Model(&FormSubmissionEntity{}).Where("project_id = ? AND visitor_ip_hash = ? AND create_time >= ?", row.ProjectID, row.VisitorIPHash, since).Count(&count).Error; err != nil {
				return err
			}
			if count >= limit {
				return nil
			}
		}
		if err := tx.Create(row).Error; err != nil {
			return err
		}
		inserted = true
		return nil
	})
	return inserted, err
}

// ListFormSubmissions 在工程作用域内读取指定页面的收件，计数与分页使用同一表单筛选条件。
func (m *Model) ListFormSubmissions(ctx context.Context, src FormSubmissionSource, instance string, page, limit int) (list []*FormSubmissionEntity, pg pagination.Page, err error) {
	// 同一表单可能在运营翻页时继续收件；总数、夹页和明细共用一次只读快照。
	err = m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, src.ProjectID); err != nil {
			return err
		}
		q := tx.Model(&FormSubmissionEntity{}).
			Where("project_id = ? AND source_type = ? AND source_id = ? AND locale = ? AND form_node_id = ?",
				src.ProjectID, src.SourceType, src.SourceID, src.Locale, instance)
		if err := q.Count(&pg.Total).Error; err != nil {
			return err
		}
		pg.Page, pg.Limit = pagination.ClampPage(page, limit, pg.Total), limit
		return q.Omit("VisitorIPHash").Order("create_time DESC, id DESC").Limit(limit).Offset(pagination.PageOffset(pg.Page, limit)).Find(&list).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return list, pg, err
}
