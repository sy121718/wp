package support

import (
	"regexp"
	"strings"
	"testing"

	"go_wp/internal/templates"
)

var previewOnlyLines = regexp.MustCompile(`(?m)^[ \t]*(?:<meta name="site-preview-(?:mode|state)"[^\n]*>|\.sky-preview-notice\{[^\n]*\}|<aside class="sky-preview-notice" role="status">[^\n]*</aside>)[ \t]*\n`)

// 预览会额外注入 .sky-render-failed 容错样式（T1），正式产物不应携带。
var previewOnlyCSSBlock = regexp.MustCompile(`(?ms)^[ \t]*\.sky-render-failed[ \t]*\{.*?^[ \t]*\}[ \t]*\n(?:[ \t]*\n)?`)
var trackingConfigLine = regexp.MustCompile(`(?m)window\.__skyTrack=\{[^\n]*\};\n`)

// 预览内联运行时脚本、发布产物外链 runtime-<hash>.js，属于传输形态差异；
// 内容一致性比较前统一剥掉所有 script 块（结构化数据与脚本各自另有断言）。
var comparableScriptBlock = regexp.MustCompile(`(?s)[ \t]*<script\b[^>]*>.*?</script>[ \t]*\n?`)

func ComparableSiteHTML(t *testing.T, html string) string {
	t.Helper()
	track, err := templates.StaticJS("track.js")
	if err != nil {
		t.Fatal(err)
	}
	_ = track
	html = previewOnlyLines.ReplaceAllString(html, "")
	html = previewOnlyCSSBlock.ReplaceAllString(html, "")
	html = trackingConfigLine.ReplaceAllString(html, "")
	html = comparableScriptBlock.ReplaceAllString(html, "")
	html = strings.Replace(html, strings.TrimSpace(track), "", 1)
	return html
}
