package analyticsservice

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	analyticsdto "go_wp/internal/module/analytics/dto"
	analyticsmodel "go_wp/internal/module/analytics/model"

	"github.com/google/uuid"
)

const (
	maxPathLen = 512

	maxReferrerLen = 255
)

var langPattern = regexp.MustCompile("^[A-Za-z0-9-]{1,35}$")

func (s *Service) Collect(ctx context.Context, req *analyticsdto.CollectReq) (err error) {
	if req == nil {
		return nil
	}
	var event collectEvent
	switch req.Kind {
	case "":
		if req.ViewID != "" || req.Version != "" || req.Seq != "" || req.LCP != "" || req.INP != "" || req.CLS != "" {
			return nil
		}
		view, ok := s.buildEntity(req)
		if !ok {
			return nil
		}
		event.view = view
	case "vitals":
		event.vital = s.buildVital(req)
		if event.vital == nil {
			return nil
		}
	default:
		return nil
	}
	if s.isActiveProject(ctx, event.projectID()) {
		s.enqueueEvent(event)
	}
	return nil
}

func (s *Service) buildEntity(req *analyticsdto.CollectReq) (e *analyticsmodel.PageViewEntity, ok bool) {
	projectID := strings.TrimSpace(req.ProjectID)
	if _, perr := uuid.Parse(projectID); perr != nil {

		return nil, false
	}
	path := sanitizeTrackPath(req.Path)
	if path == "" {
		return nil, false
	}
	lang := strings.TrimSpace(req.Lang)
	if !langPattern.MatchString(lang) {
		lang = ""
	}
	// 同一浏览器访问不同工程时，不产生可串联的访客标识。
	anon := func(raw string) string {
		if strings.TrimSpace(raw) == "" {
			return ""
		}
		return s.hashAnon(projectID + ":" + raw)
	}
	var siteID *string
	if rawSite := strings.TrimSpace(req.SiteID); rawSite != "" {
		if _, serr := uuid.Parse(rawSite); serr == nil {
			siteID = &rawSite
		}
	}
	return &analyticsmodel.PageViewEntity{
		ProjectID:    projectID,
		SiteID:       siteID,
		Path:         path,
		Lang:         lang,
		SessionID:    anon(req.Session),
		VisitorHash:  anon(req.Visitor),
		ReferrerHost: normalizeReferrer(req.Referrer),
		UAClass:      uaClass(req.UserAgent),
		IPHash:       s.hashAnon(req.IP),
		ViewedAt:     s.now(),
	}, true
}

// cleanUTF8MaxBytes 过滤 NUL 字节与非法 UTF-8 序列，并按完整 rune 边界截断到不超过 maxBytes 字节。
// PostgreSQL text 列会拒绝 0x00 与损坏的多字节序列，单条脏数据即可毒化整批插入。
func cleanUTF8MaxBytes(s string, maxBytes int) string {
	if s == "" || maxBytes <= 0 {
		return ""
	}
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	if len(s) <= maxBytes {
		return s
	}
	n := maxBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func sanitizeTrackPath(raw string) string {
	path := strings.TrimSpace(raw)
	if path == "" {
		return ""
	}
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	path = cleanUTF8MaxBytes(path, maxPathLen)
	if !strings.HasPrefix(path, "/") {
		return ""
	}
	return path
}

func normalizeReferrer(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	host := raw
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		host = u.Host
	}

	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	host = strings.ToLower(host)
	return cleanUTF8MaxBytes(host, maxReferrerLen)
}

var botMarkers = []string{
	"bot", "spider", "crawler", "crawl", "slurp", "curl/", "wget", "python-requests",
	"go-http-client", "headlesschrome", "phantomjs", "monitor", "uptimerobot", "pingdom",
	"facebookexternalhit", "semrush", "ahrefs", "bytespider", "petalbot",
}

func uaClass(ua string) string {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return ""
	}
	lower := strings.ToLower(ua)
	for _, marker := range botMarkers {
		if strings.Contains(lower, marker) {
			return "bot"
		}
	}
	if strings.Contains(lower, "ipad") || strings.Contains(lower, "tablet") ||
		strings.Contains(lower, "playbook") || strings.Contains(lower, "silk") {
		return "tablet"
	}
	if strings.Contains(lower, "mobi") || strings.Contains(lower, "android") ||
		strings.Contains(lower, "iphone") || strings.Contains(lower, "ipod") ||
		strings.Contains(lower, "windows phone") {
		return "mobile"
	}
	return "desktop"
}
