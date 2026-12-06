package producthttp

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	productcontract "go_wp/internal/module/product/contract"
)

func readerIfaceType() reflect.Type {
	return reflect.TypeOf((*productcontract.ProductPageReader)(nil)).Elem()
}

func TestPageHandleReaderIsConstructorRequired(t *testing.T) {
	field, ok := reflect.TypeOf(ProductHandleDeps{}).FieldByName("Reader")
	if !ok {
		t.Fatal("ProductHandleDeps 必须声明 Reader 字段（读模型不是构造实参 = 漏接退化成运行期）")
	}
	if got, want := field.Type, readerIfaceType(); got != want {
		t.Fatalf("ProductHandleDeps.Reader 应为读模型 %v，实际 %v", want, got)
	}
	if got := reflect.TypeOf(NewProductHandle).NumOut(); got != 1 {
		t.Fatalf("NewProductHandle 应只返回 1 个值，实际 %d 个", got)
	}
}

func TestSetupProductRoutesTakesBuiltService(t *testing.T) {
	routes := reflect.TypeOf(setupProductRoutes)
	svcType := reflect.TypeOf((*productcontract.ProductService)(nil)).Elem()
	hasService, hasCaps := false, false
	for i := 0; i < routes.NumIn(); i++ {
		if routes.In(i) == svcType {
			hasService = true
		}
		// 按类型名字符串判定，测试自身不 import 能力容器包。
		if strings.Contains(routes.In(i).String(), "wiring.Caps") {
			hasCaps = true
		}
	}
	if !hasService {
		t.Fatalf("装配入口必须直接接收成品 %v（Service 由应用启动层构造，HTTP 不再自己 new）", svcType)
	}
	if hasCaps {
		t.Fatal("装配入口不得再接收 *wiring.Caps：能力容器只归应用启动层")
	}
	if routes.NumOut() != 1 || routes.Out(0) != reflect.TypeOf((*ProductHandle)(nil)) {
		t.Fatalf("装配入口应只返回 *ProductHandle，实际 %v", routes)
	}
}

func TestNoWiringInProductHTTP(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读目录失败：%v", err)
	}
	seen := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		seen++
		src, rerr := os.ReadFile(filepath.Join(".", name))
		if rerr != nil {
			t.Fatalf("读 %s 失败：%v", name, rerr)
		}
		for _, forbidden := range []string{"wiring.", "func init()"} {
			if strings.Contains(string(src), forbidden) {
				t.Errorf("%s 仍含 %q：模块装配入口只留显式构造函数，容器与包级副作用归应用启动层", name, forbidden)
			}
		}
	}
	if seen == 0 {
		t.Fatal("一个生产文件都没扫到：判据失效（目录 / 后缀判定写错了）")
	}
}

func TestNoRuntimeReaderAssertionInControllers(t *testing.T) {
	const forbidden = ".(productcontract.ProductPageReader)"
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读目录失败：%v", err)
	}
	seen := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		seen++
		src, rerr := os.ReadFile(filepath.Join(".", name))
		if rerr != nil {
			t.Fatalf("读 %s 失败：%v", name, rerr)
		}
		if strings.Contains(string(src), forbidden) {
			t.Errorf("%s 里仍有读模型运行期断言（%s）：漏接会退化成运行期 500，应改 h.reader", name, forbidden)
		}
	}
	if seen == 0 {
		t.Fatal("一个生产文件都没扫到：判据失效（目录 / 后缀判定写错了）")
	}
}
