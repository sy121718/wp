package addtocart

import (
	"errors"
	"fmt"
	"go_wp/pkg/builder/core"
	"strings"
	"testing"
)

type stubContent map[string]string

func (s stubContent) ResolveString(field string) (string, error) {
	if v, ok := s[field]; ok {
		return v, nil
	}
	return "", fmt.Errorf("未知字段 %q", field)
}

const (
	optionsJSON  = "[{\"key\":\"color\",\"name\":\"颜色\",\"values\":[{\"key\":\"red\",\"label\":\"红色\"},{\"key\":\"blue\",\"label\":\"蓝色\"}]}]"
	variantsJSON = "[" +
		"{\"id\":\"v-red\",\"sku\":\"SKU-RED\",\"price\":\"99.00\",\"comparePrice\":\"129.00\",\"enabled\":true,\"options\":{\"color\":\"red\"}}," +
		"{\"id\":\"v-blue\",\"sku\":\"SKU-BLUE\",\"price\":\"89.00\",\"enabled\":true,\"options\":{\"color\":\"blue\"}}," +
		"{\"id\":\"v-off\",\"sku\":\"SKU-OFF\",\"price\":\"79.00\",\"enabled\":false,\"options\":{\"color\":\"blue\"}}" +
		"]"
)

func baseProps() *Props { return &Props{} }
func baseContent() stubContent {
	return stubContent{"product.options": optionsJSON, "product.variants": variantsJSON}
}

func TestBuildViewBuyerChoosesOnlyCurrentProductVariants(t *testing.T) {
	v, err := BuildView(&Props{ShowQuantity: true}, baseContent(), "proj-1", "zh")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Rows) != 2 || !v.ChooseVariant || !v.ShowQuantity {
		t.Fatalf("多规格应由买家在当前表单选择: %+v", v)
	}
	if v.Rows[0].VariantID != "v-red" || v.Rows[1].VariantID != "v-blue" || !strings.Contains(v.Rows[1].Label, "蓝色") {
		t.Fatalf("规格只应来自当前商品的启用项: %+v", v.Rows)
	}
	if v.CartReadURL != "/api/site/cart?lang=zh&projectId=proj-1" || v.ProjectID != "proj-1" {
		t.Fatalf("加购应读取本工程的购物车与访客令牌: %+v", v)
	}
}
func TestBuildViewOneVariantIsAutomatic(t *testing.T) {
	v, err := BuildView(baseProps(), stubContent{"product.options": "[]", "product.variants": `[{"id":"only","enabled":true,"sku":"DEFAULT"}]`}, "proj-1", "")
	if err != nil || v.ChooseVariant || len(v.Rows) != 1 || v.Rows[0].VariantID != "only" {
		t.Fatalf("唯一规格应自动使用: %+v %v", v, err)
	}
}
func TestLegacyProductWiringRequiresExplicitConversion(t *testing.T) {
	for _, raw := range []string{`{"productSource":"specific","productId":"old"}`, `{"variantId":"old"}`, `{"currency":"¥"}`, `{"variantMode":"perVariant"}`, `{"source":"product","optionsField":"product.options"}`} {
		if _, err := core.DecodeProps[Props]([]byte(raw)); err == nil || !strings.Contains(err.Error(), "改为当前商品加购") {
			t.Fatalf("旧接线不能静默继续执行: %s %v", raw, err)
		}
	}
}

func TestBuildViewEmptyVariantsIsUnavailable(t *testing.T) {
	for _, raw := range []string{"", "[]", `[{"id":"off","enabled":false}]`} {
		content := stubContent{"product.options": optionsJSON, "product.variants": raw}
		view, err := BuildView(baseProps(), content, "proj-1", "")
		if err != nil || len(view.Rows) != 0 || !view.Unavailable {
			t.Fatalf("无可购买规格应可编译禁用态: %+v %v", view, err)
		}
		attrs, _ := view.DeclareFeatures()
		if len(attrs) != 0 {
			t.Fatalf("禁用购买不能启用私有读写增强: %v", attrs)
		}
	}
}

func TestBuildViewWithoutProjectIsIncomplete(t *testing.T) {
	if _, err := BuildView(baseProps(), baseContent(), "", ""); !errors.Is(err, core.ErrIncompleteNode) {
		t.Fatalf("缺工程应局部占位并拒绝发布: %v", err)
	}
}

func TestBuildViewRequiresContentResolver(t *testing.T) {
	if _, err := BuildView(baseProps(), nil, "proj-1", ""); err == nil {
		t.Fatal("缺内容解析器时应构建失败")
	}
}

func TestBuildViewPropagatesResolveError(t *testing.T) {
	content := stubContent{"product.options": optionsJSON}
	if _, err := BuildView(baseProps(), content, "proj-1", ""); err == nil {
		t.Fatal("变体字段解析失败时应上抛错误")
	}
}

func TestEffectiveButtonText(t *testing.T) {
	if got := effectiveLabel(&Props{}); got != "" {
		t.Fatalf("空按钮文字应留空，让模板用界面词条兜底，实际 %q", got)
	}
	if got := effectiveLabel(&Props{Label: "  "}); got != "" {
		t.Fatalf("纯空白应留空，实际 %q", got)
	}
	if got := effectiveLabel(&Props{Label: "立刻购买"}); got != "立刻购买" {
		t.Fatalf("自定义文字应原样使用，实际 %q", got)
	}
}

func TestBuildViewBuyNowAndUnsafeURL(t *testing.T) {
	v, err := BuildView(&Props{
		ShowBuyNow:  true,
		BuyNowLabel: "马上结账",
		BuyNowURL:   "javascript:alert(1)",
		FullWidth:   true,
	}, baseContent(), "proj-1", "")
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if !v.ShowBuyNow || v.BuyNowLabel != "马上结账" || !v.FullWidth {
		t.Fatalf("立即购买视图异常: %+v", v)
	}
	if v.BuyNowHref != defaultBuyNowURL {
		t.Fatalf("危险协议应回退到 %q，实际 %q", defaultBuyNowURL, v.BuyNowHref)
	}
	attrs, _ := v.DeclareFeatures()
	joined := strings.Join(attrs, " ")
	if !strings.Contains(joined, "data-atc-buy-now") {
		t.Fatalf("开启立即购买后应声明 data-atc-buy-now: %v", attrs)
	}
}
