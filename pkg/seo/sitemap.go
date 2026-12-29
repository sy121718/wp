package seo

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type SitemapAlternate struct {
	Lang string
	Href string
}

type SitemapEntry struct {
	Loc        string
	LastMod    string
	ChangeFreq string
	Priority   string

	Alternates []SitemapAlternate
	Images     []string
	Videos     []SitemapVideo
}

type urlSet struct {
	XMLName xml.Name `xml:"urlset"`
	Xmlns   string   `xml:"xmlns,attr"`

	XmlnsXhtml string    `xml:"xmlns:xhtml,attr,omitempty"`
	XmlnsImage string    `xml:"xmlns:image,attr,omitempty"`
	XmlnsVideo string    `xml:"xmlns:video,attr,omitempty"`
	URLs       []urlNode `xml:"url"`
}

type urlNode struct {
	Loc        string         `xml:"loc"`
	LastMod    string         `xml:"lastmod,omitempty"`
	ChangeFreq string         `xml:"changefreq,omitempty"`
	Priority   string         `xml:"priority,omitempty"`
	Links      []linkNode     `xml:"xhtml:link,omitempty"`
	Images     []imageNode    `xml:"image:image,omitempty"`
	Videos     []SitemapVideo `xml:"video:video,omitempty"`
}

type imageNode struct {
	Loc string `xml:"image:loc"`
}

type linkNode struct {
	Rel      string `xml:"rel,attr"`
	Hreflang string `xml:"hreflang,attr"`
	Href     string `xml:"href,attr"`
}

const xhtmlNamespace = "http://www.w3.org/1999/xhtml"

const imageNamespace = "http://www.google.com/schemas/sitemap-image/1.1"

// SitemapImageLimit 是单个页面允许登记的图片上限。
const SitemapImageLimit = 1000

const sitemapNamespace = "http://www.sitemaps.org/schemas/sitemap/0.9"

const SitemapFileName = "sitemap.xml"

const SitemapShardLimit = 10000

const sitemapMaxBytes = 50 << 20

func SitemapShardName(i int) string {
	return fmt.Sprintf("sitemap-%d.xml", i)
}

type sitemapIndexDoc struct {
	XMLName  xml.Name           `xml:"sitemapindex"`
	Xmlns    string             `xml:"xmlns,attr"`
	Sitemaps []sitemapIndexNode `xml:"sitemap"`
}

type sitemapIndexNode struct {
	Loc string `xml:"loc"`
}

func JoinURL(baseURL, path string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return baseURL + path
}

func BuildSitemap(entries []SitemapEntry) (string, error) {
	return buildSitemap(entries, nil)
}

func buildSitemap(entries []SitemapEntry, images *robotsImages) (string, error) {
	sorted := normalizeEntries(entries)
	set := urlSet{Xmlns: sitemapNamespace}
	for _, e := range sorted {
		node := urlNode{
			Loc: e.Loc, LastMod: e.LastMod, ChangeFreq: e.ChangeFreq, Priority: e.Priority,
		}

		for _, a := range normalizeAlternates(e.Alternates) {
			node.Links = append(node.Links, linkNode{Rel: "alternate", Hreflang: a.Lang, Href: a.Href})
		}
		if len(node.Links) > 0 {
			set.XmlnsXhtml = xhtmlNamespace
		}
		for _, image := range normalizeSitemapImages(e.Images) {
			node.Images = append(node.Images, imageNode{Loc: image})
			images.add(image)
		}
		if len(node.Images) > 0 {
			set.XmlnsImage = imageNamespace
		}
		node.Videos = normalizeSitemapVideos(e.Loc, e.Videos)
		if len(node.Videos) > 0 {
			set.XmlnsVideo = videoNamespace
		}
		set.URLs = append(set.URLs, node)
	}
	body, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		return "", err
	}
	if len(xml.Header)+len(body)+1 > sitemapMaxBytes {
		return "", fmt.Errorf("Sitemap XML 超过单文件字节上限")
	}
	return xml.Header + string(body) + "\n", nil
}

func normalizeSitemapImages(images []string) []string {
	seen := make(map[string]bool, len(images))
	out := make([]string, 0, len(images))
	for _, image := range images {
		image = SitemapMediaURL(nil, image)
		if image != "" && !seen[image] {
			seen[image] = true
			out = append(out, image)
		}
	}
	slices.Sort(out)
	if len(out) > SitemapImageLimit {
		out = out[:SitemapImageLimit]
	}
	return out
}

func BuildRobots(baseURL, sitemapPath string) string {
	return buildRobots(baseURL, sitemapPath, "")
}

func buildRobots(baseURL, sitemapPath, imageRules string) string {
	if sitemapPath == "" {
		sitemapPath = "/sitemap.xml"
	}
	var sb strings.Builder
	sb.WriteString("User-agent: *\n")
	sb.WriteString("Allow: /\n")
	sb.WriteString("Disallow: /admin\n")
	sb.WriteString("Disallow: /api/\n")
	sb.WriteString("Disallow: /storage/\n")
	sb.WriteString(imageRules)
	if baseURL != "" {
		sb.WriteString("\nSitemap: ")
		sb.WriteString(JoinURL(baseURL, sitemapPath))
		sb.WriteString("\n")
	}
	return sb.String()
}

func WriteSiteFiles(dir, baseURL string, entries []SitemapEntry) error {
	return writeSiteFiles(dir, baseURL, []SitemapGroup{{Entries: entries}}, false)
}

// SitemapGroup 是一组同类的 URL；Name 用于分文件（pages / articles / products）。
type SitemapGroup struct {
	Name    string
	Entries []SitemapEntry
}

// WriteSiteFilesGrouped 按组写出 sitemap-<name>.xml，并用 sitemap.xml 做索引。
// 组内仍按 SitemapShardLimit 自动分片；没有内容的组不产生空文件。
func WriteSiteFilesGrouped(dir, baseURL string, groups []SitemapGroup) error {
	return writeSiteFiles(dir, baseURL, groups, true)
}

func writeSiteFiles(dir, baseURL string, groups []SitemapGroup, grouped bool) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	written := map[string]bool{}
	images := newRobotsImages(baseURL)
	if grouped {
		if err := writeGroupedSitemaps(dir, baseURL, groups, written, images); err != nil {
			return err
		}
	} else {
		entries := []SitemapEntry(nil)
		if len(groups) > 0 {
			entries = groups[0].Entries
		}
		if err := writeDefaultSitemap(dir, baseURL, entries, written, images); err != nil {
			return err
		}
	}
	if err := pruneSitemapFiles(dir, written); err != nil {
		return err
	}
	rb := buildRobots(baseURL, "/"+SitemapFileName, images.rules())
	if len(rb) > robotsMaxBytes {
		return fmt.Errorf("robots.txt 基础规则超过 500 KiB")
	}
	return writeFileAtomic(filepath.Join(dir, "robots.txt"), []byte(rb))
}

func writeDefaultSitemap(dir, baseURL string, entries []SitemapEntry, written map[string]bool, images *robotsImages) error {
	shards := ShardEntries(entries)
	if len(shards) <= 1 {
		sm, err := buildSitemap(entries, images)
		if err != nil {
			return err
		}
		return writeFileAtomic(filepath.Join(dir, SitemapFileName), []byte(sm))
	}
	locs := make([]string, 0, len(shards))
	for i, shard := range shards {
		content, err := buildSitemap(shard, images)
		if err != nil {
			return err
		}
		name := SitemapShardName(i + 1)
		if err := writeFileAtomic(filepath.Join(dir, name), []byte(content)); err != nil {
			return err
		}
		written[name] = true
		locs = append(locs, JoinURL(baseURL, "/"+name))
	}
	index, err := BuildSitemapIndex(locs)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, SitemapFileName), []byte(index))
}

func writeGroupedSitemaps(dir, baseURL string, groups []SitemapGroup, written map[string]bool, images *robotsImages) error {
	seen := map[string]bool{}
	locs := make([]string, 0, len(groups))
	for _, group := range groups {
		name := sanitizeSitemapGroupName(group.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		shards := ShardEntries(group.Entries)
		if len(shards) == 0 {
			continue
		}
		for i, shard := range shards {
			content, err := buildSitemap(shard, images)
			if err != nil {
				return err
			}
			fileName := sitemapGroupFileName(name, i+1, len(shards))
			if err := writeFileAtomic(filepath.Join(dir, fileName), []byte(content)); err != nil {
				return err
			}
			written[fileName] = true
			locs = append(locs, JoinURL(baseURL, "/"+fileName))
		}
	}
	if len(locs) == 0 {
		sm, err := BuildSitemap(nil)
		if err != nil {
			return err
		}
		return writeFileAtomic(filepath.Join(dir, SitemapFileName), []byte(sm))
	}
	index, err := BuildSitemapIndex(locs)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, SitemapFileName), []byte(index))
}

func sitemapGroupFileName(name string, part, parts int) string {
	if parts <= 1 {
		return "sitemap-" + name + ".xml"
	}
	return "sitemap-" + name + "-" + strconv.Itoa(part) + ".xml"
}

func sanitizeSitemapGroupName(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	name := strings.Trim(b.String(), "-")
	if name == "" || (name[0] < 'a' || name[0] > 'z') || len(name) > 24 {
		return ""
	}
	return name
}

func normalizeEntries(entries []SitemapEntry) []SitemapEntry {
	out := make([]SitemapEntry, 0, len(entries))
	seen := map[string]bool{}
	for _, e := range entries {
		if strings.TrimSpace(e.Loc) == "" || seen[e.Loc] {
			continue
		}
		seen[e.Loc] = true
		out = append(out, e)
	}
	slices.SortStableFunc(out, func(a, b SitemapEntry) int { return cmp.Compare(a.Loc, b.Loc) })
	return out
}

func ShardEntries(entries []SitemapEntry) [][]SitemapEntry {
	normalized := normalizeEntries(entries)
	if len(normalized) == 0 {
		return nil
	}
	shards := make([][]SitemapEntry, 0, (len(normalized)+SitemapShardLimit-1)/SitemapShardLimit)
	// 媒体密集时先触及字节上限，为文档头、命名空间和根标签保留空间。
	const budget = sitemapMaxBytes - 1024
	start, size := 0, 0
	for i, entry := range normalized {
		n := sitemapEntryBudget(entry)
		if i > start && (i-start == SitemapShardLimit || size+n > budget) {
			shards = append(shards, normalized[start:i])
			start, size = i, 0
		}
		size += n
	}
	return append(shards, normalized[start:])
}

// 按字段原始字节保守预留 XML 转义和 URL 编码开销，不提前构造整个大文档。
// 固定部分分别覆盖 url、语言链接、图片、视频的标签和缩进。
func sitemapEntryBudget(e SitemapEntry) int {
	n := 256 + 6*(len(e.Loc)+len(e.LastMod)+len(e.ChangeFreq)+len(e.Priority))
	for _, alt := range e.Alternates {
		n += 96 + 6*(len(alt.Lang)+len(alt.Href))
	}
	for _, image := range e.Images {
		n += 96 + 6*len(image)
	}
	for _, v := range e.Videos {
		n += 384 + 6*(len(v.Thumbnail)+len(v.Title)+len(v.Description)+len(v.ContentURL)+len(v.PlayerURL))
	}
	return n
}

func BuildSitemapIndex(locs []string) (string, error) {
	doc := sitemapIndexDoc{Xmlns: sitemapNamespace}
	for _, l := range locs {
		if strings.TrimSpace(l) == "" {
			continue
		}
		doc.Sitemaps = append(doc.Sitemaps, sitemapIndexNode{Loc: l})
	}
	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return xml.Header + string(body) + "\n", nil
}

func pruneSitemapFiles(dir string, keep map[string]bool) error {
	names, err := filepath.Glob(filepath.Join(dir, "sitemap-*.xml"))
	if err != nil {
		return err
	}
	for _, path := range names {
		name := filepath.Base(path)
		if keep[name] {
			continue
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func isSitemapShardName(name string) bool {
	num := strings.TrimSuffix(strings.TrimPrefix(name, "sitemap-"), ".xml")
	if num == name || num == "" {
		return false
	}
	n, err := strconv.Atoi(num)
	return err == nil && n > 0
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Chmod(0o644); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func EntryForPath(baseURL, path string) SitemapEntry {
	return EntryForPathAt(baseURL, path, time.Time{})
}

// EntryForPathAt 生成带真实发布/更新时间 lastmod 的 sitemap 条目。
func EntryForPathAt(baseURL, path string, updated time.Time) SitemapEntry {
	freq, prio := "weekly", "0.7"
	if path == "/" || path == "" {
		freq, prio = "daily", "1.0"
	}
	lastmod := ""
	if !updated.IsZero() {
		lastmod = updated.UTC().Format(time.RFC3339)
	}
	return SitemapEntry{Loc: JoinURL(baseURL, path), LastMod: lastmod, ChangeFreq: freq, Priority: prio}
}

func EntriesFromPaths(baseURL string, paths []string) []SitemapEntry {
	out := make([]SitemapEntry, 0, len(paths))
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		out = append(out, EntryForPath(baseURL, p))
	}
	return out
}

func normalizeAlternates(in []SitemapAlternate) []SitemapAlternate {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	main := make([]SitemapAlternate, 0, len(in))
	xdefault := ""
	for _, a := range in {
		lang := strings.TrimSpace(a.Lang)
		href := strings.TrimSpace(a.Href)
		if lang == "" || href == "" || seen[lang] {
			continue
		}
		seen[lang] = true
		if lang == "x-default" {
			if xdefault == "" {
				xdefault = href
			}
			continue
		}
		main = append(main, SitemapAlternate{Lang: lang, Href: href})
	}
	if len(main) < 2 {
		return nil
	}
	slices.SortStableFunc(main, func(a, b SitemapAlternate) int { return cmp.Compare(a.Lang, b.Lang) })
	if xdefault == "" {
		return main
	}
	return append(main, SitemapAlternate{Lang: "x-default", Href: xdefault})
}
