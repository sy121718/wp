package imbotmodel

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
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
	return m.db.WithContext(ctx).Create(e).Error
}

func (m *DeliveryLogModel) ListPage(ctx context.Context, projectID string, offset, limit int) ([]*DeliveryLogEntity, int64, error) {
	if m == nil || m.db == nil {
		return nil, 0, errors.New("imbot: db unavailable")
	}
	q := m.db.WithContext(ctx).Model(&DeliveryLogEntity{})
	if pid := strings.TrimSpace(projectID); pid != "" {
		q = q.Where("project_id = ? OR project_id IS NULL", pid)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []*DeliveryLogEntity
	if total == 0 {
		return list, 0, nil
	}
	err := q.Order("create_time DESC, id DESC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}
