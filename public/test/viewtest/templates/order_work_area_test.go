package templates

import (
	"strings"
	"testing"

	orderdto "go_wp/internal/module/order/dto"
	"go_wp/pkg/view"
	"golang.org/x/net/html"
)

func TestOrderDetailActivityAndProductSnapshot(t *testing.T) {
	const page = "admin/order/order_detail.html"
	data := adminSalesAccessCases()[page].data
	order := data["Order"].(*orderdto.OrderDetailResp)
	order.Head.Status = "paid"
	order.Logs = append(order.Logs, &orderdto.StatusLogResp{
		FromStatus: "pending", ToStatus: "paid", OperatorType: "system", Remark: "到账 <确认>", CreateTime: order.Head.CreateTime,
	})
	data["Blocks"].(*orderdto.OrderEBlockViews).Actions = orderdto.OrderActions{CanAdjustItems: true, CanDispatch: true}
	for _, allow := range []bool{true, false} {
		data["canAccess"] = func(string, ...string) bool { return allow }
		data["resource"] = func(path, method string) *view.Resource {
			if allow {
				return &view.Resource{URL: path, Title: path}
			}
			return nil
		}
		root := templateDOM(t, page, data)
		side := firstNode(root, func(n *html.Node) bool { return peClass(n, "work-side") })
		body := firstNode(root, func(n *html.Node) bool { return peClass(n, "work-body") })
		if side == nil || body == nil {
			t.Fatal("订单详情缺少正文或右栏")
		}
		history := firstNode(side, func(n *html.Node) bool { return peEl(n, "ol") && peClass(n, "work-history") })
		if history == nil || len(peKids(history)) != len(order.Logs) {
			t.Fatal("右栏应保留同一状态下的每一条日志")
		}
		text := strings.Join(strings.Fields(peText(history)), " ")
		for _, want := range []string{"待付款 → 待处理", "后台 小周", "库存预占成功", "到账 <确认>"} {
			if !strings.Contains(text, want) {
				t.Errorf("订单日志缺少 %q，实际为 %q", want, text)
			}
		}
		if strings.Count(text, "→") != 1 {
			t.Fatal("创建或备注被误标成状态变化")
		}
		if !strings.Contains(peText(body), "桌面音响") || !strings.Contains(peText(body), "DEMO-01") {
			t.Fatal("无论有无商品访问权限，都应显示下单时的商品快照")
		}
		for _, target := range []struct {
			root       *html.Node
			attr, path string
		}{
			{body, "href", "/admin/products/detail?"},
			{body, "data-drawer-src", "/admin/orders/items-adjust-form?"},
			{side, "data-drawer-src", "/admin/orders/dispatch-form?"},
		} {
			link := firstNode(target.root, func(n *html.Node) bool { return strings.HasPrefix(peAttr(n, target.attr), target.path) })
			if (link != nil) != allow {
				t.Errorf("授权 %v 时 %s 的位置或可见性错误", allow, target.path)
			}
		}
	}
}

func TestOrderSettingsSeparateSaves(t *testing.T) {
	const page = "admin/order/order_settings.html"
	data := adminSalesAccessCases()[page].data
	for _, grant := range []string{"/api/order/update", "/admin/orders/settings/notify/save"} {
		data["canAccess"] = func(path string, method ...string) bool {
			return path == grant && len(method) == 1 && method[0] == "POST"
		}
		root := templateDOM(t, page, data)
		for _, target := range []struct {
			id, action, grant string
			fields            []string
		}{
			{"order-settings-form", "/admin/orders/settings/save", "/api/order/update", []string{"unpaidCancelMinutes", "returnWindowDays", "orderNoPrefix"}},
			{"order-notify-settings-form", "/admin/orders/settings/notify/save", "/admin/orders/settings/notify/save", []string{"paidTemplate"}},
		} {
			forms := formsByPostAction(root, target.action)
			if len(forms) != 1 || peAttr(forms[0], "id") != target.id || !peHasAttr(forms[0], "data-write-reload") {
				t.Fatalf("缺少独立的保存表单 %s", target.id)
			}
			editable := grant == target.grant
			for _, name := range target.fields {
				field := firstNode(forms[0], func(n *html.Node) bool { return peAttr(n, "name") == name })
				if field == nil || peHasAttr(field, "disabled") == editable {
					t.Errorf("授权 %s 时字段 %s 的表单或读写状态错误", grant, name)
				}
			}
			buttons := peAll(root, func(n *html.Node) bool {
				return peEl(n, "button") && peAttr(n, "type") == "submit" && peAttr(n, "form") == target.id
			})
			if !editable && len(buttons) > 0 {
				t.Errorf("未授权的保存按钮 %s 可见", target.id)
			}
			if editable && (len(buttons) != 1 || peUp(buttons[0], func(n *html.Node) bool { return peClass(n, "work-actions") }) == nil) {
				t.Errorf("操作区应仅有一个提交到 %s 的保存按钮", target.id)
			}
		}
	}
}

func TestOrderDetailSectionLinksMatchVisibleContent(t *testing.T) {
	const page = "admin/order/order_detail.html"
	for _, full := range []bool{false, true} {
		data := adminSalesAccessCases()[page].data
		if full {
			blocks := data["Blocks"].(*orderdto.OrderEBlockViews)
			blocks.Tracking = []orderdto.TrackingEvent{{TrackingNo: "TRACK-1"}}
			blocks.Profit = &orderdto.OrderProfitView{}
			blocks.Frozen = true
			blocks.Actions = orderdto.OrderActions{CanAdjustCompleted: true}
			data["DiscountDetails"] = []*orderdto.OrderDiscountDetailResp{{RuleName: "优惠"}}
			data["CustomerHistory"] = &orderdto.CustomerOrderHistoryResp{MatchedBy: "email", OrderCount: 1}
		} else {
			data["Order"].(*orderdto.OrderDetailResp).Head.Attribution = nil
			data["Blocks"] = (*orderdto.OrderEBlockViews)(nil)
		}
		root := templateDOM(t, page, data)
		nav := firstNode(root, func(n *html.Node) bool { return peClass(n, "work-nav") })
		if nav == nil {
			t.Fatal("缺少订单详情分区目录")
		}
		for _, target := range []string{"overview", "items", "customer", "actions", "history", "source", "discounts", "amounts", "packages", "tracking", "cost-adj-widget", "fees", "returns", "corrections", "adjustments", "customer-history"} {
			id := "od-" + target
			want := full || target == "overview" || target == "items" || target == "customer" || target == "actions" || target == "history"
			linked := firstNode(nav, func(n *html.Node) bool { return n.Parent == nav && peAttr(n, "href") == "#"+id }) != nil
			shown := firstNode(root, func(n *html.Node) bool { return peAttr(n, "id") == id }) != nil
			if linked != want || shown != want {
				t.Errorf("区域 %s 应展示 %v，实际目录 %v，正文 %v", id, want, linked, shown)
			}
		}
	}
}
