package aiservice

import (
	"context"
	aienums "go_wp/internal/module/ai/enums"
	"strings"
	"testing"
)

func TestProductCSVPrice(t *testing.T) {
	const data = "\ufeff商品名称,SKU,网址别名,售价（元）\n钢笔,A,pen,11.58\n"
	body := map[string]any{"sku": "A", "slug": "pen", "defaultPrice": 11.58}
	ctx := WithProductFile(context.Background(), "goods.CSV", data)
	if !productFileMatches(ctx, body) || productFileMatches(WithProductFile(ctx, "goods.csv", data+"钢笔,A,pen,11.58\n"), body) {
		t.Fatal("匹配或去重异常")
	}
	for _, v := range []any{nil, "11.58", 1158.0, 11.581, 0.0} {
		body["defaultPrice"] = v
		if productFileMatches(ctx, body) {
			t.Fatal(v)
		}
	}
	if !productFileMatches(context.Background(), body) {
		t.Fatal("本轮校验越界")
	}
}
func TestPageTopics(t *testing.T) {
	for input, want := range map[string]string{"大学报到新生手册": "education", "咖啡店菜单": "dining", "工业设备详情页": "industry", "开发者云服务": "technology", "摄影作品集": "studio", "新刊": "editorial"} {
		if inferIndustry(input).key != want {
			t.Fatal(input)
		}
	}
}

func TestDraftCSVContext(t *testing.T) {
	const csv = "售价（元）,商品名称,网址别名,SKU\n10.50,宣纸,xuan,X-1\n"
	ctx := WithProductFile(context.Background(), "test.csv", csv)
	rows := ctx.Value(draftFileKey{}).([]map[string]string)
	if len(rows) != 1 || rows[0]["price"] != "10.50" || rows[0]["sku"] != "X-1" || rows[0]["name"] != "宣纸" || rows[0]["slug"] != "xuan" {
		t.Fatal(rows)
	}
	if strings.Contains(ProductFileContext(ctx, "test.csv", csv, "整表导入草稿"), "宣纸") || !strings.Contains(ProductFileContext(ctx, "test.csv", csv, "统计价格"), "宣纸") {
		t.Fatal("附件上下文选择错误")
	}
	for _, bad := range []string{csv + "10.50,宣纸,xuan,X-1\n", csv + "10.58,,,X-2\n", csv + "x,毛笔,brush,X-2\n", "商品名称,SKU,售价（元）\n宣纸,X-1,10.50\n", "售价（元）,商品名称,网址别名,SKU,库存\n10.50,宣纸,xuan,X-1,50\n"} {
		if WithProductFile(context.Background(), "t.csv", bad).Value(draftFileKey{}) != nil {
			t.Fatal("不完整的表不应进入批量导入")
		}
	}
}

func TestDraftToolsRespectScope(t *testing.T) {
	p := &OpenAPIToolProvider{}
	ctx := WithOverview(context.Background(), 7, "p", "")
	for _, blocked := range []context.Context{WithOverview(ctx, 7, "p", "site"), WithOverview(ctx, 8, "p", ""), WithToolExecutionMode(ctx, ExecModeReadOnly), ctx} {
		blocked = WithProductFile(blocked, "a.csv", "商品名称,SKU,网址别名,售价（元）\n钢笔,A,pen,11.58\n")
		for tool, args := range map[string]string{"create_blank_page": `{"projectId":"q","draftPath":"/abc"}`, "import_product_drafts": `{"projectId":"q"}`} {
			res, err := p.Run(blocked, 7, tool, args)
			if err != nil || res.Status != aienums.ToolCallStatusForbidden || res.ActionConfirm != nil {
				t.Fatal(tool, err, res)
			}
		}
	}
}
