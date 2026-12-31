package builder

import (
	"context"
	"fmt"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/cache"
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
			out.WriteString("'use strict';\n")
			out.WriteString(src)
		}
		out.WriteString("\n;\n")
		out.WriteString(block.Source)
		if block.DeferViewport {
			selParts := make([]string, len(block.Feats))
			for i, f := range block.Feats {
				selParts[i] = "[" + f + "]"
			}
			selJSON, err := json.Marshal(strings.Join(selParts, ","))
			if err != nil {
				return "", fmt.Errorf("编码增强选择器 %s 失败: %w", block.Fns[0], err)
			}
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
	out.WriteString("]);\n")
	source := out.String()
	if !publish {
		return "(function(){" + source + "})();\n", nil
	}
	// 成套组件跨页面复用。键含入口、全部选中源码及启动顺序，不缓存页面或业务数据。
	if len(source) > 128<<10 {
		return compileEnhancements(source)
	}
	return enhancePrograms.Remember(context.Background(), source, func(context.Context) (string, error) {
		return compileEnhancements(source)
	})
}

var enhancePrograms = cache.NewLocalCache(cache.LocalOptions[string, string]{Capacity: 32})

func compileEnhancements(source string) (string, error) {
	// esbuild 只对顶层声明做可达性分析，先裁掉不使用的公共函数，再恢复独立闭包和严格模式。
	result := api.Transform(source, api.TransformOptions{
		TreeShaking: api.TreeShakingTrue, MinifyWhitespace: true, Charset: api.CharsetUTF8,
		Sourcefile: "enhance.js",
	})
	if len(result.Errors) != 0 {
		details := api.FormatMessages(result.Errors, api.FormatMessagesOptions{Kind: api.ErrorMessage})
		return "", fmt.Errorf("编译页面增强脚本失败: %s", strings.Join(details, "\n"))
	}
	return "(function(){" + string(result.Code) + "})();\n", nil
}
