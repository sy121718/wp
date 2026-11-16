package wiring

// 能力键就是类型本身：谁提供 pagecontract.PageService，谁就被 Must[pagecontract.PageService] 取到。
// 只有同一类型存在多份实例时（三个 *gin.RouterGroup、主库与日志库）才需要名字消歧。

import (
	"reflect"
	"strings"
)

// typeOf 取类型参数对应的 reflect.Type。
func typeOf[T any]() reflect.Type { return reflect.TypeFor[T]() }

// typeName 是报错用的可读类型名：去掉指针与仓库前缀。
func typeName(t reflect.Type) string {
	if t == nil {
		return "<nil>"
	}
	s := strings.ReplaceAll(t.String(), "go_wp/internal/module/", "")
	return strings.TrimPrefix(s, "*")
}

// label 描述一个能力：类型 +（可选）实例名。
func label(t reflect.Type, name string) string {
	if name == "" {
		return typeName(t)
	}
	return typeName(t) + "#" + name
}

// assignable 判断已提供的类型 have 能否当作 want 使用：
// 完全相同，或 have 的方法集包含 want（更窄的接口由同一个实例满足）。
func assignable(have, want reflect.Type) bool {
	if have == nil || want == nil {
		return false
	}
	if have == want {
		return true
	}
	if want.Kind() != reflect.Interface {
		return false
	}
	if have.Kind() == reflect.Interface {
		return have.Implements(want)
	}
	return have.AssignableTo(want)
}

// describe 是装配报错里的一行说明。
func describe(t reflect.Type, name, desc string) string {
	out := label(t, name)
	if desc != "" {
		out += "（" + desc + "）"
	}
	return out
}
