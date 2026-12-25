package paymenthttp

import (
	"os"
	"strings"
	"testing"
)

// 支付后台三个页面 + 三个抽屉的静态契约：
//
//	· 设置页是「渠道卡片网格」而不是表单页 —— 卡面必须有配置抽屉入口与测试连接写表单；
//	· 列表页空态整行进 tbody（colspan 与表头列数一致）、金额走 money()、时间走 formatTime()；
//	· 详情抽屉是只读片段（data-drawer-fragment + data-drawer-readonly），且不带写表单。
func TestPaymentAdminTemplatesContract(t *testing.T) {
	cases := []struct {
		file     string
		contains []string
		absent   []string
	}{
		{
			file: "settings.html",
			contains: []string{
				`queryURL("/admin/payments/settings/form", "project"`,
				`/admin/payments/settings/test`,
				`data-write`, `{{csrfField()}}`,
				`{{t(ch.LabelKey, ch.Title)}}`,
			},
		},
		{
			file: "transactions.html",
			contains: []string{
				`<table x-table`, `x-row-actions`, `x-empty-cell`,
				`{{row.Currency}} {{row.AmountText}}`,
				`{{formatTime(row.CreateTime)}}`,
				`queryURL("/admin/payments/transactions/detail", "project"`,
			},
			absent: []string{`money(row.AmountMinor`},
		},
		{
			file: "webhooks.html",
			contains: []string{
				`<table x-table`, `x-empty-cell`, `{{formatTime(row.CreateTime)}}`,
				`queryURL("/admin/payments/webhooks/detail", "project"`,
			},
			// 列表页不再铺报文原文：原文只在详情抽屉里展示。
			absent: []string{`{{row.PayloadText}}`},
		},
		{
			file:     "drawers/transaction_detail.html",
			contains: []string{`data-drawer-fragment`, `data-drawer-readonly`, `{{tx.Currency}} {{tx.AmountText}}`, `{{tx.Currency}} {{tx.FeeFixedText}}`},
			absent:   []string{`data-write`, `<form`, `money(tx.AmountMinor`},
		},
		{
			file:     "drawers/webhook_detail.html",
			contains: []string{`data-drawer-fragment`, `data-drawer-readonly`, `{{log.PayloadText}}`, `log.Direction == "outbound_api"`},
			absent:   []string{`data-write`, `<form`},
		},
		{
			file:     "drawers/channel_config_form.html",
			contains: []string{`<form x-drawer`, `</form>`, `name="fieldKey"`, `name="fieldValue"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			raw, err := os.ReadFile("../../../../templates/admin/payment/" + tc.file)
			if err != nil {
				t.Fatalf("读取模板 %s: %v", tc.file, err)
			}
			body := string(raw)
			if tc.file == "drawers/channel_config_form.html" && (strings.Count(body, "<form") != 1 || strings.Count(body, "</form>") != 1) {
				t.Error("渠道抽屉必须只有一个原生表单")
			}
			for _, want := range tc.contains {
				if !strings.Contains(body, want) {
					t.Errorf("%s 缺少 %q", tc.file, want)
				}
			}
			for _, unwanted := range tc.absent {
				if strings.Contains(body, unwanted) {
					t.Errorf("%s 不应出现 %q", tc.file, unwanted)
				}
			}
		})
	}
}
