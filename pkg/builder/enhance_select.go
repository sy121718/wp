package builder

import (
	"fmt"
	"strings"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func enhanceScriptFor(attrs htmlFeatures, src string, publish bool) (string, error) {
	var out strings.Builder
	var initializers []string
	for _, block := range core.MatchingEnhanceBlocks(attrs) {
		if len(initializers) == 0 {
			if strings.TrimSpace(src) == "" {
				if publish {
					return "", fmt.Errorf("缺少客户端增强入口，无法启动 %s", block.Fns[0])
				}
				return "", nil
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
		return "", nil
	}
	// 只拼接完整编译单元与登记的函数名，不定位或改写生成源码。
	out.WriteString("\n;\nrunSiteEnhancements([")
	out.WriteString(strings.Join(initializers, ","))
	out.WriteString("]);\n})();\n")
	return out.String(), nil
}
