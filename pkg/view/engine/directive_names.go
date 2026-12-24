package engine

import (
	"maps"
	"slices"
)

// DirectiveNames 返回扩展指令的有序名称，供模板工具读取，不暴露编译回调。
func (r *SugarRegistry) DirectiveNames() []string {
	return slices.Sorted(maps.Keys(r.directives))
}
