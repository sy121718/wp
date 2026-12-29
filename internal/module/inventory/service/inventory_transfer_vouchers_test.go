package inventoryservice

import (
	"testing"
	"time"

	inventorymodel "go_wp/internal/module/inventory/model"
	json "go_wp/pkg/jsonx"
)

func TestTransferVoucherValidation(t *testing.T) {
	now := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	const valid = `{"attachment_id":4,"usage_type":"request","sort":0,"create_time":"2026-01-01T08:00:00Z"}`
	for _, raw := range []string{
		`[]`, `null`, `{"vouchers":null}`, `{"vouchers":{}}`,
		`{"vouchers":[` + valid + `,` + valid + `]}`,
		`{"vouchers":[{"attachment_id":4,"usage_type":"wrong","create_time":"2026-01-01T08:00:00Z"}]}`,
		`{"vouchers":[{"attachment_id":0,"usage_type":"request","create_time":"2026-01-01T08:00:00Z"}]}`,
		`{"vouchers":[{"attachment_id":4,"usage_type":"request"}]}`,
	} {
		e := &inventorymodel.TransferEntity{Item: json.RawMessage(raw)}
		if _, _, err := transferVouchers(e.Item); err == nil {
			t.Fatalf("读取时应拒绝异常数据 %s", raw)
		}
		if err := addTransferVouchers(e, TransferAttachmentShip, []int64{2}, now); err == nil || string(e.Item) != raw {
			t.Fatalf("不应覆盖异常数据 %s", raw)
		}
	}
	var e inventorymodel.TransferEntity
	if err := addTransferVouchers(&e, "wrong", []int64{1}, now); err == nil || e.Item != nil {
		t.Fatal("不应写入未知阶段")
	}
}

func TestTransferVoucherStableOrder(t *testing.T) {
	// 同序凭证的迁移顺序由原始记录编号决定，与附件编号无关。
	e := inventorymodel.TransferEntity{Item: json.RawMessage(`{"vouchers":[
        {"attachment_id":8,"usage_type":"request","sort":2,"create_time":"2026-01-01T16:00:00+08:00"},
        {"attachment_id":4,"usage_type":"request","sort":2,"create_time":"2026-01-01T08:00:00Z"},
        {"attachment_id":5,"usage_type":"request","sort":1,"create_time":"2026-01-01T08:00:00Z"}
    ]}`)}
	if err := addTransferVouchers(&e, TransferAttachmentShip, []int64{4, 8, 4}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	item, rows, err := transferVouchers(e.Item)
	if err != nil {
		t.Fatal(err)
	}
	var fields []map[string]json.RawMessage
	if err := json.Unmarshal(item["vouchers"], &fields); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 || len(fields) != 5 {
		t.Fatalf("凭证按阶段去重失败 %+v", rows)
	}
	for i, id := range []int64{5, 8, 4, 4, 8} {
		row := fields[i]
		if len(row) != 4 || row["sort"] == nil || row["usage_type"] == nil || row["attachment_id"] == nil || row["create_time"] == nil || rows[i].AttachmentID != id {
			t.Fatalf("第 %d 个凭证字段或顺序不符 %s", i, item["vouchers"])
		}
	}
}
