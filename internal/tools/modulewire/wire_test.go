package modulewire

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, alpha, beta, extra string) string {
	t.Helper()
	root := t.TempDir()
	write := func(path, body string) {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module go_wp\n\ngo 1.24\n")
	write("pkg/modulekit/kit.go", `package modulekit
 type Manifest struct{Name string}
 type Provider interface{ModuleManifest() Manifest}`)
	write("internal/routers/modules.go", `package routers
 import("go_wp/pkg/modulekit"; "go_wp/internal/module/alpha/http"; "go_wp/internal/module/beta/http")
 type moduleWiring struct{`+extra+`}
 func ModuleManifests() []modulekit.Manifest{return []modulekit.Manifest{alphahttp.Manifest(),betahttp.Manifest()}}`)
	for name, src := range map[string]string{"alpha": alpha, "beta": beta} {
		write("internal/module/"+name+"/http/routes.go", "package "+name+"http\n"+`
 import "go_wp/pkg/modulekit"
 type Module struct{Service *Service}
 type Service struct{}
 func Manifest() modulekit.Manifest{return modulekit.Manifest{Name:"`+name+`"}}
 func(m *Module) ModuleManifest()modulekit.Manifest{return Manifest()}
 func(m *Module) Setup(){}
 `+src)
	}
	return root
}

const simpleBeta = `type Deps struct{}
func(*Service) Orders(){}
func NewModule(d Deps)*Module{return &Module{Service:new(Service)}}`
const alphaConsumer = `type Deps struct{History interface{Orders()}}
func NewModule(d Deps)(*Module,error){return &Module{Service:new(Service)},nil}`

func TestGenerateAndCheck(t *testing.T) {
	root := fixture(t, alphaConsumer, simpleBeta, "")
	target := filepath.Join(root, "internal/routers/wiring_gen.go")
	if err := Run(t.Context(), root, true); err == nil {
		t.Fatal("检查没有拒绝缺失文件")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("只读检查写了文件")
	}
	if err := Run(t.Context(), root, false); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), root, true); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "./internal/routers")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("生成代码编译失败 %v %s", err, out)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "d.History = modBeta.Service") {
		t.Fatalf("未按契约注入 %s", data)
	}
	if err := os.WriteFile(target, []byte("package routers\n// stale"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), root, true); err == nil || !strings.Contains(err.Error(), "wp wire") {
		t.Fatalf("未识别过期文件 %v", err)
	}
	if err := Run(t.Context(), root, false); err == nil || !strings.Contains(err.Error(), "拒绝覆盖") {
		t.Fatalf("未保护手写文件 %v", err)
	}
	if err := os.WriteFile(target, []byte(header+"\npackage routers\nimport _ \"go_wp/removed\""), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), root, false); err != nil {
		t.Fatal(err)
	}
	if recovered, err := os.ReadFile(target); err != nil || string(recovered) != string(data) {
		t.Fatalf("未恢复过期产物 %v", err)
	}
}

func TestRejectBadDependencies(t *testing.T) {
	for _, tc := range []struct{ name, a, b, w, want string }{
		{"漏传", alphaConsumer, strings.ReplaceAll(simpleBeta, "Orders", "Gone"), "", "Deps.History"},
		{"多实现", "func(*Service) Orders(){}\n" + alphaConsumer, simpleBeta, "", "多个"},
		{"循环", "func(*Service) Credits(){}\n" + alphaConsumer, strings.Replace(simpleBeta, "struct{}", "struct{Credit interface{Credits()}}", 1), "", "alpha -> beta -> alpha"},
		{"指定错误来源", strings.Replace(alphaConsumer, "Orders()}", "Orders()} `wire:\"ghost.Service\"`", 1), simpleBeta, "", "ghost.Service"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, tc.a, tc.b, tc.w)
			err := Run(t.Context(), root, false)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("应包含 %s，实际 %v", tc.want, err)
			}
		})
	}
}

func addRouterFile(t *testing.T, root, name, src string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "internal/routers", name), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestExplicitDependencies(t *testing.T) {
	const alpha = `type Deps struct{History interface{Orders()}}
 func NewModule(d Deps)*Module{return &Module{}}
 func(*Module)Link(Deps){}`
	for _, tc := range []struct{ name, body, want string }{
		{"漏传", "", "Deps.History"},
		{"拒绝手写构造", "func(w *moduleWiring) install(){w.a=alphahttp.NewModule(alphahttp.Deps{})}", "手写构造"},
		{"空值", "func(w *moduleWiring) provideAlpha()alphahttp.Deps{return alphahttp.Deps{History:nil}}", "History 显式传入 nil"},
		{"类型转换空值", "func(w *moduleWiring) provideAlpha()alphahttp.Deps{return alphahttp.Deps{History:(*alphahttp.Service)(nil)}}", "显式传入 nil"},
		{"提供", "func(w *moduleWiring) provideAlpha()alphahttp.Deps{return alphahttp.Deps{History:new(alphahttp.Service)}}", ""},
		{"晚接", "func(w *moduleWiring) readyAlpha()error{w.a.Link(alphahttp.Deps{History:new(alphahttp.Service)});return nil}", ""},
		{"晚接为空", "func(w *moduleWiring) readyAlpha()error{w.a.Link(alphahttp.Deps{History:nil});return nil}", "显式传入 nil"},
		{"多出口", "func(w *moduleWiring) provideAlpha()alphahttp.Deps{if w.a==nil{return alphahttp.Deps{}};return alphahttp.Deps{}}", "一个成功出口"},
		{"错误实例", "func(w *moduleWiring) readyAlpha()error{new(alphahttp.Module).Link(alphahttp.Deps{History:new(alphahttp.Service)});return nil}", "实例字段"},
		{"值接收者", "func(w moduleWiring) readyAlpha()error{return nil}", "指针接收者"},
		{"适配与晚接重复", "func(w *moduleWiring) provideAlpha()alphahttp.Deps{return alphahttp.Deps{History:new(alphahttp.Service)}};func(w *moduleWiring) readyAlpha()error{w.a.Link(alphahttp.Deps{History:new(alphahttp.Service)});return nil}", "重复提供"},
		{"错误签名", "func(w *moduleWiring) provideAlpha()int{return 1}", "必须返回"},
		{"错误模块", "func(w *moduleWiring) readyAbsent()error{return nil}", "没有对应的模块"},
		{"适配循环", "func(w *moduleWiring) provideAlpha()alphahttp.Deps{return alphahttp.Deps{History:w.a.Service}}", "循环依赖"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// alpha.Service 唯一实现该接口时会自动推断成自环。漏传用例移除实现。
			a := alpha + "\nfunc(*Service)Orders(){}"
			if tc.name == "漏传" {
				a = alpha
			}
			root := fixture(t, a, strings.ReplaceAll(simpleBeta, "Orders", "Gone"), "a *alphahttp.Module")
			addRouterFile(t, root, "hooks.go", "package routers\nimport \"go_wp/internal/module/alpha/http\"\nvar _ *alphahttp.Module\n"+tc.body)
			err := Run(t.Context(), root, false)
			if tc.want == "" && err != nil {
				t.Fatal(err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("应包含 %s，实际 %v", tc.want, err)
			}
		})
	}
}

func TestHookOrderAndErrors(t *testing.T) {
	a := "type Deps struct{Platform *Service `wire:\"platform\"`; Label string; Secret string `wire:\"secret\"`}\n" + `
func NewModule(d Deps)*Module{
 if d.Platform==nil||d.Label!="provided"||d.Secret!="ready"{panic("初始化顺序错误")}
 return &Module{Service:d.Platform}
}`
	// 既有的字段表中 alpha 排在前面。生成器必须先执行 beta 的初始化。
	root := fixture(t, a, simpleBeta, "alpha *alphahttp.Module;beta *betahttp.Module;secret string `after:\"beta\"`; platform *alphahttp.Service;fail int")
	addRouterFile(t, root, "hooks.go", `package routers
 import("errors";"go_wp/internal/module/alpha/http")
 var sentinel=errors.New("failure")
 func(w *moduleWiring)readyBeta()error{
  if w.beta==nil{panic("实例未在正确时机写入")}
  if w.fail==1{return sentinel}
  w.secret="ready"
  return nil
 }
 func(w *moduleWiring)provideAlpha()(alphahttp.Deps,error){
  if w.fail==2{return alphahttp.Deps{},sentinel}
  return alphahttp.Deps{Label:"provided"},nil
 }`)
	addRouterFile(t, root, "hooks_test.go", `package routers
 import("errors";"testing";"strings";"go_wp/internal/module/alpha/http")
 func TestHooks(t *testing.T){
  for f,name:=range []string{"","初始化模块 beta","准备模块 alpha"}{
   w:=&moduleWiring{platform:new(alphahttp.Service),fail:f}
   ms,err:=w.wiredModules()
   if f==0{
    if err!=nil||len(ms)!=2||ms[0]!=w.alpha||ms[1]!=w.beta||w.alpha.Service!=w.platform{t.Fatalf("实例重复构造或顺序有误 %v",err)}
   }else if !errors.Is(err,sentinel)||!strings.Contains(err.Error(),name)||ms!=nil||w.alpha!=nil{t.Fatalf("错误未中止构造 %v",err)}
  }
 }`)
	if err := Run(t.Context(), root, false); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "./internal/routers")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("初始化测试失败 %v %s", err, out)
	}
}

func TestGeneratedLifecycle(t *testing.T) {
	alpha := "type Deps struct{History interface{Orders()} `wire:\"beta.Service\"`; Extra interface{Missing()} `wire:\",optional\"`}\n" + `
func (*Service) Orders(){}
type buildError struct{}
func (*buildError) Error()string{return "build"}
var Failure error = new(buildError)
var Fail,Empty bool
func NewModule(d Deps)(*Module,error){
 if d.History==nil || d.Extra!=nil{panic("依赖赋值错误")}
 if Fail{return nil,Failure}
 if Empty{return nil,nil}
 return &Module{},nil
}`
	root := fixture(t, alpha, simpleBeta, "")
	body := `package routers
import("errors"; "strings"; "testing"; "go_wp/internal/module/alpha/http")
func TestRuntime(t *testing.T){
 w:=new(moduleWiring)
 mods,err:=w.wiredModules()
 if err!=nil||len(mods)!=2||mods[0].ModuleManifest().Name!="alpha"||mods[1].ModuleManifest().Name!="beta"{t.Fatalf("挂载顺序错误 %v %v",mods,err)}
 alphahttp.Fail=true
 if _,err=w.wiredModules(); !errors.Is(err,alphahttp.Failure)||!strings.Contains(err.Error(),"alpha"){t.Fatalf("构造错误失去上下文 %v",err)}
 alphahttp.Fail=false
 alphahttp.Empty=true
 if _,err=w.wiredModules(); err==nil || !strings.Contains(err.Error(),"空实例"){t.Fatalf("未拒绝空实例 %v",err)}
}`
	if err := os.WriteFile(filepath.Join(root, "internal/routers/run_test.go"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), root, false); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "./internal/routers")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("生成代码运行失败 %v %s", err, out)
	}
}
