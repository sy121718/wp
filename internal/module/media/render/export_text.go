// Package mediarender 承接媒体导出 ZIP 内的 README 文本渲染：service 只交事实，模板输出归口在这里。
package mediarender

import (
	"strings"

	mediaenums "go_wp/internal/module/media/enums"
	mediamodel "go_wp/internal/module/media/model"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
)

// ReadmeFacts 是 ZIP 说明文件的渲染输入。
type ReadmeFacts struct {
	Kind, Dir, VariantType, StatusKey, StatusFallback, Name string
}

// Renderer 实现媒体导出文本渲染端口，供组合根注入 service。
type Renderer struct{}

func variantStatusFact(status string) (key, fallback string) {
	switch status {
	case mediamodel.VariantStatusPending:
		return "medVarPending", "排队中（pending）"
	case mediamodel.VariantStatusProcessing:
		return "medVarProc", "生成中（processing）"
	case mediamodel.VariantStatusFailed:
		return "medVarFailed", "生成失败（failed）"
	default:
		return mediaenums.VariantStatusMissing, "无变体记录（missing）"
	}
}

func renderReadme(lang string, facts ReadmeFacts) (string, error) {
	if strings.TrimSpace(lang) == "" {
		lang = i18n.GetDefaultLang()
	}
	return templates.RenderFragmentForLang("media_export_readme", lang, facts)
}

// VariantReadme 生成不可用变体目录中的 README.txt。
func (Renderer) VariantReadme(dirName, status, lang string) (string, error) {
	key, fallback := variantStatusFact(status)
	dirType := dirName
	switch dirName {
	case "thumb":
		dirType = mediamodel.VariantTypeThumb
	case "small":
		dirType = mediamodel.VariantTypeSmall
	case "medium":
		dirType = mediamodel.VariantTypeMedium
	case "full":
		dirType = mediamodel.VariantTypeFull
	case "webp":
		dirType = mediamodel.VariantTypeWebp
	default:
		dirType = ""
	}
	return renderReadme(lang, ReadmeFacts{
		Kind: "variant", Dir: dirName, VariantType: dirType,
		StatusKey: key, StatusFallback: fallback,
	})
}

// OriginalReadme 生成原图不可用时的说明文本。
func (Renderer) OriginalReadme(kind, lang string) (string, error) {
	return renderReadme(lang, ReadmeFacts{Kind: kind})
}

// PackageReadFailedText 渲染 ZIP 中无法读取的文件的替代说明。
func (Renderer) PackageReadFailedText(name, lang string) (string, error) {
	return renderReadme(lang, ReadmeFacts{Kind: "readFailed", Name: name})
}
