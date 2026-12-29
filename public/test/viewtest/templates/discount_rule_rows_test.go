package templates

import (
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
)

func TestDiscountRuleRowsShareDisabledPrototype(t *testing.T) {
	data := groupDData(map[string]any{
		"ProjectID": "project", "BaseCurrency": "CNY", "Editing": nil,
		"CondRows":    []orderdto.DiscountCondRowResp{{Kind: "legacy", Unknown: true, Values: "A<B"}},
		"ActRows":     []orderdto.DiscountActRowResp{{Kind: "bogo", BuyQty: "3", GetQty: "2", GetPct: "90"}},
		"CondOptions": []orderdto.DiscountOptionResp{},
		"ActOptions":  []orderdto.DiscountOptionResp{{Value: "bogo", LabelKey: "discAct", LabelFallback: "优惠动作", PlaceholderKey: "drPhBuy", PlaceholderText: "买几件"}},
	})
	out, err := render(t, groupDSet(t), "admin/order/drawers/discount_rule_form.html", data, groupDRenderScope())
	if err != nil {
		t.Fatal(err)
	}
	for _, mark := range []string{`value="legacy"`, `value="A&lt;B"`, `value="3"`, `value="2"`, `value="90"`, `<fieldset hidden disabled data-dr-tpl="cond">`, `<fieldset hidden disabled data-dr-tpl="act">`} {
		if strings.Count(out, mark) != 1 {
			t.Errorf("编辑值或原型 %q 输出次数错误", mark)
		}
	}
	for _, mark := range []string{`name="condKind"`, `name="actKind"`, `name="actGetPct"`, `data-wb-native`, `value="bogo"`} {
		if strings.Count(out, mark) != 2 {
			t.Errorf("%q 应在原型与现有行中各出现一次", mark)
		}
	}
	if strings.Contains(out, "<template") {
		t.Fatal("远程抽屉禁止运行时 template")
	}
}
