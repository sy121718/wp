package publish

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go_wp/pkg/logger"
)

const NotFoundFileName = "404.html"

var siteRootFileNames = map[string]struct{}{
	"sitemap.xml":    {},
	"robots.txt":     {},
	"feed.xml":       {},
	NotFoundFileName: {},
}

func IsSiteRootFile(rel string) bool {
	rel = filepath.ToSlash(strings.TrimSpace(rel))
	if rel == "" || strings.Contains(rel, "/") {
		return false
	}
	_, ok := siteRootFileNames[rel]
	return ok
}

func NotFoundPagePath(activeRoot string) string {
	return filepath.Join(activeRoot, NotFoundFileName)
}

func ReadNotFoundPage(activeRoot string) (body []byte, ok bool) {
	if strings.TrimSpace(activeRoot) == "" {
		return nil, false
	}
	data, err := os.ReadFile(NotFoundPagePath(activeRoot))
	if err != nil || len(data) == 0 {
		return nil, false
	}
	return data, true
}

func RemoveNotFoundPage(activeRoot string) error {
	if strings.TrimSpace(activeRoot) == "" {
		return nil
	}
	if err := os.Remove(NotFoundPagePath(activeRoot)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func SyncNotFoundPage(activeRoot, html string) error {
	if strings.TrimSpace(activeRoot) == "" {
		return nil
	}
	if strings.TrimSpace(html) == "" {
		return RemoveNotFoundPage(activeRoot)
	}
	if _, serr := os.Stat(activeRoot); serr != nil {
		if os.IsNotExist(serr) {
			return nil
		}
		return serr
	}
	target := NotFoundPagePath(activeRoot)
	f, cerr := os.CreateTemp(activeRoot, "404.html.tmp-*")
	if cerr != nil {
		return fmt.Errorf("创建自定义 404 临时文件失败: %w", cerr)
	}
	tmp := f.Name()
	cleanupTmp := func() {
		if rmErr := os.Remove(tmp); rmErr != nil && !os.IsNotExist(rmErr) {
			logger.Scene("publish").With("path", tmp).Warn("清理自定义 404 临时文件失败: " + rmErr.Error())
		}
	}
	if _, werr := f.WriteString(html); werr != nil {
		_ = f.Close()
		cleanupTmp()
		return fmt.Errorf("写入自定义 404 页失败: %w", werr)
	}
	if cerr := f.Chmod(0o644); cerr != nil {
		_ = f.Close()
		cleanupTmp()
		return fmt.Errorf("设置自定义 404 权限失败: %w", cerr)
	}
	if serr := f.Sync(); serr != nil {
		_ = f.Close()
		cleanupTmp()
		return fmt.Errorf("同步自定义 404 临时文件失败: %w", serr)
	}
	if cerr := f.Close(); cerr != nil {
		cleanupTmp()
		return fmt.Errorf("关闭自定义 404 临时文件失败: %w", cerr)
	}
	if rerr := os.Rename(tmp, target); rerr != nil {
		cleanupTmp()
		return fmt.Errorf("落盘自定义 404 页失败: %w", rerr)
	}
	return nil
}
