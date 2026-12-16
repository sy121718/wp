package utils

import "strings"

var jsonSafeReplacer = strings.NewReplacer(
	"<", `\u003c`,
	">", `\u003e`,
	"&", `\u0026`,
	"\u2028", `\u2028`,
	"\u2029", `\u2029`,
)

// JsonSafe 把已序列化 JSON 里可能闭合 `<script>` 或破坏 JS 字面量的字符
//（`<`、`>`、`&`、U+2028、U+2029）转成合法 Unicode 转义，同时保持标准 json.Unmarshal 可无损还原。
func JsonSafe(s string) string {
	return jsonSafeReplacer.Replace(s)
}
