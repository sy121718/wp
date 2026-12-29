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
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
		"go_wp/pkg/web.(*Ctx).HTML":           {TplArg: 1, DataArg: 2},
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
	Forwarded       int // web 框架内部转发，实际入口另计
	NonViews        int // 明确为非 HTML 的响应
	ParseSkipped    int // 模板解析失败，等于没校验
	UncoveredCalls  int // 未确定模板或数据来源的调用点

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
	Block        string
	TemplateName string // 相对于实际命中的加载根，用于引擎解析相对引用。
}

// 只认当前函数的返回语句。回调内部的 return 不提供路由的模板数据。
func enclosingHandler(info *types.Info, stack []ast.Node, inline map[*ast.FuncLit]*types.Func) *types.Func {
	for i := len(stack) - 1; i >= 0; i-- {
		switch d := stack[i].(type) {
		case *ast.FuncLit:
			return inline[d]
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
	sources := map[string][]pageDataSource{}
	bound, err := boundPageTemplates(pkgs, opt, report)
	if err != nil {
		return nil, err
	}

	record := func(pos token.Position, views []handlerView, named *types.Named) {
		if len(views) == 0 {
			return
		}
		if views[0].nonViewOnly {
			report.NonViews++
			return
		}
		report.CallSites++
		missed := false
		for _, v := range views {
			path, name, ok := resolveTemplatePath(opt.Roots, v.template)
			var reason string
			switch {
			case v.template == "":
				reason = "未确定模板或路由"
			case !ok:
				reason = "未找到绑定模板 " + v.template
			case named == nil:
				reason = v.template + " 数据类型或键无法静态确定"
			}
			if reason != "" {
				report.Skipped = append(report.Skipped, fmt.Sprintf("%s：%s", pos, reason))
				missed = true
				continue
			}
			if !slices.ContainsFunc(sources[path], func(other pageDataSource) bool {
				if other.Block != v.block {
					return false
				}
				// map 字面量没有具名类型，按键和值类型去重。DTO 保留原类型的方法集。
				if named.Obj().Pkg() == nil && other.Named.Obj().Pkg() == nil {
					return types.Identical(named.Underlying(), other.Named.Underlying())
				}
				return types.Identical(named, other.Named)
			}) {
				sources[path] = append(sources[path], pageDataSource{named, v.block, name})
			}
		}
		if missed {
			report.UncoveredCalls++
		}
	}
	for _, pkg := range pkgs {
		info := pkg.TypesInfo
		if info == nil {
			continue
		}
		origins := dataOrigins{pkg: pkg, renders: opt.Renders}
		for _, file := range pkg.Syntax {
			ast.PreorderStack(file, nil, func(node ast.Node, stack []ast.Node) bool {
				switch n := node.(type) {
				case *ast.ReturnStmt:
					if len(n.Results) == 0 || info.Types[n.Results[0]].IsNil() {
						return true
					}
					fn := enclosingHandler(info, stack, bound.inline)
					views := bound.byFunc[fn]
					if len(views) > 0 {
						if _, data := directHandler(fn); data {
							record(pkg.Fset.Position(n.Pos()), views, origins.resolve(0, n.Results))
						}
					}
				case *ast.CallExpr:
					shape, matched := renderShapeOf(n, info, opt.Renders)
					if !matched {
						return true
					}
					fn := enclosingHandler(info, stack, bound.inline)
					views := bound.byFunc[fn]
					if shape.TplArg >= 0 {
						tpl, _ := constStringValue(info, shape.TplArg, n)
						if tpl == "" && forwardsViewData(info, fn, n, shape.DataArg) {
							report.Forwarded++
							return true
						}
						view := handlerView{template: tpl}
						if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Block" {
							block, known := constStringValue(info, 1, n)
							if !known || block == "" {
								view.template = ""
							}
							view.block = block
						}
						views = []handlerView{view}
					}
					record(pkg.Fset.Position(n.Pos()), views, origins.resolve(shape.DataArg, n.Args))
				}
				return true
			})
		}
	}
	report.MappedTemplates = len(sources)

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
	set := jet.NewSet(loader, jet.WithSafeWriter(nil), jet.InDevelopmentMode(), jet.WithTemplateNameExtensions([]string{"", ".html"}), viewjet.WithAdminSugar())
	for _, path := range paths {
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		rel := relTemplatePath(opt.Roots[0], path)
		list := sources[path]
		// 诊断路径可跨模板根，但 Jet 必须用实际加载根下的模板名称解析相对引用。
		tpl, parseErr := set.Parse(list[0].TemplateName, string(content))
		if parseErr != nil || tpl == nil {
			report.ParseSkipped++
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s: 页面字段未校验，模板解析失败：%v", rel, parseErr))
			continue
		}
		reported := map[string]struct{}{}
		for _, src := range list {
			root := tpl.Root
			if src.Block != "" {
				root = nil
				for _, node := range tpl.Root.Nodes {
					if block, ok := node.(*jet.BlockNode); ok && block.Name == src.Block {
						root = block.List
						break
					}
				}
				if root == nil {
					report.Warnings = append(report.Warnings, fmt.Sprintf("%s: 未找到可校验的局部块 %s", rel, src.Block))
					continue
				}
			}
			var refs []fieldRef
			walkTemplateNode(root, dotState{typ: src.Named, keys: projectedKeys(src.Named, map[*types.Named]bool{})}, &refs)
			for _, ref := range refs {
				typ, missing := ref.resolve()
				path := strings.Join(ref.Ident, ".")
				if typ == nil && missing == "" {
					report.SkippedFields++
					report.Degraded = append(report.Degraded, fmt.Sprintf("%s:%d .%s（字段链类型不确定）", rel, ref.Line, path))
					continue
				}
				report.CheckedFields++
				if missing == "" {
					continue
				}
				line := fmt.Sprintf("%s:%d: 页面模板引用了 %s 上不存在的字段 .%s", rel, ref.Line, typeDisplay(ref.Dot), path)
				if len(ref.Ident) == 1 {
					names := slices.Sorted(maps.Keys(ref.keys))
					if ref.keys == nil {
						if t, ok := asNamedStruct(ref.Dot); ok {
							for f := range t.Underlying().(*types.Struct).Fields() {
								if f.Exported() {
									names = append(names, f.Name())
								}
							}
						}
					}
					line += "（可用字段：" + strings.Join(names, ", ") + "）"
				}
				if _, dup := reported[line]; dup {
					continue
				}
				reported[line] = struct{}{}
				report.Warnings = append(report.Warnings, line)
			}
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

// Ctx 在内部转交路由视图或 Fragment 的原始参数。真正的模板由外层调用者决定。
func forwardsViewData(info *types.Info, fn *types.Func, call *ast.CallExpr, index int) bool {
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "go_wp/pkg/web" || index < 0 || index >= len(call.Args) {
		return false
	}
	sig := fn.Signature()
	if sig.Recv() == nil {
		return false
	}
	recv, ok := asNamedStruct(sig.Recv().Type())
	id, isVar := call.Args[index].(*ast.Ident)
	if !ok || recv.Obj().Name() != "Ctx" || !isVar {
		return false
	}
	for param := range sig.Params().Variables() {
		if info.Uses[id] == param {
			return true
		}
	}
	return false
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
func typeDisplay(named types.Type) string {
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

// 仅根数据经过 view.MapOf。嵌入字段按声明顺序提升，直接字段覆盖提升键。
func projectedKeys(t *types.Named, active map[*types.Named]bool) map[string]types.Type {
	if active[t] {
		return nil
	}
	active[t] = true
	defer delete(active, t)
	keys := map[string]types.Type{}
	st := t.Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Anonymous() {
			if child, ok := asNamedStruct(f.Type()); ok {
				for k, v := range projectedKeys(child, active) {
					if _, exists := keys[k]; !exists {
						keys[k] = v
					}
				}
			}
			continue
		}
		if !f.Exported() && f.Pkg() != nil {
			continue
		}
		name := reflect.StructTag(st.Tag(i)).Get("view")
		if name == "" {
			name = f.Name()
		}
		keys[name] = f.Type()
	}
	return keys
}

type fieldRef struct {
	Ident []string
	Line  int
	Dot   types.Type
	keys  map[string]types.Type
}

// 返回链尾类型或首个缺失字段。两者均空表示证据不足，不能计入已校验。
func (r fieldRef) resolve() (types.Type, string) {
	cur := r.Dot
	for i, name := range r.Ident {
		if cur == nil {
			return nil, ""
		}
		if i == 0 && r.keys != nil {
			cur = r.keys[name]
			if cur == nil {
				if _, ok := requestFactKeys[name]; ok {
					return nil, ""
				}
				return nil, name
			}
			continue
		}
		obj, _, _ := types.LookupFieldOrMethod(cur, true, nil, name)
		if obj != nil && obj.Exported() {
			cur = obj.Type()
			continue
		}
		if _, ok := asNamedStruct(cur); ok {
			return nil, name
		}
		return nil, ""
	}
	return cur, ""
}

type dotState struct {
	typ  types.Type
	keys map[string]types.Type
	vars map[string]types.Type
}

func (s dotState) exprType(expr jet.Expression) types.Type {
	var ref fieldRef
	switch e := expr.(type) {
	case *jet.IdentifierNode:
		return s.vars[e.Ident]
	case *jet.FieldNode:
		ref = fieldRef{Ident: e.Ident, Dot: s.typ, keys: s.keys}
	case *jet.ChainNode:
		ref = fieldRef{Ident: e.Field, Dot: s.exprType(e.Node)}
	default:
		return nil
	}
	t, _ := ref.resolve()
	return t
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

// rangeVars 计算 `{{range i, v := …}}` 声明的循环变量类型。
//
// 与引擎执行期一致：两个变量时第一个是键/索引（切片/数组/通道是 int，映射是键类型），
// 第二个是元素；只有一个变量时它绑定元素。键不是 DTO，键链上的引用自然降级。
func rangeVars(set *jet.SetNode, collType, elem types.Type) map[string]types.Type {
	if set == nil || len(set.Left) == 0 {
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

func walkTemplateNode(node jet.Node, scope dotState, refs *[]fieldRef) {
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
			walkTemplateNode(child, scope, refs)
		}
	case *jet.ActionNode:
		if n == nil {
			return
		}
		walkTemplateNode(n.Pipe, scope, refs)
		// `{{ x := .Field }}` 的右值挂在 Set 上，不是 Pipe；漏掉它会少校验一大片。
		if n.Set != nil {
			for _, expr := range n.Set.Right {
				walkTemplateNode(expr, scope, refs)
			}
		}
	case *jet.PipeNode:
		if n == nil {
			return
		}
		for _, cmd := range n.Cmds {
			walkTemplateNode(cmd, scope, refs)
		}
	case *jet.CommandNode:
		if n == nil {
			return
		}
		walkTemplateNode(n.BaseExpr, scope, refs)
		for _, expr := range n.Exprs {
			walkTemplateNode(expr, scope, refs)
		}
	case *jet.CallExprNode:
		if n == nil {
			return
		}
		walkTemplateNode(n.BaseExpr, scope, refs)
		for _, expr := range n.Exprs {
			walkTemplateNode(expr, scope, refs)
		}
	case *jet.TernaryExprNode:
		if n != nil {
			walkTemplateNode(n.Boolean, scope, refs)
			walkTemplateNode(n.Left, scope, refs)
			walkTemplateNode(n.Right, scope, refs)
		}
	case *jet.ComparativeExprNode:
		if n != nil {
			walkTemplateNode(n.Left, scope, refs)
			walkTemplateNode(n.Right, scope, refs)
		}
	case *jet.AdditiveExprNode:
		if n != nil {
			walkTemplateNode(n.Left, scope, refs)
			walkTemplateNode(n.Right, scope, refs)
		}
	case *jet.MultiplicativeExprNode:
		if n != nil {
			walkTemplateNode(n.Left, scope, refs)
			walkTemplateNode(n.Right, scope, refs)
		}
	case *jet.LogicalExprNode:
		if n != nil {
			walkTemplateNode(n.Left, scope, refs)
			walkTemplateNode(n.Right, scope, refs)
		}
	case *jet.NumericComparativeExprNode:
		if n != nil {
			walkTemplateNode(n.Left, scope, refs)
			walkTemplateNode(n.Right, scope, refs)
		}
	case *jet.NotExprNode:
		if n != nil {
			walkTemplateNode(n.Expr, scope, refs)
		}
	case *jet.CoalesceNode:
		if n != nil {
			for _, expr := range n.Operands {
				walkTemplateNode(expr, scope, refs)
			}
		}
	case *jet.IndexExprNode:
		if n != nil {
			walkTemplateNode(n.Base, scope, refs)
			walkTemplateNode(n.Index, scope, refs)
		}
	case *jet.SliceExprNode:
		if n != nil {
			walkTemplateNode(n.Base, scope, refs)
			walkTemplateNode(n.Index, scope, refs)
			walkTemplateNode(n.EndIndex, scope, refs)
		}
	case *jet.FieldNode:
		if n == nil || len(n.Ident) == 0 || n.Ident[0] == "" {
			return
		}
		*refs = append(*refs, fieldRef{Ident: n.Ident, Line: n.Line, Dot: scope.typ, keys: scope.keys})
	case *jet.ChainNode:
		if n == nil {
			return
		}
		walkTemplateNode(n.Node, scope, refs)
		if len(n.Field) > 0 {
			*refs = append(*refs, fieldRef{Ident: n.Field, Line: n.Line, Dot: scope.exprType(n.Node)})
		}
	case *jet.IfNode:
		if n == nil {
			return
		}
		// if 的表达式与两个分支都在原 dot 下求值。
		walkTemplateNode(n.Expression, scope, refs)
		if n.Set != nil {
			for _, expr := range n.Set.Right {
				walkTemplateNode(expr, scope, refs)
			}
		}
		walkTemplateNode(n.List, scope, refs)
		walkTemplateNode(n.ElseList, scope, refs)
	case *jet.RangeNode:
		if n == nil {
			return
		}
		// 被遍历的表达式本身仍在当前 dot 下求值。
		walkTemplateNode(n.Expression, scope, refs)
		collection := n.Expression
		if n.Set != nil {
			for _, expr := range n.Set.Right {
				walkTemplateNode(expr, scope, refs)
			}
			// `{{range i, v := .Items}}` 的被遍历值挂在 Set.Right 上。
			collection = nil
			if len(n.Set.Right) == 1 {
				collection = n.Set.Right[0]
			}
		}
		collType := scope.exprType(collection)
		elem, _ := rangeElemType(collType)
		// 引擎只在没有循环变量时切换 dot。
		body := dotState{typ: elem, vars: scope.vars}
		if n.Set != nil && len(n.Set.Left) > 0 {
			body = scope
			body.vars = mergeVars(scope.vars, rangeVars(n.Set, collType, elem))
		}
		walkTemplateNode(n.List, body, refs)
		// {{else}} 分支的 dot 保持不变。
		walkTemplateNode(n.ElseList, scope, refs)
	case *jet.BlockNode:
		if n == nil {
			return
		}
		// go_wp 的页面都是 `{{extends "layout"}}{{block body()}}…{{end}}`：
		// 页面体不在 Root 上，而在 BlockNode.List 里，不下探等于整页没查。
		// 块参数仅创建局部变量，只有显式上下文表达式才会切换 dot。
		sameDot := scope
		if n.Expression != nil {
			sameDot = dotState{vars: scope.vars}
		}
		walkTemplateNode(n.List, sameDot, refs)
		// Content 是 {{yield}} 传进来的片段，用调用方（当前）的 dot 渲染。
		walkTemplateNode(n.Content, scope, refs)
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
		if path := base + ".html"; fileExists(path) {
			return path, relTemplatePath(root, path), true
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
			"（另有 %d 个框架转发、%d 个非视图返回），"+
			"%d 个调用点未能归属（模板或数据类型未确定），"+
			"字段校验 %d 处（含 range 元素字段），"+
			"未校验 %d 处（类型链断点或无法推断的元素类型），"+
			"%d 个模板解析失败未校验，告警 %d 条\n",
		report.CallSites, report.MappedTemplates, report.Forwarded, report.NonViews,
		report.UncoveredCalls, report.CheckedFields, report.SkippedFields, report.ParseSkipped, len(report.Warnings))
	return report.Warnings, nil
}
