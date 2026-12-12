package utils

import (
	"regexp"
	"strings"
)

var (
	reScriptBlock   = regexp.MustCompile(`(?is)<script\b[^>]*>[\s\S]*?</script>`)
	reNoscriptBlock = regexp.MustCompile(`(?is)<noscript\b[^>]*>[\s\S]*?</noscript>`)
)

// StripHTMLRuntimeTags removes runtime <script> and <noscript> blocks from static HTML thumbnails
// rendered inside sandbox="allow-same-origin" preview iframes without script execution permission.
func StripHTMLRuntimeTags(raw string) string {
	if raw == "" {
		return raw
	}
	cleaned := reScriptBlock.ReplaceAllString(raw, "")
	cleaned = reNoscriptBlock.ReplaceAllString(cleaned, "")
	return strings.TrimSpace(cleaned)
}
