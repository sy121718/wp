package web

import (
	"slices"
	"strings"
	"sync"
	"testing"
)

// 本文件证明命名路由契约：名字唯一、路径参数转义、查询串确定性、缺参报错、
// 并发只读安全。URL 是模板与后台页面生成链接的唯一来源，出错不能静默降级。

func namedHandler(c *Ctx) {}

func TestNamedRouteURL(t *testing.T) {
	r := New(nil)
	admin := r.Group("/admin")
	admin.GET("/products/{id}", namedHandler).Name("admin.product.show")
	admin.GET("/products/{id}/edit", namedHandler).Name("admin.product.edit")
	admin.GET("/projects/{project}/products/{product}", namedHandler).Name("admin.product.scoped")
	r.GET("/files/{path...}", namedHandler).Name("files.raw")
	r.GET("/mirror/:id/*id", namedHandler).Name("mirror")
	r.GET("/admin/skus/", namedHandler).Name("skus")
	r.GET("///static//page//", namedHandler).Name("static")
	r.GET("/missing/{}", namedHandler).Name("unnamed")
	r.GET("/:", namedHandler).Name("emptyColon")
	r.GET("/a/:/b", namedHandler).Name("middleColon")
	r.GET("/time/12:30", namedHandler).Name("literalColon")
	r.GET("/a/:id/b", namedHandler).Name("namedColon")
	r.GET("/", namedHandler).Name("home")

	cases := []struct {
		name    string
		route   string
		kv      []string
		want    string
		wantErr string
	}{
		{name: "单路径参数", route: "admin.product.show", kv: []string{"id", "p-1"}, want: "/admin/products/p-1"},
		{name: "路径参数 + 查询参数按键排序", route: "admin.product.edit", kv: []string{"tab", "price", "id", "p-1", "lang", "zh-CN"}, want: "/admin/products/p-1/edit?lang=zh-CN&tab=price"},
		{name: "中文与空格被 PathEscape", route: "admin.product.show", kv: []string{"id", "外套 A 款"}, want: "/admin/products/%E5%A4%96%E5%A5%97%20A%20%E6%AC%BE"},
		{name: "问号井号百分号被 PathEscape", route: "admin.product.show", kv: []string{"id", "a?b#c%d/e"}, want: "/admin/products/a%3Fb%23c%25d%2Fe"},
		{name: "空查询值被跳过", route: "admin.product.edit", kv: []string{"id", "p-1", "tab", ""}, want: "/admin/products/p-1/edit"},
		{name: "两个路径参数", route: "admin.product.scoped", kv: []string{"project", "pj 1", "product", "p#2"}, want: "/admin/projects/pj%201/products/p%232"},
		{name: "通配段保留层级并逐段转义", route: "files.raw", kv: []string{"path", "a b/c#d.txt"}, want: "/files/a%20b/c%23d.txt"},
		{name: "重复路径键能同时填充普通段和通配段", route: "mirror", kv: []string{"id", "old", " id ", "a b/c", "q", "x+y"}, want: "/mirror/a%20b%2Fc/a%20b/c?q=x%2By"},
		{name: "通配段跳过空段和点段", route: "files.raw", kv: []string{"path", "/a//./../b/"}, want: "/files/a/b"},
		{name: "通配段全部被过滤", route: "files.raw", kv: []string{"path", "/.././"}, want: "/files/"},
		{name: "静态路径去尾斜杠", route: "skus", want: "/admin/skus"},
		{name: "静态路径按原有段拆分", route: "static", want: "/static//page"},
		{name: "静态查询按转义前的键排序并覆盖重复项", route: "skus", kv: []string{"z", "old", "汉", "#", " z ", "x y", "a+b", "2", "q", "gone", "q", ""}, want: "/admin/skus?a%2Bb=2&z=x+y&%E6%B1%89=%23"},
		{name: "多查询参数", route: "home", kv: []string{"z", "1", "m", "2", "b", "3", "c", "4", "d", "5", "e", "6", "f", "7", "g", "8", "a", "9"}, want: "/?a=9&b=3&c=4&d=5&e=6&f=7&g=8&m=2&z=1"},
		{name: "根路径", route: "home", want: "/"},
		{name: "空路径键仍报缺参", route: "unnamed", wantErr: "缺少路径参数"},
		{name: "单独冒号视为空参数名", route: "emptyColon", wantErr: `缺少路径参数 ""`},
		{name: "中间空参数名不能退化为静态段", route: "middleColon", kv: []string{"q", "a"}, wantErr: `缺少路径参数 ""`},
		{name: "字面冒号保留", route: "literalColon", want: "/time/12:30"},
		{name: "非空冒号参数正常转义", route: "namedColon", kv: []string{"id", "a/b"}, want: "/a/a%2Fb/b"},
		{name: "后写空值覆盖路径键", route: "admin.product.show", kv: []string{"id", "p-1", " id ", ""}, wantErr: "缺少路径参数"},
		{name: "未知路由先于参数校验", route: "absent", kv: []string{" "}, wantErr: "未注册的路由名"},
		{name: "参数个数先于空键校验", route: "admin.product.show", kv: []string{" ", "1", "q"}, wantErr: "成对出现"},
		{name: "空键先于路径缺参校验", route: "admin.product.show", kv: []string{"q", "1", " ", "2"}, wantErr: "参数名不能为空"},
		{name: "缺必填路径参数", route: "admin.product.show", kv: nil, wantErr: "缺少路径参数"},
		{name: "参数个数为奇数", route: "admin.product.show", kv: []string{"id"}, wantErr: "成对出现"},
		{name: "参数名为空", route: "admin.product.show", kv: []string{"", "x"}, wantErr: "参数名不能为空"},
		{name: "未注册的路由名", route: "admin.nope", wantErr: "未注册的路由名"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := slices.Clone(tc.kv)
			got, err := r.URL(tc.route, tc.kv...)
			if !slices.Equal(original, tc.kv) {
				t.Fatalf("反查修改了调用方参数：%q → %q", original, tc.kv)
			}
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("应当报错（%s），得到 %q", tc.wantErr, got)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("错误文案应含 %q，得到 %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("不应报错: %v", err)
			}
			if got != tc.want {
				t.Fatalf("URL(%q, %v) = %q，应为 %q", tc.route, tc.kv, got, tc.want)
			}
		})
	}
}

func TestNamedRouteDuplicatePanics(t *testing.T) {
	r := New(nil)
	r.GET("/a/{id}", namedHandler).Name("dup")
	defer func() {
		rec := recover()
		if rec == nil {
			t.Fatal("重名路由必须 panic，实际没有")
		}
		if !strings.Contains(rec.(string), "路由名重复") {
			t.Fatalf("panic 文案应说明重名，得到 %v", rec)
		}
	}()
	r.POST("/b/{id}", namedHandler).Name("dup")
}

func TestNamedRouteEmptyNamePanics(t *testing.T) {
	r := New(nil)
	defer func() {
		if recover() == nil {
			t.Fatal("空路由名必须 panic")
		}
	}()
	r.GET("/a", namedHandler).Name("   ")
}

func TestNamedRouteRenameKeepsSingleEntry(t *testing.T) {
	r := New(nil)
	h := r.GET("/a", namedHandler).Name("old")
	h.Name("new")
	if _, err := r.URL("old"); err == nil {
		t.Fatal("改名后旧名不应还能反查")
	}
	if got, err := r.URL("new"); err != nil || got != "/a" {
		t.Fatalf("新名反查失败: %q %v", got, err)
	}
	if names := r.RouteNames(); len(names) != 1 || names[0] != "new" {
		t.Fatalf("RouteNames 应只剩 new，得到 %v", names)
	}
}

func TestNamedRouteNamesSorted(t *testing.T) {
	r := New(nil)
	r.GET("/z", namedHandler).Name("zeta")
	r.GET("/a", namedHandler).Name("alpha")
	r.GET("/m", namedHandler).Name("mu")
	got := r.RouteNames()
	want := []string{"alpha", "mu", "zeta"}
	if len(got) != len(want) {
		t.Fatalf("RouteNames 数量 %d，应为 %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("RouteNames[%d] = %q，应为 %q（整体 %v）", i, got[i], want[i], got)
		}
	}
}

func TestNamedRouteRoutesCarryName(t *testing.T) {
	r := New(nil)
	r.GET("/a/{id}", namedHandler).Name("alpha")
	found := false
	for _, info := range r.Routes() {
		if info.Path == "/a/{id}" {
			found = true
			if info.Name != "alpha" {
				t.Fatalf("Routes() 应带路由名，得到 %q", info.Name)
			}
		}
	}
	if !found {
		t.Fatal("Routes() 里找不到已注册路由")
	}
}

func TestNamedRouteURLConcurrent(t *testing.T) {
	r := New(nil)
	r.GET("/products/{id}", namedHandler).Name("admin.product.show")
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if got, err := r.URL("admin.product.show", "id", "p-1", "tab", "price"); err != nil || got != "/products/p-1?tab=price" {
					t.Errorf("并发反查失败: %q %v", got, err)
					return
				}
				_ = r.RouteNames()
			}
		}()
	}
	wg.Wait()
}

// 使用后台列表中的常见反查形状，实参与路由表在计时前准备。
func BenchmarkNamedRouteURL(b *testing.B) {
	r := New(nil)
	r.GET("/admin/inventory/skus", namedHandler).Name("skus")
	r.GET("/admin/products/{id}/edit", namedHandler).Name("edit")
	r.GET("/files/{path...}", namedHandler).Name("files")
	for _, tc := range []struct {
		test, name string
		kv         []string
	}{
		{"static", "skus", nil},
		{"path", "edit", []string{"id", "p-1"}},
		{"warehouse", "skus", []string{"project", "pr1", "warehouseId", "w12"}},
		{"mixed", "edit", []string{"tab", "price", "id", "p-1", "lang", "zh-CN", "q", "a b"}},
		{"wildcard", "files", []string{"path", "a b/c#d.txt"}},
		{"many", "skus", []string{"z", "1", "m", "2", "b", "3", "c", "4", "d", "5", "e", "6", "f", "7", "g", "8", "a", "9", "y", "10"}},
	} {
		b.Run(tc.test, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := r.URL(tc.name, tc.kv...); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
