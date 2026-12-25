package response

import (
	"strings"

	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
)

// RenderDetailText 把业务错误 Tail 里的受控编码明细渲染成可读补充说明。
//
// 严格 fail-closed：非受控编码形态或损坏编码只记日志并丢弃，绝不把原始 tail 透出给界面；
// 未登记 fallback 的明细 key 同样省略并告警。
func RenderDetailText(c *web.Ctx, scene, tail string, fallbacks map[string]string) string {
	parts, ok := i18n.ParseErrorDetails(tail)
	if !ok {
		logger.Scene(scene).With("tail", i18n.DetailTailForLog(tail)).
			Warn("业务错误的补充说明不是登记的词条形态，已丢弃（不再原样透出）")
		return ""
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		fallback, registered := fallbacks[p.Key]
		if !registered || fallback == "" {
			logger.Scene(scene).With("detail_key", p.Key).
				Warn("业务错误的补充说明词条未登记，已省略该段")
			continue
		}
		out = append(out, FillText(c, p.Key, fallback, p.Args))
	}
	return strings.Join(out, "；")
}

// errorDetailsOf 把 Tail 里的受控编码明细（i18n.ErrorDetail / JoinErrorDetails 产物）
// 提取成 data.details 的结构化数组，交给数据消费者按需读取，不进入主 message。
//
// 只接受合法编码：明文 tail、损坏编码与内部原文一律丢弃，不把任意文本透出。
// 明细 key 与参数保持机器可读原样，不在出口二次取词，避免已译 message 变形。
func errorDetailsOf(raw string) []map[string]any {
	parts, ok := i18n.ParseErrorDetails(raw)
	if !ok {
		return nil
	}
	details := make([]map[string]any, 0, len(parts))
	for _, part := range parts {
		args := make(map[string]string, len(part.Args))
		for name, value := range part.Args {
			args[name] = value
		}
		details = append(details, map[string]any{"key": part.Key, "args": args})
	}
	return details
}
