package seo

import (
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const robotsMaxBytes = 500 << 10

// 只接受普通存储路径，避免将通配符、控制字符、转义分隔符等写成匹配规则。
var storageImagePath = regexp.MustCompile(`^/storage/([A-Za-z0-9_-][A-Za-z0-9_.-]*/)*[A-Za-z0-9_-][A-Za-z0-9_.-]*\.(?i:jpg|jpeg|png|gif|webp|avif)$`)

type robotsImages struct {
	base      *url.URL
	paths     map[string]bool
	remaining int
}

func newRobotsImages(baseURL string) *robotsImages {
	base, err := url.Parse(baseURL)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Hostname() == "" || base.User != nil {
		return nil
	}
	return &robotsImages{base: base, paths: make(map[string]bool), remaining: robotsMaxBytes - len(BuildRobots(baseURL, ""))}
}

// 直接消费写入 XML 的图片，沿用分组、分片、去重和单页图片数量上限。
func (r *robotsImages) add(image string) {
	if r == nil || r.remaining < 0 {
		return
	}
	u, err := url.Parse(image)
	if err != nil || u.Scheme != r.base.Scheme || !strings.EqualFold(u.Host, r.base.Host) || u.User != nil || u.RawQuery != "" || u.ForceQuery {
		return
	}
	path := u.EscapedPath()
	if !storageImagePath.MatchString(path) || r.paths[path] {
		return
	}
	r.remaining -= len("Allow: $\n") + len(path)
	if r.remaining >= 0 {
		r.paths[path] = true
	}
}

func (r *robotsImages) rules() string {
	if r == nil {
		return ""
	}
	if r.remaining < 0 {
		// 超限时不按遍历顺序任意放行一部分图片，保留原有目录禁令。
		return "# 图片规则超过 robots.txt 长度预算，已保留存储目录禁令。\n"
	}
	var out strings.Builder
	for _, path := range slices.Sorted(maps.Keys(r.paths)) {
		out.WriteString("Allow: ")
		out.WriteString(path)
		out.WriteString("$\n")
	}
	return out.String()
}
