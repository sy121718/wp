package publish

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go_wp/pkg/web/pathkit"
)

var reservedPrefixes = []string{
	"/admin",
	"/api",
	"/_fragments",
	"/assets",
	"/objects",
}

func NormalizeURL(raw string) (string, error) {
	p, err := pathkit.NormalizeRoutePath(raw)
	if err != nil {
		return "", err
	}
	for _, rp := range reservedPrefixes {
		if p == rp || strings.HasPrefix(p, rp+"/") {
			return "", fmt.Errorf("路径 %q 为系统保留路径（%s）", p, rp)
		}
	}
	return p, nil
}

func CleanSiteRel(raw string) (rel string, ok bool) {
	if strings.ContainsAny(raw, "#\\\x00") {
		return "", false
	}
	rel = strings.Trim(strings.TrimSpace(raw), "/")
	if rel == "" {
		return "", true
	}
	clean := filepath.ToSlash(filepath.Clean(rel))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || filepath.IsAbs(clean) {
		return "", false
	}
	return clean, true
}

func ResolveActiveEntry(root, rel string) (entry string, ok bool) {
	clean, valid := CleanSiteRel(rel)
	if !valid {
		return "", false
	}

	direct := clean
	if direct == "" {
		direct = "index"
	}
	if hasEntryHTML(root, direct) {
		return direct, true
	}
	base, found := strings.CutSuffix(clean, "/index.html")
	if !found || base == "" || !hasEntryHTML(root, base) {
		return "", false
	}
	return base, true
}

func hasEntryHTML(root, rel string) bool {
	dir, linked, err := ActiveEntryDir(root, rel)
	return err == nil && linked && isRegularFile(filepath.Join(dir, "index.html"))
}

func isRegularFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
