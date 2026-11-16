package producthttp

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	productcontract "go_wp/internal/module/product/contract"
	"go_wp/pkg/wiring"
)

func readerIfaceType() reflect.Type {
	return reflect.TypeOf((*productcontract.ProductPageReader)(nil)).Elem()
}

func TestPageHandleReaderIsConstructorRequired(t *testing.T) {
	ctor := reflect.TypeOf(NewProductPageHandle)
	if ctor.NumIn() != 2 {
		t.Fatalf("NewProductPageHandle 应有 2 个形参（products / reader），实际 %d 个", ctor.NumIn())
	}
	if got, want := ctor.In(1), readerIfaceType(); got != want {
		t.Fatalf("第 2 个形参应为 %v，实际 %v（读模型不再是构造实参 = 漏接退化成运行期）", want, got)
	}
	if ctor.NumOut() != 1 {
		t.Fatalf("NewProductPageHandle 应只返回 1 个值，实际 %d 个", ctor.NumOut())
	}
}

func TestSetupProductRoutesIsSingleCapabilityEntry(t *testing.T) {
	routes := reflect.TypeOf(SetupProductRoutes)
	if routes.NumIn() != 1 || routes.In(0) != reflect.TypeOf((*wiring.Caps)(nil)) {
		t.Fatalf("装配入口应只接收 *wiring.Caps，实际 %v", routes)
	}
	if routes.NumOut() != 1 {
		t.Fatalf("装配入口应只返回 ProductService（能力交给容器，句柄与读模型不外流），实际 %d 个", routes.NumOut())
	}
	if got, want := routes.Out(0), reflect.TypeOf((*productcontract.ProductService)(nil)).Elem(); got != want {
		t.Fatalf("返回值应为 %v，实际 %v", want, got)
	}
	// 读模型仍是页面句柄的构造实参（见 TestPageHandleReaderIsConstructorRequired）：
	// 装配入口自己把它交给页面挂载，不经返回值外流。
	pages := reflect.TypeOf(SetupProductPages)
	// 形参顺序：reg / pages / api / writeHandle / products / reader / projects …
	if pages.NumIn() < 7 {
		t.Fatalf("SetupProductPages 形参不足（reg / pages / api / writeHandle / products / reader / projects …），实际 %d 个", pages.NumIn())
	}
	if got, want := pages.In(5), readerIfaceType(); got != want {
		t.Fatalf("SetupProductPages 第 6 个形参应为读模型 %v，实际 %v", want, got)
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
