package modulewire

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
)

// Dependencies 从当前源码读取模块的直接装配关系。生成物只用于检查漂移，
// 即使文件缺失或过期，也可以在重新生成之前核对依赖。
func Dependencies(ctx context.Context, root, name string, usedBy bool) (string, error) {
	if name == "" {
		return "", errors.New("请指定模块名")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	p, err := analyze(ctx, root, name)
	if err != nil {
		return "", err
	}
	data, err := render(p)
	if err != nil {
		return "", err
	}
	old, err := os.ReadFile(filepath.Join(root, generated))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var out strings.Builder
	if !bytes.Equal(data, old) {
		out.WriteString("提示　生成文件缺失或过期，以下按当前源码分析。更新请运行 go run ./cmd/wp wire。\n")
	}
	target := p.routes[slices.IndexFunc(p.routes, func(n *node) bool { return n.name == name })]
	pos := func(at token.Pos) string {
		loc := p.routers.Fset.Position(at)
		path, e := filepath.Rel(root, loc.Filename)
		if e != nil {
			path = loc.Filename
		}
		return fmt.Sprintf("%s:%d", filepath.ToSlash(path), loc.Line)
	}
	if usedBy {
		fmt.Fprintf(&out, "%s 的直接使用方（按主路由顺序）\n", name)
	} else {
		fmt.Fprintf(&out, "%s  静态生成 · 构造顺序 %d/%d · 构造依赖无环\n", name, slices.Index(p.sorted, target)+1, len(p.sorted))
		fmt.Fprintf(&out, "构造  %s  %s\n", target.ctor.Name(), pos(target.ctor.Pos()))
		if target.provider.IsValid() {
			fmt.Fprintf(&out, "适配  provide%s  %s\n", target.ident(), pos(target.provider))
		}
		if target.ready.IsValid() {
			fmt.Fprintf(&out, "初始化  ready%s  %s\n", target.ident(), pos(target.ready))
		} else {
			out.WriteString("初始化  无额外 ready 方法\n")
		}
	}
	links := p.linkReferences()
	table := tabwriter.NewWriter(&out, 0, 0, 2, ' ', 0)
	count, users := 0, 0
	for _, n := range p.routes {
		if !usedBy && n != target || usedBy && n == target {
			continue
		}
		before := count
		for _, ref := range p.references(n, links[n]) {
			if usedBy && ref.source != target {
				continue
			}
			field := ref.field
			if usedBy {
				field = n.name + "." + field
			}
			fmt.Fprintf(table, "%s\t→ %s\t%s\t%s\n", field, ref.label, ref.stage, pos(ref.at))
			count++
		}
		if count > before {
			users++
		}
	}
	if err := table.Flush(); err != nil {
		return "", err
	}
	if usedBy && count > 0 {
		fmt.Fprintf(&out, "共 %d 个模块，%d 条装配关系。\n", users, count)
	}
	if count == 0 {
		if usedBy {
			out.WriteString("未发现直接使用该模块的装配关系。\n")
		} else {
			out.WriteString("无直接依赖。\n")
		}
	}
	out.WriteString("范围　仅列直接装配关系。Link 按静态类型识别，不展开回调与传递依赖。\n")
	return out.String(), nil
}

type reference struct {
	field, label, stage string
	source              *node
	at                  token.Pos
}

func (p *plan) references(n *node, links []reference) []reference {
	var result []reference
	bindings := make(map[string]binding, len(n.fields))
	for _, b := range n.fields {
		bindings[b.field] = b
	}
	for f := range n.deps.Underlying().(*types.Struct).Fields() {
		name := f.Name()
		r := reference{field: name, stage: "构造", at: f.Pos()}
		b, ok := bindings[name]
		switch {
		case ok:
			r.label = b.from.display()
			r.source = p.sourceModule(b.from)
			if b.from.owner == nil && r.source != nil {
				r.label += "（" + r.source.name + " 初始化）"
			}
			if b.optional {
				r.stage = "可选"
			}
		case n.supplied[name] != nil:
			r.label = "provide" + n.ident() + "()"
			r.stage = "适配"
			r.at = n.provider
		case n.late[name] != nil:
			continue // 下方实际 Link 调用包含来源和连接位置。
		default:
			r.label = "未接入，保留零值"
			r.stage = "可选"
		}
		result = append(result, r)
	}
	for _, dep := range n.requires {
		result = append(result, reference{dep.method + "()", dep.module.name, "前置", dep.module, dep.pos})
	}
	return append(result, links...)
}

// 展示统一用模块目录名，不暴露组合根字段别名，例如 orders.Service 显示为 order.Service。
func (s source) display() string {
	if s.owner == nil {
		return s.key
	}
	_, member, _ := strings.Cut(s.key, ".")
	return s.owner.name + "." + member
}

// Link 不参与构造排序。按实际接收者和实参的静态类型识别回接，
// 复杂适配不猜具体实现，只给出源码位置。绝不输出表达式或配置值。
func (p *plan) linkReferences() map[*node][]reference {
	owner := map[*types.Named]source{}
	for _, n := range p.routes {
		owner[n.result] = source{key: n.name, owner: n}
	}
	for _, src := range p.catalog {
		if src.owner == nil {
			continue
		}
		t := pointerTarget(src.typ)
		if _, duplicate := owner[t]; duplicate {
			owner[t] = source{}
			continue
		}
		owner[t] = src
	}
	links := map[*node][]reference{}
	info := p.routers.TypesInfo
	for _, file := range p.routers.Syntax {
		ast.Inspect(file, func(x ast.Node) bool {
			call, ok := x.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !strings.HasPrefix(sel.Sel.Name, "Link") || info.Selections[sel] == nil {
				return true
			}
			n := owner[pointerTarget(info.TypeOf(sel.X))].owner
			if n == nil {
				return true
			}
			add := func(field string, v ast.Expr) {
				src := owner[pointerTarget(info.TypeOf(v))]
				label := sel.Sel.Name + "()"
				if src.owner != nil {
					label = src.display()
				}
				links[n] = append(links[n], reference{field, label, "回接", src.owner, v.Pos()})
			}
			if lit, ok := call.Args[0].(*ast.CompositeLit); ok {
				for _, item := range lit.Elts {
					if kv, ok := item.(*ast.KeyValueExpr); ok {
						if key, ok := kv.Key.(*ast.Ident); ok {
							add(key.Name, kv.Value)
						}
					}
				}
			} else {
				add(sel.Sel.Name, call.Args[0])
			}
			return true
		})
	}
	return links
}
