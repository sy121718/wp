package main

// 页面模板字段校验：把「模板里引用的裸字段」与「控制器传给渲染入口的 data 的静态类型」对上。
//
// 为什么必须用 go/types 而不是正则：
//  1. 模板名是包级常量、data 是局部变量，两者在源码里从不以字面量形式相邻出现。
//     data 的静态类型由被调函数的返回类型决定（`view, verr := h.settingsData(...)` 后
//     直接 `RenderPage(c, tpl, view)`），只有类型检查器能回答「这个表达式是什么类型」。
//  2. 结构体字段集合包含嵌入提升、类型别名、泛型实例化与指针解引用；正则只能匹配
//     字面文本，无法判断 `.Orders` 是字段、方法名，还是从嵌入结构提升上来的。
//  3. 常量模板名可能由 `const dir = "admin/"` + `dir + "order.html"` 拼成，
//     只有 constant.Value 能求值到确定字符串，正则抠引号会静默漏掉这类调用点。
//  4. 反过来说，正则也分不清「tpl 是模板名」还是「第二个参数是别的字符串」——
//     位置由函数签名决定，而不是由引号出现顺序决定。
//
// 本轮边界：只校验顶层（dot 仍是渲染根）的字段引用。`{{ range .Orders }}` 块内
// dot 变成元素，元素类型推断留待后续，块内引用一律计为「未校验」而不是猜。

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/engine/loaders/multi"

	"golang.org/x/tools/go/packages"
)

// renderShape 描述一个渲染入口在实参表里的位置（下标从 0 起）。
type renderShape struct {
	TplArg  int
	DataArg int
}

// defaultRenderShapes 是本仓渲染入口清单，键为「包路径.函数名」；
// 方法入口键为「包路径.(*接收者).方法名」。
//
// 键用 go/types 解析出的真实函数对象拼装，不按源码里的标识符名匹配：
// 同一个名字可能被别名导入（pageview / view 都指向 go_wp/pkg/view），
// 也可能被同名函数遮蔽。只有函数对象能确定它到底属于哪个包。
func defaultRenderShapes() map[string]renderShape {
	return map[string]renderShape{
		"go_wp/pkg/view.RenderPage":           {TplArg: 1, DataArg: 2},
		"go_wp/pkg/view.RenderFragment":       {TplArg: 1, DataArg: 2},
		"go_wp/pkg/view.RenderBare":           {TplArg: 1, DataArg: 2},
		"go_wp/pkg/view.RenderFragmentStatus": {TplArg: 2, DataArg: 3},
		"go_wp/pkg/web.(*Ctx).HTML":           {TplArg: 1, DataArg: 2},
	}
}

// pageCheckOptions 是一次校验的全部输入。测试用同一个入口喂最小夹具模块。
type pageCheckOptions struct {
	// Dir 是加载包的目录（模块根），packages.Load 的 Dir。
	Dir string
	// Patterns 是包匹配模式，默认覆盖本模块全部包。
	Patterns []string
	// Renders 是渲染入口清单。
	Renders map[string]renderShape
	// Roots 是模板根，按顺序尝试解析模板名。
	Roots []string
	// Verbose 打开时逐条打印被跳过的模板及原因（回答「哪些没覆盖」）。
	Verbose bool
}

// defaultPageCheckOptions 是主流程用的配置。
func defaultPageCheckOptions(roots []string, verbose bool) pageCheckOptions {
	return pageCheckOptions{
		Dir:      repoRootDir(),
		Patterns: []string{"./..."},
		Renders:  defaultRenderShapes(),
		Roots:    roots,
		Verbose:  verbose,
	}
}

// pageFieldReport 是覆盖率统计与告警清单。告警只打印，不参与退出码。
type pageFieldReport struct {
	CallSites       int // 命中的渲染调用点总数
	MappedTemplates int // 成功建立「模板 → data 类型」映射的模板数
	Conflicts       int // 同一模板被映射到多个不同类型，已跳过
	Unreliable      int // 同一模板另有出口传 map/接口，键空间静态不可见，已跳过
	ParseSkipped    int // 模板解析失败，等于没校验
	UncoveredCalls  int // 有调用点但模板名不是常量、或 data 类型不是结构体

	CheckedFields int // 真正参与校验的顶层字段引用数
	SkippedFields int // 顶层以外的引用（range 块内）与无法继续推断的链，计未校验

	Warnings []string
	// Skipped 是「建立了调用点但没参与校验」的模板与原因，供 -v 打印。
	Skipped []string
}

// pageDataSource 是一个模板名对应的 data 静态类型。
type pageDataSource struct {
	Named *types.Named
	Type  string // 展示用类型名（不带包路径）
}

// checkPageFields 加载包 → 收集渲染调用 → 建「模板 → data 类型」映射 → 校验模板字段。
func checkPageFields(opt pageCheckOptions) (*pageFieldReport, error) {
	report := &pageFieldReport{}

	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps,
		Dir:   opt.Dir,
		Tests: false,
	}
	pkgs, err := packages.Load(cfg, opt.Patterns...)
	if err != nil {
		return nil, err
	}
	// 包加载有错时类型信息不完整，继续校验会把「没解析到」当成「字段不存在」，
	// 变成一大片误报。此处整体放弃，由调用方打印说明。
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return nil, fmt.Errorf("包 %s 加载失败：%v", pkg.PkgPath, pkg.Errors[0])
		}
	}

	// 模板名按「模板真实文件路径」归档：同一个模板可能写成 "admin/a.html"，
	// 也可能写成 "/admin/a.html"，落到磁盘是同一个文件。
	sources := map[string]pageDataSource{}
	typesByFile := map[string][]pageDataSource{}
	// unreliable 记录「同一模板还有出口传了 map/any」的模板：静态看不到那些键，
	// 只按结构体判会整页误报，因此这些模板整体跳过。
	unreliable := map[string]bool{}

	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				shape, matched := renderShapeOf(call, pkg.TypesInfo, opt.Renders)
				if !matched {
					return true
				}
				report.CallSites++

				tpl, ok := constStringValue(pkg.TypesInfo, shape.TplArg, call)
				if !ok {
					report.UncoveredCalls++
					return true
				}
				path, ok := resolveTemplatePath(opt.Roots, tpl)
				if !ok {
					report.UncoveredCalls++
					return true
				}
				named, ok := dataStructType(pkg.TypesInfo, shape.DataArg, call)
				if !ok {
					// 同一模板还有别的出口传 map[string]any 时，那个出口提供的键
					// 静态看不到；只按结构体判会把整页字段全报成缺陷，因此整块放弃。
					unreliable[path] = true
					report.UncoveredCalls++
					return true
				}
				src := pageDataSource{Named: named, Type: typeDisplay(named)}
				typesByFile[path] = append(typesByFile[path], src)
				return true
			})
		}
	}

	// 同一模板被不同类型渲染：说明调用点之间存在真实分歧（或其中一处传错），
	// 本轮不猜哪一个对，整块跳过并计入冲突。
	for path, list := range typesByFile {
		if unreliable[path] {
			report.Unreliable++
			report.Skipped = append(report.Skipped, relTemplatePath(opt.Roots[0], path)+"：另有出口传 map/接口，键空间静态不可见")
			continue
		}
		var chosen pageDataSource
		conflict := false
		for i, src := range list {
			if i == 0 {
				chosen = src
				continue
			}
			if !types.Identical(chosen.Named, src.Named) {
				conflict = true
				break
			}
		}
		if conflict {
			report.Conflicts++
			report.Skipped = append(report.Skipped, relTemplatePath(opt.Roots[0], path)+"：被多个不同类型的 DTO 渲染")
			continue
		}
		sources[path] = chosen
		report.MappedTemplates++
	}

	// 模板集合要稳定：先按路径排序再逐条解析，告警顺序才可回归比对。
	paths := make([]string, 0, len(sources))
	for path := range sources {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	// 与 main.go 一致：把全部模板根都挂上。只用第一个根会让「import 公共 partial」
	// 的页面解析失败，然后被静默跳过 —— 覆盖率会凭空掉一截且看不出原因。
	loaders := make([]jet.Loader, 0, len(opt.Roots))
	for _, root := range opt.Roots {
		if info, statErr := os.Stat(root); statErr == nil && info.IsDir() {
			loaders = append(loaders, jet.NewOSFileSystemLoader(root))
		}
	}
	if len(loaders) == 0 {
		return report, nil
	}
	var loader jet.Loader = loaders[0]
	if len(loaders) > 1 {
		loader = multi.NewLoader(loaders...)
	}
	set := jet.NewSet(loader, jet.WithSafeWriter(nil), jet.InDevelopmentMode())
	for _, path := range paths {
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			continue
		}
		rel := relTemplatePath(opt.Roots[0], path)
		// 用真实引擎解析：字段引用的 AST 由引擎给出，不自写模板解析器。
		tpl, parseErr := set.Parse(rel, string(content))
		if parseErr != nil || tpl == nil {
			// 语法错误已由 main.go 的 parse 检查报出，这里不重复报；
			// 但要计数：解析失败的模板等于没校验，必须让人看得见。
			report.ParseSkipped++
			continue
		}
		refs, skipped := collectRootFields(tpl.Root)
		report.SkippedFields += skipped
		src := sources[path]
		available := strings.Join(sortedKeys(viewKeySet(src.Named)), ", ")
		reported := map[string]struct{}{}
		for _, ref := range refs {
			report.CheckedFields++
			missing := missingFieldPath(src.Named, ref.Ident)
			if missing == "" {
				continue
			}
			// 同一行的同一字段重复出现只报一次：告警是给人读的，不是引用计数。
			line := fmt.Sprintf(
				"%s:%d: 页面模板引用了 %s 上不存在的字段 .%s（可用字段：%s）",
				rel, ref.Line, src.Type, missing, available,
			)
			if _, dup := reported[line]; dup {
				continue
			}
			reported[line] = struct{}{}
			report.Warnings = append(report.Warnings, line)
		}
	}

	sort.Strings(report.Warnings)
	return report, nil
}

// renderShapeOf 判断一个调用是否是登记过的渲染入口，并返回实参位置。
//
// 判据来自 types.Info 里的函数对象：别名导入、同名遮蔽、方法接收者都在这里定死。
func renderShapeOf(call *ast.CallExpr, info *types.Info, shapes map[string]renderShape) (renderShape, bool) {
	var fn *types.Func
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		fn, _ = info.Uses[fun].(*types.Func)
	case *ast.SelectorExpr:
		fn, _ = info.Uses[fun.Sel].(*types.Func)
	}
	if fn == nil || fn.Pkg() == nil {
		return renderShape{}, false
	}
	key := fn.Pkg().Path() + "." + fn.Name()
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		recv := sig.Recv().Type()
		if ptr, isPtr := recv.(*types.Pointer); isPtr {
			recv = ptr.Elem()
		}
		named, isNamed := recv.(*types.Named)
		if !isNamed {
			return renderShape{}, false
		}
		key = fn.Pkg().Path() + ".(*" + named.Obj().Name() + ")." + fn.Name()
	}
	shape, ok := shapes[key]
	if !ok {
		return renderShape{}, false
	}
	return shape, true
}

// constStringValue 用 go/types 的常量求值取第 index 个实参的字符串值。
//
// 常量拼装（`const dir = "admin/"; dir + "order.html"`）、具名常量、以及
// 跨包常量都能算出确定结果，正则抠引号做不到这一点。
func constStringValue(info *types.Info, index int, call *ast.CallExpr) (string, bool) {
	if index < 0 || index >= len(call.Args) {
		return "", false
	}
	tv, ok := info.Types[call.Args[index]]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// dataStructType 取第 index 个实参的静态类型，且要求它（解引用后）是结构体。
func dataStructType(info *types.Info, index int, call *ast.CallExpr) (*types.Named, bool) {
	if index < 0 || index >= len(call.Args) {
		return nil, false
	}
	tv, ok := info.Types[call.Args[index]]
	if !ok || tv.Type == nil {
		return nil, false
	}
	return asNamedStruct(tv.Type)
}

// asNamedStruct 解指针后要求底层是结构体。map/接口/切片等一律返回 false：
// 这正是「拿不到类型就跳过、不要猜」的落点。
func asNamedStruct(t types.Type) (*types.Named, bool) {
	for {
		ptr, ok := t.(*types.Pointer)
		if !ok {
			break
		}
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return nil, false
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return nil, false
	}
	return named, true
}

// typeDisplay 给告警用的类型名：用包名限定而不是完整路径，读起来短且够定位。
func typeDisplay(named *types.Named) string {
	return types.TypeString(named, func(p *types.Package) string { return p.Name() })
}

// requestFactKeys 是渲染期由共享基础设施注入的键，不属于任何 DTO。
//
// 来源（改动这些地方时同步这里，否则会变成误报或漏报）：
//   - pkg/view/admin_page.go 的 PreparePage：csrf_token / PermSet / Buttons /
//     NavItems / NavCurrentPath / SidebarPinned / CurrentUser；
//   - pkg/view/map.go 的 AttachPagination：Pagination；
//   - pkg/view/jet/request_text.go 的 Inject：lang / t / langs / req_path / lang_redirect。
var requestFactKeys = map[string]struct{}{
	"csrf_token": {}, "PermSet": {}, "Buttons": {}, "NavItems": {}, "NavCurrentPath": {},
	"SidebarPinned": {}, "CurrentUser": {}, "Pagination": {},
	"lang": {}, "t": {}, "langs": {}, "req_path": {}, "lang_redirect": {},
}

// viewKeySet 收集模板真正能访问到的键（含嵌入提升与 view tag 改名）。
//
// 模板拿到的不是 DTO 本身，而是 pkg/view.MapOf 把 DTO 展开出来的 map：
// 只有导出字段、键名默认取字段名、可用 `view:"x"` 改名、嵌入结构体的键提升上来。
// 因此判据必须是「MapOf 会产出哪些键」，而不是「结构体有哪些字段名」——
// 只按字段名判会把 workbench 里 `.title` / `.pageId` 这类改名键全报成缺陷。
func viewKeySet(named *types.Named) map[string]struct{} {
	out := map[string]struct{}{}
	for key := range requestFactKeys {
		out[key] = struct{}{}
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return out
	}
	collectViewKeys(st, out, map[*types.Struct]bool{}, 0)
	return out
}

func collectViewKeys(st *types.Struct, out map[string]struct{}, seen map[*types.Struct]bool, depth int) {
	if st == nil || depth > 6 || seen[st] {
		return
	}
	seen[st] = true
	for i := 0; i < st.NumFields(); i++ {
		field := st.Field(i)
		if field.Anonymous() {
			// MapOf 对嵌入字段只做键提升，不放它自己的名字，这里保持一致。
			if embedded, ok := asNamedStruct(field.Type()); ok {
				inner, _ := embedded.Underlying().(*types.Struct)
				collectViewKeys(inner, out, seen, depth+1)
			}
			continue
		}
		if !field.Exported() {
			continue
		}
		out[field.Name()] = struct{}{}
		if tag := viewTagName(st.Tag(i)); tag != "" {
			out[tag] = struct{}{}
		}
	}
}

// viewTagName 取结构体字段的 `view:"..."` 键名覆盖。
func viewTagName(tag string) string {
	return reflect.StructTag(tag).Get("view")
}

// lookupViewKey 在 DTO 里找一个键（字段名或 view tag），返回该键的值类型。
//
// 顺序与 MapOf 一致：本层直接字段优先，找不到再进嵌入结构体（外层覆盖内层）。
func lookupViewKey(t types.Type, name string) (types.Type, bool) {
	named, ok := asNamedStruct(t)
	if !ok {
		return nil, false
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil, false
	}
	return lookupKeyInStruct(st, name, 0)
}

func lookupKeyInStruct(st *types.Struct, name string, depth int) (types.Type, bool) {
	if st == nil || depth > 6 {
		return nil, false
	}
	for i := 0; i < st.NumFields(); i++ {
		field := st.Field(i)
		if field.Anonymous() || !field.Exported() {
			continue
		}
		if field.Name() == name || viewTagName(st.Tag(i)) == name {
			return field.Type(), true
		}
	}
	for i := 0; i < st.NumFields(); i++ {
		field := st.Field(i)
		if !field.Anonymous() {
			continue
		}
		embedded, ok := asNamedStruct(field.Type())
		if !ok {
			continue
		}
		inner, _ := embedded.Underlying().(*types.Struct)
		if found, ok := lookupKeyInStruct(inner, name, depth+1); ok {
			return found, true
		}
	}
	return nil, false
}

// missingFieldPath 按字段链逐跳查表，返回第一个不存在的跳（含其后余下路径）。
//
// 某一跳不是结构体（切片/映射/接口/标量）时停止并返回空：本轮不做元素类型推断，
// 猜下去会把合法模板报成缺陷。这正是「拿不到类型就跳过、不要猜」的落点。
func missingFieldPath(root *types.Named, idents []string) string {
	if root == nil || len(idents) == 0 {
		return ""
	}
	// 渲染期注入的请求事实键不属于 DTO，模板引用它们完全合法。
	if _, injected := requestFactKeys[idents[0]]; injected {
		return ""
	}
	var cur types.Type = root
	for i, name := range idents {
		if name == "" {
			return ""
		}
		// 当前跳不是结构体（any / 接口 / map / 切片 / 标量）：类型链断在这里，
		// 后面几跳根本无从判断，整链算未校验而不是缺陷。DTO 里 `Err any`、
		// `Settings map[string]any` 这类写法在真实代码里很常见，不挡住会刷屏误报。
		if _, ok := asNamedStruct(cur); !ok {
			return ""
		}
		fieldType, ok := lookupViewKey(cur, name)
		if !ok {
			return strings.Join(idents[i:], ".")
		}
		if i == len(idents)-1 {
			return ""
		}
		cur = fieldType
	}
	return ""
}

// fieldRef 是一条顶层字段引用；Ident 保留整条链（`.A.B` → ["A","B"]）。
type fieldRef struct {
	Ident []string
	Line  int
}

// collectRootFields 收集 dot 仍是渲染根的字段引用，返回（引用表, 未校验条数）。
//
// 引擎的 AST 决定了作用域规则：{{if}} 不改变 dot，{{range}} 的块体把 dot 换成
// 元素，{{range}} 的 {{else}} 分支 dot 不变。所以只有 range 块体需要降级为
// 「未校验」，不是简单按缩进或按关键字一刀切。
func collectRootFields(root *jet.ListNode) ([]fieldRef, int) {
	var refs []fieldRef
	skipped := 0
	walkTemplateNode(root, true, &refs, &skipped)
	return refs, skipped
}

func walkTemplateNode(node jet.Node, rootDot bool, refs *[]fieldRef, skipped *int) {
	switch n := node.(type) {
	case nil:
		return
	case *jet.ListNode:
		// 引擎里子节点一律是指针字段，nil 会以「类型化 nil」进入接口，
		// 上面的 case nil 匹配不到，每个分支必须自己挡一次。
		if n == nil {
			return
		}
		for _, child := range n.Nodes {
			walkTemplateNode(child, rootDot, refs, skipped)
		}
	case *jet.ActionNode:
		if n == nil {
			return
		}
		walkTemplateNode(n.Pipe, rootDot, refs, skipped)
		// `{{ x := .Field }}` 的右值挂在 Set 上，不是 Pipe；漏掉它会少校验一大片。
		if n.Set != nil {
			for _, expr := range n.Set.Right {
				walkTemplateNode(expr, rootDot, refs, skipped)
			}
		}
	case *jet.PipeNode:
		if n == nil {
			return
		}
		for _, cmd := range n.Cmds {
			walkTemplateNode(cmd, rootDot, refs, skipped)
		}
	case *jet.CommandNode:
		if n == nil {
			return
		}
		walkTemplateNode(n.BaseExpr, rootDot, refs, skipped)
		for _, expr := range n.Exprs {
			walkTemplateNode(expr, rootDot, refs, skipped)
		}
	case *jet.FieldNode:
		if n == nil || len(n.Ident) == 0 || n.Ident[0] == "" {
			return
		}
		if !rootDot {
			*skipped++
			return
		}
		*refs = append(*refs, fieldRef{Ident: n.Ident, Line: n.Line})
	case *jet.IfNode:
		if n == nil {
			return
		}
		// if 的表达式与两个分支都在原 dot 下求值。
		walkTemplateNode(n.Expression, rootDot, refs, skipped)
		if n.Set != nil {
			for _, expr := range n.Set.Right {
				walkTemplateNode(expr, rootDot, refs, skipped)
			}
		}
		walkTemplateNode(n.List, rootDot, refs, skipped)
		walkTemplateNode(n.ElseList, rootDot, refs, skipped)
	case *jet.RangeNode:
		if n == nil {
			return
		}
		// 被遍历的表达式本身仍在当前 dot 下求值。
		walkTemplateNode(n.Expression, rootDot, refs, skipped)
		if n.Set != nil {
			for _, expr := range n.Set.Right {
				walkTemplateNode(expr, rootDot, refs, skipped)
			}
		}
		// 块体里 dot 变成元素：本轮不做元素类型推断，整块降级为未校验。
		walkTemplateNode(n.List, false, refs, skipped)
		// {{else}} 分支的 dot 保持不变。
		walkTemplateNode(n.ElseList, rootDot, refs, skipped)
	case *jet.BlockNode:
		if n == nil {
			return
		}
		// go_wp 的页面都是 `{{extends "layout"}}{{block body()}}…{{end}}`：
		// 页面体不在 Root 上，而在 BlockNode.List 里，不下探等于整页没查。
		// 只有「无参数、无自定义 dot 表达式」的块才沿用当前 dot；
		// 带参数的块由 {{yield}} 传值，dot 是什么静态看不到，降级为未校验。
		sameDot := rootDot && n.Expression == nil &&
			(n.Parameters == nil || len(n.Parameters.List) == 0)
		walkTemplateNode(n.List, sameDot, refs, skipped)
		// Content 是 {{yield}} 传进来的片段，用调用方（当前）的 dot 渲染。
		walkTemplateNode(n.Content, rootDot, refs, skipped)
	default:
		// 其余节点（try/catch、内建表达式等）本轮不下探：少报好过误报。
	}
}

// resolveTemplatePath 把模板名解析到磁盘文件，规则与 main.go 的引用检查一致。
func resolveTemplatePath(roots []string, name string) (string, bool) {
	ref := strings.TrimPrefix(name, "/")
	if ref == "" {
		return "", false
	}
	for _, root := range roots {
		base := filepath.Join(root, filepath.FromSlash(ref))
		if fileExists(base) {
			return base, true
		}
		for _, suffix := range []string{".jet", ".html.jet", ".jet.html", ".html"} {
			if fileExists(base + suffix) {
				return base + suffix, true
			}
		}
	}
	return "", false
}

// relTemplatePath 输出模板相对第一个模板根的路径（与既有告警格式一致）。
func relTemplatePath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

// reportPageFields 打印覆盖率统计与告警清单。
//
// 告警只打印、不进入退出码：本轮是新检查器，误报率尚未压到可以阻塞构建的水平，
// 阻塞会让所有人都被迫加豁免。统计行进 stderr（与既有汇总一致），提五行进 stdout
// 便于 grep。
func reportPageFields(opt pageCheckOptions) {
	report, err := checkPageFields(opt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "jetcheck: 页面字段校验跳过：%v\n", err)
		return
	}
	for _, warning := range report.Warnings {
		fmt.Println(warning)
	}
	if opt.Verbose {
		for _, skipped := range report.Skipped {
			fmt.Fprintf(os.Stderr, "jetcheck: 未覆盖 %s\n", skipped)
		}
	}
	fmt.Fprintf(os.Stderr,
		"jetcheck: 页面字段：%d 个渲染调用点，%d 个模板建立映射"+
			"（%d 个因类型冲突跳过，%d 个因另有 map 出口跳过），"+
			"%d 个调用点未能归属（模板名非常量 / 模板文件解析不到），"+
			"顶层字段校验 %d 处，未校验 %d 处（range 块内或类型链断点），"+
			"%d 个模板解析失败未校验，告警 %d 条\n",
		report.CallSites, report.MappedTemplates, report.Conflicts, report.Unreliable,
		report.UncoveredCalls, report.CheckedFields, report.SkippedFields, report.ParseSkipped, len(report.Warnings))
}
