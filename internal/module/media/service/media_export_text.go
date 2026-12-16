package mediaservice

import mediarender "go_wp/internal/module/media/render"

// mediaReadmeFacts 保留为包内别名，供测试构造事实。
type mediaReadmeFacts = mediarender.ReadmeFacts

func buildVariantReadme(dirName, status, lang string) (string, error) {
	return mediarender.VariantReadme(dirName, status, lang)
}

func originalReadmeText(kind, lang string) (string, error) {
	return mediarender.OriginalReadme(kind, lang)
}

// PackageReadFailedText 渲染 ZIP 中无法读取的文件的替代说明。
func PackageReadFailedText(name, lang string) (string, error) {
	return mediarender.PackageReadFailedText(name, lang)
}

const (
	originalReadmePathInvalid = "pathInvalid"
	originalReadmeMissing     = "missing"
)
