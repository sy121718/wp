package builder

import (
	"context"
	"strings"

	jet "go_wp/pkg/view/engine"
)

// themeOverlayPrefix 是主题组件模板的候选目录前缀（逻辑键的第一段）。
//
// 组件 Set 由 internal/templates 构造：嵌入源是 internal/templates/components，
// 磁盘源是交给 templates.NewComponentSet 的目录。两支都按目录清单收录模板，
// 主题只要在源里放 themes/<ThemeID>/<组件名>.html，逻辑键 "themes/<ThemeID>/<组件名>"
// 就自动可解析，不需要在 Set 构造处额外注册，也不需要第二套装载器。
const themeOverlayPrefix = "themes"

// componentTemplateResolver 构造构建期「主题覆盖优先、缺失回退默认」的组件模板解析链。
//
// 未声明主题时返回 nil：调用方完全不走解析，连一次模板存在性探测都不会发生
// （默认关闭、零额外开销）。声明主题时按引擎的 ThemeFallbackResolver 语义解析：
//   - themes/<ThemeID>/<组件名> 存在 → 用主题版本；
//   - 不存在 → 原样用默认组件模板。
//
// 构建期主题是本次编译的常量（compileConfig.theme），不随请求切换，
// 因此 themeOf 忽略 ctx；ThemeID 走白名单字符集，避免主题 id 被当成路径段。
func componentTemplateResolver(set *jet.Set, theme *ThemeSettings) func(string) string {
	themeID := ""
	if theme != nil {
		themeID = strings.TrimSpace(theme.ThemeID)
	}
	if set == nil || !isThemeSlug(themeID) {
		return nil
	}
	chain := jet.ChainResolvers(set.ThemeFallbackResolver(themeOverlayPrefix, func(context.Context) string {
		return themeID
	}))
	return func(name string) string {
		if strings.TrimSpace(name) == "" {
			return name
		}
		target, err := chain(context.Background(), name)
		if err != nil || target.TemplateName == "" {
			return name
		}
		return target.TemplateName
	}
}

// isThemeSlug 判定主题 id 是否是安全的目录名：字母、数字、连字符与下划线，且首字符为字母。
func isThemeSlug(id string) bool {
	if id == "" {
		return false
	}
	for i, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
		if i == 0 && (r == '-' || r == '_' || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}
