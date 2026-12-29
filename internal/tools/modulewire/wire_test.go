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

func TestManualConstructionAndLink(t *testing.T) {
	for _, tc := range []struct {
		name, fields, link string
		valid              bool
	}{
		{"漏传", "", "", false},
		{"字面量为空", "History:nil", "", false},
		{"空指针转接口", "History:(*betahttp.Service)(nil)", "", false},
		{"构造时提供", "History:new(betahttp.Service)", "", true},
		{"晚接", "", "w.a.Link(alphahttp.Deps{History:new(betahttp.Service)})", true},
		{"晚接为空", "", "w.a.Link(alphahttp.Deps{History:nil})", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, alphaConsumer+"\nfunc(*Module)Link(Deps){}", simpleBeta, "a *alphahttp.Module")
			body := "package routers\nimport (\"go_wp/internal/module/alpha/http\"; \"go_wp/internal/module/beta/http\")\n" +
				"func(w *moduleWiring) install(){var err error; w.a,err=alphahttp.NewModule(alphahttp.Deps{" + tc.fields + "}); if err!=nil{panic(err)}; " + tc.link + "}\nvar _ *betahttp.Service"
			if err := os.WriteFile(filepath.Join(root, "internal/routers/install.go"), []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
			err := Run(t.Context(), root, false)
			if tc.valid && err != nil {
				t.Fatal(err)
			}
			if !tc.valid && (err == nil || !strings.Contains(err.Error(), "漏传 Deps.History")) {
				t.Fatalf("未定位遗漏字段 %v", err)
			}
		})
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
