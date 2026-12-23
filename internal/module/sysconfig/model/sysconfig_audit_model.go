package sysconfigmodel

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SettingAuditEntity 是全站共用 setting_audit_logs 的一行（追加式，禁止改删）。
type SettingAuditEntity struct {
	ProjectID    *string   `gorm:"column:project_id"`
	Module       string    `gorm:"column:module"`
	SettingKey   string    `gorm:"column:setting_key"`
	OldValue     string    `gorm:"column:old_value"`
	NewValue     string    `gorm:"column:new_value"`
	OperatorID   string    `gorm:"column:operator_id"`
	OperatorName string    `gorm:"column:operator_name"`
	CreateTime   time.Time `gorm:"column:create_time;autoCreateTime:false;default:now()"`
}

func (SettingAuditEntity) TableName() string { return "setting_audit_logs" }

// RecordGroupDiffTx 在同一事务内把 sys_config 分组的字段变化逐项写入 setting_audit_logs。
func (m *Model) RecordGroupDiffTx(ctx context.Context, tx *gorm.DB, groupKey string, oldData, newData JSONMap, operatorID int64, operatorName string) error {
	keys := make(map[string]struct{}, len(oldData)+len(newData))
	for k := range oldData {
		keys[k] = struct{}{}
	}
	for k := range newData {
		keys[k] = struct{}{}
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)

	opIDStr := ""
	if operatorID > 0 {
		opIDStr = strconv.FormatInt(operatorID, 10)
	}
	rows := make([]SettingAuditEntity, 0, len(sorted))
	for _, k := range sorted {
		ov := fmt.Sprint(oldData[k])
		nv := fmt.Sprint(newData[k])
		if oldData[k] == nil {
			ov = ""
		}
		if newData[k] == nil {
			nv = ""
		}
		if ov == nv {
			continue
		}
		if isSensitiveSettingKey(k) {
			if ov != "" {
				ov = "[REDACTED]"
			}
			if nv != "" {
				nv = "[REDACTED]"
			}
		}
		rows = append(rows, SettingAuditEntity{
			Module:       "sysconfig",
			SettingKey:   groupKey + "." + k,
			OldValue:     ov,
			NewValue:     nv,
			OperatorID:   opIDStr,
			OperatorName: operatorName,
			CreateTime:   time.Now(),
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&rows).Error
}

func (m *Model) FindDataByKeyTx(tx *gorm.DB, groupKey string) (JSONMap, error) {
	var row SysConfigEntity
	err := tx.Model(&SysConfigEntity{}).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("config_data").
		Where("group_key = ?", groupKey).
		Take(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return row.ConfigData, nil
}

func isSensitiveSettingKey(k string) bool {
	low := strings.ToLower(strings.TrimSpace(k))
	return strings.HasSuffix(low, "_enc") ||
		strings.Contains(low, "token") ||
		strings.Contains(low, "secret") ||
		strings.Contains(low, "password")
}
