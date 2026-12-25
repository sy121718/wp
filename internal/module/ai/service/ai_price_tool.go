package aiservice

import (
	"context"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	json "go_wp/pkg/jsonx"
)

const priceRoute = "/api/v1/products/variants/bulk-price"

func priceTool() aidto.ToolSpec {
	return aidto.ToolSpec{Name: "batch_product_prices", Description: "按明确 SKU 一次提交整批，最多100件，金额为元字符串。同步商品默认价和唯一同 SKU 变体价。先一次列表核对两者均等于 expected，旧价不一致、缺失、重复、多变体会整批拒绝。遵循当前预演或执行模式。", Parameters: json.RawMessage(`{"type":"object","required":["projectId","prices"],"additionalProperties":false,"properties":{"projectId":{"type":"string"},"prices":{"type":"array","minItems":1,"maxItems":100,"items":{"type":"object","additionalProperties":false,"required":["sku","expected","price"],"properties":{"sku":{"type":"string"},"expected":{"type":"string","description":"当前元价"},"price":{"type":"string","description":"目标元价"}}}}}}`)}
}
func (p *OpenAPIToolProvider) runPriceTool(ctx context.Context, uid int64, text string) (ToolRunResult, error) {
	var input struct {
		ProjectID string `json:"projectId"`
		Prices    []struct {
			SKU      string `json:"sku"`
			Expected string `json:"expected"`
			Price    string `json:"price"`
		} `json:"prices"`
	}
	if json.Unmarshal([]byte(text), &input, json.RejectUnknownMembers(true)) != nil || input.ProjectID == "" || len(input.Prices) < 1 || len(input.Prices) > 100 {
		return ToolRunResult{Text: "Expected projectId and 1-100 explicit SKU prices in yuan.", Status: aienums.ToolCallStatusArgsError}, nil
	}
	args, e := json.Marshal(callAPIArgs{Method: "POST", Path: priceRoute, ProjectID: input.ProjectID, Body: map[string]any{"projectId": input.ProjectID, "prices": input.Prices}})
	if e != nil {
		return ToolRunResult{}, e
	}
	return p.runCallAPI(ctx, uid, string(args))
}
