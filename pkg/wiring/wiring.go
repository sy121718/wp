package wiring

// wiring 是装配期能力容器：模块在装配时声明「我能提供什么」（Provide）与
// 「我需要什么」（Require/Optional），装配收尾统一解析（Resolve）。
//
// 这样应用装配层不必知道每个模块之间的接线细节：加一个模块只改它自己的
// Assemble（提供 + 需要），入口只剩一条按顺序的模块清单。缺失的必需能力
// 在装配结束时一次性报出，不必散落 190 条手写端口常量与人工记账。

import (
	"fmt"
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

// Key 是能力的名字，形如 "page.PageService"（模块.能力）。
type Key string

// 平台句柄键：由装配入口提供，模块按需取用。
const (
	KeyDB            Key = "platform.db"
	KeyRouter        Key = "platform.router"
	KeyAPI           Key = "platform.api"
	KeyAuthorizedAPI Key = "platform.authorized-api"
	KeyAdminPages    Key = "platform.admin-pages"
	KeyWorkbenchPages Key = "platform.workbench-pages"
	KeyToolRegistry  Key = "platform.tool-registry"
	KeyRouteRegistry Key = "platform.route-registry"

	// 平台服务：由入口在装模块之前提供，模块按需取用。
	KeySysConfigService Key = "platform.sysconfig.service"
	KeySysConfigDict    Key = "platform.sysconfig.dict"
	KeyAdminAuthz       Key = "platform.admin.authz"
	KeyPermDirectory    Key = "platform.admin.perm-directory"
	KeyAIBindings       Key = "platform.ai.route-bindings"
	KeyPublishFanout    Key = "platform.publish.fanout"
	KeyReadyzRegistry   Key = "platform.readyz.receipts"
)

// Slot 是装配期共享的可变槽：装配入口先提供槽，模块写入，收尾阶段读用。
type Slot[T any] struct {
	V T
}

type binding struct {
	key      Key
	desc     string
	required bool
	apply    func(any) error
}

// Caps 是一次装配的能力容器。零值不可用，用 New 创建。
type Caps struct {
	mu       sync.Mutex
	values   map[Key]any
	provided []Key
	bindings []binding
	tasks    []lifecycle.BackgroundTask
	degraded []string
	resolved bool

	// 能力的构造配方（由模块 init 登记）与懒构造状态：
	// factories 决定“怎么造”，building/stack 用于检测构造期的循环依赖。
	factories    map[Key]Factory
	factoryOrder []Key
	building     map[Key]bool
	stack        []Key
}

func New() *Caps {
	c := &Caps{
		values:    map[Key]any{},
		factories: map[Key]Factory{},
		building:  map[Key]bool{},
	}
	c.inheritFactories()
	return c
}

// Provide 登记一项能力。nil 值视为「没提供」，只有 Require 时才报缺失。
func (c *Caps) Provide(key Key, v any) {
	if c == nil || key == "" || v == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.values[key]; !ok {
		c.provided = append(c.provided, key)
	}
	c.values[key] = v
}

// Get 取回一项能力。
func (c *Caps) Get(key Key) (any, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.values[key]
	return v, ok
}

// Require 登记一项必需能力：Resolve 时缺失即装配失败。
func (c *Caps) Require(key Key, desc string, apply func(any) error) {
	c.bind(key, desc, true, apply)
}

// Optional 登记一项可选能力：Resolve 时缺失只记降级，不影响装配。
func (c *Caps) Optional(key Key, desc string, apply func(any) error) {
	c.bind(key, desc, false, apply)
}

func (c *Caps) bind(key Key, desc string, required bool, apply func(any) error) {
	if c == nil || apply == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bindings = append(c.bindings, binding{key: key, desc: desc, required: required, apply: apply})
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

// Resolve 按登记顺序执行全部绑定。必需能力缺失时返回一条汇总错误，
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
		v, ok := c.values[b.key]
		note := describe(b.key, b.desc)
		if !ok || v == nil {
			if b.required {
				missing = append(missing, note)
			} else {
				degraded = append(degraded, note)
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

// Provided 返回已提供的能力键（排序后），用于装配自检与排错。
// LogDegraded 把「可选能力没接上」写进启动日志：装配仍然成功，但降级要留痕。
func (c *Caps) LogDegraded(scene string) {
	if c == nil {
		return
	}
	for _, note := range c.Degraded() {
		logger.Scene(scene).Warn("可选能力未接上（降级运行）：" + note)
	}
}

func (c *Caps) Provided() []Key {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Key, len(c.provided))
	copy(out, c.provided)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func describe(key Key, desc string) string {
	if desc == "" {
		return string(key)
	}
	return string(key) + "（" + desc + "）"
}

// Must 取一项必需能力；缺失直接 panic（装配期缺陷，越早暴露越好）。
func Must[T any](c *Caps, key Key) T {
	if c != nil {
		// 先取已构造的实例；没有就按模块登记的配方就地构造（依赖递归展开）。
		if v, ok := c.instantiate(key); ok {
			if typed, ok := v.(T); ok {
				return typed
			}
		}
	}
	panic("装配缺少能力 " + string(key) + "（已提供：" + ProvidedList(c) + "）")
}

// Try 取一项可选能力。
func Try[T any](c *Caps, key Key) (T, bool) {
	var zero T
	if c == nil {
		return zero, false
	}
	v, ok := c.Get(key)
	if !ok || v == nil {
		return zero, false
	}
	typed, ok := v.(T)
	if !ok {
		return zero, false
	}
	return typed, true
}

// Require 是泛型版的必需能力登记。
func Require[T any](c *Caps, key Key, desc string, apply func(T) error) {
	c.Require(key, desc, func(v any) error {
		typed, ok := v.(T)
		if !ok {
			return fmt.Errorf("能力类型不符：得到 %T", v)
		}
		return apply(typed)
	})
}

// Opt 是泛型版的可选能力登记。
func Opt[T any](c *Caps, key Key, desc string, apply func(T) error) {
	c.Optional(key, desc, func(v any) error {
		typed, ok := v.(T)
		if !ok {
			return fmt.Errorf("能力类型不符：得到 %T", v)
		}
		return apply(typed)
	})
}

// ProvidedList 是排错用的能力清单文本。
func ProvidedList(c *Caps) string {
	keys := c.Provided()
	if len(keys) == 0 {
		return "无"
	}
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = string(k)
	}
	return strings.Join(parts, ", ")
}

// 平台句柄的取值入口：模块装配函数只关心「我要什么」，不必记键名。
func DB(c *Caps) *gorm.DB { return Must[*gorm.DB](c, KeyDB) }

func Router(c *Caps) *gin.Engine { return Must[*gin.Engine](c, KeyRouter) }

func API(c *Caps) *gin.RouterGroup { return Must[*gin.RouterGroup](c, KeyAPI) }

func AuthorizedAPI(c *Caps) *mw.RouteGroup { return Must[*mw.RouteGroup](c, KeyAuthorizedAPI) }

func AdminPages(c *Caps) *gin.RouterGroup { return Must[*gin.RouterGroup](c, KeyAdminPages) }

func WorkbenchPages(c *Caps) *gin.RouterGroup { return Must[*gin.RouterGroup](c, KeyWorkbenchPages) }

func Tools(c *Caps) *mcp.Registry { return Must[*mcp.Registry](c, KeyToolRegistry) }

func RouteRegistry(c *Caps) *mw.Registry { return Must[*mw.Registry](c, KeyRouteRegistry) }
