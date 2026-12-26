package model

import (
	"go_wp/pkg/pagination"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// Transaction 是支付或退款操作的最小单位金额快照。
type Transaction struct {
	ID, ProjectID                                                   string
	OrderID                                                         uint64
	OrderNo, ChannelID, ChannelCode, Driver, Kind, Status, Currency string
	AmountMinor                                                     int64
	ProviderTradeNo, ProviderRequestID, IdempotencyKey, ActionType  string
	ActionPayload                                                   map[string]any `gorm:"serializer:json"`
	FeeRateBPS                                                      int            `gorm:"column:fee_rate_bps"`
	FeeFixedCents                                                   int64
	ErrorCode, ErrorMessage                                         string
	PaidAt                                                          *time.Time
	CreateTime, UpdateTime                                          time.Time
}

func (Transaction) TableName() string { return "payment_transactions" }

// InsertTransactionTx 持久化外部调用前的支付操作。
func (s *Store) InsertTransactionTx(tx *gorm.DB, row *Transaction) (bool, error) {
	q := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "project_id"}, {Name: "idempotency_key"}}, DoNothing: true}).Create(row)
	return q.RowsAffected == 1, q.Error
}

// TransactionTx 根据稳定操作号读取支付操作。
func (s *Store) TransactionTx(tx *gorm.DB, project, key string, lock bool) (Transaction, error) {
	var row Transaction
	if lock {
		tx = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := tx.Where("project_id = ? AND idempotency_key = ?", project, key).Take(&row).Error
	return row, err
}

// ProviderTransactionTx 只按已登记的上游标识定位交易。
func (s *Store) ProviderTransactionTx(tx *gorm.DB, project, channel, kind, provider string, lock bool) (Transaction, error) {
	var row Transaction
	if lock {
		tx = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := tx.Where("project_id = ? AND channel_id = ? AND kind = ? AND provider_trade_no = ?", project, channel, kind, provider).Take(&row).Error
	return row, err
}

// UpdateTransactionTx 更新已锁定操作的可变字段。
func (s *Store) UpdateTransactionTx(tx *gorm.DB, row *Transaction) error {
	return tx.Model(row).Where("project_id = ?", row.ProjectID).Select("ChannelID", "ChannelCode", "Driver", "FeeRateBPS", "FeeFixedCents", "Status", "ProviderTradeNo", "ProviderRequestID", "ActionType", "ActionPayload", "ErrorCode", "ErrorMessage", "PaidAt", "UpdateTime").Updates(row).Error
}

// ReservedRefundsTx 在原支付行加锁后汇总退款预留及已退金额。
func (s *Store) ReservedRefundsTx(tx *gorm.DB, project string, order uint64) (int64, error) {
	var value int64
	err := tx.Model(&Transaction{}).Where("project_id = ? AND order_id = ? AND kind = ? AND status IN ?", project, order, "refund", []string{"pending", "succeeded"}).Select("COALESCE(SUM(amount_minor), 0)").Scan(&value).Error
	return value, err
}

// ListTransactionsTx 按工程和筛选条件读取支付流水。
func (s *Store) ListTransactionsTx(tx *gorm.DB, project, order, channel, status string, resolve pagination.Range) ([]Transaction, int64, error) {
	var rows []Transaction
	var total int64
	q := tx.Model(&Transaction{}).Where("project_id = ?", project)
	if order != "" {
		q = q.Where("order_no = ?", order)
	}
	if channel != "" {
		q = q.Where("channel_code = ?", channel)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	offset, limit := resolve(total)
	err := q.Order("create_time DESC, id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, total, err
}

// TransactionByIDTx 按工程读取流水，处理验签回执时锁定该行。
func (s *Store) TransactionByIDTx(tx *gorm.DB, project, id string, lock bool) (Transaction, error) {
	if lock {
		tx = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var row Transaction
	err := tx.Where("project_id = ? AND id = ?", project, id).Take(&row).Error
	return row, err
}

// ReturnTransactionTx 将回跳令牌限制在原发起工程与通道。
func (s *Store) ReturnTransactionTx(tx *gorm.DB, project, code, ref string) (Transaction, error) {
	var row Transaction
	err := tx.Where("project_id = ? AND channel_code = ? AND id = ? AND kind = ?", project, code, ref, "charge").Take(&row).Error
	return row, err
}
