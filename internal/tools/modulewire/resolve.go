package modulewire

import (
	"fmt"
	"go/types"
	"reflect"
	"slices"
	"strings"
)

// source 只能来自组合根的明确端口。字段名不参与类型推断。
type source struct {
	key      string
	typ      types.Type
	owner    *node
	explicit bool
}

type binding struct {
	field    string
	from     source
	optional bool
}

func (p *plan) sources(w *types.Struct) []source {
	var sources []source
	for field := range w.Fields() {
		switch field.Name() {
		case "platform", "l10n", "visitorWrites", "visitorIdentity", "secret", "appName", "debug", "hub", "assignables":
			sources = append(sources, source{key: field.Name(), typ: field.Type(), explicit: field.Name() != "platform" && field.Name() != "l10n"})
		}
	}
	for _, n := range p.routes {
		key := n.slot
		if key == "" {
			key = n.name
		}
		st, ok := n.result.Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for f := range st.Fields() {
			if f.Name() != "Service" && (n.name != "project" || f.Name() != "Sites") {
				continue
			}
			if pointerTarget(f.Type()) == nil {
				continue
			}
			sources = append(sources, source{key: key + "." + f.Name(), typ: f.Type(), owner: n})
		}
	}
	return sources
}

func fieldRule(tag string) (string, bool, error) {
	value, ok := reflect.StructTag(tag).Lookup("wire")
	if !ok && strings.Contains(tag, "wire:") {
		return "", false, fmt.Errorf("无效 wire 标签 %q", tag)
	}
	key, opt, has := strings.Cut(value, ",")
	if has && opt != "optional" {
		return "", false, fmt.Errorf("不支持的 wire 选项 %q", opt)
	}
	return key, has, nil
}

func (p *plan) resolve(w *types.Struct) error {
	p.catalog = p.sources(w)
	for _, n := range p.routes {
		st := n.deps.Underlying().(*types.Struct)
		for i := 0; i < st.NumFields(); i++ {
			field := st.Field(i)
			key, optional, err := fieldRule(st.Tag(i))
			if err == nil {
				supplied, late := n.supplied[field.Name()], n.late[field.Name()]
				switch {
				case supplied != nil && late != nil:
					err = fmt.Errorf("provide 和 Link 重复提供该字段")
				case supplied != nil || late != nil:
					if key != "" {
						err = fmt.Errorf("显式赋值和 wire 来源不能同时声明")
					}
					if late != nil && !types.AssignableTo(late, field.Type()) {
						err = fmt.Errorf("Link 的类型 %s 不满足契约", late)
					}
				default:
					err = n.match(p.catalog, field, key, optional)
				}
			}
			if err != nil {
				return fmt.Errorf("%s：模块 %s 的 %s.%s (%s)：%w", n.pkg.Fset.Position(field.Pos()), n.name, n.deps.Obj().Name(), field.Name(), field.Type(), err)
			}
		}
	}
	return p.sort()
}

func (n *node) match(sources []source, field *types.Var, key string, optional bool) error {
	if !field.Exported() || field.Embedded() {
		return fmt.Errorf("依赖必须是导出的具名字段")
	}
	if it, ok := field.Type().Underlying().(*types.Interface); ok && it.Empty() {
		return fmt.Errorf("请使用窄契约，不能注入空接口")
	}
	var candidates []source
	for _, s := range sources {
		if key != "" && s.key != key || key == "" && s.explicit {
			continue
		}
		if types.AssignableTo(s.typ, field.Type()) {
			candidates = append(candidates, s)
		} else if key != "" {
			return fmt.Errorf("指定来源 %s (%s) 不满足契约", key, s.typ)
		}
	}
	switch len(candidates) {
	case 0:
		if key != "" {
			return fmt.Errorf("未找到指定来源 %q", key)
		}
		if optional {
			return nil
		}
		return fmt.Errorf("没有匹配的服务，请检查模块登记及契约实现")
	case 1:
		n.fields = append(n.fields, binding{field.Name(), candidates[0], optional})
		return nil
	default:
		var names []string
		for _, c := range candidates {
			names = append(names, c.key)
		}
		return fmt.Errorf("存在多个实现 %s，请用 wire 标签明确来源", strings.Join(names, "、"))
	}
}

func (p *plan) sourceModule(s source) *node {
	if s.owner != nil {
		return s.owner
	}
	return p.producers[s.key]
}

// 构造顺序包括普通契约、特殊适配和初始化所需的前置模块。挂载顺序仍取主路由。
func (p *plan) sort() error {
	done := map[*node]bool{}
	var path []*node
	var visit func(*node) error
	visit = func(n *node) error {
		if n == nil || done[n] {
			return nil
		}
		if i := slices.Index(path, n); i >= 0 {
			var names []string
			for _, m := range path[i:] {
				names = append(names, m.name)
			}
			return fmt.Errorf("循环依赖 %s，请拆分契约或改为显式 Link", strings.Join(append(names, n.name), " -> "))
		}
		path = append(path, n)
		for _, f := range n.fields {
			if err := visit(p.sourceModule(f.from)); err != nil {
				return fmt.Errorf("%s.%s: %w", n.name, f.field, err)
			}
		}
		for _, dep := range n.requires {
			if err := visit(dep.module); err != nil {
				return fmt.Errorf("%s 的适配或初始化依赖 %s: %w", n.name, dep.module.name, err)
			}
		}
		path = path[:len(path)-1]
		done[n] = true
		p.sorted = append(p.sorted, n)
		return nil
	}
	for _, n := range p.priority {
		if err := visit(n); err != nil {
			return err
		}
	}
	return nil
}
