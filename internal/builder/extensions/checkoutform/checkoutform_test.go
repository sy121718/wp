package checkoutform

import (
	commerceport "go_wp/internal/builder/commerceport"
	"strings"
	"testing"

	ordercontract "go_wp/internal/module/order/contract"
	"go_wp/pkg/builder/core"
)

func testContext() *core.RenderContext {
	ctx := &core.RenderContext{ProjectID: "p-42", Lang: "en-US"}
	commerceport.SetCheckout(ctx, commerceport.CheckoutInput{
		Countries:      []commerceport.CheckoutCountry{{Code: "CN", Label: "China"}, {Code: "US", Label: "United States"}},
		DefaultCountry: "CN",
	})
	return ctx
}

func mustRequired() []Field {
	fields := []Field{}
	for _, f := range ordercontract.CheckoutFormFields() {
		if f.Required {
			fields = append(fields, Field{Key: f.Key})
		}
	}
	return fields
}

func fullSelection() []Field {
	fields := []Field{}
	for _, f := range ordercontract.CheckoutFormFields() {
		fields = append(fields, Field{Key: f.Key})
	}
	return fields
}

func withFields(extra ...Field) []Field {
	return append(mustRequired(), extra...)
}

func TestValidateExtra(t *testing.T) {
	tests := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"空字段列表（用默认勾选）合法", &Props{}, false},
		{"仅必填字段合法", &Props{Fields: mustRequired()}, false},
		{"全部字段合法", &Props{Fields: fullSelection()}, false},
		{"非法 key 拒绝", &Props{Fields: withFields(Field{Key: "nickname"})}, true},
		{"大小写不合法的 key 拒绝", &Props{Fields: withFields(Field{Key: "Email"})}, true},
		{"空 key 拒绝", &Props{Fields: withFields(Field{Key: ""})}, true},
		{"系统字段（不进表单）拒绝", &Props{Fields: withFields(Field{Key: "requestId"})}, true},
		{"重复 key 拒绝", &Props{Fields: withFields(Field{Key: "province"}, Field{Key: "province"})}, true},
		{"必填字段缺失拒绝", &Props{Fields: []Field{{Key: "email"}, {Key: "name"}, {Key: "phone"}}}, true},
		{"标签超长拒绝", &Props{Fields: withFields(Field{Key: "province", Label: strings.Repeat("字", maxLabelLen+1)})}, true},
		{"占位提示超长拒绝", &Props{Fields: withFields(Field{Key: "province", Placeholder: strings.Repeat("字", maxPlaceholderLen+1)})}, true},
		{"提交文字超长拒绝", &Props{SubmitLabel: strings.Repeat("字", maxSubmitLabelLen+1)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateExtra(tt.props, "cf1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateExtra(%+v) err=%v, wantErr=%v", tt.props, err, tt.wantErr)
			}
		})
	}
}

func TestValidateExtraFieldCountLimit(t *testing.T) {
	fields := mustRequired()
	for len(fields) < maxFields+1 {

		fields = append(fields, Field{Key: "zip"})
	}
	if err := validateExtra(&Props{Fields: fields}, "cf1"); err == nil {
		t.Fatalf("字段数 %d 应被拒绝（上限 %d）", len(fields), maxFields)
	}
}

func TestResolveSelectionDefaults(t *testing.T) {
	selected, err := resolveSelection(&Props{})
	if err != nil {
		t.Fatalf("resolveSelection: %v", err)
	}
	got := map[string]bool{}
	for _, f := range selected {
		got[f.Key] = true
	}
	for _, f := range ordercontract.CheckoutFormFields() {
		if f.Required && !got[f.Key] {
			t.Errorf("默认选择缺少必填字段 %q", f.Key)
		}
		if f.DefaultOn && !got[f.Key] {
			t.Errorf("默认选择缺少默认勾选字段 %q", f.Key)
		}
	}

	for _, key := range []string{"shipName", "shipPhone"} {
		if got[key] {
			t.Errorf("默认选择不该包含 %q（缺省沿用联系人）", key)
		}
	}
}

func TestBuildViewWithoutProjectID(t *testing.T) {
	view, err := BuildView(&Props{}, &core.RenderContext{})
	if err != nil {
		t.Fatalf("缺工程 id 不该报错，得到: %v", err)
	}
	if !view.Unavailable {
		t.Fatal("缺工程 id 应渲染不可用提示")
	}
	if len(view.Groups) != 0 {
		t.Fatalf("提示分支不该渲染字段，得到 %d 组", len(view.Groups))
	}
	attrs, classes := view.DeclareFeatures()
	if len(attrs) != 0 || len(classes) != 0 {
		t.Fatalf("提示分支不该登记任何运行时特征，得到 %v / %v", attrs, classes)
	}
}

func TestBuildViewMissingCountries(t *testing.T) {
	ctx := &core.RenderContext{ProjectID: "p-1"}
	_, err := BuildView(&Props{Fields: withFields(Field{Key: "country"})}, ctx)
	if err == nil {
		t.Fatal("表单含国家字段、未注入国家清单时应报错")
	}
	if !strings.Contains(err.Error(), "国家") {
		t.Fatalf("错误信息应点明国家清单缺失，得到: %v", err)
	}
}

func TestBuildViewNoCountryFieldNeedsNoCountries(t *testing.T) {
	ctx := &core.RenderContext{ProjectID: "p-1"}
	fields := []Field{}
	for _, f := range ordercontract.CheckoutFormFields() {
		if f.Type == ordercontract.CheckoutFieldCountry {
			continue
		}
		fields = append(fields, Field{Key: f.Key})
	}
	if _, err := BuildView(&Props{Fields: fields}, ctx); err != nil {
		t.Fatalf("不含国家字段时不该因缺国家清单报错: %v", err)
	}
}

func TestBuildViewGroupsOrderAndBillingSwitch(t *testing.T) {
	ctx := &core.RenderContext{ProjectID: "p-1", Lang: "zh-CN"}
	commerceport.SetCheckout(ctx, commerceport.CheckoutInput{
		Countries:      []commerceport.CheckoutCountry{{Code: "CN", Label: "中国"}, {Code: "US", Label: "美国"}},
		DefaultCountry: "CN",
	})
	fields := withFields(Field{Key: "country"}, Field{Key: "billAddress"})

	view, err := BuildView(&Props{Fields: fields}, ctx)
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if len(view.Groups) == 0 {
		t.Fatal("应至少有一个分组")
	}
	if got := view.Groups[0].Key; got != ordercontract.CheckoutGroupContact {
		t.Fatalf("首个分组应为联系信息，得到 %q", got)
	}
	for _, g := range view.Groups {
		if g.Key == ordercontract.CheckoutGroupBilling {
			t.Fatalf("未开账单地址时不该渲染账单组: %+v", g)
		}
	}

	shipping := groupOf(view.Groups, ordercontract.CheckoutGroupShipping)
	if shipping == nil || len(shipping.Fields) == 0 {
		t.Fatal("应有收货地址分组")
	}
	if shipping.Fields[0].Key != "address" || shipping.Fields[1].Key != "country" {
		t.Fatalf("收货组应按作者配置的顺序渲染（address → country）: %+v", shipping.Fields)
	}

	view, err = BuildView(&Props{Fields: fields, CollectBilling: true}, ctx)
	if err != nil {
		t.Fatalf("BuildView(collectBilling): %v", err)
	}
	if groupOf(view.Groups, ordercontract.CheckoutGroupBilling) == nil {
		t.Fatal("开启账单地址后应渲染账单组")
	}
}

func TestBuildViewCountryOptionSelected(t *testing.T) {
	ctx := &core.RenderContext{ProjectID: "p-1"}
	commerceport.SetCheckout(ctx, commerceport.CheckoutInput{
		Countries:      []commerceport.CheckoutCountry{{Code: "CN", Label: "中国"}, {Code: "US", Label: "美国"}},
		DefaultCountry: "us",
	})
	view, err := BuildView(&Props{Fields: withFields(Field{Key: "country"})}, ctx)
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	var country *FieldView
	for i := range view.Groups {
		for j := range view.Groups[i].Fields {
			if view.Groups[i].Fields[j].Key == "country" {
				country = &view.Groups[i].Fields[j]
			}
		}
	}
	if country == nil {
		t.Fatal("找不到国家字段")
	}
	if len(country.Options) != 2 {
		t.Fatalf("国家选项数量应为 2，得到 %d", len(country.Options))
	}
	if country.Options[0].Selected || !country.Options[1].Selected {
		t.Fatalf("默认国家应为 US（大小写不敏感）: %+v", country.Options)
	}

	checkout := commerceport.CheckoutOf(ctx)
	checkout.DefaultCountry = "ZZ"
	commerceport.SetCheckout(ctx, checkout)
	view, err = BuildView(&Props{Fields: withFields(Field{Key: "country"})}, ctx)
	if err != nil {
		t.Fatalf("BuildView(未知默认国家): %v", err)
	}
	for _, g := range view.Groups {
		for _, f := range g.Fields {
			for _, o := range f.Options {
				if o.Selected {
					t.Fatalf("默认国家不在字典里时不该预选任何项: %+v", o)
				}
			}
		}
	}
}

func TestBuildViewRequiredCanOnlyTighten(t *testing.T) {
	ctx := &core.RenderContext{ProjectID: "p-1"}
	fields := withFields(Field{Key: "zip", Required: true})
	for i := range fields {
		if fields[i].Key == "email" {
			fields[i].Required = false
		}
	}
	view, err := BuildView(&Props{Fields: fields}, ctx)
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	required := map[string]bool{}
	for _, g := range view.Groups {
		for _, f := range g.Fields {
			required[f.Key] = f.Required
		}
	}
	if !required["email"] {
		t.Fatal("清单必填项不能被放松（email 仍应为 required）")
	}
	if !required["zip"] {
		t.Fatal("作者可以把可选字段加严为必填（zip）")
	}
}

func TestBuildViewCheckoutProjectAndLocale(t *testing.T) {
	ctx := testContext()
	view, err := BuildView(&Props{}, ctx)
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	if view.ProjectID != "p-42" || view.Locale != "en-US" {
		t.Fatalf("结算工程、语言及同源购物车读取不一致: %+v", view)
	}
	if view.SubmitLabel != "" {
		t.Fatalf("作者没填提交文字时应留空，让模板用词条兜底，得到 %q", view.SubmitLabel)
	}
	if got, _ := Widget.Spec.DefaultProps["submitLabel"].(string); got != DefaultSubmitLabel {
		t.Fatalf("检查器默认值应与 DefaultSubmitLabel 一致，得到 %q", got)
	}
}

func TestDeclareFeatures(t *testing.T) {
	ctx := testContext()
	view, err := BuildView(&Props{}, ctx)
	if err != nil {
		t.Fatalf("BuildView: %v", err)
	}
	attrs, classes := view.DeclareFeatures()
	for _, want := range []string{"data-write", "data-site-read", "data-site-cart"} {
		if !contains(attrs, want) {
			t.Errorf("表单分支应登记 %q，得到 %v", want, attrs)
		}
	}
	for _, want := range []string{"btn", "btn-primary", "form-input", "form-select", "form-textarea"} {
		if !contains(classes, want) {
			t.Errorf("结算应声明公共控件 %q，得到 %v", want, classes)
		}
	}
}

func TestFieldCatalogAlignedWithCheckoutChain(t *testing.T) {

	want := []string{
		"email", "name", "phone",
		"shipName", "shipPhone", "country", "province", "city", "district", "address", "zip",
		"remark",
		"billName", "billPhone", "billCountry", "billProvince", "billCity", "billDistrict", "billAddress", "billZip",
		"requestId", "locale",
	}
	got := map[string]bool{}
	for _, f := range ordercontract.CheckoutFields() {
		got[f.Key] = true
	}
	for _, key := range want {
		if !got[key] {
			t.Errorf("字段清单缺少结算链路会收的参数 %q", key)
		}
	}
	if len(got) != len(want) {
		t.Errorf("字段清单有 %d 项、结算链路收 %d 项（多出来的必须能说出谁读它）", len(got), len(want))
	}

	for _, forbidden := range []string{"shippingTotal", "total", "subtotal", "discountTotal", "userId", "user", "paid"} {
		if got[forbidden] {
			t.Errorf("字段库不该包含 %q（金额与归属是收银台上的东西，不能让客户端填）", forbidden)
		}
	}
}

func groupOf(groups []GroupView, key string) *GroupView {
	for i := range groups {
		if groups[i].Key == key {
			return &groups[i]
		}
	}
	return nil
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
