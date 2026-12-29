package purchasehttp

import (
	"testing"

	purchasedto "go_wp/internal/module/purchase/dto"
	json "go_wp/pkg/jsonx"
)

func TestPurchaseJSONDTOsIgnoreClientOperatorID(t *testing.T) {
	payload := []byte(`{"operatorId":"forged-admin","id":"1","orderId":"1","sourceId":"1","variantId":"1"}`)

	var create purchasedto.CreatePurchaseOrderReq
	if err := json.Unmarshal(payload, &create); err != nil {
		t.Fatal(err)
	}
	if create.OperatorID != "" {
		t.Fatalf("CreatePurchaseOrderReq 不应接受客户端 operatorId，实际 %q", create.OperatorID)
	}

	var update purchasedto.UpdatePurchaseOrderReq
	if err := json.Unmarshal(payload, &update); err != nil {
		t.Fatal(err)
	}
	if update.OperatorID != nil {
		t.Fatalf("UpdatePurchaseOrderReq 不应接受客户端 operatorId，实际 %v", *update.OperatorID)
	}

	var receipt purchasedto.RegisterReceiptReq
	if err := json.Unmarshal(payload, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.OperatorID != "" {
		t.Fatalf("RegisterReceiptReq 不应接受客户端 operatorId，实际 %q", receipt.OperatorID)
	}

	var prod purchasedto.ProductionInboundReq
	if err := json.Unmarshal(payload, &prod); err != nil {
		t.Fatal(err)
	}
	if prod.OperatorID != "" {
		t.Fatalf("ProductionInboundReq 不应接受客户端 operatorId，实际 %q", prod.OperatorID)
	}
}
