package templates

import (
	"strings"
	"testing"
)

// 业务原文可能恰好等于有效的系统词条，切换语言也不能把它当作键。
func TestPurchaseReturnReasonStaysUserText(t *testing.T) {
	for _, lang := range []string{"zh-CN", "en-US"} {
		scope := groupDRenderScopeFor(lang)
		tr := scope.Translate
		scope.Translate = func(key, fallback string) string {
			if key == "commonCancel" {
				t.Errorf("%s 误把退货原因当作系统词条", lang)
			}
			return tr(key, fallback)
		}
		rows := []map[string]any{}
		for _, reason := range []string{"commonCancel", "<strong>退货</strong>", ""} {
			rows = append(rows, map[string]any{"ReturnNo": "R1", "Reason": reason, "BaseCurrency": "CNY", "BaseTotal": 1, "OperatorName": "test", "CreateTime": "2026-01-01"})
		}
		body, err := render(t, groupDSet(t), "admin/purchase/components/purchase_returns_panel.html", map[string]any{"Returns": rows}, scope)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{">commonCancel<", "&lt;strong&gt;退货&lt;/strong&gt;", ">—<"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s 缺少 %s", lang, want)
			}
		}
	}
}

func TestPurchaseReturnsEmptyKeepsHeader(t *testing.T) {
	body, err := render(t, groupDSet(t), "admin/purchase/components/purchase_returns_panel.html", map[string]any{"Returns": []any{}}, groupDRenderScopeFor("zh-CN"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<thead", "退货单号", `colspan="7"`, `role="status"`, "这张采购单还没有退货记录。"} {
		if !strings.Contains(body, want) {
			t.Errorf("退货空表缺少 %s，输出 %s", want, body)
		}
	}
}
