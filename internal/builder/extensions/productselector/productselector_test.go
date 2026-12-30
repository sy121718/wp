package productselector

import (
	"errors"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
	jet "go_wp/pkg/view/engine"
)

type stubResolver struct {
	values map[string]string
	errOn  string
}

func (s stubResolver) ResolveString(field string) (string, error) {
	if s.errOn != "" && field == s.errOn {
		return "", errors.New("字段越界")
	}
	return s.values[field], nil
}

func propsOf(t *testing.T, kv map[string]any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(kv)
	if err != nil {
		t.Fatalf("props 编码失败: %v", err)
	}
	return b
}

func decodePropsOf(t *testing.T, kv map[string]any) Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal(propsOf(t, kv), &p); err != nil {
		t.Fatalf("props 解码失败: %v", err)
	}
	return p
}

const testProjectID = "proj-1"

func buildViewFor(p *Props, content core.ContentResolver) (View, error) {
	return BuildView(p, content, testProjectID, "")
}

const (
	testOptions  = `[{"key":"color","name":"颜色","values":[{"key":"red","label":"红"},{"key":"blue","label":"蓝"}]}]`
	testVariants = `[{"id":"var-1","sku":"SKU-1","price":"99","comparePrice":"129","enabled":true,"options":{"color":"red"}},` +
		`{"id":"var-2","sku":"SKU-2","price":"109","enabled":true,"options":{"color":"blue"}}]`
)

func TestValidateRequiresProductSource(t *testing.T) {
	cases := []struct {
		name string
		kv   map[string]any
		want string
	}{
		{"缺字段名", map[string]any{"optionsField": "product"}, "无效的字段路径"},
		{"跨数据源", map[string]any{"optionsField": "article.options"}, "不属于数据源 product"},
		{"非法开关", map[string]any{"stock": "on"}, "无效的实时可用量开关"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := decodePropsOf(t, c.kv)
			if err := validateExtra(&p, "n1"); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("应报 %q，实际 %v", c.want, err)
			}
		})
	}

	def := decodePropsOf(t, map[string]any{})
	if err := validateExtra(&def, "n1"); err != nil {
		t.Fatalf("默认配置应合法: %v", err)
	}
}

func TestFieldBindings(t *testing.T) {
	comp := &Component{}
	node := &core.Node{ID: "n1", Type: Type, Props: propsOf(t, map[string]any{})}
	refs, err := comp.FieldBindings(node)
	if err != nil {
		t.Fatalf("收集绑定失败: %v", err)
	}
	want := []string{"options", "variants"}
	if len(refs) != len(want) {
		t.Fatalf("应自报 %d 个绑定，实际 %+v", len(want), refs)
	}
	for i, field := range want {
		if refs[i].EntityType != "product" || refs[i].Field != field {
			t.Fatalf("第 %d 个绑定应为 product.%s，实际 %+v", i, field, refs[i])
		}
	}
}

func TestBuildViewRendersOptionsAndStock(t *testing.T) {
	p := decodePropsOf(t, map[string]any{})
	view, err := buildViewFor(&p, stubResolver{values: map[string]string{
		"product.options":  testOptions,
		"product.variants": testVariants,
	}})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if !view.HasOptions || len(view.OptionGroups) != 1 || len(view.VariantOptions) != 2 {
		t.Fatalf("视图应含 1 个维度 + 2 个组合: %+v", view)
	}
	if view.VariantOptions[0].ID != "var-1" || view.VariantOptions[0].Price != "¥99" {
		t.Fatalf("组合行应带变体 id 与货币前缀价格: %+v", view.VariantOptions[0])
	}

	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("NewEmbeddedComponentSet: %v", err)
	}
	tpl, err := set.GetTemplate("product_selector")
	if err != nil {
		t.Fatalf("GetTemplate(product_selector): %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var buf strings.Builder
	if err := tpl.Execute(&buf, vars, struct {
		Classes  string
		CustomID string
		NodeID   string
		V        View
	}{Classes: "sky-c-s1", NodeID: "s1", V: view}); err != nil {
		t.Fatalf("渲染模板失败: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		"sky-selector-group",
		"sky-selector-radio",
		`<label><input type="radio" class="sky-selector-radio" name="color" value="red"><span class="sky-selector-value">红</span></label>`,
		`data-variant-row="var-2"><span hidden data-variant-dimension="color" data-variant-value="blue">`,

		"/api/site/product/variants?projectId=proj-1&amp;variantIds=var-1",
		"data-site-poll=\"60\"",
		`aria-live="polite"`,
		"以结算时库存为准",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("产物缺少 %q\n%s", want, html)
		}
	}
}

func TestBuildViewSingleVariant(t *testing.T) {
	p := decodePropsOf(t, map[string]any{"emptyText": "该商品暂无可选规格"})
	view, err := buildViewFor(&p, stubResolver{values: map[string]string{
		"product.options":  `[]`,
		"product.variants": `[{"id":"only","sku":"SKU-1","price":"99","enabled":true,"options":{}}]`,
	}})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if view.HasOptions {
		t.Fatalf("单变体不该输出选择器: %+v", view)
	}
	if !view.HasEmpty || view.EmptyText != "该商品暂无可选规格" {
		t.Fatalf("应带空态文案: %+v", view)
	}
}

func TestBuildViewErrors(t *testing.T) {
	p := decodePropsOf(t, map[string]any{})
	if _, err := buildViewFor(&p, nil); err == nil {
		t.Fatalf("缺解析器应报错")
	}
	if _, err := buildViewFor(&p, stubResolver{errOn: "product.options"}); err == nil {
		t.Fatalf("字段越界应上抛")
	}
}

func TestShowStockOff(t *testing.T) {
	p := decodePropsOf(t, map[string]any{"stock": "off"})
	if ShowStock(&p) {
		t.Fatalf("stock=off 应关闭片段")
	}
	view, err := buildViewFor(&p, stubResolver{values: map[string]string{
		"product.options":  testOptions,
		"product.variants": testVariants,
	}})
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if view.ShowStock {
		t.Fatalf("视图应标记关闭实时可用量")
	}
}

func TestBuildViewStockFragmentURLCarriesRenderProject(t *testing.T) {
	const projectID = "proj-9"
	p := decodePropsOf(t, map[string]any{})
	view, err := BuildView(&p, stubResolver{values: map[string]string{
		"product.options":  testOptions,
		"product.variants": testVariants,
	}}, projectID, "")
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if len(view.VariantOptions) == 0 {
		t.Fatalf("应有组合行")
	}
	for _, vo := range view.VariantOptions {
		if !strings.Contains(vo.StockFactsURL, "projectId="+projectID) {
			t.Fatalf("可用量片段地址缺本次渲染的工程 %s: %q", projectID, vo.StockFactsURL)
		}
	}

	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("NewEmbeddedComponentSet: %v", err)
	}
	tpl, err := set.GetTemplate("product_selector")
	if err != nil {
		t.Fatalf("GetTemplate(product_selector): %v", err)
	}
	vars := jet.VarMap{}
	vars.Set("t", func(_, fallback string) string { return fallback })
	var buf strings.Builder
	if err := tpl.Execute(&buf, vars, struct {
		Classes  string
		CustomID string
		NodeID   string
		V        View
	}{Classes: "sky-c-s1", NodeID: "s1", V: view}); err != nil {
		t.Fatalf("渲染模板失败: %v", err)
	}
	if !strings.Contains(buf.String(), `data-site-read="/api/site/product/variants?projectId=proj-9&amp;variantIds=var-1"`) {
		t.Fatalf("产物里的可用量片段地址没带工程:\n%s", buf.String())
	}
}

func TestBuildViewSwatchColorAndImage(t *testing.T) {
	p := decodePropsOf(t, map[string]any{
		"swatchStyle": "color",
		"colorMap":    "red:#ef4444\nblue:#3b82f6",
	})
	view, err := buildViewFor(&p, stubResolver{values: map[string]string{
		"product.options":  testOptions,
		"product.variants": `[{"id":"var-1","sku":"SKU-1","price":"99","image":"https://img.test/red.jpg","enabled":true,"options":{"color":"red"}},{"id":"var-2","sku":"SKU-2","price":"109","image":"https://img.test/blue.jpg","enabled":true,"options":{"color":"blue"}}]`,
	}})
	if err != nil {
		t.Fatalf("BuildView(color): %v", err)
	}
	if view.SwatchStyle != SwatchColor || len(view.SwatchGroups) != 1 || view.SwatchGroups[0].Values[0].SwatchColor != "#ef4444" {
		t.Fatalf("颜色色板解析异常: %+v", view.SwatchGroups)
	}
	if view.VariantOptions[0].Image != "https://img.test/red.jpg" {
		t.Fatalf("规格行未携带图片事实: %+v", view.VariantOptions[0])
	}

	pImg := decodePropsOf(t, map[string]any{"swatchStyle": "image"})
	viewImg, err := buildViewFor(&pImg, stubResolver{values: map[string]string{
		"product.options":  testOptions,
		"product.variants": `[{"id":"var-1","sku":"SKU-1","price":"99","image":"https://img.test/red.jpg","enabled":true,"options":{"color":"red"}},{"id":"var-2","sku":"SKU-2","price":"109","enabled":true,"options":{"color":"blue"}}]`,
	}})
	if err != nil {
		t.Fatalf("BuildView(image): %v", err)
	}
	if viewImg.SwatchGroups[0].Values[0].SwatchImage != "https://img.test/red.jpg" {
		t.Fatalf("图样色板未绑定对应变体首图: %+v", viewImg.SwatchGroups)
	}
}

func TestSafeSwatchColorUsesCoreCSSWhitelist(t *testing.T) {
	for _, bad := range []string{"url(https://evil)", "URL(x)", "red;}", "expression(alert(1))"} {
		if safeSwatchColor(bad) {
			t.Errorf("safeSwatchColor(%q) 应为 false", bad)
		}
	}
	for _, ok := range []string{"#ff0000", "rgb(255, 0, 0)", "var(--sky-c-primary)"} {
		if !safeSwatchColor(ok) {
			t.Errorf("safeSwatchColor(%q) 应为 true", ok)
		}
	}
}

func TestSpecificProductFieldBindings(t *testing.T) {
	const id = "3b01b1d1-457b-4bb7-9efa-91f58ed2dc34"
	for _, target := range []string{id, ""} {
		refs, err := Widget.FieldBindings(&core.Node{ID: "s", Type: Type, Props: propsOf(t, map[string]any{"productSource": "specific", "productId": target})})
		if err != nil {
			t.Fatal(err)
		}
		if target == "" {
			if len(refs) != 0 {
				t.Fatalf("选品待完成时不应绑定当前商品：%v", refs)
			}
		} else if len(refs) != 2 || refs[0].EntityID != id || refs[1].EntityID != id {
			t.Fatalf("应使用已经指定的商品：%v", refs)
		}
	}
}

func TestSharedAttributesOnlyShowValuesUsedByEnabledVariants(t *testing.T) {
	p := decodePropsOf(t, map[string]any{"swatchStyle": "image"})
	v, err := buildViewFor(&p, stubResolver{values: map[string]string{
		"product.options":  `[{"key":"shape","name":"器型","values":[{"key":"cup","label":"陶杯"},{"key":"plate","label":"餐盘"}]},{"key":"glaze","name":"釉色","values":[{"key":"green","label":"苔绿"},{"key":"brown","label":"陶棕"},{"key":"ash","label":"烟灰"},{"key":"cup","label":"其他"}]}]`,
		"product.variants": `[{"id":"v1","enabled":true,"options":{"shape":"plate","glaze":"brown"}},{"id":"v2","enabled":true,"image":"/storage/green.jpg","options":{"shape":"plate","glaze":"green"}},{"id":"disabled","enabled":false,"options":{"shape":"cup","glaze":"ash"}},{"id":"incomplete","enabled":true,"options":{"glaze":"cup"}}]`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !v.HasOptions || len(v.VariantOptions) != 2 || len(v.SwatchGroups) != 2 {
		t.Fatalf("启用组合或维度发生变化: %+v", v)
	}
	shape, glaze := v.SwatchGroups[0], v.SwatchGroups[1]
	if len(shape.Values) != 1 || shape.Values[0].Key != "plate" || shape.Values[0].SwatchImage != "/storage/green.jpg" {
		t.Fatalf("餐盘只应显示本商品的器型和首张有效图: %+v", shape)
	}
	if len(glaze.Values) != 2 || glaze.Values[0].Key != "green" || glaze.Values[1].Key != "brown" || glaze.Values[1].SwatchImage != "" {
		t.Fatalf("应按属性顺序仅展示已启用的有效釉色: %+v", glaze)
	}
}
