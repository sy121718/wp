package templates

import (
	"os"
	"regexp"
	"testing"
)

// 列表可以包含单次动作和新建表单，禁止按行展开整套编辑字段。
// 付款币种由服务按工程设置与选定账单给出，模板只绑定。
func TestCommerceFormBoundaries(t *testing.T) {
	for _, tc := range []struct{ path, forbidden, regression string }{
		{"admin/subscription/index.html", `(?s)<(?:details|div|tr)\b[^>]*x-for=["'][^"']+\bin\s+\.Plans["'][^>]*>.*?(?:<form\b|\{\{\s*yield\s+plan\w*\()`, `<details x-for="p in .Plans">{{yield planForm(plan=p)}}</details>`},
		{"admin/order/taxes.html", `(?s)<tr\b[^>]*x-for=["'][^"']+\bin\s+\.Taxes\.Rules["'][^>]*>.*?(?:action=["']/admin/order-taxes/save|name=["']rate["'])`, `<tr x-for="r in .Taxes.Rules"><details><form action="/admin/order-taxes/save">`},
		{"admin/purchase/drawers/purchase_payment_form.html", `\{\{\s*\w+\s*=\s*\w+\.Currency\b`, `{{payCurrency = b.Currency}}`},
		{"admin/purchase/drawers/purchase_bill_form.html", `(?i)name=["']currency["'][^>]*:?value=["']+\w{3}["']`, `name="currency" :value='"CNY"'`},
	} {
		src, err := os.ReadFile(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		re := regexp.MustCompile(tc.forbidden)
		if !re.MatchString(tc.regression) {
			t.Fatalf("未识别历史反例 %s", tc.path)
		}
		if re.Match(src) {
			t.Errorf("%s 不得逐行复制编辑表单或在抽屉推导默认币种", tc.path)
		}
	}
}
