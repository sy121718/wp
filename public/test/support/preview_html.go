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

func ComparableSiteHTML(t *testing.T, html string) string {
	t.Helper()
	track, err := templates.StaticJS("track.js")
	if err != nil {
		t.Fatal(err)
	}
	html = previewOnlyLines.ReplaceAllString(html, "")
	html = previewOnlyCSSBlock.ReplaceAllString(html, "")
	html = trackingConfigLine.ReplaceAllString(html, "")
	html = strings.Replace(html, track, "", 1)
	html = strings.Replace(html, "<script></script>\n", "", 1)
	return html
}
