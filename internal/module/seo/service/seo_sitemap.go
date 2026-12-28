package seoservice

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"sort"
	"strings"
	"time"

	projectcontract "go_wp/internal/module/project/contract"
	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	"go_wp/pkg/logger"
)

const (
	sitemapMaxFiles    = 10
	sitemapMaxURLs     = 5000
	sitemapMaxBody     = 10 << 20
	sitemapMaxExpanded = 20 << 20
	sitemapListLimit   = 100
)

type sitemapDocument struct {
	XMLName  xml.Name
	URLs     []sitemapURLNode `xml:"url"`
	Sitemaps []sitemapRefNode `xml:"sitemap"`
}

type sitemapURLNode struct {
	Loc     string `xml:"loc"`
	Lastmod string `xml:"lastmod"`
}

type sitemapRefNode struct {
	Loc string `xml:"loc"`
}

func firstTrimmed(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return strings.TrimSpace(values[0])
}

// siteOptions 页面仅使用当前工程列出的站点。切换工程时旧筛选不再回显。
func (s *Service) siteOptions(ctx context.Context, projectID, siteID string) ([]projectcontract.SiteResp, string, error) {
	if s.sites == nil {
		if siteID != "" {
			return nil, "", seoenums.Err(seoenums.ErrProjectBad)
		}
		return nil, "", nil
	}
	list, err := s.sites.ListSites(ctx, projectID)
	if err != nil {
		return nil, "", err
	}
	selected := ""
	for _, site := range list {
		if site.ProjectID != projectID {
			return nil, "", seoenums.Err(seoenums.ErrProjectBad)
		}
		if site.ID == siteID {
			selected = siteID
		}
	}
	return list, selected, nil
}

// checkSite 在片段直读和同步抓取前复核归属，空值仅供工程级读取。
func (s *Service) checkSite(ctx context.Context, projectID, siteID string) error {
	if siteID == "" {
		return nil
	}
	if !isValidUUID(siteID) || s.sites == nil {
		return seoenums.Err(seoenums.ErrProjectBad)
	}
	site, err := s.sites.GetSite(ctx, projectID, siteID)
	if err != nil {
		return err
	}
	if site == nil || site.ProjectID != projectID || site.ID != siteID {
		return seoenums.Err(seoenums.ErrProjectBad)
	}
	return nil
}

// SitemapPanel 返回最近一次 Sitemap 同步与实际保留的 URL；传入非空 siteID 时按站点过滤。
func (s *Service) SitemapPanel(ctx context.Context, projectID string, siteID ...string) (*seodto.SitemapPanelResp, error) {
	projectID = strings.TrimSpace(projectID)
	if !isValidUUID(projectID) {
		return nil, seoenums.Err(seoenums.ErrProjectBad)
	}
	sid := firstTrimmed(siteID)
	if sid != "" && !isValidUUID(sid) {
		return nil, seoenums.Err(seoenums.ErrCrawlInvalid)
	}
	if err := s.checkSite(ctx, projectID, sid); err != nil {
		return nil, err
	}
	sync, err := s.m.LatestSitemapSync(ctx, projectID, sid)
	if err != nil {
		return nil, err
	}
	// 还没同步过也要带上 projectID：面板里的「立即同步」表单靠它提交，
	// 空串会让首次同步直接吃 400（查询串里的 project 是必填）。
	if sync == nil {
		return &seodto.SitemapPanelResp{ProjectID: projectID, SiteID: sid}, nil
	}
	rows, err := s.m.SitemapURLs(ctx, projectID, sitemapListLimit, sid)
	if err != nil {
		return nil, err
	}
	total, err := s.m.SitemapURLCount(ctx, projectID, sid)
	if err != nil {
		return nil, err
	}
	out := make([]seodto.SitemapURLRow, 0, len(rows))
	for _, row := range rows {
		lastmod := ""
		if row.Lastmod != nil {
			lastmod = row.Lastmod.Format("2006-01-02")
		}
		out = append(out, seodto.SitemapURLRow{URL: row.URL, Lastmod: lastmod})
	}
	return &seodto.SitemapPanelResp{
		ProjectID: projectID, SiteID: sid, HasSync: true, Source: sync.Source, Status: sync.Status, Error: sync.Error,
		ObservedAt: sync.ObservedAt.Format("2006-01-02 15:04"),
		URLCount:   int(total), Shown: len(out), URLs: out,
	}, nil
}

// SyncSitemap 抓取 Sitemap 或 Sitemap 索引并覆盖本工程（或指定站点）URL 列表。
// Sitemap 只表示“被发现”，不写任何收录状态。
func (s *Service) SyncSitemap(ctx context.Context, projectID, rawURL string, siteID ...string) error {
	projectID = strings.TrimSpace(projectID)
	sid := firstTrimmed(siteID)
	root, ok := normalizeHTTPURL(rawURL)
	if !isValidUUID(projectID) || !isValidUUID(sid) || !ok {
		return seoenums.Err(seoenums.ErrCrawlInvalid)
	}
	if err := s.checkSite(ctx, projectID, sid); err != nil {
		return err
	}
	queue := []string{root}
	seenFiles := map[string]bool{root: true}
	urls := make(map[string]seomodel.SitemapURL)
	partial := false
	sawURLSet := false
	files := 0

	for len(queue) > 0 && files < sitemapMaxFiles {
		current := queue[0]
		queue = queue[1:]
		files++
		page, err := s.fetchTarget(ctx, current, sitemapMaxBody)
		if err != nil {
			if files == 1 {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return err
				}
				s.recordSitemapFailure(ctx, projectID, root, "target_blocked", sid)
				return err
			}
			partial = true
			continue
		}
		if page.ErrCode != "" || page.Status < 200 || page.Status >= 300 {
			if files == 1 {
				s.recordSitemapFailure(ctx, projectID, root, "fetch_failed", sid)
				return seoenums.Err(seoenums.ErrSitemapFetch)
			}
			partial = true
			continue
		}
		body, err := decodeSitemapBody(page.Body)
		if err != nil {
			if files == 1 {
				s.recordSitemapFailure(ctx, projectID, root, "decode_failed", sid)
				return seoenums.Err(seoenums.ErrSitemapFetch)
			}
			partial = true
			continue
		}
		doc, err := parseSitemapDocument(body)
		if err != nil {
			if files == 1 {
				s.recordSitemapFailure(ctx, projectID, root, "parse_failed", sid)
				return seoenums.Err(seoenums.ErrSitemapFetch)
			}
			partial = true
			continue
		}
		if len(doc.Sitemaps) > 0 {
			for _, item := range doc.Sitemaps {
				child, ok := resolveSitemapLoc(page.FinalURL, item.Loc)
				if !ok || seenFiles[child] {
					continue
				}
				seenFiles[child] = true
				queue = append(queue, child)
			}
			continue
		}
		sawURLSet = true
		for _, item := range doc.URLs {
			resolved, ok := resolveSitemapLoc(page.FinalURL, item.Loc)
			if !ok {
				continue
			}
			if _, exists := urls[resolved]; exists {
				continue
			}
			if len(urls) >= sitemapMaxURLs {
				partial = true
				break
			}
			urls[resolved] = seomodel.SitemapURL{
				URL: resolved, Lastmod: parseLastmod(item.Lastmod), Source: root,
			}
		}
	}
	if len(queue) > 0 {
		partial = true
	}
	status := "complete"
	if partial {
		status = "partial"
	}
	rows := make([]seomodel.SitemapURL, 0, len(urls))
	keys := make([]string, 0, len(urls))
	for key := range urls {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		rows = append(rows, urls[key])
	}
	if partial && !sawURLSet && len(rows) == 0 {
		s.recordSitemapFailure(ctx, projectID, root, "child_fetch_failed", sid)
		return seoenums.Err(seoenums.ErrSitemapFetch)
	}
	sync := &seomodel.SitemapSync{
		Source: root, ObservedAt: s.now().UTC(), Status: status,
	}
	if sid != "" {
		sync.SiteID = &sid
	}
	return s.m.ReplaceSitemap(ctx, projectID, sync, rows)
}

func (s *Service) recordSitemapFailure(ctx context.Context, projectID, source, reason string, siteID ...string) {
	if s == nil || s.m == nil {
		return
	}
	rec := &seomodel.SitemapSync{
		Source: source, ObservedAt: s.now().UTC(), Status: "failed", Error: reason,
	}
	if sid := firstTrimmed(siteID); sid != "" {
		rec.SiteID = &sid
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.m.AddSitemapSync(cleanupCtx, projectID, rec); err != nil {
		logger.Scene("seo.sitemap").With("project", projectID).With("source", source).With("reason", reason).
			Error(err, "记录 Sitemap 同步失败状态失败")
	}
}

func decodeSitemapBody(body []byte) ([]byte, error) {
	if len(body) < 2 || body[0] != 0x1f || body[1] != 0x8b {
		return body, nil
	}
	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	out, err := io.ReadAll(io.LimitReader(reader, sitemapMaxExpanded+1))
	if err != nil {
		return nil, err
	}
	if len(out) > sitemapMaxExpanded {
		return nil, errors.New("sitemap 解压后过大")
	}
	return out, nil
}

func parseSitemapDocument(body []byte) (*sitemapDocument, error) {
	var doc sitemapDocument
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	switch strings.ToLower(doc.XMLName.Local) {
	case "urlset", "sitemapindex":
		return &doc, nil
	default:
		return nil, errors.New("不是 sitemap")
	}
}

func resolveSitemapLoc(baseURL, raw string) (string, bool) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", false
	}
	target, err := base.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	return normalizeHTTPURL(target.String())
}

func parseLastmod(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05-07:00", "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			date := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC)
			return &date
		}
	}
	return nil
}
