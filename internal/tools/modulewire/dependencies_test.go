package modulewire

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDependenciesReadOnly(t *testing.T) {
	const expected = "DO-NOT-PRINT-CONFIG"
	a := "type Deps struct{ History interface{Orders()}; Extra interface{Absent()} `wire:\",optional\"`; Config string; Backup interface{Orders()} }\n" + `
 func NewModule(d Deps)*Module{return &Module{Service:new(Service)}}
 func(m *Module) Link(d Deps){}
 `
	b := simpleBeta + "\nfunc(m *Module) LinkRefund(v any){}"
	root := fixture(t, a, b, "first *alphahttp.Module; second *betahttp.Module")
	addRouterFile(t, root, "adapters.go", `package routers
 import "go_wp/internal/module/alpha/http"
 func(w *moduleWiring)provideAlpha()alphahttp.Deps{
  return alphahttp.Deps{Config:"`+expected+`"}
 }
 func(w *moduleWiring)readyAlpha()error{
  orders:=w.second.Service
  w.first.Link(alphahttp.Deps{Backup:orders})
  w.second.LinkRefund(w.first.Service)
  return nil
 }`)
	path := filepath.Join(root, generated)
	query := func(name string, reverse bool) string {
		t.Helper()
		report, err := Dependencies(t.Context(), root, name, reverse)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(report, expected) || strings.Contains(report, root) {
			t.Fatalf("输出中含配置值或绝对路径 %s", report)
		}
		return report
	}
	forward := query("alpha", false)
	for _, part := range []string{"缺失或过期", "构造顺序 2/2", "构造依赖无环", "History", "beta.Service", "Extra", "未接入", "provideAlpha", "readyAlpha", "Backup", "回接", "internal/routers/adapters.go:", "internal/module/alpha/http/routes.go:"} {
		if !strings.Contains(forward, part) {
			t.Fatalf("缺少 %s\n%s", part, forward)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("查询创建文件或读取错误 %v", err)
	}
	if err := os.WriteFile(path, []byte("package routers\n// stale"), 0600); err != nil {
		t.Fatal(err)
	}
	reverse := query("beta", true)
	for _, part := range []string{"缺失或过期", "alpha.History", "alpha.Backup", "alpha.readyAlpha()", "共 1 个模块，3 条装配关系"} {
		if !strings.Contains(reverse, part) {
			t.Fatalf("缺少 %s\n%s", part, reverse)
		}
	}
	if strings.Contains(reverse, "alpha.Config") || strings.Contains(reverse, "second.Service") {
		t.Fatal(reverse)
	}
	if got := query("alpha", true); !strings.Contains(got, "beta.LinkRefund") {
		t.Fatal(got)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "package routers\n// stale" {
		t.Fatalf("查询改写了旧文件 %s %v", got, err)
	}
}

func TestDependenciesEmptyAndInvalid(t *testing.T) {
	root := fixture(t, alphaConsumer, simpleBeta, "")
	if err := Run(t.Context(), root, false); err != nil {
		t.Fatal(err)
	}
	report, err := Dependencies(t.Context(), root, "alpha", true)
	if err != nil || !strings.Contains(report, "未发现直接使用") || strings.Contains(report, "缺失或过期") {
		t.Fatalf("%s %v", report, err)
	}
	if _, err := Dependencies(t.Context(), root, "ghost", false); err == nil || !strings.Contains(err.Error(), "未登记模块") {
		t.Fatalf("未拒绝未知模块 %v", err)
	}
	broken := fixture(t, alphaConsumer, strings.ReplaceAll(simpleBeta, "Orders", "Removed"), "")
	if _, err := Dependencies(t.Context(), broken, "alpha", false); err == nil || !strings.Contains(err.Error(), "Deps.History") {
		t.Fatalf("未保留原始依赖诊断 %v", err)
	}
}
