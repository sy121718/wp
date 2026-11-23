package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var pendingControllerNormalize = map[string]bool{
	"internal/module/block/inbound/http/block_handle.go":                   true,
	"internal/module/inventory/inbound/http/inventory_reason_handle.go":    true,
	"internal/module/inventory/inbound/http/inventory_warehouse_handle.go": true,
}

// pendingControllerFiles 已清零：全模块 inbound/http 已按 <mod>_router.go / <域>_handle.go 重组。
var pendingControllerFiles = map[string]bool{}

// pendingControllerBinding 是「仍用手工逐字段读表单」的存量文件（棘轮：只减不增）。
var pendingControllerBinding = map[string]bool{}

// pendingControllerQuery 是「仍直读查询串」的存量文件（棘轮：只减不增）。
var pendingControllerQuery = map[string]bool{}

var pendingControllerMethods = map[string]bool{
	"internal/module/admin/inbound/http/admin_router.go:SetupRoutes":                               true,
	"internal/module/admin/inbound/http/admin_router.go:setupAdminPages":                           true,
	"internal/module/ai/inbound/http/ai_router.go:setupAIRoutes":                                   true,
	"internal/module/analytics/inbound/http/analytics_handle.go:AnalyticsPage":                     true,
	"internal/module/content/inbound/http/article_translations_handle.go:SaveArticleTranslations":  true,
	"internal/module/content/inbound/http/article_translations_handle.go:build":                    true,
	"internal/module/content/inbound/http/content_router.go:registerContentPages":                  true,
	"internal/module/masterdata/inbound/http/masterdata_handle.go:MasterDataChangesPage":           true,
	"internal/module/membership/inbound/http/membership_handle.go:MembershipAssignmentsPage":       true,
	"internal/module/navigation/inbound/http/navigation_page_handle.go:build":                      true,
	"internal/module/order/inbound/http/order_create_handle.go:render":                             true,
	"internal/module/order/inbound/http/return_handle.go:ReturnsPage":                              true,
	"internal/module/order/inbound/http/sales_handle.go:SalesOverviewPage":                         true,
	"internal/module/page/inbound/http/page_router.go:setupPageRoutes":                             true,
	"internal/module/page/inbound/http/page_translations_handle.go:SavePageTranslations":           true,
	"internal/module/page/inbound/http/page_translations_handle.go:buildPageTranslationsData":      true,
	"internal/module/page/inbound/http/page_translations_handle.go:buildSiteContentIndex":          true,
	"internal/module/project/inbound/http/project_settings_handle.go:SaveSiteLocales":              true,
	"internal/module/project/inbound/http/project_settings_handle.go:SaveSiteSettings":             true,
	"internal/module/project/inbound/http/project_settings_handle.go:mergeSiteSettings":            true,
	"internal/module/project/inbound/http/project_theme_settings_handle.go:SaveThemeSettings":      true,
	"internal/module/project/inbound/http/project_theme_settings_handle.go:loadThemeSettings":      true,
	"internal/module/user/inbound/http/customer_page_handle.go:CustomerCohortPage":                 true,
	"internal/module/user/inbound/http/customer_page_handle.go:CustomerDetailPage":                 true,
	"internal/module/user/inbound/http/customer_page_handle.go:CustomerRfmPage":                    true,
	"internal/module/user/inbound/http/customer_page_handle.go:CustomersPage":                      true,
	"internal/module/user/inbound/http/customer_page_handle.go:customerCounterTabs":                true,
	"internal/module/user/inbound/http/customer_page_handle.go:customerDetailPageData":             true,
	"internal/module/workbench/inbound/http/canvas_handle.go:Workbench":                            true,
	"internal/module/workbench/inbound/http/canvas_handle.go:workbenchBlock":                       true,
	"internal/module/workbench/inbound/http/canvas_handle.go:workbenchTemplate":                    true,
	"internal/module/workbench/inbound/http/canvas_preview_handle.go:workbenchInstance":            true,
	"internal/module/workbench/inbound/http/dashboard_handle.go:collectOrderOverview":              true,
	"internal/module/contenttemplate/inbound/http/contenttemplates_handle.go:contentTemplatesPage": true,
	"internal/module/inventory/inbound/http/inventory_page_handle.go:InventoryStockDetailPage":     true,
	"internal/module/mail/inbound/http/mail_router.go:setupMailPagesWithDeps":                      true,
	"internal/module/order/inbound/http/coupon_handle.go:couponsPage":                              true,
	"internal/module/order/inbound/http/order_handle.go:ordersPage":                                true,
	"internal/module/order/inbound/http/order_router.go:setupOrderPages":                           true,
}

const controllerMethodMaxLines = 60

var (
	// 路由入口 Setup<Mod>Routes 不处理请求，只接收成品服务、构造句柄并挂载路由。
	// 服务构造与跨模块接线由启动组合根负责。
	controllerFileName = regexp.MustCompile(`^[a-z0-9_]+_(router|handle)\.go$`)
	// 只禁**自动合并**的入口：ShouldBind/Bind 会按 Content-Type 选 binder 并把
	// query 并进表单，写 body 与查询串的边界因此不存在。原生显式绑定
	// （ShouldBindWith/ShouldBindJSON/ShouldBindQuery）与手工读表单属另一条判据。
	controllerAutoBindMethods = map[string]bool{
		"ShouldBind": true, "Bind": true,
	}
	// 手工逐字段读表单：按文件棘轮，只减不增。
	controllerManualFormMethods = map[string]bool{
		"PostForm": true, "GetPostForm": true, "PostFormArray": true, "GetPostFormArray": true,
	}

	// 只约束查询串。c.Param 是路径参数（路由段），不属于「入参走 Query[T]」的范围。
	controllerQueryMethods = map[string]bool{
		"Query": true, "DefaultQuery": true,
	}
)

func controllerDirs(t *testing.T) []string {
	t.Helper()
	root := repoRoot(t)
	dirs, err := filepath.Glob(filepath.Join(root, "internal/module/*/inbound/http"))
	if err != nil {
		t.Fatalf("枚举控制器目录失败: %v", err)
	}
	return dirs
}

func TestControllerFileNames(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	for _, dir := range controllerDirs(t) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", dir, err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			rel, _ := filepath.Rel(root, filepath.Join(dir, name))
			rel = filepath.ToSlash(rel)
			if controllerFileName.MatchString(name) {
				continue
			}
			seen[rel] = true
			if !pendingControllerFiles[rel] {
				t.Errorf("%s：控制器文件只允许 <模块>_router.go / <域>_handle.go", rel)
			}
		}
	}
	for rel := range pendingControllerFiles {
		if !seen[rel] {
			t.Errorf("pendingControllerFiles 登记了 %s，但该文件已合规或已不存在 —— 请删掉这条登记", rel)
		}
	}
}

// TestControllerNoAutoBinding 禁止自动合并的绑定入口（ShouldBind / Bind）。
//
// 它们按 Content-Type 选 binder 并把 query 并进表单，写 body 与查询串的边界因此不存在。
// 原生显式绑定是规范允许的：ShouldBindWith(FormPost/FormMultipart)、ShouldBindJSON、
// ShouldBindQuery，以及 pkg/binding 的 ParseForm / ParseJSON / Query。
func TestControllerNoAutoBinding(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				ast.Inspect(file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || !controllerAutoBindMethods[sel.Sel.Name] {
						return true
					}
					t.Errorf("%s:%d：控制器不用自动绑定的 %s（按 Content-Type 选 binder 且合并 query）—— "+
						"普通写用 ShouldBindWith(..., binding.FormPost)，复杂输入用 ShouldBindJSON，查询用 ShouldBindQuery",
						rel, fset.Position(call.Pos()).Line, sel.Sel.Name)
					return true
				})
			}
		}
	}
}

// TestControllerNoManualFormReads 是手工逐字段读表单的棘轮：存量只减不增。
func TestControllerNoManualFormReads(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				ast.Inspect(file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || !controllerManualFormMethods[sel.Sel.Name] {
						return true
					}
					seen[rel] = true
					if !pendingControllerBinding[rel] {
						t.Errorf("%s:%d：控制器不手工逐字段读表单 %s —— 绑定成 DTO（原生显式绑定或 ParseForm）",
							rel, fset.Position(call.Pos()).Line, sel.Sel.Name)
					}
					return true
				})
			}
		}
	}
	for rel := range pendingControllerBinding {
		if !seen[rel] {
			t.Errorf("pendingControllerBinding 登记了 %s，但该文件已无手工读表单 —— 请删掉这条登记", rel)
		}
	}
}

func TestControllerQueryBinding(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				ast.Inspect(file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || !controllerQueryMethods[sel.Sel.Name] {
						return true
					}

					if id, isIdent := sel.X.(*ast.Ident); !isIdent || id.Name != "c" {
						return true
					}
					seen[rel] = true
					if !pendingControllerQuery[rel] {
						t.Errorf("%s:%d：控制器不直读查询串 %s —— 入参走 pkg/binding 的 Query[T]（键名写在 dto 的 form tag）",
							rel, fset.Position(call.Pos()).Line, sel.Sel.Name)
					}
					return true
				})
			}
		}
	}
	for rel := range pendingControllerQuery {
		if !seen[rel] {
			t.Errorf("pendingControllerQuery 登记了 %s，但该文件已无手工读查询串 —— 请删掉这条登记", rel)
		}
	}
}

// moduleAssemblyEntry 是模块唯一的装配入口（见 AGENTS.md 不变量 8），不是控制器方法。
var moduleAssemblyEntry = regexp.MustCompile(`^Setup[A-Z]\w*(Routes|Pages)$`)

func TestControllerMethodSize(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			for path, file := range pkg.Files {
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				for _, decl := range file.Decls {
					fn, ok := decl.(*ast.FuncDecl)
					if !ok || fn.Body == nil {
						continue
					}
					// 装配入口不是请求处理器：它构造模块、挂路由、接端口，体量不按控制器方法衡量。
					if moduleAssemblyEntry.MatchString(fn.Name.Name) {
						continue
					}
					start := fset.Position(fn.Pos()).Line
					end := fset.Position(fn.End()).Line
					lines := end - start + 1
					if lines <= controllerMethodMaxLines {
						continue
					}
					key := rel + ":" + fn.Name.Name
					seen[key] = true
					if !pendingControllerMethods[key] {
						t.Errorf("%s：方法 %s 有 %d 行（上限 %d）—— 装配/取数/逐行映射应下沉到 service",
							rel, fn.Name.Name, lines, controllerMethodMaxLines)
					}
				}
			}
		}
	}
	for key := range pendingControllerMethods {
		if !seen[key] {
			t.Errorf("pendingControllerMethods 登记了 %s，但该方法已达标或不存在 —— 请删掉这条登记", key)
		}
	}
}

// 页面出口判据：控制器可以选真实模板并交业务事实（AGENTS.md 两种合法出口形状），
// 但只能用共享渲染入口——它们注入请求语言、CSRF 与后台请求事实；不得直连模板引擎。

// controllerRawRenderEntries 是绕过共享接线的直连出口：控制器不得使用。
var controllerRawRenderEntries = map[string]bool{
	"RenderHTML":      true,
	"HTMLRender":      true,
	"ExecuteTemplate": true,
}

func controllerIsRouter(name string) bool {
	return name == "router.go" || strings.HasSuffix(name, "_router.go")
}

func TestControllerRenderExit(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			for path, file := range pkg.Files {
				if controllerIsRouter(filepath.Base(path)) {
					continue
				}
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				ast.Inspect(file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					if controllerRawRenderEntries[sel.Sel.Name] {
						t.Errorf("%s:%d：控制器不经共享渲染入口直接调用 %s —— 用 pkg/view 的 RenderPage / RenderBare / RenderTemplate / RenderFragment，由它注入请求语言与后台请求事实",
							rel, fset.Position(call.Pos()).Line, sel.Sel.Name)
					}
					return true
				})
			}
		}
	}
}

// controllerUIRetiredPath 是已清退的旧后台渲染包：它不存在，控制器也不得再 import。
const controllerUIRetiredPath = "go_wp/internal/adminui"

// TestControllerNoUILineImport 是终局断言：旧后台渲染包已删除，
// 控制器不能再依赖它取词 / 读请求 / 写响应 —— 对应职责分别在
// pkg/view/jet、pkg/binding、pkg/response。
func TestControllerNoUILineImport(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			for path, file := range pkg.Files {
				if controllerIsRouter(filepath.Base(path)) {
					continue
				}
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				for _, imp := range file.Imports {
					if imp.Path == nil || imp.Path.Value != "\""+controllerUIRetiredPath+"\"" {
						continue
					}
					t.Errorf("%s:%d：旧后台渲染包已删除，控制器不得再 import %s —— "+
						"取词走 pkg/view/jet、读请求走 pkg/binding、响应走 pkg/response",
						rel, fset.Position(imp.Pos()).Line, controllerUIRetiredPath)
				}
			}
		}
	}
}

func TestControllerNoNormalization(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, dir := range controllerDirs(t) {
		pkgs, err := parser.ParseDir(fset, dir, func(fi os.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", dir, err)
		}
		for _, pkg := range pkgs {
			for path, file := range pkg.Files {
				if controllerIsRouter(filepath.Base(path)) {
					continue
				}
				rel, _ := filepath.Rel(root, path)
				rel = filepath.ToSlash(rel)
				ast.Inspect(file, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					pkgIdent, ok := sel.X.(*ast.Ident)
					if !ok || pkgIdent.Name != "bulkids" || sel.Sel.Name != "Normalize" {
						return true
					}
					seen[rel] = true
					if !pendingControllerNormalize[rel] {
						t.Errorf("%s:%d：控制器不做批量 id 归一 —— 归一（去重 / 上限）搬进 service，"+
							"控制器只绑请求、调用例、写响应",
							rel, fset.Position(call.Pos()).Line)
					}
					return true
				})
			}
		}
	}
	for rel := range pendingControllerNormalize {
		if !seen[rel] {
			t.Errorf("pendingControllerNormalize 登记了 %s，但该文件已不做归一 —— 请删掉这条登记", rel)
		}
	}
}
