package inventoryservice

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	inventorymodel "go_wp/internal/module/inventory/model"
	json "go_wp/pkg/jsonx"
)

type transferVoucher struct {
	AttachmentID int64     `json:"attachment_id"`
	UsageType    string    `json:"usage_type"`
	Sort         int       `json:"sort"`
	CreateTime   time.Time `json:"create_time"`
}

func validTransferUsage(usage string) bool {
	return usage == TransferAttachmentRequest || usage == TransferAttachmentShip || usage == TransferAttachmentReceive
}

func sortTransferVouchers(rows []transferVoucher) {
	// 迁移时相同阶段、序号已按旧记录编号排好，稳定排序保留其先后关系。
	slices.SortStableFunc(rows, func(a, b transferVoucher) int {
		if a.UsageType != b.UsageType {
			return cmp.Compare(a.UsageType, b.UsageType)
		}
		return cmp.Compare(a.Sort, b.Sort)
	})
}

func transferVouchers(raw json.RawMessage) (map[string]json.RawMessage, []transferVoucher, error) {
	var item map[string]json.RawMessage
	if err := json.Unmarshal(json.Or(raw, "{}"), &item); err != nil {
		return nil, nil, fmt.Errorf("解析调拨单扩展数据失败: %w", err)
	}
	if item == nil {
		return nil, nil, errors.New("调拨单扩展数据必须是对象")
	}
	data, present := item["vouchers"]
	if !present {
		return item, nil, nil
	}
	var rows []transferVoucher
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, nil, fmt.Errorf("解析调拨凭证失败: %w", err)
	}
	if rows == nil {
		return nil, nil, errors.New("调拨凭证必须是数组")
	}
	type key struct {
		usage string
		id    int64
	}
	seen := make(map[key]bool, len(rows))
	for _, row := range rows {
		k := key{row.UsageType, row.AttachmentID}
		if !validTransferUsage(k.usage) || k.id <= 0 || row.CreateTime.IsZero() || seen[k] {
			return nil, nil, errors.New("调拨凭证无效或在同一阶段重复")
		}
		seen[k] = true
	}
	return item, rows, nil
}

// 只在新建或已持有调拨单行锁时调用。保留其他扩展键的原始 JSON，凭证和状态一起落库。
func addTransferVouchers(e *inventorymodel.TransferEntity, usage string, ids []int64, now time.Time) error {
	if !validTransferUsage(usage) || now.IsZero() {
		return errors.New("调拨凭证阶段或时间无效")
	}
	item, rows, err := transferVouchers(e.Item)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		e.Item = json.Or(e.Item, "{}")
		return nil
	}
	seen := make(map[int64]bool, len(ids))
	for _, row := range rows {
		if row.UsageType == usage {
			seen[row.AttachmentID] = true
		}
	}
	for _, id := range ids {
		if id <= 0 {
			return errors.New("调拨凭证附件编号无效")
		}
		if !seen[id] {
			rows = append(rows, transferVoucher{AttachmentID: id, UsageType: usage, Sort: len(seen), CreateTime: now})
			seen[id] = true
		}
	}
	sortTransferVouchers(rows)
	item["vouchers"], err = json.Marshal(rows)
	if err != nil {
		return fmt.Errorf("编码调拨凭证失败: %w", err)
	}
	merged, err := json.Marshal(item)
	if err != nil {
		return fmt.Errorf("编码调拨单扩展数据失败: %w", err)
	}
	e.Item = merged
	return nil
}
