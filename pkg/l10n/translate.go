package l10n

import (
	"context"
	"errors"
)

// ErrTranslatorUnavailable 表示组合根没有装配槽位翻译器。
var ErrTranslatorUnavailable = errors.New("l10n: translator is not configured")

// ExpertOption 只公开名称、基础角色与固定版本引用。不得将指令或参考资料送到选择器。
type ExpertOption struct {
	Ref, Name, Base string
}

// TranslateInput 是单个槽位的结构化翻译上下文。
//
// 只带槽位自身的元数据与主语言原文：AI 适配器不需要知道实体长什么样，
// 也不需要访问控制面数据库（AGENTS.md 不变量 9）。
type TranslateInput struct {
	ProjectID  string
	EntityType string
	EntityID   string
	SlotPath   string
	Lang       string
	// Role 仅用于主动请求的市场文案预览。普通队列不指定角色。
	Role string
	// RolePreferences 为服务端核验的个人市场角色偏好，只在单次试写时作为参考资料。
	RolePreferences string

	FieldKind FieldKind
	MaxBytes  int
	MaxRunes  int

	// SourceText 是槽位当前的主语言原文。
	SourceText string

	// PreviousSourceText / PreviousText 仅在槽位 stale（原文已再变、已审译文
	// 出自旧原文）时非空，供模型按原文 Diff 增量更新，而不是整段重译。
	PreviousSourceText string
	PreviousText       string

	// ProviderKey / Model 为空时由翻译器实现按 AI 目录择优。
	ProviderKey string
	Model       string
}

// TranslateOutput 是一次槽位翻译的结果与所用供应商事实。
type TranslateOutput struct {
	Text        string
	ProviderKey string
	Model       string
}

// SlotTranslator 是内容本地化对 AI 的唯一端口。
//
// 实现放在业务侧（internal/module/ai 的 outbound 适配器），由组合根注入；
// pkg/l10n 与 l10n 基础层不 import 任何业务模块。
type SlotTranslator interface {
	TranslateSlot(ctx context.Context, in TranslateInput) (TranslateOutput, error)
}
