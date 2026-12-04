package l10n

import (
	"context"
	"regexp"
	"strings"
)

// skipValue 判定「不需要翻译」的值：纯数字、标点、符号与空白。
var skipValue = regexp.MustCompile(`^[\p{N}\p{P}\p{S}\s]*$`)

// ShouldTranslate 说明一段主语言原文是否值得送去翻译。
// 价格、编号、纯符号这类值换语言不会变，送去翻译只是噪声。
func ShouldTranslate(text string) bool {
	s := strings.TrimSpace(text)
	return s != "" && !skipValue.MatchString(s)
}

// ContextField 从旧的「实体.字段」上下文里取出字段名（末段）。
// 内容槽位按字段名寻址：product.title 与 seo.title 都落到 title 槽位。
func ContextField(contextName string) string {
	contextName = strings.TrimSpace(contextName)
	if i := strings.LastIndexByte(contextName, '.'); i >= 0 {
		return contextName[i+1:]
	}
	return contextName
}

// SourceTranslation 是一次按「字段 + 主语言原文」的译文查询。
type SourceTranslation struct {
	Field  string
	Source string
}

// SourceTranslator 是构建期的内容译文读口：给定实体字段的主语言原文，
// 返回该语种下已生效的译文。只读 approved 侧，草稿永不进入构建。
//
// 由 internal/module/l10n 实现（读 sys_localization）；pkg 不依赖业务模块，
// 业务侧只按接口注入，所以这里只留契约。
type SourceTranslator interface {
	TranslateSources(ctx context.Context, projectID, lang string, items []SourceTranslation) (map[SourceTranslation]string, error)
}
