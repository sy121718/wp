package jet

// 每个标签组独立保存初始面板，未声明的嵌套组也要隔开上层的选择。
func bindTabs(props map[string]string) (string, string) {
	selected := props["active"]
	delete(props, "active")
	if selected == "" {
		selected = `""`
	}
	return "__tabsActive", selected
}
