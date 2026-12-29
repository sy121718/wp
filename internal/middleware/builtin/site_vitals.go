package builtin

import (
	"net/http"
	"path/filepath"

	"go_wp/pkg/web"
)

// SetSiteVitalVersion 在访问控制和规范跳转后、条件缓存前调用。只认已固定的公开正文，
// 不重读 active，不为资产、未匹配的站点或受保护的页面生成标记。
func SetSiteVitalVersion(c *web.Ctx, sign func(project, site, path, hash string) string) {
	if sign == nil || (c.Request().Method != http.MethodGet && c.Request().Method != http.MethodHead) {
		return
	}
	v, _ := c.Get(siteTargetKey)
	target, ok := v.(siteTarget)
	if !ok || target.asset || target.blocked || target.dir == "" || target.file == "" ||
		filepath.Base(target.file) != "index.html" || c.Header().Get("Cache-Control") != "" {
		return
	}
	project, site, _, _, ok := SiteScopeFromCtx(c)
	if !ok || project == "" {
		return
	}
	if token := sign(project, site, c.Request().URL.EscapedPath(), filepath.Base(target.dir)); token != "" {
		c.Header().Add("Server-Timing", `gwpub;desc="`+token+`"`)
	}
}
