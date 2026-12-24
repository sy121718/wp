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
// 沿路由绑定直接返回的数据和显式渲染调用追踪字段，包含可推断的 range 元素。

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	jet "go_wp/pkg/view/engine"
	"go_wp/pkg/view/engine/loaders/multi"
	viewjet "go_wp/pkg/view/jet"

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
		"go_wp/pkg/web.(*Ctx).Respond":        {TplArg: -1, DataArg: 0},
		"go_wp/pkg/web.(*Ctx).View":           {TplArg: 0, DataArg: 1},
		"go_wp/pkg/web.(*Ctx).Fragment":       {TplArg: 0, DataArg: 1},
		"go_wp/pkg/web.(*Ctx).BareView":       {TplArg: 0, DataArg: 1},
		"go_wp/pkg/web.(*Ctx).FragmentStatus": {TplArg: 1, DataArg: 2},
		"go_wp/pkg/web.(*Ctx).Block":          {TplArg: 0, DataArg: 2},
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

// pageFieldReport 是覆盖率统计与字段问题清单。已确认的字段问题参与退出码。
type pageFieldReport struct {
	CallSites       int // 命中的渲染调用点总数
	MappedTemplates int // 成功建立「模板 → data 类型」映射的模板数
	Conflicts       int // 同一模板被映射到多个不同类型，已跳过
	Unreliable      int // 同一模板另有出口传 map/接口，键空间静态不可见，已跳过
	ParseSkipped    int // 模板解析失败，等于没校验
	UncoveredCalls  int // 有调用点但模板名不是常量、或 data 类型不是结构体

	CheckedFields int // 真正参与校验的字段引用数（含 range 元素字段）
	SkippedFields int // 无法校验的字段引用数：类型链断点，或 range 元素类型推断不出来

	Warnings []string
	// Skipped 是「建立了调用点但没参与校验」的模板与原因，供 -v 打印。
	Skipped []string
	// Degraded 是无法校验的字段引用明细（模板:行 .链 + 原因），-v 时打印：
	// 「未校验」是个数字，回答「剩下的到底是什么」只能靠这份清单。
	Degraded []string
}

// pageDataSource 是一个模板名对应的 data 静态类型。
type pageDataSource struct {
	Named        *types.Named
	Type         string // 展示用类型名（不带包路径）
	TemplateName string // 相对于实际命中的加载根，用于引擎解析相对引用。
}

// 只认当前函数的返回语句。回调内部的 return 不提供路由的模板数据。
func enclosingHandler(info *types.Info, stack []ast.Node) *types.Func {
	for i := len(stack) - 1; i >= 0; i-- {
		switch d := stack[i].(type) {
		case *ast.FuncLit:
			return nil
		case *ast.FuncDecl:
			handler, _ := info.Defs[d.Name].(*types.Func)
			return handler
		}
	}
	return nil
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
	bound, err := boundPageTemplates(pkgs, opt.Roots)
	if err != nil {
		return nil, err
	}

	record := func(pos token.Position, tpl string, named *types.Named, viaRoute bool) {
		report.CallSites++
		path, name, ok := resolveTemplatePath(opt.Roots, tpl)
		if tpl == "" || !ok {
			if viaRoute {
				reason := "无法确定唯一整页模板（动态路由、多模板或局部块）"
				if tpl != "" {
					reason = "未找到绑定模板 " + tpl
				}
				report.Skipped = append(report.Skipped, fmt.Sprintf("%s：%s", pos, reason))
			}
			report.UncoveredCalls++
			return
		}
		if named == nil {
			unreliable[path] = true
			report.UncoveredCalls++
			return
		}
		typesByFile[path] = append(typesByFile[path], pageDataSource{Named: named, Type: typeDisplay(named), TemplateName: name})
	}
	for _, pkg := range pkgs {
		info := pkg.TypesInfo
		if info == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			ast.PreorderStack(file, nil, func(node ast.Node, stack []ast.Node) bool {
				if ret, ok := node.(*ast.ReturnStmt); ok {
					if len(ret.Results) > 0 && info.Types[ret.Results[0]].IsNil() {
						return true
					}
					handler := enclosingHandler(info, stack)
					view, registered := bound[handler]
					if !registered || view.nonViewOnly {
						return true
					}
					if _, data := directHandler(handler); data {
						named, _ := dataStructType(info, 0, ret.Results)
						record(pkg.Fset.Position(ret.Pos()), view.template, named, true)
					}
					return true
				}
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				shape, matched := renderShapeOf(call, info, opt.Renders)
				if !matched {
					return true
				}
				tpl, _ := constStringValue(info, shape.TplArg, call)
				if shape.TplArg < 0 {
					view := bound[enclosingHandler(info, stack)]
					if view.nonViewOnly {
						return true
					}
					tpl = view.template
				}
				named, _ := dataStructType(info, shape.DataArg, call.Args)
				record(pkg.Fset.Position(call.Pos()), tpl, named, shape.TplArg < 0)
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
	set := jet.NewSet(loader, jet.WithSafeWriter(nil), jet.InDevelopmentMode(), viewjet.WithAdminSugar())
	for _, path := range paths {
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			continue
		}
		rel := relTemplatePath(opt.Roots[0], path)
		src := sources[path]
		// 诊断路径可跨模板根，但 Jet 必须用实际加载根下的模板名称解析相对引用。
		tpl, parseErr := set.Parse(src.TemplateName, string(content))
		if parseErr != nil || tpl == nil {
			report.ParseSkipped++
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s: 页面字段未校验，模板解析失败：%v", rel, parseErr))
			continue
		}
		refs, orphans := collectFields(tpl.Root, dotState{known: true, typ: src.Named})
		report.SkippedFields += len(orphans)
		for _, orphan := range orphans {
			report.Degraded = append(report.Degraded,
				fmt.Sprintf("%s:%d .%s（dot 不可推断）", rel, orphan.Line, strings.Join(orphan.Ident, ".")))
		}
		reported := map[string]struct{}{}
		for _, ref := range refs {
			dot := ref.Dot
			if dot == nil {
				// 没有根类型的入口：按渲染根 DTO 校验（历史口径）。
				dot = src.Named
			}
			named, ok := asNamedStruct(dot)
			if !ok {
				// range 元素类型是标量/接口/映射值域：链断在这里，计未校验而不是缺陷。
				report.SkippedFields++
				report.Degraded = append(report.Degraded, fmt.Sprintf("%s:%d .%s（dot 类型 %s 不是结构体）",
					rel, ref.Line, strings.Join(ref.Ident, "."), types.TypeString(dot, nil)))
				continue
			}
			report.CheckedFields++
			missing := missingFieldPath(named, ref.Ident)
			if missing == "" {
				continue
			}
			available := strings.Join(sortedKeys(viewKeySet(named)), ", ")
			// 同一行的同一字段重复出现只报一次：告警是给人读的，不是引用计数。
			line := fmt.Sprintf(
				"%s:%d: 页面模板引用了 %s 上不存在的字段 .%s（可用字段：%s）",
				rel, ref.Line, typeDisplay(named), missing, available,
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
func dataStructType(info *types.Info, index int, args []ast.Expr) (*types.Named, bool) {
	if index < 0 || index >= len(args) {
		return nil, false
	}
	tv, ok := info.Types[args[index]]
	if !ok || tv.Type == nil {
		return nil, false
	}
	if tuple, ok := tv.Type.(*types.Tuple); ok && tuple.Len() == 2 && len(args) == 1 {
		return asNamedStruct(tuple.At(0).Type())
	}
	return asNamedStruct(tv.Type)
}

// asNamedStruct 解指针后要求底层是结构体。map/接口/切片等一律返回 false：
// 这正是「拿不到类型就跳过、不要猜」的落点。
func asNamedStruct(t types.Type) (*types.Named, bool) {
	for {
		// contract 层大量使用 `type X = dto.X` 别名：go/types 用 *types.Alias 表示，
		// 不先展开就会把别名当成「不是结构体」，整块数据被误判为不可校验。
		if alias, ok := t.(*types.Alias); ok {
			t = types.Unalias(alias)
			continue
		}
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
//   - pkg/view/admin_page.go 的 PreparePage：csrf_token / Buttons /
//     NavItems / NavCurrentPath / SidebarPinned / CurrentUser；
//   - pkg/view/map.go 的 AttachPagination：Pagination；
//   - pkg/view/jet/request_text.go 的 Inject：lang / t / langs / req_path / lang_redirect。
var requestFactKeys = map[string]struct{}{
	"csrf_token": {}, "Buttons": {}, "NavItems": {}, "NavCurrentPath": {},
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
			// 模板可以调用值上的方法（`row.CompletedAt.Format("2006-01-02")`）：方法名不是
			// 字段，但完全合法。方法之后无法静态继续，整链按「已校验」处理，不猜。
			if methodExists(cur, name) {
				return ""
			}
			return strings.Join(idents[i:], ".")
		}
		if i == len(idents)-1 {
			return ""
		}
		cur = fieldType
	}
	return ""
}

// methodExists 判断该类型上是否有同名方法（含指针方法集）。
//
// MapOf 展开的是渲染根，键只有字段；但字段值本身是原始值，模板在值上调用方法是合法的，
// 因此链上任何一跳命中方法都算合法终点。
func methodExists(t types.Type, name string) bool {
	if t == nil || name == "" {
		return false
	}
	obj, _, _ := types.LookupFieldOrMethod(t, true, nil, name)
	_, isFunc := obj.(*types.Func)
	return isFunc
}

// fieldRef 是一条字段引用；Ident 保留整条链（`.A.B` → ["A","B"]）。
//
// Dot 是该引用所处的 dot 静态类型：顶层引用是渲染根的 DTO，`{{range}}` 块体里是
// 推断出来的元素类型。Dot 为 nil 表示走查时拿不到类型（collectRootFields 这个旧入口），
// 校验阶段按渲染根 DTO 处理。
type fieldRef struct {
	Ident []string
	Line  int
	Dot   types.Type
}

// dotState 是走查时的作用域：当前 dot 能否校验、类型是什么、range 循环变量绑定了什么。
//
// known=false 表示 dot 已经离开渲染根、且元素类型推断不出来（any / 接口 / 泛型参数 /
// 类型链断点）：块体内引用整体降级为未校验，不猜。typ 只在 known 为真时有意义：
// 没有根类型的入口 known 为真而 typ 为 nil。
type dotState struct {
	known bool
	typ   types.Type
	vars  map[string]types.Type
}

// withoutDot 返回「dot 已不可校验、但循环变量仍然有效」的作用域。
func (s dotState) withoutDot() dotState {
	return dotState{vars: s.vars}
}

// chainType 从给定 dot 类型出发逐跳查字段，返回链尾类型。
//
// 任何一跳不是结构体、或键不存在都返回 false：这正是「拿不到类型就跳过、不要猜」。
func chainType(dot types.Type, idents []string) (types.Type, bool) {
	if dot == nil || len(idents) == 0 {
		return nil, false
	}
	cur := dot
	for _, name := range idents {
		if name == "" {
			return nil, false
		}
		fieldType, ok := lookupViewKey(cur, name)
		if !ok {
			return nil, false
		}
		cur = fieldType
	}
	return cur, true
}

// rangeElemType 由集合类型推断 range 的元素类型：切片/数组/通道取元素，映射取值。
//
// 接口（含 any）、泛型参数、标量与类型链断点一律返回 false，调用方保持原有降级语义。
func rangeElemType(t types.Type) (types.Type, bool) {
	if t == nil {
		return nil, false
	}
	for {
		ptr, ok := t.(*types.Pointer)
		if !ok {
			break
		}
		t = ptr.Elem()
	}
	switch u := t.Underlying().(type) {
	case *types.Slice:
		return u.Elem(), true
	case *types.Array:
		return u.Elem(), true
	case *types.Chan:
		return u.Elem(), true
	case *types.Map:
		// 映射取值：块体 dot 是 value；key 只能通过两个循环变量的第一个拿到。
		return u.Elem(), true
	}
	return nil, false
}

// rangeCollection 解出 range 被遍历的值表达式：(起点 dot 类型, 字段链, 是否解出)。
//
// 只认两种形状：`{{range .Items}}`（链从当前 dot 起）与 `{{range v.Children}}`
// （链从已推断出的循环变量起）。函数调用、管道、下标表达式都不猜。
func (s dotState) rangeCollection(expr jet.Expression) (types.Type, []string, bool) {
	switch e := expr.(type) {
	case *jet.FieldNode:
		if e == nil || len(e.Ident) == 0 || !s.known || s.typ == nil {
			return nil, nil, false
		}
		return s.typ, e.Ident, true
	case *jet.ChainNode:
		if e == nil || len(e.Field) == 0 {
			return nil, nil, false
		}
		id, ok := e.Node.(*jet.IdentifierNode)
		if !ok || id == nil {
			return nil, nil, false
		}
		bound, ok := s.vars[id.Ident]
		if !ok || bound == nil {
			return nil, nil, false
		}
		return bound, e.Field, true
	}
	return nil, nil, false
}

// rangeVars 计算 `{{range i, v := …}}` 声明的循环变量类型。
//
// 与引擎执行期一致：两个变量时第一个是键/索引（切片/数组/通道是 int，映射是键类型），
// 第二个是元素；只有一个变量时它绑定元素。键不是 DTO，键链上的引用自然降级。
func rangeVars(set *jet.SetNode, collType, elem types.Type) map[string]types.Type {
	if set == nil || len(set.Left) == 0 || elem == nil {
		return nil
	}
	out := make(map[string]types.Type, len(set.Left))
	if len(set.Left) == 1 {
		if name := varName(set.Left[0]); name != "" {
			out[name] = elem
		}
		return out
	}
	if key := rangeKeyType(collType); key != nil {
		if name := varName(set.Left[0]); name != "" {
			out[name] = key
		}
	}
	if name := varName(set.Left[1]); name != "" {
		out[name] = elem
	}
	return out
}

// varName 取赋值左侧的变量名；不是普通标识符时返回空串（该槽位放弃推断）。
func varName(e jet.Expression) string {
	if id, ok := e.(*jet.IdentifierNode); ok && id != nil {
		return id.Ident
	}
	return ""
}

// rangeKeyType 给切片/数组/通道的索引类型（int）与映射的键类型；不认识返回 nil。
func rangeKeyType(t types.Type) types.Type {
	for {
		ptr, ok := t.(*types.Pointer)
		if !ok {
			break
		}
		t = ptr.Elem()
	}
	if t == nil {
		return nil
	}
	switch u := t.Underlying().(type) {
	case *types.Slice:
		return types.Typ[types.Int]
	case *types.Array:
		return types.Typ[types.Int]
	case *types.Chan:
		return types.Typ[types.Int]
	case *types.Map:
		return u.Key()
	}
	return nil
}

// mergeVars 把本次 range 声明的变量叠到外层作用域上。
//
// 块体是新的词法层：变量只对块体有效，不向外层泄漏。
func mergeVars(base, extra map[string]types.Type) map[string]types.Type {
	if len(extra) == 0 {
		return base
	}
	out := make(map[string]types.Type, len(base)+len(extra))
	for name, t := range base {
		out[name] = t
	}
	for name, t := range extra {
		out[name] = t
	}
	return out
}

// collectRootFields 收集 dot 仍是渲染根的字段引用，返回（引用表, 未校验条数）。
//
// 这是「没有根类型」的入口：range 块体一律降级为未校验（与历史口径一致），供不关心
// 类型的调用方使用；检查器本身走 collectFields 并带上根 DTO 类型。
func collectRootFields(root *jet.ListNode) ([]fieldRef, int) {
	refs, orphans := collectFields(root, dotState{known: true})
	return refs, len(orphans)
}

// collectFields 按作用域走查模板，收集字段引用并统计无法校验的条数。
//
// 引擎的 AST 决定了作用域规则：{{if}} 不改变 dot，{{range}} 的块体把 dot 换成元素，
// {{range}} 的 {{else}} 分支 dot 不变。所以 range 块体只有在元素类型推断出来时
// 才能按元素类型校验，否则整块降级为未校验。
func collectFields(root *jet.ListNode, scope dotState) ([]fieldRef, []fieldRef) {
	var refs, orphans []fieldRef
	walkTemplateNode(root, scope, &refs, &orphans)
	return refs, orphans
}

func walkTemplateNode(node jet.Node, scope dotState, refs, orphans *[]fieldRef) {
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
			walkTemplateNode(child, scope, refs, orphans)
		}
	case *jet.ActionNode:
		if n == nil {
			return
		}
		walkTemplateNode(n.Pipe, scope, refs, orphans)
		// `{{ x := .Field }}` 的右值挂在 Set 上，不是 Pipe；漏掉它会少校验一大片。
		if n.Set != nil {
			for _, expr := range n.Set.Right {
				walkTemplateNode(expr, scope, refs, orphans)
			}
		}
	case *jet.PipeNode:
		if n == nil {
			return
		}
		for _, cmd := range n.Cmds {
			walkTemplateNode(cmd, scope, refs, orphans)
		}
	case *jet.CommandNode:
		if n == nil {
			return
		}
		walkTemplateNode(n.BaseExpr, scope, refs, orphans)
		for _, expr := range n.Exprs {
			walkTemplateNode(expr, scope, refs, orphans)
		}
	case *jet.CallExprNode:
		if n == nil {
			return
		}
		walkTemplateNode(n.BaseExpr, scope, refs, orphans)
		for _, expr := range n.Exprs {
			walkTemplateNode(expr, scope, refs, orphans)
		}
	case *jet.TernaryExprNode:
		if n != nil {
			walkTemplateNode(n.Boolean, scope, refs, orphans)
			walkTemplateNode(n.Left, scope, refs, orphans)
			walkTemplateNode(n.Right, scope, refs, orphans)
		}
	case *jet.ComparativeExprNode:
		if n != nil {
			walkTemplateNode(n.Left, scope, refs, orphans)
			walkTemplateNode(n.Right, scope, refs, orphans)
		}
	case *jet.AdditiveExprNode:
		if n != nil {
			walkTemplateNode(n.Left, scope, refs, orphans)
			walkTemplateNode(n.Right, scope, refs, orphans)
		}
	case *jet.MultiplicativeExprNode:
		if n != nil {
			walkTemplateNode(n.Left, scope, refs, orphans)
			walkTemplateNode(n.Right, scope, refs, orphans)
		}
	case *jet.LogicalExprNode:
		if n != nil {
			walkTemplateNode(n.Left, scope, refs, orphans)
			walkTemplateNode(n.Right, scope, refs, orphans)
		}
	case *jet.NumericComparativeExprNode:
		if n != nil {
			walkTemplateNode(n.Left, scope, refs, orphans)
			walkTemplateNode(n.Right, scope, refs, orphans)
		}
	case *jet.NotExprNode:
		if n != nil {
			walkTemplateNode(n.Expr, scope, refs, orphans)
		}
	case *jet.CoalesceNode:
		if n != nil {
			for _, expr := range n.Operands {
				walkTemplateNode(expr, scope, refs, orphans)
			}
		}
	case *jet.IndexExprNode:
		if n != nil {
			walkTemplateNode(n.Base, scope, refs, orphans)
			walkTemplateNode(n.Index, scope, refs, orphans)
		}
	case *jet.SliceExprNode:
		if n != nil {
			walkTemplateNode(n.Base, scope, refs, orphans)
			walkTemplateNode(n.Index, scope, refs, orphans)
			walkTemplateNode(n.EndIndex, scope, refs, orphans)
		}
	case *jet.FieldNode:
		if n == nil || len(n.Ident) == 0 || n.Ident[0] == "" {
			return
		}
		if !scope.known {
			// dot 已离开渲染根且元素类型推断不出来：记为未校验，不当作缺陷。
			*orphans = append(*orphans, fieldRef{Ident: n.Ident, Line: n.Line})
			return
		}
		*refs = append(*refs, fieldRef{Ident: n.Ident, Line: n.Line, Dot: scope.typ})
	case *jet.ChainNode:
		if n == nil || len(n.Field) == 0 {
			return
		}
		// `v.Name`：以循环变量为起点的链，变量类型推断出来才参与校验；
		// 其余起点（函数调用结果、下标表达式、未绑定变量）沿用旧行为不下探。
		id, ok := n.Node.(*jet.IdentifierNode)
		if !ok || id == nil {
			return
		}
		bound, ok := scope.vars[id.Ident]
		if !ok || bound == nil {
			return
		}
		// 变量类型不是结构体（any / 标量 / 映射值域）时无可校验，沿用旧行为不计：
		// 变量链不是「块内 dot 字段」，把它算进未校验只会虚增数字。
		if _, ok := asNamedStruct(bound); !ok {
			return
		}
		*refs = append(*refs, fieldRef{Ident: n.Field, Line: n.Line, Dot: bound})
	case *jet.IfNode:
		if n == nil {
			return
		}
		// if 的表达式与两个分支都在原 dot 下求值。
		walkTemplateNode(n.Expression, scope, refs, orphans)
		if n.Set != nil {
			for _, expr := range n.Set.Right {
				walkTemplateNode(expr, scope, refs, orphans)
			}
		}
		walkTemplateNode(n.List, scope, refs, orphans)
		walkTemplateNode(n.ElseList, scope, refs, orphans)
	case *jet.RangeNode:
		if n == nil {
			return
		}
		// 被遍历的表达式本身仍在当前 dot 下求值。
		walkTemplateNode(n.Expression, scope, refs, orphans)
		collection := n.Expression
		if n.Set != nil {
			for _, expr := range n.Set.Right {
				walkTemplateNode(expr, scope, refs, orphans)
			}
			// `{{range i, v := .Items}}` 的被遍历值挂在 Set.Right 上。
			collection = nil
			if len(n.Set.Right) == 1 {
				collection = n.Set.Right[0]
			}
		}
		// 元素类型推断（成功与否决定块体能否校验）。
		var collType, elem types.Type
		elemOK := false
		if base, path, ok := scope.rangeCollection(collection); ok {
			if ct, ok := chainType(base, path); ok {
				collType = ct
				elem, elemOK = rangeElemType(ct)
			}
		}
		// 引擎语义：只有「无变量的 range」才把 dot 换成元素；带变量时 dot 不变，
		// 元素只能通过变量访问 —— pkg/view/engine/eval.go 的
		// `if valVarSlot < 0 { st.context = rangeValue }`。
		var body dotState
		switch {
		case n.Set != nil && len(n.Set.Left) > 0:
			body = dotState{known: scope.known, typ: scope.typ, vars: scope.vars}
			if elemOK {
				body.vars = mergeVars(scope.vars, rangeVars(n.Set, collType, elem))
			}
		default:
			// 无变量：元素类型推断成功则按元素类型校验，否则保持原有降级语义。
			body = dotState{vars: scope.vars}
			if elemOK {
				body.known, body.typ = true, elem
			}
		}
		walkTemplateNode(n.List, body, refs, orphans)
		// {{else}} 分支的 dot 保持不变。
		walkTemplateNode(n.ElseList, scope, refs, orphans)
	case *jet.BlockNode:
		if n == nil {
			return
		}
		// go_wp 的页面都是 `{{extends "layout"}}{{block body()}}…{{end}}`：
		// 页面体不在 Root 上，而在 BlockNode.List 里，不下探等于整页没查。
		// 只有「无参数、无自定义 dot 表达式」的块才沿用当前 dot；
		// 带参数的块由 {{yield}} 传值，dot 是什么静态看不到，降级为未校验。
		sameDot := scope
		if !(scope.known && n.Expression == nil &&
			(n.Parameters == nil || len(n.Parameters.List) == 0)) {
			sameDot = scope.withoutDot()
		}
		walkTemplateNode(n.List, sameDot, refs, orphans)
		// Content 是 {{yield}} 传进来的片段，用调用方（当前）的 dot 渲染。
		walkTemplateNode(n.Content, scope, refs, orphans)
	default:
		// 其余节点（try/catch、内建表达式等）本轮不下探：少报好过误报。
	}
}

// resolveTemplatePath 返回磁盘路径及实际加载根下的模板名称。
func resolveTemplatePath(roots []string, name string) (string, string, bool) {
	ref := strings.TrimPrefix(name, "/")
	if ref == "" {
		return "", "", false
	}
	for _, root := range roots {
		base := filepath.Join(root, filepath.FromSlash(ref))
		if fileExists(base) {
			return base, relTemplatePath(root, base), true
		}
		for _, suffix := range []string{".jet", ".html.jet", ".jet.html", ".html"} {
			if fileExists(base + suffix) {
				path := base + suffix
				return path, relTemplatePath(root, path), true
			}
		}
	}
	return "", "", false
}

// relTemplatePath 输出模板相对第一个模板根的路径（与既有告警格式一致）。
func relTemplatePath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

// reportPageFields 打印覆盖率，返回参与阻断的字段问题及检查器错误。
func reportPageFields(opt pageCheckOptions) ([]string, error) {
	report, err := checkPageFields(opt)
	if err != nil {
		return nil, err
	}
	if opt.Verbose {
		for _, degraded := range report.Degraded {
			fmt.Fprintf(os.Stderr, "jetcheck: 未校验 %s\n", degraded)
		}
		for _, skipped := range report.Skipped {
			fmt.Fprintf(os.Stderr, "jetcheck: 未覆盖 %s\n", skipped)
		}
	}
	fmt.Fprintf(os.Stderr,
		"jetcheck: 页面字段：%d 个渲染调用点，%d 个模板建立映射"+
			"（%d 个因类型冲突跳过，%d 个因另有 map 出口跳过），"+
			"%d 个调用点未能归属（模板名非常量 / 模板文件解析不到），"+
			"字段校验 %d 处（含 range 元素字段），"+
			"未校验 %d 处（类型链断点或无法推断的元素类型），"+
			"%d 个模板解析失败未校验，告警 %d 条\n",
		report.CallSites, report.MappedTemplates, report.Conflicts, report.Unreliable,
		report.UncoveredCalls, report.CheckedFields, report.SkippedFields, report.ParseSkipped, len(report.Warnings))
	return report.Warnings, nil
}
