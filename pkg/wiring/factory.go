package wiring

// 能力的“配方”：模块在 init 里登记怎么造，容器在第一次取用时才构造。
//
// 这样装配不需要集中清单，也不需要启动顺序：谁先被取到，谁先构造；
// 构造过程中继续取别人，依赖链递归展开。环只能靠 Require/Optional
// 的构造后注入打破，容器检测到构造中的环会直接报出链路。

import (
	"fmt"
	"strings"
	"sync"
)

// Factory 是一项能力的构造配方。Build 里可以继续 Must 别的能力。
type Factory struct {
	Key   Key
	Build func(*Caps) any
}

var registry = struct {
	mu        sync.Mutex
	factories map[Key]Factory
	order     []Key
}{factories: map[Key]Factory{}}

// Register 登记一项能力的构造方式；同一能力重复登记视为装配缺陷。
func Register[T any](key Key, build func(*Caps) T) {
	if key == "" || build == nil {
		panic("wiring.Register 需要非空能力键与构造函数")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if _, exists := registry.factories[key]; exists {
		panic("能力 " + string(key) + " 被重复登记：两个模块声明提供同一项能力")
	}
	registry.factories[key] = Factory{Key: key, Build: func(c *Caps) any { return build(c) }}
	registry.order = append(registry.order, key)
}

// Registered 返回已登记的能力键（按登记顺序），用于装配自检与排错。
func Registered() []Key {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	out := make([]Key, len(registry.order))
	copy(out, registry.order)
	return out
}

// ResetRegistry 清空全局登记表，只给测试用：避免用例之间互相污染。
func ResetRegistry() {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	registry.factories = map[Key]Factory{}
	registry.order = nil
}

// inheritFactories 把全局登记表带进本次装配实例。
func (c *Caps) inheritFactories() {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for k, f := range registry.factories {
		c.factories[k] = f
	}
	for _, k := range registry.order {
		c.factoryOrder = append(c.factoryOrder, k)
	}
}

// instantiate 构造一项尚未提供的能力；已在构造中的能力再次被取用即循环依赖。
func (c *Caps) instantiate(key Key) (any, bool) {
	c.mu.Lock()
	if v, ok := c.values[key]; ok {
		c.mu.Unlock()
		return v, true
	}
	if c.building[key] {
		chain := append(append([]Key{}, c.stack...), key)
		c.mu.Unlock()
		panic("循环依赖（只能靠 Require/Optional 的构造后注入打破）：" + joinKeys(chain))
	}
	factory, ok := c.factories[key]
	if !ok {
		c.mu.Unlock()
		return nil, false
	}
	c.building[key] = true
	c.stack = append(c.stack, key)
	c.mu.Unlock()

	v := factory.Build(c)

	c.mu.Lock()
	delete(c.building, key)
	c.stack = c.stack[:len(c.stack)-1]
	// 构造函数里可能已经 Provide 过同一个键（装配入口末尾的 Provide 就是这条路径），
	// 此时保留模块自己的实例，避免同一能力在清单里出现两次。
	if v != nil {
		if _, exists := c.values[key]; !exists {
			c.values[key] = v
			c.provided = append(c.provided, key)
		}
	}
	c.mu.Unlock()
	return v, v != nil
}

// Boot 按登记顺序把每一项已登记能力都构造出来（构造过程会递归拉起依赖）。
//
// 顺序只决定“谁先被遍历”，不决定装配结果：任何依赖在第一次被取用时
// 都会就地把提供方构造出来，所以模块之间没有启动顺序。
func (c *Caps) Boot() error {
	if c == nil {
		return nil
	}
	var failed []string
	for _, key := range c.factoryOrder {
		if _, ok := c.instantiate(key); !ok {
			failed = append(failed, string(key))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("能力构造失败（构造函数返回 nil）：%s", strings.Join(failed, ", "))
	}
	return nil
}

// Alias 让另一项能力复用同一个实例：目标先构造，再按 T 断言暴露。
//
// 一个模块的 service 常常同时满足多个契约（库存既是 InventoryService 又是
// TransferService），用 Alias 声明“同一实例的另一个出口”，避免重复构造。
func Alias[T any](key Key, target Key) {
	Register[T](key, func(c *Caps) T {
		v, ok := c.instantiate(target)
		if !ok {
			panic("能力别名 " + string(key) + " 的目标 " + string(target) + " 未登记")
		}
		typed, ok := v.(T)
		if !ok {
			panic("能力别名 " + string(key) + " 的类型与目标 " + string(target) + " 不符")
		}
		return typed
	})
}

func joinKeys(keys []Key) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = string(k)
	}
	return strings.Join(parts, " → ")
}
