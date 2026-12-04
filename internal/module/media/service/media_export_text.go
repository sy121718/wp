package mediaservice

import (
	"strings"

	mediaenums "go_wp/internal/module/media/enums"
	mediamodel "go_wp/internal/module/media/model"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
)

// mediaReadmeFacts 是 ZIP 说明文件的渲染输入。
type mediaReadmeFacts struct {
	Kind, Dir, VariantType, StatusKey, StatusFallback, Name string
}

func variantStatusFact(status string) (key, fallback string) {
	switch status {
	case mediamodel.VariantStatusPending:
		return "admin.media.variantStatus.pending", "排队中（pending）"
	case mediamodel.VariantStatusProcessing:
		return "admin.media.variantStatus.processing", "生成中（processing）"
	case mediamodel.VariantStatusFailed:
		return "admin.media.variantStatus.failed", "生成失败（failed）"
	default:
		return mediaenums.VariantStatusMissing, "无变体记录（missing）"
	}
}

func renderMediaReadme(lang string, facts mediaReadmeFacts) (string, error) {
	if strings.TrimSpace(lang) == "" {
		lang = i18n.GetDefaultLang()
	}
	return templates.RenderFragmentForLang("media_export_readme", lang, facts)
}

// buildVariantReadme 生成不可用变体目录中的 README.txt。
func buildVariantReadme(dirName, status, lang string) (string, error) {
	key, fallback := variantStatusFact(status)
	return renderMediaReadme(lang, mediaReadmeFacts{
		Kind: "variant", Dir: dirName, VariantType: zipDirVariantType(dirName),
		StatusKey: key, StatusFallback: fallback,
	})
}

func originalReadmeText(kind, lang string) (string, error) {
	return renderMediaReadme(lang, mediaReadmeFacts{Kind: kind})
}

// PackageReadFailedText 渲染 ZIP 中无法读取的文件的替代说明。
func PackageReadFailedText(name, lang string) (string, error) {
	return renderMediaReadme(lang, mediaReadmeFacts{Kind: "readFailed", Name: name})
}

const (
	originalReadmePathInvalid = "pathInvalid"
	originalReadmeMissing     = "missing"
)
