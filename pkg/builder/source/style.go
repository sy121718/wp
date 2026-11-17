package source

// StyleSink 收集组件样式声明；按断点、伪类、容器/主题查询分类写入。
type StyleSink interface {
	Add(breakpoint, selector string, decls []string)

	AddHover(selector string, decls []string)

	AddHoverNone(selector string, decls []string)

	AddActive(selector string, decls []string)

	AddContainer(condition, selector string, decls []string)

	AddThemeQuery(containerName, prop, value, selector string, decls []string)

	AddStyleQuery(containerName, prop, value, selector string, decls []string)
}
