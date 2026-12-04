package orderhttp

import (
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	json "go_wp/pkg/jsonx"
)

func TestReturnResponseCarriesStatusFact(t *testing.T) {
	body, err := json.Marshal(orderdto.ReturnResp{Status: "requested"})
	if err != nil {
		t.Fatal(err)
	}
	if wire := string(body); !strings.Contains(wire, `"status":"requested"`) || strings.Contains(wire, `"statusLabel"`) {
		t.Fatalf("退货数据响应应提供状态值，实际 %s", body)
	}
}
