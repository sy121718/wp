package builder

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	"go_wp/internal/builder/commerceport"
	"go_wp/internal/builder/extensions/checkoutform"
	cartdto "go_wp/internal/module/cart/dto"
	ordercontract "go_wp/internal/module/order/contract"
	orderdto "go_wp/internal/module/order/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/webtest"
)

// TestPublishedCommerceWriteFields 把本次发布产物实际能发出的原生字段交给字段扫描器；不请求数据库或业务服务器。
func TestPublishedCommerceWriteFields(t *testing.T) {
	for _, kind := range []string{"checkout", "returns"} {
		t.Run(kind, func(t *testing.T) {
			const project = "10000000-0000-4000-8000-000000000001"
			owner, dto := "orders_widget", reflect.TypeFor[orderdto.ReturnFormReq]()
			nodes := []*core.Node{probeNode("orders", "core.orderList", `{}`)}
			wantCheckout := map[string][]string{}
			if kind == "checkout" {
				owner, dto, nodes = "checkoutform", reflect.TypeFor[cartdto.CheckoutFormReq](), nil
				for _, id := range []string{"all", "required", "default"} {
					props := checkoutform.Props{CollectBilling: id == "all", ShowShippingProgress: id == "all"}
					want := []string{"projectId", "locale", "requestId", "couponCode", "quoteToken", "cancelUrl", "paymentMethod", "paymentSession", "paymentToken", "returnUrl"}
					if props.ShowShippingProgress {
						want = append(want, "shippingProgress")
					}
					for _, field := range ordercontract.CheckoutFormFields() {
						if id == "required" && !field.Required || id == "default" && (!field.DefaultOn || field.Group == ordercontract.CheckoutGroupBilling) {
							continue
						}
						want = append(want, field.Key)
						if id != "default" {
							props.Fields = append(props.Fields, checkoutform.Field{Key: field.Key})
						}
					}
					slices.Sort(want)
					wantCheckout[id] = want
					raw, err := json.Marshal(props)
					if err != nil {
						t.Fatal(err)
					}
					nodes = append(nodes, probeNode(id, "core.checkoutForm", string(raw)))
				}
			}
			compiled := crosscheckCompile(t, crosscheckSet(t), nodes, WithCompileMode(CompileModePublish), WithProjectID(project), WithLanguage("zh-CN"), WithUISources(realUISources(t)), WithRenderAttachment(commerceport.CheckoutOption(checkoutCountries())), WithRenderAttachment(commerceport.FeatureOption(projectcontract.FeatureShippingProgress)))
			samples := browserWriteFields(t, renderOrFatal(t, compiled))
			if len(samples) != 3 {
				t.Fatalf("%s 缺少就绪态或作者选项的样本：%v", kind, samples)
			}
			var endpoint string
			fields := map[string]bool{}
			for id, sample := range samples {
				if endpoint != "" && endpoint != sample.Endpoint {
					t.Fatal("样本来自不同端点")
				}
				endpoint = sample.Endpoint
				v, err := url.ParseQuery(sample.Body)
				if err != nil {
					t.Fatal(err)
				}
				names := make([]string, 0, len(v))
				for name := range v {
					names = append(names, name)
					fields[name] = true
				}
				slices.Sort(names)
				c := webtest.Context(nil, httptest.NewRecorder())
				c.SetRequest(httptest.NewRequest("POST", "/", strings.NewReader(sample.Body)))
				c.Request().Header.Set("Content-Type", "application/x-www-form-urlencoded")
				if kind == "checkout" {
					if !slices.Equal(names, wantCheckout[id]) {
						t.Fatalf("结算实例 %s：实际 %v，作者字段目录 %v", id, names, wantCheckout[id])
					}
					for name, values := range v {
						if len(values) != 1 {
							t.Fatalf("结算实例 %s 重复提交 %s", id, name)
						}
					}
					req, err := binding.Form[cartdto.CheckoutFormReq](c)
					if err != nil || req.ProjectID != project || req.RequestID == "" {
						t.Fatalf("结算实例 %s 真实 binder 拒绝或缺少定位头：%v", id, err)
					}
					if req.ShippingProgress != (id == "all") {
						t.Fatalf("结算实例 %s 免邮进度未按组件选择绑定", id)
					}
					if id == "all" {
						if req.Country != "US" || req.BillCountry != "JP" || req.ShipName != "样本-shipName" || req.BillName != "样本-billName" || req.Remark != "样本-remark" {
							t.Fatal("发布表单中的收货、账单和备注没有由真实表单钩子分别绑定")
						}
					}
				} else {
					want := map[string]struct{ ids, qty []string }{"none": {}, "both": {[]string{"71", "83"}, []string{"2", "3"}}, "second": {[]string{"83"}, []string{"3"}}}
					items, ok := want[id]
					if !ok || v.Has("items") {
						t.Fatalf("退货样本 %s 不是原生明细", id)
					}
					req, err := binding.Form[orderdto.ReturnFormReq](c)
					if err != nil || req.ProjectID != project || req.OrderID != 42 || req.RequestID == "" || req.Reason != "尺码" || !slices.Equal(req.ItemIDs, items.ids) || !slices.Equal(req.Quantities, items.qty) {
						t.Fatalf("退货样本 %s 原生请求 %q 未按所选明细配对绑定：%v", id, sample.Body, err)
					}
					for key, vals := range v {
						if key != "orderItemId" && key != "quantity" && len(vals) != 1 {
							t.Fatalf("退货样本 %s 重复提交表单头 %s", id, key)
						}
					}
				}
			}
			source, ok := core.OwnedTemplate(owner)
			if !ok || len(fields) == 0 {
				t.Fatal("缺少本次真实属主模板或字段样本")
			}
			proof, err := json.Marshal(map[string]any{"endpoint": endpoint, "dto": dto.PkgPath() + "." + dto.Name(), "fields": slices.Sorted(maps.Keys(fields)), "source": fmt.Sprintf("%x", sha256.Sum256([]byte(source)))})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("GOWP_NATIVE_FIELDS %s", proof)
		})
	}
}

type nativeWriteSample struct{ Endpoint, Body string }

// browserWriteFields 用系统已有的 Chromium 读取本地发布文档；驱动仅注入读事实与观测点，不安装依赖。
func browserWriteFields(t *testing.T, document string) map[string]nativeWriteSample {
	t.Helper()
	chrome := os.Getenv("GOWP_CHROME")
	if chrome == "" {
		for _, name := range []string{"google-chrome", "chromium", "chromium-browser"} {
			if path, err := exec.LookPath(name); err == nil {
				chrome = path
				break
			}
		}
	}
	if chrome == "" {
		t.Skip("没有已安装的 Chromium，未检查原生字段")
	}
	probe, err := os.ReadFile("testdata/commerce_write_fields.js")
	if err != nil {
		t.Fatal(err)
	}
	document = strings.Replace(document, "<head>", "<head><script>"+string(probe)+"</script>", 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, document)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	args := []string{"--headless", "--disable-gpu", "--disable-background-networking", "--no-first-run", "--no-proxy-server", "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1", "--user-data-dir=" + t.TempDir(), "--virtual-time-budget=4000", "--dump-dom", server.URL}
	if os.Getuid() == 0 {
		args = append([]string{"--no-sandbox"}, args...)
	}
	raw, err := exec.CommandContext(ctx, chrome, args...).Output()
	if err != nil {
		t.Fatalf("运行本机 Chromium 失败：%v", err)
	}
	dom, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	for n := range dom.Descendants() {
		if n.Data == "pre" && formFieldAttrs(n)["id"] == "observed-write-fields" && n.FirstChild != nil {
			var samples map[string]nativeWriteSample
			if err := json.Unmarshal([]byte(n.FirstChild.Data), &samples); err != nil {
				t.Fatalf("无有效字段证据：%s", n.FirstChild.Data)
			}
			return samples
		}
	}
	t.Fatal("Chromium 没有产出字段证据")
	return nil
}
