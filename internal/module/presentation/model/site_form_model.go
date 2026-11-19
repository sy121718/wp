package presentationmodel

import (
	"context"
	"time"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/rls"
)

// FormSubmissionEntity 站点表单提交（core.form 的统一收件记录）。
// payload 是服务端按表单声明做键白名单与长度校验后的字段名→值对象，原样入库。
type FormSubmissionEntity struct {
	ID            int64           `gorm:"column:id;primaryKey"`
	ProjectID     string          `gorm:"column:project_id;not null"`
	PagePath      string          `gorm:"column:page_path"`
	FormNodeID    string          `gorm:"column:form_node_id"`
	Payload       json.RawMessage `gorm:"column:payload;type:jsonb"`
	VisitorIPHash string          `gorm:"column:visitor_ip_hash"`
	Locale        string          `gorm:"column:locale"`
	CreateTime    time.Time       `gorm:"column:create_time"`
}

func (FormSubmissionEntity) TableName() string { return "site_form_submissions" }

// InsertFormSubmission 落一条表单提交；RLS 按工程作用域写入。
func (m *Model) InsertFormSubmission(ctx context.Context, projectID string, row *FormSubmissionEntity) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Create(row).Error
	})
}

// CountFormSubmissionsSince 统计某来源（IP 哈希）自给定时刻以来的提交数，用于防刷限流。
func (m *Model) CountFormSubmissionsSince(ctx context.Context, projectID, ipHash string, since time.Time) (n int64, err error) {
	if ipHash == "" {
		return 0, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&FormSubmissionEntity{}).
			Where("project_id = ?", projectID).
			Where("visitor_ip_hash = ?", ipHash).
			Where("create_time >= ?", since).
			Count(&n).Error
	})
	return n, err
}

// ListFormSubmissions 后台列表：按工程倒序，可按页面路径过滤。
func (m *Model) ListFormSubmissions(ctx context.Context, projectID, pagePath string, limit, offset int) (list []*FormSubmissionEntity, total int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&FormSubmissionEntity{}).Where("project_id = ?", projectID)
		if pagePath != "" {
			q = q.Where("page_path = ?", pagePath)
		}
		if err := q.Count(&total).Error; err != nil {
			return err
		}
		return q.Order("create_time DESC, id DESC").Limit(limit).Offset(offset).Find(&list).Error
	})
	return list, total, err
}
