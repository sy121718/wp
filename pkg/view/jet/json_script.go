package jet

import (
	"bytes"
	"io"

	jet "go_wp/pkg/view/engine"
)

var jsonScriptReplacer = bytesReplacePairs{
	{old: []byte("<"), val: []byte(`\u003c`)},
	{old: []byte(">"), val: []byte(`\u003e`)},
	{old: []byte("&"), val: []byte(`\u0026`)},
	{old: []byte("\u2028"), val: []byte(`\u2028`)},
	{old: []byte("\u2029"), val: []byte(`\u2029`)},
}

type bytesReplacePairs []struct {
	old []byte
	val []byte
}

// EscapeJSONForScript 将已序列化的 JSON 字节中会破坏 `<script>` 宿主解析或 JS 字面量的字符
// 转义为等价 Unicode 序列（`<`、`>`、`&`、U+2028、U+2029），阻止 `</script>` 与 `<!--` 注入，
// 同时保持结果为标准合法 JSON（JSON.parse / json.Unmarshal 可无损还原）。
func EscapeJSONForScript(b []byte) []byte {
	out := b
	for _, pair := range jsonScriptReplacer {
		if bytes.Contains(out, pair.old) {
			out = bytes.ReplaceAll(out, pair.old, pair.val)
		}
	}
	return out
}

// JsonScriptPrinter 是注入 Jet 的受控 JSON-in-script 输出函数（SafeWriter 形态）。
func JsonScriptPrinter(w io.Writer, b []byte) {
	_, _ = w.Write(EscapeJSONForScript(b))
}

func jsonScriptGlobal() jet.SafeWriter {
	return jet.SafeWriter(JsonScriptPrinter)
}
