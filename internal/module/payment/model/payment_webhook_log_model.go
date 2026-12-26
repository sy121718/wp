package model

import (
	"go_wp/pkg/pagination"
	"gorm.io/gorm"
	"time"
)

// WebhookLog 是不可变的脱敏网关交互记录。
type WebhookLog struct {
	ID, ProjectID                               string
	ChannelID                                   *string
	Driver, Direction, OrderNo, ProviderTradeNo string
	Verified                                    bool
	HTTPStatus                                  int               `gorm:"column:http_status"`
	HeadersJSON                                 map[string]string `gorm:"column:headers_json;serializer:json"`
	PayloadText, ErrorMessage                   string
	LatencyMS                                   int `gorm:"column:latency_ms"`
	CreateTime                                  time.Time
}

func (WebhookLog) TableName() string { return "payment_webhook_logs" }

// AppendWebhookTx 追加脱敏日志。
func (s *Store) AppendWebhookTx(tx *gorm.DB, row *WebhookLog) error { return tx.Create(row).Error }

// WebhookLogByIDTx 按工程读单条回调日志（后台只读详情用）。
func (s *Store) WebhookLogByIDTx(tx *gorm.DB, project, id string) (WebhookLog, error) {
	var row WebhookLog
	err := tx.Where("project_id = ? AND id = ?", project, id).Take(&row).Error
	return row, err
}

// ListWebhookLogsTx 读取工程内的脱敏回调日志。
func (s *Store) ListWebhookLogsTx(tx *gorm.DB, project, order, driver string, resolve pagination.Range) ([]WebhookLog, int64, error) {
	var rows []WebhookLog
	var total int64
	q := tx.Model(&WebhookLog{}).Where("project_id = ?", project)
	if order != "" {
		q = q.Where("order_no = ?", order)
	}
	if driver != "" {
		q = q.Where("driver = ?", driver)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset, limit := resolve(total)
	err := q.Order("create_time DESC, id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, total, err
}
