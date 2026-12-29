package main

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"
)

func TestScaffoldCreatesCompilableModule(t *testing.T) {
	root := t.TempDir()
	opts := options{name: "demo", pascal: "Demo", display: "示例"}
	if err := scaffold(root, opts); err != nil {
		t.Fatalf("scaffold: %v", err)
	}
	wantFiles := []string{
		"internal/module/demo/contract/demo_service.go",
		"internal/module/demo/dto/demo_req.go",
		"internal/module/demo/dto/demo_resp.go",
		"internal/module/demo/enums/demo_enums.go",
		"internal/module/demo/model/demo_model.go",
		"internal/module/demo/service/demo_service.go",
		"internal/module/demo/http/demo_router.go",
		"internal/module/demo/http/manifest.go",
		"internal/module/demo/http/demo_handle.go",
		"internal/templates/admin/demo/demo_list.html",
		"internal/templates/admin/demo/drawers/demo_form.html",
		"public/schema/tables/demo_items.sql",
		"public/lang/zh-CN/demo.json",
		"public/lang/en-US/demo.json",
		"public/test/demo/rls_demo_scope_test.go",
	}
	for _, rel := range wantFiles {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("缺少生成文件 %s: %v", rel, err)
		}
	}
	// 生成物至少语法正确：Go 文件能被解析，模板含标准部件。
	fset := token.NewFileSet()
	for _, rel := range wantFiles {
		if !strings.HasSuffix(rel, ".go") {
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := parser.ParseFile(fset, path, nil, 0); err != nil {
			t.Errorf("生成的 %s 语法错误: %v", rel, err)
		}
	}
	handler, err := os.ReadFile(filepath.Join(root, "internal/module/demo/http/demo_handle.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(handler), "c.Request().Context()") || !strings.Contains(string(handler), "return h.svc.List(c.Context(), req)") {
		t.Error("生成的控制器应直接传递请求上下文和服务结果")
	}
	router, err := os.ReadFile(filepath.Join(root, "internal/module/demo/http/demo_router.go"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(root, "internal/module/demo/http/manifest.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"type DemoDeps struct", "Platform *platform.Platform", "Projects projectcontract.ProjectLister", "func NewDemoModule(d DemoDeps) *DemoModule", "d.Platform.DB, d.Projects"} {
		if !strings.Contains(string(router), want) {
			t.Errorf("脚手架接线缺少 %q", want)
		}
	}
	if strings.Contains(string(router), " Link(") || strings.Contains(string(router), " Tasks(") {
		t.Fatal("普通模块不应生成空生命周期方法")
	}
	for _, want := range []string{"func Manifest() modulekit.Manifest", `Name:       "demo"`, `"demo_items"`} {
		if !strings.Contains(string(manifest), want) {
			t.Errorf("manifest.go 缺少自包含声明 %q", want)
		}
	}
	contractSrc, err := os.ReadFile(filepath.Join(root, "internal/module/demo/contract/demo_service.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"type BasicReader interface", "type ItemBasic = demodto.ItemBasic", "GetBasic(", "ByIDs(", "ListAllBasic("} {
		if !strings.Contains(string(contractSrc), want) {
			t.Errorf("contract 缺少轻量基础契约 %q", want)
		}
	}
	modelSrc, err := os.ReadFile(filepath.Join(root, "internal/module/demo/model/demo_model.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CreateTx(", "CreateBatchTx(", "PatchTx(", "DeleteTx(", "DeleteBatchTx("} {
		if !strings.Contains(string(modelSrc), want) {
			t.Errorf("model 缺少分开的 *Tx 原语 %q", want)
		}
	}
	handle, err := os.ReadFile(filepath.Join(root, "internal/module/demo/http/demo_handle.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(handle), "*demoservice.Service") || strings.Contains(string(handle), "democontract") || strings.Contains(string(contractSrc), "type Service interface") {
		t.Fatal("控制器必须使用本模块具体服务，跨模块只暴露基础读口")
	}
	if strings.Count(string(router), `g.POST(`) != 3 || strings.Contains(string(router), ".Action()") {
		t.Fatalf("纯写路由应按签名使用操作消息: %s", router)
	}
	if !strings.Contains(string(router), `.Fragment("admin/demo/drawers/demo_form.html")`) || !strings.Contains(string(router), `.Page("admin/demo/demo_list.html")`) {
		t.Error("路由应声明列表和抽屉视图")
	}
	if strings.Contains(string(handle), ".html") || strings.Count(string(handle), "(any, error)") != 2 || strings.Count(string(handle), "(c *web.Ctx) error") != 3 || strings.Count(string(handle), "return h.svc.") != 5 {
		t.Error("控制器应直接交付数据或写结果")
	}
	service, err := os.ReadFile(filepath.Join(root, "internal/module/demo/service/demo_service.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(service), "return s.Get(ctx, req.ProjectID, req.ID)") || strings.Contains(string(handle), "projectcontract.") || !strings.Contains(string(service), "projectcontract.PickSelected(") {
		t.Error("工程选择应由服务处理，写后不再回查")
	}
	list, err := os.ReadFile(filepath.Join(root, "internal/templates/admin/demo/demo_list.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`{{import "../partials/list_shell.html"}}`,
		`<div class="empty-state" role="status">`, `<nav x-pagination`, `{{csrfField()}}`,
		`data-write`, `method="post" action="/admin/demo/delete"`, `data-write-reload`, `<div data-write-result hidden></div>`,
		`name="projectId"`, `data-drawer-src="/admin/demo/form?projectId=`,
	} {
		if !strings.Contains(string(list), want) {
			t.Errorf("列表模板缺少 %q", want)
		}
	}
	for _, bad := range []string{`?project=`, `name="project"`, `data-write-target="result"`, `data-write-swap="innerHTML"`} {
		if strings.Contains(string(list), bad) {
			t.Errorf("列表模板不应包含旧参数或重复的默认属性 %q", bad)
		}
	}
	schema, err := os.ReadFile(filepath.Join(root, "public/schema/tables/demo_items.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(schema), "WHERE deleted_at IS NULL AND code <> ''") {
		t.Errorf("建表唯一索引缺少非空短码过滤条件")
	}
	form, err := os.ReadFile(filepath.Join(root, "internal/templates/admin/demo/drawers/demo_form.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<form x-drawer method="post"`,
		`{{import "../../partials/form_field.html"}}`,
		`:action="action"`, `</form>`,
	} {
		if !strings.Contains(string(form), want) {
			t.Errorf("表单模板缺少 %q", want)
		}
	}
	if err := scaffold(root, opts); err == nil {
		t.Fatal("重复目录应当报错")
	}
}

func TestGeneratedI18nKeysShortAndPaired(t *testing.T) {
	root := t.TempDir()
	opts := options{name: "shipping", pascal: "Shipping", display: "配送"}
	if err := scaffold(root, opts); err != nil {
		t.Fatalf("scaffold: %v", err)
	}
	loadEntries := func(lang string) map[string]bool {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, "public/lang", lang, "shipping.json"))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Entries []struct {
				Key string `json:"key"`
			} `json:"entries"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s json 解析失败: %v", lang, err)
		}
		out := make(map[string]bool, len(doc.Entries))
		prev := ""
		for _, e := range doc.Entries {
			if prev != "" && e.Key <= prev {
				t.Errorf("%s/shipping.json key %q 未按升序排列（前一条 %q）", lang, e.Key, prev)
			}
			prev = e.Key
			out[e.Key] = true
		}
		return out
	}
	zh := loadEntries("zh-CN")
	en := loadEntries("en-US")
	keyRe := regexp.MustCompile(`t\("([^"]+)"`)
	var keys []string
	for _, rel := range []string{
		"internal/templates/admin/shipping/shipping_list.html",
		"internal/templates/admin/shipping/drawers/shipping_form.html",
	} {
		body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range keyRe.FindAllStringSubmatch(string(body), -1) {
			keys = append(keys, m[1])
		}
	}
	if len(keys) < 8 {
		t.Fatalf("模板取词过少（%d），判据可能空转", len(keys))
	}
	for _, key := range keys {
		if len(key) > 15 {
			t.Errorf("生成 key %q 超过 15 字符（短 key 规则）", key)
		}
		if !zh[key] || !en[key] {
			t.Errorf("词条 JSON 缺少成对 key %s (zh=%v en=%v)", key, zh[key], en[key])
		}
	}
	// 业务错误 key 也必须 ≤15 且成对 seed。
	enums, err := os.ReadFile(filepath.Join(root, "internal/module/shipping/enums/shipping_enums.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`"(Err[A-Za-z0-9]+)"`).FindAllStringSubmatch(string(enums), -1) {
		key := m[1]
		if len(key) > 15 {
			t.Errorf("业务错误 key %q 超过 15 字符", key)
		}
		if !zh[key] || !en[key] {
			t.Errorf("词条 JSON 缺少成对业务错误 %s (zh=%v en=%v)", key, zh[key], en[key])
		}
	}
}

// 只复制接线、路由及 RLS 用例所需的源码与内嵌资产，避开本地配置、运行日志和数据库。
func scaffoldRepo(t *testing.T) string {
	t.Helper()
	repo, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	const sources = `{{if and .Module .Module.Main}}{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .EmbedFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{end}}`
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", sources, "./internal/routers", "./public/test/support", "./cmd/module-wire", "./cmd/wp")
	cmd.Dir = repo
	cmd.Env = append(cmd.Environ(), "GOWORK=off")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	paths, err := cmd.Output()
	if err != nil {
		t.Fatalf("枚举脚手架测试源码失败 %v\n%s", err, stderr.String())
	}
	files := []string{"go.mod", "go.sum"}
	for line := range strings.SplitSeq(string(paths), "\n") {
		if line == "" {
			continue
		}
		rel, err := filepath.Rel(repo, filepath.FromSlash(line))
		if err != nil || !filepath.IsLocal(rel) {
			t.Fatalf("源码路径 %q 无效，%v", line, err)
		}
		if filepath.ToSlash(rel) != "internal/routers/wiring_gen.go" {
			files = append(files, rel)
		}
	}
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(repo, rel))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.CopyFS(filepath.Join(root, "third_party"), os.DirFS(filepath.Join(repo, "third_party"))); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestScaffoldGeneratedModuleCompiles(t *testing.T) {
	root := scaffoldRepo(t)
	opts := options{name: "mkmodt", pascal: "Mkmodt", display: "编译验证"}
	if err := scaffold(root, opts); err != nil {
		t.Fatalf("scaffold: %v", err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = root
		cmd.Env = append(cmd.Environ(), "GOWORK=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go %s 失败: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	// 模拟开发者在主路由导入新包并登记一项，不手工补接线代码。
	routes := filepath.Join(root, "internal/routers/modules.go")
	original, err := os.ReadFile(routes)
	if err != nil {
		t.Fatal(err)
	}
	wired := strings.Replace(string(original), "import (", `import (
 mkmodthttp "go_wp/internal/module/mkmodt/http"`, 1)
	wired = strings.Replace(wired, "return []modulekit.Manifest{", "return []modulekit.Manifest{mkmodthttp.Manifest(),", 1)
	if err := os.WriteFile(routes, []byte(wired), 0600); err != nil {
		t.Fatal(err)
	}
	run("run", "./cmd/wp", "wire")
	run("run", "./cmd/wp", "wire", "-check")
	run("run", "./cmd/wp", "check:module", opts.name)
	run("build", "./internal/module/"+opts.name+"/...")
	testPath := filepath.Join(root, "internal/routers/scaffold_probe_test.go")
	if err := os.WriteFile(testPath, []byte(scaffoldRouteProbe), 0600); err != nil {
		t.Fatal(err)
	}
	run("test", "-run", "^TestScaffoldRoutes$", "-count=1", "./internal/routers")
	run("test", "-c", "-o", filepath.Join(root, "rls.test"), "./public/test/"+opts.name+"/...")
}

func TestModuleNameValidation(t *testing.T) {
	for _, bad := range []string{"", "a", "Aaa", "a-b", "abcdefghi", "1abc"} {
		if nameRe.MatchString(bad) {
			t.Errorf("非法模块名 %q 被接受", bad)
		}
	}
	for _, good := range []string{"ab", "payment", "shipping", "loyalty8"} {
		if !nameRe.MatchString(good) {
			t.Errorf("合法模块名 %q 被拒绝", good)
		}
	}
}

// 只挂临时模块，其他业务服务无需启动。完整装配另由隔离库路由审计覆盖。
const scaffoldRouteProbe = `package routers

import (
	projecthttp "go_wp/internal/module/project/http"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/platform"
	"go_wp/pkg/web"
	"strings"
	"testing"
)

func TestScaffoldRoutes(t *testing.T) {
	r := web.New(nil)
	w := &moduleWiring{
		platform: &platform.Platform{AdminPages: r.Group("/admin").Page()},
		projects: &projecthttp.ProjectModule{},
	}
	if ModuleManifests()[0].Name != "mkmodt" {
		t.Fatal("登记未进入清单")
	}
	if _, err := w.wireMkmodt(); err == nil || !strings.Contains(err.Error(), "MkmodtDeps.Projects") {
		t.Fatalf("缺少工程服务时应指出依赖字段，实际 %v", err)
	}
	w.projects.Service = new(projectservice.Service)
	m, err := w.wireMkmodt()
	if err != nil {
		t.Fatal(err)
	}
	m.Setup()
	want := map[string]bool{"GET /admin/mkmodt": true, "GET /admin/mkmodt/form": true,
		"POST /admin/mkmodt/create": true, "POST /admin/mkmodt/update": true, "POST /admin/mkmodt/delete": true}
	for _, rt := range r.Routes() {
		key := rt.Method + " " + rt.Path
		if !want[key] {
			t.Fatalf("未知或重复的路由 %s", key)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Fatalf("未挂载路由 %v", want)
	}
}
`
