package purchasehttp

import (
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
	"strings"
)

const purchaseErrScene = "purchase"

var (
	purchaseSourceBackKeys = []string{"project", "type", "relatedParty", "status", "keyword", "page", "limit"}
	purchaseOrderBackKeys  = []string{"project", "status", "sourceId", "keyword", "page", "limit"}
)

func operatorFromContext(c *web.Ctx) (id string) {
	if name := strings.TrimSpace(mw.GetUsername(c)); name != "" {
		return name
	}
	value, exists := c.Get("user_id")
	if !exists {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case interface{ String() string }:
		return v.String()
	default:
		return ""
	}
}
