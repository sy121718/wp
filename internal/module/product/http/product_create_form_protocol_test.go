package producthttp

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/view/jet"
)

const createFormPath = "../../../templates/admin/product/components/product_create_form.html"

func readCreateForm(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(createFormPath)
	if err != nil {
		t.Fatalf("读建表单模板失败: %v", err)
	}
	page := string(raw)

	idAt := strings.Index(page, `id="product-create-form"`)
	if idAt < 0 {
		t.Fatal("建表单模板里找不到 id=product-create-form")
	}
	start := strings.LastIndex(page[:idAt], "<form")
	if start < 0 {
		t.Fatal("建表单模板里找不到 <form 起始标签")
	}
	end := strings.Index(page[start:], "</form>")
	if end < 0 {
		t.Fatal("建表单模板里找不到表单的闭合标签")
	}
	return page[start : start+end]
}

func formFieldNames(form string) map[string]bool {
	names := map[string]bool{}
	for _, m := range regexp.MustCompile(`name="([^"]+)"`).FindAllStringSubmatch(form, -1) {
		names[m[1]] = true
	}
	delete(names, "csrf_token")
	return names
}

func stripJetComments(src string) string {
	re := regexp.MustCompile("(?s)\\{\\*.*?\\*\\}")
	return re.ReplaceAllString(src, "")
}

func TestProductCreateFormFieldsMatchCreateReq(t *testing.T) {
	form := readCreateForm(t)

	if !strings.Contains(form, `method="post" action="/api/product/create"`) {
		t.Fatal("建表单必须声明真实 POST 写端点")
	}
	if !strings.Contains(form, `data-write-nav="[data-product-created-link]"`) {
		t.Error("导航必须引用 Jet 成功片段中的链接，不是 URL 插值串")
	}

	allowed := map[string]bool{}
	typ := reflect.TypeOf(productdto.CreateReq{})
	for i := 0; i < typ.NumField(); i++ {
		tag := typ.Field(i).Tag.Get("form")
		if tag == "" || tag == "-" {
			continue
		}
		name := strings.SplitN(tag, ",", 2)[0]
		if name != "" && name != "-" {
			allowed[name] = true
		}
	}

	names := formFieldNames(form)
	for name := range names {
		if !allowed[name] {
			t.Errorf("表单字段 name=%q 在 CreateReq 里没有对应的原生 form tag", name)
		}
	}

	for _, want := range []string{
		"projectId", "name", "slug", "sku", "productType",
		"defaultPrice", "attributeIds",
	} {
		if !names[want] {
			t.Errorf("建表单缺少协议字段 name=%q", want)
		}
	}

	for _, gone := range []string{"skuSource", "warehouseSku", "warehouseIds", "trackQuantity", "quantity", "externalSku"} {
		if names[gone] {
			t.Errorf("建表单不该再有 name=%q 的控件（从仓库选那条来路已从页面撤掉）", gone)
		}
	}
}

func TestProductCreateFormDeclaresBaseAttributes(t *testing.T) {
	source := readCreateForm(t)
	form, err := jet.ExpandAdminSugar(createFormPath, source)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`method="post" action="/api/product/create"`, `data-write-target="result"`, `data-write-swap="innerHTML"`, `data-write `, `data-write-status`, `data-write-result`} {
		if !strings.Contains(form, want) {
			t.Errorf("建表单缺少 %q", want)
		}
	}

	for _, field := range []string{`data-show-if-key="setDefaultPrice"`, `data-show-if-field="setDefaultPrice"`} {
		if !strings.Contains(source, field) {
			t.Errorf("建表单缺少联动声明 %q", field)
		}
	}
	for _, gone := range []string{"hx-post=", "hx-sync=", "hx-disable=", "data-product-create-host", "data-write-url", "product={id}", "data-sku-preview", "data-warehouse-sku"} {
		if strings.Contains(form, gone) {
			t.Errorf("建表单仍含已撤掉的提交机制 %q", gone)
		}
	}

	page, err := os.ReadFile("../../../templates/admin/product/products_new.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(form, "data-work-main") || !strings.Contains(form, "data-work-save") ||
		!regexp.MustCompile(`<button[^>]+form="product-create-form"[^>]+data-requires-js hidden disabled`).Match(page) {
		t.Error("外部新建按钮应绑定当前表单，并在增强完成前禁用")
	}
}
