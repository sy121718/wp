package contentservice

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	contentmodel "go_wp/internal/module/content/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
)

// ArticleSlugSlot 是文章本地化 slug 的槽位路径（虚拟槽位，不进渲染文档）。
const ArticleSlugSlot = "slug"

// articleSlotSpecs 是文章内容的本地化槽位表：路径即 contents.data 的 JSON 字段名。
//
// contents.data 是 jsonb，没有 Go 结构可以反射，所以文章槽位在这里显式声明；
// 组件自身的槽位仍由 l10n tag 反射派生，两条来源不重叠。
// seo 槽位与动态绑定 BindL10n 的映射同源（seoTitle → seo/title）。
var articleSlotSpecs = []struct {
	Path string
	Key  string
	Kind l10n.FieldKind
}{
	{Path: "title", Key: "title", Kind: l10n.KindPlain},
	{Path: "excerpt", Key: "excerpt", Kind: l10n.KindText},
	{Path: "body", Key: "body", Kind: l10n.KindHTML},
	{Path: "seo/title", Key: "seoTitle", Kind: l10n.KindPlain},
	{Path: "seo/description", Key: "seoDescription", Kind: l10n.KindText},
}

// articleL10nProvider 把文章内容实体接进统一翻译中心：归属校验读 contents，
// 主语言槽位只取文章自己的 data 字段。
type articleL10nProvider struct {
	m *contentmodel.Model
}

// NewArticleL10nProvider 构造文章本地化 Provider；组合根显式注册，不做进程级单例。
func NewArticleL10nProvider(m *contentmodel.Model) l10n.Provider {
	return &articleL10nProvider{m: m}
}

// L10nProvider 交本模块的本地化 Provider，供组合根注册。
func (s *Service) L10nProvider() l10n.Provider {
	return NewArticleL10nProvider(s.m)
}

func (p *articleL10nProvider) EntityType() string { return l10n.EntityArticle }

func (p *articleL10nProvider) VerifyOwner(ctx context.Context, tx *gorm.DB, projectID, entityID string) error {
	if _, err := p.m.GetTx(ctx, tx, projectID, entityID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return l10n.ErrNotFound
		}
		return err
	}
	return nil
}

func (p *articleL10nProvider) Slots(ctx context.Context, tx *gorm.DB, projectID, entityID string) ([]l10n.SourceSlot, error) {
	e, err := p.m.GetTx(ctx, tx, projectID, entityID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, l10n.ErrNotFound
		}
		return nil, err
	}
	data := map[string]any{}
	if len(e.Data) > 0 {
		if uerr := json.Unmarshal(e.Data, &data); uerr != nil {
			return nil, uerr
		}
	}
	out := make([]l10n.SourceSlot, 0, len(articleSlotSpecs)+2)
	if strings.TrimSpace(e.Slug) != "" {
		out = append(out, l10n.SourceSlot{Path: ArticleSlugSlot, Text: e.Slug, Kind: l10n.KindSlug})
	}
	for _, spec := range articleSlotSpecs {
		text, ok := data[spec.Key].(string)
		if !ok || strings.TrimSpace(text) == "" {
			continue
		}
		out = append(out, l10n.SourceSlot{Path: spec.Path, Text: text, Kind: spec.Kind})
	}
	if og, ok := data["ogImage"].(string); ok && strings.TrimSpace(og) != "" {
		out = append(out, l10n.SourceSlot{Path: "seo/ogImage", Text: og, Kind: l10n.KindMedia})
	}
	return out, nil
}

// SlugSlotPath 声明文章 slug 槽位路径，供 URLResolver 组装本地化路径。
func (p *articleL10nProvider) SlugSlotPath() string { return ArticleSlugSlot }
