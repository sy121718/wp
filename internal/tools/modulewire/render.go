package modulewire

import (
	"fmt"
	"go/format"
	"slices"
	"strings"
)

func (n *node) ident() string    { return strings.ToUpper(n.name[:1]) + n.name[1:] }
func (n *node) local() string    { return "mod" + n.ident() }
func (n *node) typeName() string { return "*" + n.name + "http." + n.result.Obj().Name() }

func (n *node) inputs() []*node {
	var inputs []*node
	for _, b := range n.fields {
		if owner := b.from.owner; owner != nil && owner.shared == "" && !slices.Contains(inputs, owner) {
			inputs = append(inputs, owner)
		}
	}
	return inputs
}

// render 只输出普通的构造调用和具名字段。没有运行时容器或通过名字查找服务。
func render(p *plan) ([]byte, error) {
	var out strings.Builder
	emit := func(s string, args ...any) { fmt.Fprintf(&out, s+"\n", args...) }
	emit(header)
	emit("package routers")
	emit("import (")
	emit("%q", "fmt")
	emit("%q", "go_wp/pkg/modulekit")
	for _, n := range p.sorted {
		emit("%shttp %q", n.name, n.pkg.PkgPath)
	}
	emit(")")
	emit("func (w *moduleWiring) wiredModules() ([]modulekit.Provider,error){")
	for _, n := range p.routes {
		if n.shared != "" {
			emit("if w.%s==nil{return nil,fmt.Errorf(%q)}", n.shared, "共享模块 "+n.name+" 缺少实例 w."+n.shared)
		}
	}
	for _, n := range p.sorted {
		var args []string
		for _, src := range n.inputs() {
			args = append(args, src.local())
		}
		emit("%s,err:=w.wire%s(%s)", n.local(), n.ident(), strings.Join(args, ","))
		emit("if err!=nil{return nil,err}")
	}
	emit("return []modulekit.Provider{")
	for _, n := range p.routes {
		if n.shared != "" {
			emit("w.%s,", n.shared)
		} else {
			emit("%s,", n.local())
		}
	}
	emit("},nil\n}")
	for _, n := range p.sorted {
		var params []string
		for _, src := range n.inputs() {
			params = append(params, src.local()+" "+src.typeName())
		}
		emit("\nfunc (w *moduleWiring) wire%s(%s) (%s,error){", n.ident(), strings.Join(params, ","), n.typeName())
		emit("var d %shttp.%s", n.name, n.deps.Obj().Name())
		for _, f := range n.fields {
			src := "w." + f.from.key
			op, sliceOp, join := " == nil", " == 0", " || "
			if f.optional {
				op, sliceOp, join = " != nil", " > 0", " && "
			}
			var tests []string
			if owner := f.from.owner; owner != nil {
				base := "w." + owner.shared
				if owner.shared == "" {
					base = owner.local()
				}
				tests = append(tests, base+op)
				_, attr, _ := strings.Cut(f.from.key, ".")
				src = base + "." + attr
			}
			if f.from.key == "visitorWrites" {
				tests = append(tests, "len("+src+")"+sliceOp)
			} else {
				tests = append(tests, src+op)
			}
			condition := strings.Join(tests, join)
			if f.optional {
				emit("if %s{d.%s=%s}", condition, f.field, src)
			} else {
				emit("if %s {return nil,fmt.Errorf(%q)}", condition, "模块 "+n.name+" 缺少 "+n.deps.Obj().Name()+"."+f.field+"，来源 "+f.from.key)
				emit("d.%s=%s", f.field, src)
			}
		}
		call := n.name + "http." + n.ctor.Name() + "(d)"
		if n.returnsErr {
			emit("m,err:=%s", call)
			emit("if err!=nil{return nil,fmt.Errorf(%q,err)}", "构造模块 "+n.name+": %w")
		} else {
			emit("m:=%s", call)
		}
		emit("if m==nil{return nil,fmt.Errorf(%q)}", "模块 "+n.name+" 的 "+n.ctor.Name()+" 返回空实例")
		emit("return m,nil\n}")
	}
	data, err := format.Source([]byte(out.String()))
	if err != nil {
		return nil, fmt.Errorf("格式化模块接线: %w", err)
	}
	return data, nil
}
