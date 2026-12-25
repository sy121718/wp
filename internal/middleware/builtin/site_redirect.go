package builtin

import (
	publish "go_wp/pkg/publish"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"go_wp/pkg/seo"
	"go_wp/pkg/web"
	"go_wp/pkg/web/safepath"
)

func SiteFaceRel(prefix, fullPath string) (rel string, ok bool) {
	if prefix == "" {
		return strings.TrimPrefix(fullPath, "/"), true
	}
	if fullPath == prefix {
		return "", true
	}
	if !strings.HasPrefix(fullPath, prefix+"/") {
		return "", false
	}
	return strings.TrimPrefix(fullPath, prefix), true
}

func SiteRedirectMiddleware(prefix string) web.Middleware {
	guards := newGuardMetaCache(guardMetaCacheCapacity, publish.ReadGuardMeta)
	return func(c *web.Ctx) {
		markNoStoreIfGuarded := func(dir string) {
			if dir == "" || c.Writer().Header().Get("Cache-Control") != "" {
				return
			}
			if g, gerr := guards.read(dir); gerr != nil || g != nil {
				c.SetHeader("Cache-Control", "private, no-store")
			}
		}
		if target, ok := indexAliasRedirectOf(prefix, c.Request().URL.Path); ok {
			markNoStoreIfGuarded(requestTarget(c, prefix).dir)
			c.Redirect(http.StatusMovedPermanently, target)
			c.Abort()
			return
		}
		rt := requestTarget(c, prefix)
		target, code, ok := redirectTargetOf(rt)
		if !ok {
			c.Next()
			return
		}
		markNoStoreIfGuarded(rt.dir)
		c.Redirect(code, target)
		c.Abort()
	}
}

func indexAliasRedirectOf(prefix, fullPath string) (target string, ok bool) {
	if strings.ContainsRune(fullPath, '\\') {
		return "", false
	}
	rel, ok := SiteFaceRel(prefix, fullPath)
	if !ok {
		return "", false
	}
	rel = strings.TrimSuffix(rel, "/")
	if rel == "" {
		return "", false
	}
	sitePath := rel
	if !strings.HasPrefix(sitePath, "/") {
		sitePath = "/" + sitePath
	}
	if strings.HasPrefix(sitePath, "//") {
		return "", false
	}
	if !seo.IsPublicIndexAlias(sitePath) {
		return "", false
	}
	canon := seo.CanonicalPublicPath(sitePath)
	if !safepath.IsSameOriginPath(canon) {
		return "", false
	}
	if prefix != "" {
		return strings.TrimSuffix(prefix, "/") + canon, true
	}
	return canon, true
}

func redirectTargetOf(targetFile siteTarget) (target string, code int, ok bool) {
	if !targetFile.index || targetFile.dir == "" {
		return "", 0, false
	}
	dir := targetFile.dir
	data, err := os.ReadFile(filepath.Join(dir, "redirect.json"))
	if err != nil {
		return "", 0, false
	}
	directive, perr := publish.ParseRedirectEntry(data)
	if perr != nil || directive == nil {
		return "", 0, false
	}
	target, nerr := publish.NormalizeRedirectTarget(directive.TargetPath)
	if nerr != nil {
		return "", 0, false
	}
	code = directive.StatusCode
	if code != http.StatusMovedPermanently && code != http.StatusFound {
		return "", 0, false
	}
	return target, code, true
}
