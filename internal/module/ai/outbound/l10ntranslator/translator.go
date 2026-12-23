package l10ntranslator

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/l10n"
)

// AIService 是本适配器需要的 AI 能力子集（由 ai 服务满足）。
type AIService interface {
	ListProviders(ctx context.Context) ([]aidto.Provider, error)
	Chat(ctx context.Context, req *aidto.ChatReq) (*aidto.ChatResult, error)
}

// Translator 用已配置的 AI 供应商做槽位级翻译。
//
// 它是 l10n 基础层端口在业务侧的适配器：组合根构造并注入 l10n 服务，
// 基础层不 import ai 模块（AGENTS.md 不变量 9）。
type Translator struct {
	ai AIService
}

// New 构造翻译适配器。
func New(ai AIService) *Translator { return &Translator{ai: ai} }

// ErrNoProvider 表示 AI 目录里没有可用供应商。
var ErrNoProvider = errors.New("没有可用的 AI 供应商")

// TranslateSlot 调一次非流式对话，返回译文与所用供应商事实。
func (t *Translator) TranslateSlot(ctx context.Context, in l10n.TranslateInput) (l10n.TranslateOutput, error) {
	if t == nil || t.ai == nil {
		return l10n.TranslateOutput{}, l10n.ErrTranslatorUnavailable
	}
	if in.FieldKind == l10n.KindMedia {
		return l10n.TranslateOutput{}, l10n.ErrMediaNotTranslatable
	}
	providerKey, model, err := t.resolve(ctx, in.ProviderKey, in.Model)
	if err != nil {
		return l10n.TranslateOutput{}, err
	}
	res, err := t.ai.Chat(ctx, &aidto.ChatReq{
		ProviderKey: providerKey, Model: model,
		Input:           buildPrompt(in),
		MaxOutputTokens: 2048,
		Messages: []aidto.ChatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: buildPrompt(in)},
		},
	})
	if err != nil {
		return l10n.TranslateOutput{}, err
	}
	return l10n.TranslateOutput{Text: res.Output, ProviderKey: providerKey, Model: model}, nil
}

// resolve 选取供应商与模型：设置里指定优先，否则取第一个启用且带模型的供应商。
func (t *Translator) resolve(ctx context.Context, wantProvider, wantModel string) (string, string, error) {
	providers, err := t.ai.ListProviders(ctx)
	if err != nil {
		return "", "", err
	}
	wantProvider = strings.TrimSpace(wantProvider)
	wantModel = strings.TrimSpace(wantModel)
	for _, p := range providers {
		if p.Status != 1 || !p.HasAPIKey || !aienums.IsSupportedProtocol(p.Protocol) || len(p.Models) == 0 {
			continue
		}
		if wantProvider != "" && p.ProviderKey != wantProvider {
			continue
		}
		if wantModel != "" {
			for _, m := range p.Models {
				if m.ID == wantModel {
					return p.ProviderKey, m.ID, nil
				}
			}
			continue
		}
		return p.ProviderKey, p.Models[0].ID, nil
	}
	if wantProvider != "" || wantModel != "" {
		return "", "", fmt.Errorf("%w: 指定的 %s/%s", ErrNoProvider, wantProvider, wantModel)
	}
	return "", "", ErrNoProvider
}

const systemPrompt = "你是网站内容本地化翻译器。只输出译文本身，不要解释、不要加引号、不要加代码围栏。"

// buildPrompt 把槽位元数据与原文组织成结构化请求。
func buildPrompt(in l10n.TranslateInput) string {
	lines := []string{
		"把下面的内容从站点主语言翻译到目标语言。" + "目标语言代码：" + in.Lang,
		"字段类型：" + string(in.FieldKind) + "（plain 单行 / text 多行纯文本 / html 富文本 / url 链接 / slug 路径片段）",
	}
	if in.MaxRunes > 0 {
		lines = append(lines, fmt.Sprintf("译文最多 %d 个字符。", in.MaxRunes))
	}
	if in.MaxBytes > 0 {
		lines = append(lines, fmt.Sprintf("译文最多 %d 字节。", in.MaxBytes))
	}
	switch in.FieldKind {
	case l10n.KindHTML:
		lines = append(lines, "保留原有 HTML 结构与标签，只翻译可见文本；不要新增脚本、样式或事件属性。")
	case l10n.KindSlug:
		lines = append(lines, "只输出小写字母、数字、连字符与下划线组成的路径片段，不要斜杠。")
	case l10n.KindURL:
		lines = append(lines, "只输出一个合法链接；站内相对路径保持以 / 开头。")
	}
	lines = append(lines, "保留原文中的占位符、变量与大写标识符不变。")
	if in.PreviousSourceText != "" && in.PreviousText != "" {
		lines = append(lines,
			"这个槽位已有旧译文，但原文已更新。请对照旧原文、旧译文与新原文，只调整变化的部分，输出完整的新译文。",
			"旧原文：", in.PreviousSourceText,
			"旧译文：", in.PreviousText,
		)
	}
	lines = append(lines, "原文：", in.SourceText, "只输出译文：")
	return strings.Join(lines, "\n")
}
