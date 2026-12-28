package customerhttp

import (
	"os"
	"strings"
	"testing"

	customerdto "go_wp/internal/module/customer/dto"
	customerservice "go_wp/internal/module/customer/service"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
)

// 高级筛选里的每一个维度都必须计入筛选态：
// 漏一个就会出现「明显筛过了，空态却说还没有任何客户」。
func TestCustomerFilterActiveCoversEveryDimension(t *testing.T) {
	base := customerdto.CustomerFilter{Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll}
	if customerservice.CustomerListFacts(nil, base).FilterActive {
		t.Fatal("空筛选不该判为筛选态")
	}
	cases := map[string]customerdto.CustomerFilter{
		"keyword":       {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll, Keyword: "  alice "},
		"status":        {Status: 1, EmailVerified: usercontract.EmailVerifiedAll},
		"emailVerified": {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedYes},
		"locked":        {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll, Locked: true},
		"segment":       {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll, Segment: "new"},
		"segmentFrom":   {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll, SegmentFrom: "2026-01-01"},
		"segmentTo":     {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll, SegmentTo: "2026-02-01"},
		"minOrders":     {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll, MinOrders: 2},
		"rfm":           {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll, RfmSegment: "vip"},
		"activity":      {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll, Activity: "active"},
		"churn":         {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll, Churn: "yellow"},
		"tier":          {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll, TierID: 4},
		"registeredFrom": {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll,
			RegisteredFrom: "2026-01-01"},
		"registeredTo": {Status: userenums.StatusAll, EmailVerified: usercontract.EmailVerifiedAll,
			RegisteredTo: "2026-01-31"},
	}
	for name, filter := range cases {
		if !customerservice.CustomerListFacts(nil, filter).FilterActive {
			t.Errorf("维度 %s 未被判为筛选态", name)
		}
	}
}

// 新建客户抽屉与回执片段的静态契约：入口端点、字段名、一次性口令的呈现方式。
func TestCustomerCreateTemplatesContract(t *testing.T) {
	drawer, err := os.ReadFile("../../../../templates/admin/user/drawers/customer_form.html")
	if err != nil {
		t.Fatalf("读取抽屉模板：%v", err)
	}
	body := string(drawer)
	for _, want := range []string{
		`<form x-drawer`, `</form>`,
		`action="/api/customer/create"`,
		`name="email"`, `name="username"`, `name="displayName"`, `name="phone"`, `name="password"`, `name="remark"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("抽屉模板缺少 %q", want)
		}
	}
	if strings.Count(body, "<form") != 1 || strings.Count(body, "</form>") != 1 {
		t.Error("抽屉必须只有一个原生表单")
	}

	result, err := os.ReadFile("../../../../templates/admin/user/components/customer_created.html")
	if err != nil {
		t.Fatalf("读取回执模板：%v", err)
	}
	out := string(result)
	// 口令是否回显由 TestCustomerCreateEndpoint 覆盖，这里只核对复制按钮与唯一口令目标。
	for _, want := range []string{`data-copy="#customer-created-password"`, `id="customer-created-password"`, `{{.Password}}`} {
		if strings.Count(out, want) != 1 {
			t.Errorf("回执模板应有唯一的 %q", want)
		}
	}
}
