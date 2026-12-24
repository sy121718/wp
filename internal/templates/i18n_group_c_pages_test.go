package templates

import (
	"testing"

	jet "go_wp/pkg/view/engine"
	viewjet "go_wp/pkg/view/jet"
)

func TestGroupCPagesParse(t *testing.T) {
	loader := testTemplateLoader()
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	injectGlobals(set)
	files := []string{
		"admin/order/coupons", "admin/order/aftersales", "admin/order/return_detail", "admin/order/orders",
		"admin/user/customers",
		"admin/user/customer_detail", "admin/mail/mail", "admin/mail/mail_templates",
		"admin/mail/mail_contacts", "admin/mail/mail_campaigns", "admin/mail/mail_campaign",
		"admin/mail/mail_automation", "admin/mail/mail_automation_runs",
		"admin/mail/mail_automation_run", "admin/mail/mail_automation_canvas",
	}
	for _, f := range files {
		if _, err := set.GetTemplate(f); err != nil {
			t.Fatalf("%s 解析失败: %v", f, err)
		}
	}
}
