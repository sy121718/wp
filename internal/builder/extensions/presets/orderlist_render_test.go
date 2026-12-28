package presets

import (
	"context"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/optional"
	json "go_wp/pkg/jsonx"
	"strings"
	"testing"
)

func TestOrderListCompilesPrivateReadsAndHTMLReturnForm(t *testing.T) {
	set, err := templates.NewComponentSet("../../../../internal/templates/components")
	if err != nil {
		t.Fatal(err)
	}
	doc := []byte(`{"schemaVersion":1,"settings":{"layout":{"mode":"full"}},"root":[{"id":"orders-a","type":"core.orderList","props":{"title":"我的订单记录","showTitle":true,"pageSize":5}},{"id":"orders-b","type":"core.orderList","props":{}}]}`)
	page, err := builder.ParsePage(doc)
	if err != nil {
		t.Fatal(err)
	}
	cp, err := builder.Compile(page, builder.WithCompileMode(builder.CompileModePublish), builder.WithComponentSet(set), builder.WithProjectID("project"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-component-instance="orders-a"`, `data-component-instance="orders-b"`, `data-site-view="ordersList"`, `/api/site/orders?`, `limit=5`, `data-component-part="list"`, `data-component-part="detail"`, `data-component-part="return"`, `data-component-part="result"`, `action="/api/site/orders/ui/returns"`, `data-write-target="result" data-write-swap="innerHTML"`, `data-orders-receipt data-write-result`, `data-write-session="visitor"`, `data-orders-fields disabled`, `name="orderItemId" disabled`, `name="quantity"`, `我的订单记录`} {
		if !strings.Contains(cp.HTML, want) {
			t.Errorf("缺完整静态流程 %s", want)
		}
	}
	for _, bad := range []string{`/_fragments/`, `hx-get=`, `/account`, `href="/login"`, `costPrice`} {
		if strings.Contains(cp.HTML, bad) {
			t.Errorf("残留旧接线 %s", bad)
		}
	}
}

func TestOrderPresetHasAccountAndOwnOrderTargets(t *testing.T) {
	raw, err := (BusinessPresetRegistry{}).ResolvePreset(context.Background(), "commerce.orders", 1)
	if err != nil {
		t.Fatal(err)
	}
	page, err := builder.ParsePage(json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	set, err := templates.NewComponentSet("../../../../internal/templates/components")
	if err != nil {
		t.Fatal(err)
	}
	cp, err := builder.Compile(page, builder.WithCompileMode(builder.CompileModePublish), builder.WithProjectID("project"), builder.WithComponentSet(set))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-component-action="login"`, `data-action-instance="orders-account"`, `data-action-part="login"`, `data-component-action="authenticated"`, `data-action-kind="local"`, `data-action-part="account"`} {
		if !strings.Contains(cp.HTML, want) {
			t.Errorf("默认流程未连接 %s", want)
		}
	}
}

func TestOrderToolsCompileAtComponentScope(t *testing.T) {
	set, err := templates.NewComponentSet("../../../../internal/templates/components")
	if err != nil {
		t.Fatal(err)
	}
	doc := []byte(`{"settings":{"layout":{"mode":"full"}},"root":[{"id":"single","type":"core.orderList","props":{"showOrderTracking":true,"showReorder":true},"actions":{"cart":{"kind":"instance","nodeId":"shop-cart","partKey":"cart"}}},{"id":"plain","type":"core.orderList","props":{}},{"id":"shop-cart","type":"core.cartIcon","props":{"mode":"inline"}}]}`)
	page, err := builder.ParsePage(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []optional.Options{{}, {OrderTracking: true}, {Reorder: true}, {OrderTracking: true, Reorder: true}} {
		cp, err := builder.Compile(page, builder.WithCompileMode(builder.CompileModePublish), builder.WithComponentSet(set), builder.WithProjectID("project"), builder.WithRenderAttachment(optional.Option(o)))
		if err != nil {
			t.Fatal(err)
		}
		_, script := cp.Features.Attrs()["data-order-tools"]
		enabled := o.Reorder || o.OrderTracking
		if script != enabled || strings.Contains(cp.HTML, `data-read-src="/api/site/orders/ui/tools?`) != enabled || strings.Contains(cp.HTML, "order-tools-plain") || strings.Contains(cp.HTML, `data-component-action="cart"`) != o.Reorder || strings.Contains(cp.HTML, "tracking=true") != o.OrderTracking || strings.Contains(cp.HTML, "reorder=true") != o.Reorder {
			t.Fatalf("组件能力未隔离 %+v，脚本=%t", o, script)
		}
	}
}
