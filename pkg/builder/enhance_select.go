package builder

import (
	"slices"
	"strings"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
)

func enhanceScriptFor(attrs htmlFeatures, src string) string {
	var out strings.Builder
	var initializers []string
	for _, block := range core.OwnedEnhanceBlocks() {
		if !slices.ContainsFunc(block.Feats, func(attr string) bool {
			_, ok := attrs[attr]
			return ok
		}) {
			continue
		}
		if len(initializers) == 0 {
			if strings.TrimSpace(src) == "" {
				logger.Scene("build").Warn("未注入客户端增强源码（WithEnhanceSource），产物将不含交互脚本")
				return ""
			}
			out.WriteString("(function(){'use strict';\n")
			out.WriteString(src)
		}
		out.WriteString("\n;\n")
		out.WriteString(block.Source)
		if block.DeferViewport {
			selParts := make([]string, len(block.Feats))
			for i, f := range block.Feats {
				selParts[i] = "[" + f + "]"
			}
			selJSON, _ := json.Marshal(strings.Join(selParts, ","))
			for _, fn := range block.Fns {
				initializers = append(initializers, "["+fn+","+string(selJSON)+"]")
			}
		} else {
			initializers = append(initializers, block.Fns...)
		}
	}
	if len(initializers) == 0 {
		return ""
	}
	// 只拼接完整编译单元与登记的函数名，不定位或改写生成源码。
	out.WriteString("\n;\nrunSiteEnhancements([")
	out.WriteString(strings.Join(initializers, ","))
	out.WriteString("]);\n})();\n")
	return out.String()
}
