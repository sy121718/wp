package pubservice

import (
	"cmp"
	"context"
	"fmt"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"gorm.io/gorm"

	projectcontract "go_wp/internal/module/project/contract"
	pubdto "go_wp/internal/module/publication/dto"
	"go_wp/pkg/enums"

	"go_wp/internal/builder/publish"
	pubenums "go_wp/internal/module/publication/enums"
	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/seo"
	"go_wp/pkg/web/sitehttps"
)

func siteIDFromActiveRoot(activeRoot string) string {
	cleaned := filepath.Clean(strings.TrimSpace(activeRoot))
	if cleaned == "" || cleaned == "." {
		return ""
	}
	if filepath.Base(filepath.Dir(cleaned)) != "spaces" {
		return ""
	}
	id := filepath.Base(cleaned)
	if id == "" || id == "." || id == ".." || id == string(filepath.Separator) {
		return ""
	}
	return id
}

func (s *Service) activeRoutesForDir(ctx context.Context, projectID, dir string) ([]pubmodel.RouteEntity, error) {
	if siteID := siteIDFromActiveRoot(dir); siteID != "" {
		return s.model.ListActiveRoutesBySite(ctx, projectID, siteID)
	}
	return s.model.ListActiveRoutes(ctx, projectID)
}

func (s *Service) refreshFeed(ctx context.Context, projectID, baseURL, dir string, langs []string, defaultLang, siteLangMode string) (err error) {
	if projectID == "" || dir == "" {
		return nil
	}
	if !seo.FeedEnabled() {
		return publish.WithRootWrite(dir, func() error { return seo.RemoveFeed(dir) })
	}
	routes, err := s.activeRoutesForDir(ctx, projectID, dir)
	if err != nil {
		return err
	}
	return s.refreshFeedWithRoutes(ctx, projectID, baseURL, dir, langs, defaultLang, siteLangMode, routes)
}

// refreshFeedWithRoutes 复用已读路由表，避免重复 ListActiveRoutes；
// 能通过页面类型判断文章时只解析文章产物，并在达到 FeedLimit 时立即停止。
func (s *Service) refreshFeedWithRoutes(ctx context.Context, projectID, baseURL, dir string,
	langs []string, defaultLang, siteLangMode string, routes []pubmodel.RouteEntity) error {
	if projectID == "" || dir == "" {
		return nil
	}
	return publish.WithRootWrite(dir, func() error {
		return s.writeFeedWithRoutesLocked(ctx, projectID, baseURL, dir, langs, defaultLang, siteLangMode, routes)
	})
}

func (s *Service) writeFeedWithRoutesLocked(ctx context.Context, projectID, baseURL, dir string,
	langs []string, defaultLang, siteLangMode string, routes []pubmodel.RouteEntity) error {
	if projectID == "" || dir == "" {
		return nil
	}
	if !seo.FeedEnabled() {
		return seo.RemoveFeed(dir)
	}
	var kinds map[string]string
	if s.pageKinds != nil {
		paths := make([]string, 0, len(routes))
		for _, rt := range routes {
			if rt.PresentationID == nil || strings.TrimSpace(*rt.PresentationID) == "" {
				paths = append(paths, rt.Path)
			}
		}
		if len(paths) > 0 {
			if resolved, err := s.pageKinds.KindsOfPaths(ctx, projectID, paths); err == nil {
				kinds = resolved
			}
		}
	}
	items := feedItemsWithKinds(dir, baseURL, routes, langs, defaultLang, siteLangMode, kinds)
	channel := feedChannel(dir, baseURL, routes, langs, defaultLang, siteLangMode)
	return seo.WriteFeed(dir, channel, items, seo.FeedLimit())
}

func siteLangRule(langs []string, defaultLang, siteLangMode string) (rule publish.LangURLRule, ok bool) {
	if !i18n.SiteLangURLsSeparated(i18n.SiteLangURLMode(siteLangMode)) || len(langs) < 2 {
		return publish.LangURLRule{}, false
	}

	return pipeline.LangURLRuleOf(i18n.SiteLangURLMode(siteLangMode), defaultLang), true
}

func feedItems(dir, baseURL string, routes []pubmodel.RouteEntity, langs []string, defaultLang, siteLangMode string) []seo.FeedItem {
	return feedItemsWithKinds(dir, baseURL, routes, langs, defaultLang, siteLangMode, nil)
}

func feedItemsWithKinds(dir, baseURL string, routes []pubmodel.RouteEntity, langs []string, defaultLang, siteLangMode string, kinds map[string]string) []seo.FeedItem {
	rule, separate := siteLangRule(langs, defaultLang, siteLangMode)

	separate = separate && strings.TrimSpace(defaultLang) != ""

	cands := make([]pubmodel.RouteEntity, 0, len(routes))
	for _, rt := range routes {
		if rt.PresentationID == nil || strings.TrimSpace(*rt.PresentationID) == "" {
			if len(kinds) == 0 || !strings.EqualFold(strings.TrimSpace(kinds[rt.Path]), "article") {
				continue
			}
		}
		if separate {
			lang, _, ok := rule.Locate(rt.Path, langs)
			if !ok || !strings.EqualFold(lang, defaultLang) {
				continue
			}
		}
		cands = append(cands, rt)
	}
	slices.SortStableFunc(cands, func(a, b pubmodel.RouteEntity) int {
		if c := b.UpdatedAt.Compare(a.UpdatedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.Path, b.Path)
	})

	limit := seo.FeedLimit()
	if limit <= 0 {
		limit = len(cands)
	}
	items := make([]seo.FeedItem, 0, min(len(cands), limit))
	for _, rt := range cands {
		if len(items) >= limit {
			break
		}
		file, ok := activeHTMLFile(dir, rt.Path)
		if !ok {
			continue
		}
		doc, ok := readFeedDoc(file)
		if !ok || !doc.isArticle() {
			continue
		}
		items = append(items, seo.FeedItem{
			Title:       doc.Title,
			Link:        seo.JoinURL(baseURL, rt.Path),
			Description: doc.Description,
			PubDate:     rt.UpdatedAt,
		})
	}
	return items
}

func feedChannel(dir, baseURL string, routes []pubmodel.RouteEntity, langs []string, defaultLang, siteLangMode string) seo.FeedChannel {
	ch := seo.FeedChannel{
		Link:     seo.JoinURL(baseURL, "/"),
		Language: strings.TrimSpace(defaultLang),
	}
	for _, p := range homeCandidatePaths(langs, defaultLang, siteLangMode) {
		if ch.Title != "" && ch.Description != "" {
			break
		}
		file, ok := activeHTMLFile(dir, p)
		if !ok {
			continue
		}
		doc, ok := readFeedDoc(file)
		if !ok {
			continue
		}
		if ch.Title == "" {
			ch.Title = doc.Title
		}
		if ch.Description == "" {
			ch.Description = doc.Description
		}
	}
	if ch.Title == "" {
		ch.Title = feedHost(baseURL)
	}
	return ch
}

func homeCandidatePaths(langs []string, defaultLang, siteLangMode string) []string {
	out := make([]string, 0, 3)
	if rule, ok := siteLangRule(langs, defaultLang, siteLangMode); ok && strings.TrimSpace(defaultLang) != "" {
		if p, err := rule.Path(defaultLang, "/"); err == nil {
			out = append(out, p)
		}
	}
	out = append(out, "/index", "/")

	seen := make(map[string]bool, len(out))
	uniq := make([]string, 0, len(out))
	for _, p := range out {
		if seen[p] {
			continue
		}
		seen[p] = true
		uniq = append(uniq, p)
	}
	return uniq
}

func feedHost(baseURL string) string {
	raw := strings.TrimSpace(baseURL)
	if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return strings.TrimRight(raw, "/")
}

type feedDoc struct {
	Title string

	Description string

	Canonical string

	Types []string
}

var feedArticleTypes = map[string]bool{
	"article": true, "newsarticle": true, "blogposting": true, "techarticle": true,
	"socialmediaposting": true, "report": true, "scholarlyarticle": true,
}

func (d feedDoc) isArticle() bool {
	for _, t := range d.Types {
		name := strings.ToLower(strings.TrimSpace(t))
		name = strings.TrimPrefix(name, "https://schema.org/")
		name = strings.TrimPrefix(name, "http://schema.org/")
		if feedArticleTypes[name] || strings.HasSuffix(name, "article") {
			return true
		}
	}
	return false
}

func parseFeedDoc(r io.Reader) (doc feedDoc, err error) {
	z := html.NewTokenizer(r)
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		tok := z.Token()
		switch tok.Data {
		case "title":

			if doc.Title == "" && z.Next() == html.TextToken {
				doc.Title = strings.TrimSpace(z.Token().Data)
			}
		case "meta":
			if strings.EqualFold(attr(tok, "name"), "description") && doc.Description == "" {
				doc.Description = strings.TrimSpace(attr(tok, "content"))
			}
		case "link":
			if strings.EqualFold(attr(tok, "rel"), "canonical") && doc.Canonical == "" {
				doc.Canonical = strings.TrimSpace(attr(tok, "href"))
			}
		case "script":
			if !strings.EqualFold(strings.TrimSpace(attr(tok, "type")), "application/ld+json") {
				continue
			}
			if z.Next() != html.TextToken {
				continue
			}
			doc.Types = append(doc.Types, jsonLDTypes(z.Token().Data)...)
		}
	}
	return doc, nil
}

func jsonLDTypes(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var root any
	if err := json.Unmarshal([]byte(raw), &root); err != nil {
		return nil
	}
	var out []string
	collectLDTypes(root, &out)
	return out
}

func collectLDTypes(node any, out *[]string) {
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			collectLDTypes(item, out)
		}
	case map[string]any:
		if t, ok := v["@type"]; ok {
			collectLDTypes(t, out)
		}
		if g, ok := v["@graph"]; ok {
			collectLDTypes(g, out)
		}
	case string:
		if s := strings.TrimSpace(v); s != "" {
			*out = append(*out, s)
		}
	}
}

func readFeedDoc(file string) (doc feedDoc, ok bool) {
	f, err := os.Open(file)
	if err != nil {
		return feedDoc{}, false
	}
	defer f.Close()
	parsed, perr := parseFeedDoc(f)
	if perr != nil {
		return feedDoc{}, false
	}
	return parsed, true
}

func activeHTMLFile(dir, path string) (string, bool) {
	rel := strings.Trim(strings.TrimSpace(path), "/")

	if rel == "" {
		rel = "index"
	}
	cands := []string{
		filepath.Join(dir, filepath.FromSlash(rel), "index.html"),
		filepath.Join(dir, filepath.FromSlash(rel)),
	}
	for _, cand := range cands {
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return cand, true
		}
	}
	return "", false
}

func (s *Service) RefreshSiteFiles(ctx context.Context, projectID, baseURL, dir string, langs []string, defaultLang, siteLangMode, sitemapMode, notFoundHTML string) (err error) {
	if projectID == "" || dir == "" {
		return nil
	}

	routes, err := s.activeRoutesForDir(ctx, projectID, dir)
	if err != nil {
		return err
	}
	entries := sitemapEntriesWithRoutes(baseURL, routes, langs, defaultLang, siteLangMode)
	if err := publish.WithRootWrite(dir, func() error {
		entries, err := sitemapEntriesFromActiveHTML(dir, baseURL, entries)
		if err != nil {
			return err
		}
		writeMap := func() error { return seo.WriteSiteFiles(dir, baseURL, entries) }
		if sitemapMode == sitemapModeSplit {
			groups, gerr := s.groupSitemapEntries(ctx, projectID, baseURL, routes, entries)
			if gerr != nil {
				logger.Scene("publication").With("project", projectID).
					Error(gerr, "sitemap 分组失败，回退默认 sitemap")
			} else {
				writeMap = func() error { return seo.WriteSiteFilesGrouped(dir, baseURL, groups) }
			}
		}
		if err := publish.SyncNotFoundPage(dir, notFoundHTML); err != nil {
			return err
		}
		if err := writeMap(); err != nil {
			return err
		}
		if ferr := s.writeFeedWithRoutesLocked(ctx, projectID, baseURL, dir, langs, defaultLang, siteLangMode, routes); ferr != nil {
			logger.Scene("publication").With("dir", dir).Error(ferr, "feed.xml 刷新失败")
			return ferr
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

const (
	AuditLevelError   = "error"
	AuditLevelWarning = "warning"
	AuditLevelInfo    = "info"
)

const (
	AuditTitleMissing       = "title_missing"
	AuditTitleDuplicate     = "title_duplicate"
	AuditDescriptionMissing = "description_missing"
	AuditCanonicalMissing   = "canonical_missing"
	AuditImageAltMissing    = "image_alt_missing"
	AuditInternalLinkBroken = "internal_link_broken"
	AuditHreflangIncomplete = "hreflang_incomplete"
)

type AuditDocument struct {
	Path        string
	Title       string
	Description string
	Canonical   string
	ImageSrcs   []string
	Links       []string
	Hreflangs   []string
}

func ParseAuditDocument(path string, r io.Reader) (doc AuditDocument, err error) {
	doc.Path = path
	z := html.NewTokenizer(r)
	collectAlt := false
	var imgSrc string
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			if err := z.Err(); err != io.EOF {
				return AuditDocument{}, err
			}
			break
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		tok := z.Token()
		switch tok.Data {
		case "title":
			if z.Next() == html.TextToken {
				doc.Title = strings.TrimSpace(z.Token().Data)
			}
		case "meta":
			name := attr(tok, "name")
			if strings.EqualFold(name, "description") {
				doc.Description = strings.TrimSpace(attr(tok, "content"))
			}
		case "link":
			rel := strings.ToLower(attr(tok, "rel"))
			switch {
			case rel == "canonical":
				doc.Canonical = strings.TrimSpace(attr(tok, "href"))
			case rel == "alternate":
				if h := strings.TrimSpace(attr(tok, "hreflang")); h != "" {
					doc.Hreflangs = append(doc.Hreflangs, h)
				}
			}
		case "img":
			imgSrc = strings.TrimSpace(attr(tok, "src"))
			if strings.TrimSpace(attr(tok, "alt")) == "" && imgSrc != "" {
				doc.ImageSrcs = append(doc.ImageSrcs, imgSrc)
			}
			collectAlt = false
		case "a":
			if href := strings.TrimSpace(attr(tok, "href")); isInternalLink(href) {
				doc.Links = append(doc.Links, href)
			}
		}
		_ = collectAlt
	}
	return doc, nil
}

func attr(tok html.Token, key string) string {
	for _, a := range tok.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func isInternalLink(href string) bool {
	if href == "" || !strings.HasPrefix(href, "/") || strings.HasPrefix(href, "//") {
		return false
	}
	return true
}

func AuditSite(docs []AuditDocument, activePaths map[string]bool) (issues []AuditIssue) {
	byTitle := map[string][]string{}
	for _, d := range docs {
		if d.Title == "" {
			issues = append(issues, AuditIssue{Path: d.Path, Item: AuditTitleMissing, Level: AuditLevelError})
		} else {
			byTitle[d.Title] = append(byTitle[d.Title], d.Path)
		}
		if d.Description == "" {
			issues = append(issues, AuditIssue{Path: d.Path, Item: AuditDescriptionMissing, Level: AuditLevelWarning})
		}
		if d.Canonical == "" {
			issues = append(issues, AuditIssue{Path: d.Path, Item: AuditCanonicalMissing, Level: AuditLevelWarning})
		}
		for _, src := range d.ImageSrcs {
			issues = append(issues, AuditIssue{Path: d.Path, Item: AuditImageAltMissing, Level: AuditLevelWarning,
				Params: AuditIssueParams{Src: src}})
		}
		for _, href := range d.Links {
			if !linkExists(href, activePaths) {
				issues = append(issues, AuditIssue{Path: d.Path, Item: AuditInternalLinkBroken, Level: AuditLevelError,
					Params: AuditIssueParams{Href: href}})
			}
		}

		if len(d.Hreflangs) == 1 {
			issues = append(issues, AuditIssue{Path: d.Path, Item: AuditHreflangIncomplete, Level: AuditLevelWarning})
		}
	}

	titles := make([]string, 0, len(byTitle))
	for title := range byTitle {
		titles = append(titles, title)
	}
	slices.Sort(titles)
	for _, title := range titles {
		pages := byTitle[title]
		if len(pages) < 2 {
			continue
		}
		slices.Sort(pages)

		issues = append(issues, AuditIssue{Item: AuditTitleDuplicate, Level: AuditLevelWarning,
			Params: AuditIssueParams{Title: title, Paths: append([]string(nil), pages...)}})
	}
	return issues
}

func linkExists(href string, activePaths map[string]bool) bool {
	if len(activePaths) == 0 {
		return true
	}
	p := href
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if p == "" || p == "/" {
		p = "/"
	}
	for _, cand := range []string{p, strings.TrimSuffix(p, "/"), p + "/"} {
		if cand != "" && activePaths[cand] {
			return true
		}
	}
	return false
}

func CollectActiveDocuments(dir string, activePaths []string) (docs []AuditDocument, err error) {
	for _, access := range activePaths {
		path, err := normalizePath(access)
		if err != nil || path != access || strings.TrimSpace(dir) == "" {
			return nil, fmt.Errorf("非法激活路径 %q", access)
		}
		file, ok := activeHTMLFile(dir, access)
		if !ok {
			return nil, fmt.Errorf("激活页面缺少 HTML 产物 %q", access)
		}
		f, err := os.Open(file)
		if err != nil {
			return nil, err
		}
		doc, parseErr := ParseAuditDocument(access, f)
		closeErr := f.Close()
		if parseErr != nil {
			return nil, parseErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		docs = append(docs, doc)
	}
	return docs, nil
}

// SEOAuditService 只审计所选站点自身的激活路由及对应发布空间。
type SEOAuditService struct {
	model     *pubmodel.Model
	sites     projectcontract.SiteReader
	langModes projectcontract.SiteLangModeReader
}

func NewSEOAuditService(db *gorm.DB, sites projectcontract.SiteReader, langModes projectcontract.SiteLangModeReader) *SEOAuditService {
	return &SEOAuditService{model: pubmodel.NewPublicationModel(db), sites: sites, langModes: langModes}
}

func (s *SEOAuditService) RunSEOAudit(ctx context.Context, req *pubdto.SeoAuditReq) (AuditResult, error) {
	if req == nil || req.Project == "" || req.SiteID == "" {
		return AuditResult{}, pubenums.Err(pubenums.ErrInvalidParam)
	}
	if s.langModes == nil {
		return AuditResult{}, fmt.Errorf("缺少工程语言 URL 读口")
	}
	site, err := s.sites.GetSite(ctx, req.Project, req.SiteID)
	if err != nil {
		return AuditResult{}, err
	}
	if site == nil || site.ProjectID != req.Project || site.ID != req.SiteID {
		return AuditResult{}, enums.Err(enums.ErrNotFound)
	}
	dir, err := publish.SpaceRoot(publish.ActiveRoot(), site.ID)
	if err != nil {
		return AuditResult{}, err
	}
	routes, err := s.model.ListAuditRoutes(ctx, site.ProjectID, site.ID)
	if err != nil {
		return AuditResult{}, err
	}
	origin := strings.TrimSpace(site.PrimaryDomain)
	if origin != "" && !strings.Contains(origin, "://") {
		if sitehttps.Enabled() {
			origin = "https://" + origin
		} else {
			origin = "http://" + origin
		}
	}
	rawMode, err := s.langModes.SiteLangURLMode(ctx, site.ProjectID)
	if err != nil {
		return AuditResult{}, err
	}
	mode := i18n.DefaultSiteLangURLMode()
	if strings.TrimSpace(rawMode) != "" {
		mode, err = i18n.ParseSiteLangURLMode(rawMode)
		if err != nil {
			return AuditResult{}, err
		}
	}
	rule := pipeline.LangURLRuleOf(mode, site.DefaultLang)
	homes := map[string]bool{"/": true, "/index": true}
	for _, route := range routes {
		if _, logical, ok := rule.Locate(route.Path, site.EnabledLangs); ok && logical == "/" {
			homes[route.Path] = true
		}
	}
	var result AuditResult
	// 先取业务路由快照，再只在发布根锁内读文件；不反向获取业务锁。
	err = publish.WithRootWrite(dir, func() error {
		var auditErr error
		result, auditErr = collectPublishedAudit(ctx, dir, origin, routes, req.MaxPages, homes)
		return auditErr
	})
	if err != nil {
		return AuditResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return AuditResult{}, err
	}
	return result, nil
}
