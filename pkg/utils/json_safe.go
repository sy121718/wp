package utils

import "strings"

// JsonSafe 把已序列化 JSON 里的 `<` 转成合法的 JSON Unicode 转义 \u003c，
// 阻止 `</script>` 提前闭合宿主脚本块与 `<!--` 触发 HTML 注释解析，
// 同时保持结果是合法 JSON（标准 json.Unmarshal 可 100% 还原原值）。
func JsonSafe(s string) string {
	return strings.ReplaceAll(s, "<", `\u003c`)
}
