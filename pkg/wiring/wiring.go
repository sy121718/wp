package wiring

// wiring 是装配期能力容器：模块在 init 里登记「怎么造」，第一次取用时按需构造，
// 依赖递归展开；构造期成环直接 panic 并打印链路。
//
// 能力键是类型本身，不是字符串：写业务的人只需要知道「我要 PageService」。
// 装配层只有模块 import 与一次 Boot，不写清单、不排顺序。

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
)

// 平台句柄中同类型多实例的名字（三个 *gin.RouterGroup 各是哪一个）。
const (
	NameAPI       = "api"
	NameAdmin     = "admin"
	NameWorkbench = "workbench"
)

// Slot 是装配期共享的可变槽：装配入口先提供槽，模块写入，收尾阶段读用。
type Slot[T any] struct {
	V T
}

type valueEntry struct {
	typ  reflect.Type
	name string
	v    any
}

type binding struct {
	typ      reflect.Type
	name     string
	desc     string
	required bool
	apply    func(any) error
}

// capKey 标识一项具体能力（类型 + 实例名）。
type capKey struct {
	typ  reflect.Type
	name string
}

// Caps 是一次装配的能力容器。零值不可用，用 New 创建。
type Caps struct {
	mu       sync.Mutex
	values   []valueEntry
	bindings []binding
	tasks    []lifecycle.BackgroundTask
	degraded []string
	resolved bool

	// 能力的构造配方（由模块 init 登记）与懒构造状态：
	// factories 决定“怎么造”，building/stack 用于检测构造期的循环依赖。
	factories []factoryEntry
	building  map[capKey]bool
	stack     []capKey
}

func New() *Caps {
	c := &Caps{building: map[capKey]bool{}}
	c.inheritFactories()
	return c
}

// Provide 交出一项能力。类型参数就是别的模块取用它时写的类型。
func Provide[T any](c *Caps, v T) { provide(c, "", v) }

// ProvideNamed 交出同类型多实例中的一份（后台页面组、工作台页面组）。
func ProvideNamed[T any](c *Caps, name string, v T) {
	if name == "" {
		panic("wiring.ProvideNamed 需要实例名")
	}
	provide(c, name, v)
}

func provide[T any](c *Caps, name string, v T) {
	if c == nil {
		return
	}
	// 真空 nil 视为「没提供」：加载失败时模块返回 nil，不能让 Must 拿到一个空指针。
	if any(v) == nil {
		return
	}
	c.setValue(valueEntry{typ: typeOf[T](), name: name, v: any(v)})
}

func (c *Caps) setValue(e valueEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setValueLocked(e)
}

func (c *Caps) setValueLocked(e valueEntry) {
	for i, old := range c.values {
		if old.typ == e.typ && old.name == e.name {
			c.values[i] = e
			return
		}
	}
	c.values = append(c.values, e)
}

// Get 只取已提供的能力，不触发构造。
func Get[T any](c *Caps) (T, bool) { return getNamed[T](c, "") }

// GetNamed 只取已提供的同名实例，不触发构造。
func GetNamed[T any](c *Caps, name string) (T, bool) { return getNamed[T](c, name) }

func getNamed[T any](c *Caps, name string) (T, bool) {
	var zero T
	if c == nil {
		return zero, false
	}
	v, ok, err := c.matchValue(typeOf[T](), name)
	if err != nil || !ok {
		return zero, false
	}
	typed, ok := v.(T)
	if !ok {
		return zero, false
	}
	return typed, true
}

// Must 取一项能力；没有实例就按已登记的配方构造（依赖递归展开）。
// 找不到提供方直接 panic：装配缺陷越早暴露越好。
func Must[T any](c *Caps) T { return mustNamed[T](c, "") }

// MustNamed 取同类型多实例中的指定一份。
func MustNamed[T any](c *Caps, name string) T { return mustNamed[T](c, name) }

func mustNamed[T any](c *Caps, name string) T {
	want := typeOf[T]()
	if c != nil {
		if v, ok, err := c.matchValue(want, name); err != nil {
			panic(err.Error())
		} else if ok {
			if typed, ok := v.(T); ok {
				return typed
			}
		}
		if v, ok := c.instantiate(want, name); ok {
			if typed, ok := v.(T); ok {
				return typed
			}
		}
	}
	panic("装配缺少能力 " + label(want, name) + "（已提供：" + ProvidedList(c) + "）")
}

// Try 取一项可选能力：只取已提供的，不触发构造。
func Try[T any](c *Caps) (T, bool) { return getNamed[T](c, "") }

// Require 登记一项必需能力：Resolve 时找不到提供方即装配失败。
func Require[T any](c *Caps, desc string, apply func(T) error) {
	bindTyped(c, "", desc, true, apply)
}

// Opt 登记一项可选能力：Resolve 时缺失只记降级，不影响装配。
func Opt[T any](c *Caps, desc string, apply func(T) error) {
	bindTyped(c, "", desc, false, apply)
}

func bindTyped[T any](c *Caps, name, desc string, required bool, apply func(T) error) {
	if c == nil || apply == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bindings = append(c.bindings, binding{
		typ:      typeOf[T](),
		name:     name,
		desc:     desc,
		required: required,
		apply: func(v any) error {
			typed, ok := v.(T)
			if !ok {
				return fmt.Errorf("能力类型不符：得到 %T", v)
			}
			return apply(typed)
		},
	})
}

// AddTasks 登记模块的后台循环；由装配入口在 Resolve 之后统一启动。
func (c *Caps) AddTasks(tasks ...lifecycle.BackgroundTask) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, task := range tasks {
		if task.Start != nil {
			c.tasks = append(c.tasks, task)
		}
	}
}

// Tasks 返回已登记的后台循环。
func (c *Caps) Tasks() []lifecycle.BackgroundTask {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]lifecycle.BackgroundTask, len(c.tasks))
	copy(out, c.tasks)
	return out
}

// Resolve 执行全部 Require/Opt 绑定。必需能力缺失时返回一条汇总错误，
// 可选能力缺失记进 Degraded。
func (c *Caps) Resolve() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	if c.resolved {
		c.mu.Unlock()
		return nil
	}
	c.resolved = true
	// 复制一份绑定后解锁再执行：绑定回调里要读其他能力（Get/Must），
	// 持锁执行会自锁。回调里不得再登记新的绑定（不会被执行）。
	bindings := make([]binding, len(c.bindings))
	copy(bindings, c.bindings)
	c.mu.Unlock()

	var missing []string
	var degraded []string
	for _, b := range bindings {
		note := describe(b.typ, b.name, b.desc)
		v, ok, err := c.matchValue(b.typ, b.name)
		if err != nil {
			missing = append(missing, note+": "+err.Error())
			continue
		}
		if !ok {
			if b.required {
				missing = append(missing, note+": 没有模块提供它")
			} else {
				degraded = append(degraded, note+": 没有模块提供它")
			}
			continue
		}
		if err := b.apply(v); err != nil {
			if b.required {
				missing = append(missing, note+": "+err.Error())
			} else {
				degraded = append(degraded, note+": "+err.Error())
			}
		}
	}

	c.mu.Lock()
	c.degraded = append(c.degraded, degraded...)
	c.mu.Unlock()

	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("装配缺少必需能力（%d 项）：\n  %s", len(missing), strings.Join(missing, "\n  "))
	}
	return nil
}

// Degraded 返回缺失的可选能力说明（含注入失败）。
func (c *Caps) Degraded() []string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.degraded))
	copy(out, c.degraded)
	return out
}

// LogDegraded 把「可选能力没接上」写进启动日志：装配仍然成功，但降级要留痕。
func (c *Caps) LogDegraded(scene string) {
	if c == nil {
		return
	}
	for _, note := range c.Degraded() {
		logger.Scene(scene).Warn("可选能力未接上（降级运行）：" + note)
	}
}

// Provided 返回已提供的能力（排序后），用于装配自检与排错。
func (c *Caps) Provided() []string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.values))
	for _, e := range c.values {
		out = append(out, label(e.typ, e.name))
	}
	sort.Strings(out)
	return out
}

// ProvidedList 是排错用的能力清单文本。
func ProvidedList(c *Caps) string {
	names := c.Provided()
	if len(names) == 0 {
		return "无"
	}
	return strings.Join(names, ", ")
}

// matchValue 在已提供实例里找 T：精确类型优先，其次「实例实现了 T」；多候选即歧义。
func (c *Caps) matchValue(want reflect.Type, name string) (any, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.matchValueLocked(want, name)
}

func (c *Caps) matchValueLocked(want reflect.Type, name string) (any, bool, error) {
	var exact, loose []valueEntry
	for _, e := range c.values {
		if e.name != name {
			continue
		}
		if e.typ == want {
			exact = append(exact, e)
			continue
		}
		// 具体实例比接口声明更准：*pageservice.Service 实现了 PublishedPageLocator，
		// 即使 Provide 时写的是更宽的 PageService 接口也能被窄接口取到。
		if assignable(e.typ, want) || assignable(reflect.TypeOf(e.v), want) {
			loose = append(loose, e)
		}
	}
	pick := exact
	if len(pick) == 0 {
		pick = loose
	}
	if len(pick) == 0 {
		return nil, false, nil
	}
	if len(pick) > 1 {
		names := make([]string, len(pick))
		for i, e := range pick {
			names[i] = typeName(reflect.TypeOf(e.v))
		}
		return nil, false, fmt.Errorf("能力歧义：%s 有 %d 个实现（%s）；请用 Named 实例或显式 Provide 指定", label(want, name), len(pick), strings.Join(names, ", "))
	}
	return pick[0].v, true, nil
}

// 平台句柄的取值入口：模块装配函数只关心「我要什么」。
func DB(c *Caps) *gorm.DB { return Must[*gorm.DB](c) }

func Router(c *Caps) *gin.Engine { return Must[*gin.Engine](c) }

// API 是未挂鉴权链的 /api 组（只给访客面与明确自带鉴权的端点用）。
func API(c *Caps) *gin.RouterGroup { return MustNamed[*gin.RouterGroup](c, NameAPI) }

// AuthorizedAPI 是按数据库策略鉴权的 /api 组。
func AuthorizedAPI(c *Caps) *mw.RouteGroup { return Must[*mw.RouteGroup](c) }

func AdminPages(c *Caps) *gin.RouterGroup { return MustNamed[*gin.RouterGroup](c, NameAdmin) }

func WorkbenchPages(c *Caps) *gin.RouterGroup { return MustNamed[*gin.RouterGroup](c, NameWorkbench) }

func Tools(c *Caps) *mcp.Registry { return Must[*mcp.Registry](c) }

func RouteRegistry(c *Caps) *mw.Registry { return Must[*mw.Registry](c) }
