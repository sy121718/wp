package response

import (
	"net/url"
	"strings"

	"go_wp/pkg/web"
)

const HeaderMessage = "X-Message"

func writeResponse(c *web.Ctx, status int, body Response) {

	if body.Message != "" {
		c.SetHeader(HeaderMessage, encodeHeaderValue(body.Message))
	}
	c.JSON(status, body)
}

func encodeHeaderValue(s string) string {
	escaped := url.PathEscape(s)

	return strings.ReplaceAll(escaped, "+", "%2B")
}
