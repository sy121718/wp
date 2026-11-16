package wiring

// 能力的“配方”：模块在 init 里登记怎么造，容器在第一次取用时才构造。
//
// 这样装配不需要集中清单，也不需要启动顺序：谁先被取到，谁先构造；
// 构造过程中继续取别人，依赖链递归展开。环只能靠 Require/Opt 的
// 构造后注入打破，容器检测到构造中的环会直接报出链路。

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
)

// factoryEntry 是一项能力的构造配方。build 里可以继续 Must 别的能力。
type factoryEntry struct {
	typ   reflect.Type
	name  string
	build func(*Caps) any
}

var registry = struct {
	mu        sync.Mutex
	factories []factoryEntry
}{}

// Register 登记一项能力的构造方式。类型参数就是能力键。
func Register[T any](build func(*Caps) T) {
	register(typeOf[T](), "", build)
}

// RegisterNamed 登记同类型多实例中的一份（例如后台页面组与工作台页面组）。
func RegisterNamed[T any](name string, build func(*Caps) T) {
	if name == "" {
		panic("wiring.RegisterNamed 需要实例名")
	}
	register(typeOf[T](), name, build)
}

func register[T any](typ reflect.Type, name string, build func(*Caps) T) {
	if build == nil {
		panic("wiring.Register 需要构造函数")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for _, f := range registry.factories {
		if f.typ == typ && f.name == name {
			panic("能力 " + label(typ, name) + " 被重复登记：两个模块声明提供同一项能力")
		}
	}
	registry.factories = append(registry.factories, factoryEntry{
		typ:   typ,
		name:  name,
		build: func(c *Caps) any { return build(c) },
	})
}

// Registered 返回已登记的能力（按登记顺序），用于装配自检与排错。
func Registered() []string {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	out := make([]string, len(registry.factories))
	for i, f := range registry.factories {
		out[i] = label(f.typ, f.name)
	}
	return out
}

// ResetRegistry 清空全局登记表，只给测试用：避免用例之间互相污染。
func ResetRegistry() {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	registry.factories = nil
}

// inheritFactories 把全局登记表带进本次装配实例。
func (c *Caps) inheritFactories() {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	c.factories = append(c.factories, registry.factories...)
}

// instantiate 构造一项尚未提供的能力；已在构造中的能力再次被取用即循环依赖。
func (c *Caps) instantiate(want reflect.Type, name string) (any, bool) {
	c.mu.Lock()
	if v, ok, err := c.matchValueLocked(want, name); err != nil {
		c.mu.Unlock()
		panic(err.Error())
	} else if ok {
		c.mu.Unlock()
		return v, true
	}
	idx, err := c.matchFactoryLocked(want, name)
	if err != nil {
		c.mu.Unlock()
		panic(err.Error())
	}
	if idx < 0 {
		c.mu.Unlock()
		return nil, false
	}
	f := c.factories[idx]
	key := capKey{typ: f.typ, name: f.name}
	if c.building[key] {
		chain := append(append([]capKey{}, c.stack...), key)
		c.mu.Unlock()
		panic("循环依赖（只能靠 Require/Opt 的构造后注入打破）：" + joinChain(chain))
	}
	c.building[key] = true
	c.stack = append(c.stack, key)
	c.mu.Unlock()

	v := f.build(c)

	c.mu.Lock()
	delete(c.building, key)
	c.stack = c.stack[:len(c.stack)-1]
	// 构造函数里可能已经 Provide 过同一能力（装配入口末尾的 Provide 就是这条路径），
	// 此时保留模块自己的实例，避免同一能力登记两次。
	if v != nil && !c.hasValueLocked(f.typ, f.name) {
		c.setValueLocked(valueEntry{typ: f.typ, name: f.name, v: v})
	}
	c.mu.Unlock()
	return v, v != nil
}

func (c *Caps) hasValueLocked(typ reflect.Type, name string) bool {
	for _, e := range c.values {
		if e.typ == typ && e.name == name {
			return true
		}
	}
	return false
}

// matchFactoryLocked 找能造出 want 的配方：精确类型优先，其次返回类型实现 want 的配方。
func (c *Caps) matchFactoryLocked(want reflect.Type, name string) (int, error) {
	exact := -1
	var loose []int
	for i, f := range c.factories {
		if f.name != name {
			continue
		}
		if f.typ == want {
			exact = i
			continue
		}
		if assignable(f.typ, want) {
			loose = append(loose, i)
		}
	}
	if exact >= 0 {
		return exact, nil
	}
	if len(loose) == 1 {
		return loose[0], nil
	}
	if len(loose) > 1 {
		names := make([]string, len(loose))
		for i, idx := range loose {
			names[i] = label(c.factories[idx].typ, c.factories[idx].name)
		}
		return -1, fmt.Errorf("能力歧义：%s 有 %d 个提供方（%s）；请用 Named 实例或显式 Provide 指定", label(want, name), len(loose), strings.Join(names, ", "))
	}
	return -1, nil
}

// Boot 按登记顺序把每一项已登记能力都构造出来（构造过程会递归拉起依赖）。
//
// 顺序只决定“谁先被遍历”，不决定装配结果：任何依赖在第一次被取用时
// 都会就地把提供方构造出来，所以模块之间没有启动顺序。
func (c *Caps) Boot() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	list := append([]factoryEntry{}, c.factories...)
	c.mu.Unlock()
	var failed []string
	for _, f := range list {
		if _, ok := c.instantiate(f.typ, f.name); !ok {
			failed = append(failed, label(f.typ, f.name))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("能力构造失败（构造函数返回 nil）：%s", strings.Join(failed, ", "))
	}
	return nil
}

func joinChain(keys []capKey) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = label(k.typ, k.name)
	}
	return strings.Join(parts, " → ")
}
