package jet

import (
	"testing"

	jet "go_wp/pkg/view/engine"
)

// memSet 构造一个带显示函数的内存模板 Set，供纯函数测试使用。
func memSet(t *testing.T, files map[string]string) *jet.Set {
	t.Helper()
	loader := jet.NewInMemLoader()
	for name, src := range files {
		loader.Set(name, src)
	}
	set := jet.NewSet(loader, jet.WithTemplateNameExtensions([]string{"", ".html"}))
	injectGlobals(set)
	return set
}

func memHTMLSet(t *testing.T, files map[string]string) *jet.Set {
	t.Helper()
	l := jet.NewInMemLoader()
	for name, src := range files {
		l.Set(name, src)
	}
	set := jet.NewSet(l, jet.WithTemplateNameExtensions([]string{"", ".html"}), WithAdminSugar())
	injectGlobals(set)
	return set
}
