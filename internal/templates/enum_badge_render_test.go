package templates

import (
	"bytes"
	"strings"
	"testing"

	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"

	"go_wp/pkg/view/ui"
)

// TestEnumBadgePartialDecidesTone 验证枚举徽标的档位由真实 Jet 片段按 Kind+Value 判定：
// 业务层只交枚举取值与已取好词的文案，配色不回到 service/enums。
func TestEnumBadgePartialDecidesTone(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)

	render := func(props ui.EnumBadgeProps) string {
		t.Helper()
		tpl, err := set.GetTemplate("admin/partials/enum_badge.html")
		if err != nil {
			t.Fatalf("解析 enum_badge 片段失败：%v", err)
		}
		vars := make(jet.VarMap)
		vars.Set("t", TranslateFunc("zh-CN"))
		var buf bytes.Buffer
		if err := tpl.Execute(&buf, vars, props); err != nil {
			t.Fatalf("渲染 enum_badge 片段失败：%v", err)
		}
		return buf.String()
	}

	cases := []struct {
		name string
		in   ui.EnumBadgeProps
		want string
	}{
		{"订单完结取 ok", ui.NewEnumBadge("orderStatus", "completed", "完结"), "badge-ok"},
		{"订单待付款取 warn", ui.NewEnumBadge("orderStatus", "pending", "待付款"), "badge-warn"},
		{"订单失败取 danger", ui.NewEnumBadge("orderStatus", "failed", "失败"), "badge-danger"},
		{"退货待审核取 warn", ui.NewEnumBadge("returnStatus", "requested", "待审核"), "badge-warn"},
		{"优惠券已过期取 danger", ui.NewEnumBadge("couponState", "expired", "已过期"), "badge-danger"},
		{"未知枚举落 mute", ui.NewEnumBadge("unknownKind", "whatever", "未知"), "badge-mute"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			got := render(c.in)
			if !strings.Contains(got, c.want) {
				t.Fatalf("期望档位 %s，实际 %q", c.want, got)
			}
			if !strings.Contains(got, c.in.Label) {
				t.Fatalf("徽标文案丢失：%q", got)
			}
		})
	}
}
