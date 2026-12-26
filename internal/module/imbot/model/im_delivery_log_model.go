package imbotmodel

import (
	"context"
	"errors"
	"go_wp/pkg/pagination"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// DeliveryLogEntity 对应 public.im_delivery_logs 表。
type DeliveryLogEntity struct {
	ID             int64     `gorm:"column:id;primaryKey;autoIncrement"`
	ProjectID      *string   `gorm:"column:project_id"`
	BotID          string    `gorm:"column:bot_id"`
	JobID          *string   `gorm:"column:job_id"`
	BizType        string    `gorm:"column:biz_type"`
	TargetType     string    `gorm:"column:target_type"`
	TargetID       string    `gorm:"column:target_id"`
	Title          string    `gorm:"column:title"`
	ContentPreview string    `gorm:"column:content_preview"`
	Status         string    `gorm:"column:status"`
	PlatformMsgID  string    `gorm:"column:platform_msg_id"`
	ErrorMsg       string    `gorm:"column:error_msg"`
	CreatedAt      time.Time `gorm:"column:create_time"`
}

func (DeliveryLogEntity) TableName() string { return "im_delivery_logs" }

// DeliveryLogModel 封装 im_delivery_logs 表的写入与分页读取原语。
type DeliveryLogModel struct {
	db *gorm.DB
}

func NewDeliveryLogModel(db *gorm.DB) *DeliveryLogModel { return &DeliveryLogModel{db: db} }

func (m *DeliveryLogModel) Create(ctx context.Context, e *DeliveryLogEntity) error {
	if m == nil || m.db == nil {
		return errors.New("imbot: db unavailable")
	}
	if e != nil && e.ProjectID != nil && strings.TrimSpace(*e.ProjectID) != "" {
		pid := strings.TrimSpace(*e.ProjectID)
		return rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
			return tx.Create(e).Error
		})
	}
	return m.db.WithContext(ctx).Create(e).Error
}

func (m *DeliveryLogModel) ListPage(ctx context.Context, projectID string, resolve pagination.Range) ([]*DeliveryLogEntity, int64, error) {
	if m == nil || m.db == nil {
		return nil, 0, errors.New("imbot: db unavailable")
	}
	pid := strings.TrimSpace(projectID)
	var total int64
	var list []*DeliveryLogEntity
	if pid == "" {
		// 未指定工程时仅允许读取平台级（project_id IS NULL）日志，严禁跨工程泄漏。
		q := m.db.WithContext(ctx).Model(&DeliveryLogEntity{}).Where("project_id IS NULL")
		if err := q.Count(&total).Error; err != nil {
			return nil, 0, err
		}
		if total == 0 {
			return list, 0, nil
		}
		offset, limit := resolve(total)
		err := q.Order("create_time DESC, id DESC").Offset(offset).Limit(limit).Find(&list).Error
		return list, total, err
	}
	err := rls.InProjectScope(ctx, m.db, pid, func(tx *gorm.DB) error {
		// 指定工程时严格限定 project_id = pid，不混入未归属（NULL）日志。
		q := tx.Model(&DeliveryLogEntity{}).Where("project_id = ?", pid)
		if err := q.Count(&total).Error; err != nil {
			return err
		}
		if total == 0 {
			return nil
		}
		offset, limit := resolve(total)
		return q.Order("create_time DESC, id DESC").Offset(offset).Limit(limit).Find(&list).Error
	})
	return list, total, err
}
