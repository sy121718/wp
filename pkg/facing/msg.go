package facing

type Msg struct {
	Key      string
	Fallback string
	Args     []string
	Named    map[string]string
}

func (m Msg) WithArgs(args ...string) Msg {
	m.Args = args
	return m
}

func (m Msg) WithNamed(params map[string]string) Msg {
	m.Named = params
	return m
}

func (m Msg) Empty() bool {
	return m.Key == "" && m.Fallback == ""
}

// NamedMessage 允许具名参数自身为消息事实，按当前语言从内向外填充。
// 普通参数保持原始值，不能把任意文本当作词条键。
type NamedMessage struct {
	Key      string
	Fallback string
	Args     map[string]any
}
