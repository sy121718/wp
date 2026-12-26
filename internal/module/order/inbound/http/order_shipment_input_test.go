package orderhttp

import (
	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// lineValues 按给定顺序造一份与浏览器一致的表单值。
func lineValues(rows ...[3]string) url.Values {
	vals := url.Values{
		"orderId": {"501"},
	}
	for _, row := range rows {
		vals["lines[][orderItemId]"] = append(vals["lines[][orderItemId]"], row[0])
		vals["lines[][quantity]"] = append(vals["lines[][quantity]"], row[1])
		vals["lines[][warehouseId]"] = append(vals["lines[][warehouseId]"], row[2])
	}
	return vals
}

func bound(vals url.Values) (*orderdto.ShipOrderReq, error) {
	c := webtest.Context(nil, httptest.NewRecorder())
	c.SetRequest(httptest.NewRequest("POST", "/", strings.NewReader(vals.Encode())))
	c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
	form, err := binding.ParseForm[orderdto.ShipOrderFormReq](c)
	if err != nil {
		return nil, err
	}
	return shipmentFromForm(form)
}

// TestShipOrderInputPairsRowsInOrder 钉住最关键的一条：
// 两行顺序为 1702 → 1701，各自的 quantity / warehouse 必须跟着自己那一行的 id，
// 而不是按 id 大小或按任意 map 顺序分配。
func TestShipOrderInputPairsRowsInOrder(t *testing.T) {
	vals := lineValues(
		[3]string{"1702", "1", "wh-b"},
		[3]string{"1701", "2", "wh-a"},
	)
	req, err := bound(vals)
	if err != nil {
		t.Fatalf("表单解析失败: %v", err)
	}
	if len(req.Lines) != 2 {
		t.Fatalf("应收 2 行，实际 %d 行: %+v", len(req.Lines), req.Lines)
	}
	first, second := req.Lines[0], req.Lines[1]
	if first.OrderItemID != 1702 || first.Quantity != 1 || first.WarehouseID != "wh-b" {
		t.Errorf("第一行（1702）配对错误: %+v", first)
	}
	if second.OrderItemID != 1701 || second.Quantity != 2 || second.WarehouseID != "wh-a" {
		t.Errorf("第二行（1701）配对错误: %+v", second)
	}
}

func TestShipOrderInputAllEmptyLeavesNoLines(t *testing.T) {
	vals := lineValues(
		[3]string{"1701", "", "wh-a"},
		[3]string{"1702", "", "wh-a"},
	)
	req, err := bound(vals)
	if err != nil {
		t.Fatalf("表单解析失败: %v", err)
	}
	if len(req.Lines) != 0 {
		t.Fatalf("一行都没填数量时 Lines 必须为空（由 service 报 ErrShipLinesRequired），实际 %+v", req.Lines)
	}
}

func TestShipOrderInputKeepsExplicitZeroQuantity(t *testing.T) {
	req, err := bound(lineValues([3]string{"1701", "0", "wh-a"}))
	if err != nil {
		t.Fatalf("表单解析失败: %v", err)
	}
	if len(req.Lines) != 1 || req.Lines[0].Quantity != 0 {
		t.Fatalf("显式填 0 必须保留（由 service 判参数错），实际 %+v", req.Lines)
	}
}

func TestShipOrderInputRejectsArrayLengthMismatch(t *testing.T) {
	// 少提交一个 quantity 控件（例如某行被误禁用）会让数组长度不一致；
	// 这时不能按下标硬配 —— 那会把后面的数量串到前一行的订单项上。
	vals := lineValues(
		[3]string{"1701", "2", "wh-a"},
		[3]string{"1702", "", "wh-b"},
	)
	vals["lines[][quantity]"] = []string{"2"}
	req, err := bound(vals)
	if err == nil {
		t.Fatalf("长度不一致必须报错，实际 %+v", req.Lines)
	}
}

func TestShipOrderFormIgnoresOperatorFields(t *testing.T) {
	values := lineValues([3]string{"123", "1", "w"})
	values.Set("operatorId", "invalid")
	values.Set("operatorName", "forged")
	req, err := bound(values)
	if err != nil || req.OperatorID != 0 || req.OperatorName != "" {
		t.Fatalf("操作者应从可信上下文获取 %+v %v", req, err)
	}
}
