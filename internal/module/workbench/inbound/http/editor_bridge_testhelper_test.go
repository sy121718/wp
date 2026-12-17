package workbenchhttp

import (
	"os"
	"strings"

	json "go_wp/pkg/jsonx"
)

// editorBridgeStaticRel 是桥脚本产物的仓库相对路径（assetbuild 生成的 /static 资产）。
const editorBridgeStaticRel = "../../../../templates/static/js/workbench/editor_bridge.js"

// editorBridgeJSSource 是测试用的桥脚本产物文本；产线注入走外链静态脚本。
var editorBridgeJSSource = func() string {
	b, err := os.ReadFile(editorBridgeStaticRel)
	if err != nil {
		return ""
	}
	return string(b)
}()

// editorBridgeScriptFor（测试夹具）把产物与文案数据块拼成可内联的测试页片段：
// 夹具没有 /static 路由，产线则走 <script src> 外链。
func editorBridgeScriptFor(tr func(key, fallback string) string) string {
	texts := make(map[string]string, len(editorBridgeTexts))
	for _, it := range editorBridgeTexts {
		texts[it.Name] = tr(it.Key, it.Fallback)
	}
	raw, _ := json.Marshal(texts)
	safe := strings.NewReplacer("<", `\u003c`, ">", `\u003e`, "&", `\u0026`).Replace(string(raw))
	return `<script type="application/json" id="wb-bridge-i18n">` + safe + `</script><script>` + editorBridgeJSSource + `</script>`
}
