// Package app 提供一个只在启动期使用的显式泛型依赖容器。
//
// 业务模块不 import 本包：模块保留普通的 NewService 构造函数，容器只由
// 组合根使用。容器支持惰性构造、接口绑定、循环依赖检测与启动期校验；
// 它不提供全局单例，也不在运行期按需解析。
package app

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
)

type provider struct {
	build    func(*App) (any, error)
	required bool
}

// App 是一次启动的依赖容器。它只在启动期单线程使用；Seal 之后不允许再注册，
// 也不允许解析尚未构造的服务。
type App struct {
	providers map[reflect.Type]*provider
	instances map[reflect.Type]any
	resolving map[reflect.Type]bool
	stack     []reflect.Type
	sealed    bool
}

// New 创建一个空的依赖容器。
func New() *App {
	return &App{
		providers: map[reflect.Type]*provider{},
		instances: map[reflect.Type]any{},
		resolving: map[reflect.Type]bool{},
	}
}

func typeKey[T any]() reflect.Type {
	return reflect.TypeOf((*T)(nil)).Elem()
}

// Provide 注册一个必需服务的构造函数。构造函数在第一次 Get 或 Validate 时执行，
// 同一个服务只构造一次。重复注册或容器已封存时 panic；这是装配错误。
func Provide[T any](a *App, build func(*App) (T, error)) {
	provide(a, build, true)
}

// ProvideOptional 注册一个非必需服务：Validate 不会强制构造它，但被依赖时仍会构造。
func ProvideOptional[T any](a *App, build func(*App) (T, error)) {
	provide(a, build, false)
}

func provide[T any](a *App, build func(*App) (T, error), required bool) {
	if a == nil {
		panic("app.Provide: 容器为 nil")
	}
	if build == nil {
		panic("app.Provide: 构造函数为 nil")
	}
	if a.sealed {
		panic("app.Provide: 容器已封存，不能再注册服务")
	}
	key := typeKey[T]()
	if _, exists := a.providers[key]; exists {
		panic("app.Provide: 服务重复注册: " + key.String())
	}
	a.providers[key] = &provider{
		build:    func(a *App) (any, error) { return build(a) },
		required: required,
	}
}

// Bind 把接口 I 绑定到已经注册的具体类型 T。Get[I] 会返回 Get[T] 的实例。
// 绑定本身也是一项服务，因此会参与重复注册与循环依赖检查。
func Bind[I any, T any](a *App) {
	Provide[I](a, func(a *App) (I, error) {
		var zero I
		value, err := Get[T](a)
		if err != nil {
			return zero, err
		}
		bound, ok := any(value).(I)
		if !ok {
			return zero, fmt.Errorf("app.Bind: %s 未实现 %s", typeKey[T](), typeKey[I]())
		}
		return bound, nil
	})
}

// Get 返回服务实例；第一次调用时递归构造依赖。依赖未注册或出现环时返回带链路的错误。
func Get[T any](a *App) (T, error) {
	var zero T
	if a == nil {
		return zero, errors.New("app.Get: 容器为 nil")
	}
	key := typeKey[T]()
	if value, ok := a.instances[key]; ok {
		return value.(T), nil
	}
	entry, ok := a.providers[key]
	if !ok {
		return zero, fmt.Errorf("app.Get: 依赖未注册: %s%s", key, a.chainSuffix(key))
	}
	if a.resolving[key] {
		return zero, fmt.Errorf("app.Get: 依赖环: %s", a.cycleChain(key))
	}
	if a.sealed {
		return zero, fmt.Errorf("app.Get: 容器已封存，不能解析未构造的服务: %s", key)
	}

	a.resolving[key] = true
	a.stack = append(a.stack, key)
	value, err := entry.build(a)
	a.stack = a.stack[:len(a.stack)-1]
	delete(a.resolving, key)
	if err != nil {
		return zero, fmt.Errorf("app.Get: 构造 %s: %w", key, err)
	}
	a.instances[key] = value
	return value.(T), nil
}

// MustGet 是 Get 的 panic 版本，供组合根在启动期使用。
func MustGet[T any](a *App) T {
	value, err := Get[T](a)
	if err != nil {
		panic(err)
	}
	return value
}

// Validate 构造全部必需服务，返回聚合后的装配错误。
// 它应在挂载路由之前调用；构造失败时服务不应开始接收请求。
func Validate(a *App) error {
	if a == nil {
		return errors.New("app.Validate: 容器为 nil")
	}
	var errs []error
	for key, entry := range a.providers {
		if !entry.required {
			continue
		}
		if _, err := getByKey(a, key); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Seal 封存容器：禁止再注册，禁止解析尚未构造的服务；已构造实例仍可读取。
func Seal(a *App) {
	if a == nil {
		panic("app.Seal: 容器为 nil")
	}
	a.sealed = true
}

// Sealed 表示容器是否已经封存。
func Sealed(a *App) bool { return a != nil && a.sealed }

func getByKey(a *App, key reflect.Type) (any, error) {
	if value, ok := a.instances[key]; ok {
		return value, nil
	}
	entry, ok := a.providers[key]
	if !ok {
		return nil, fmt.Errorf("app.Get: 依赖未注册: %s%s", key, a.chainSuffix(key))
	}
	if a.resolving[key] {
		return nil, fmt.Errorf("app.Get: 依赖环: %s", a.cycleChain(key))
	}
	a.resolving[key] = true
	a.stack = append(a.stack, key)
	value, err := entry.build(a)
	a.stack = a.stack[:len(a.stack)-1]
	delete(a.resolving, key)
	if err != nil {
		return nil, fmt.Errorf("app.Get: 构造 %s: %w", key, err)
	}
	a.instances[key] = value
	return value, nil
}

func (a *App) chainSuffix(missing reflect.Type) string {
	if len(a.stack) == 0 {
		return ""
	}
	parts := make([]string, 0, len(a.stack)+1)
	for _, item := range a.stack {
		parts = append(parts, item.String())
	}
	parts = append(parts, missing.String())
	return "\n  依赖链: " + strings.Join(parts, " -> ")
}

func (a *App) cycleChain(key reflect.Type) string {
	parts := make([]reflect.Type, 0, len(a.stack)+2)
	start := -1
	for i, item := range a.stack {
		if item == key {
			start = i
			break
		}
	}
	if start >= 0 {
		parts = append(parts, a.stack[start:]...)
	} else {
		parts = append(parts, a.stack...)
	}
	parts = append(parts, key)
	names := make([]string, 0, len(parts))
	for _, item := range parts {
		names = append(names, item.String())
	}
	return strings.Join(names, " -> ")
}
