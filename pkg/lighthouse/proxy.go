package lighthouse

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"

	"go_wp/pkg/middleware"
	"go_wp/pkg/publish"
)

var (
	runtimePath    = regexp.MustCompile(`^/_assets/js/runtime-[0-9a-f]{16}\.js$`)
	immutableMedia = regexp.MustCompile(`_(?:thumb|small|medium|full)-[0-9]+-[0-9a-f]{8}\.jpg$`)
)

const immutable = "public, max-age=31536000, immutable"

type proxy struct {
	in       Input
	gzipHTML []byte
	brHTML   []byte
	requests atomic.Int64
	bytes    atomic.Int64
}

func newProxy(in Input) (*proxy, error) {
	p := &proxy{in: in}
	if len(in.HTML) >= publish.PrecompressMinSize {
		data, err := publish.GzipDeterministic(in.HTML)
		if err != nil {
			return nil, err
		}
		p.gzipHTML = data
		p.brHTML, err = publish.BrotliHTML(in.HTML)
		if err != nil {
			return nil, err
		}
	}
	return p, nil
}

// 此代理没有上游或隧道，任何请求只能落在本地快照。
func (p *proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodConnect || r.URL.Scheme != "http" || r.URL.Host != "audit.localhost" || r.URL.User != nil || !validPath(r.URL.Path) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if p.requests.Add(1) > 512 {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	name := r.URL.Path
	if name == "/analytics/collect" && r.Method == http.MethodPost {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	gzipQ, brQ := middleware.CompressionQualities(r.Header.Get("Accept-Encoding"))
	if r.Header.Get("Range") != "" {
		gzipQ, brQ = 0, 0
	}
	if name == p.in.Path {
		if p.bytes.Add(int64(len(p.in.HTML))) > 128<<20 {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "public, max-age=60, stale-while-revalidate=300")
		h.Set("Vary", "Accept-Encoding")
		body := p.in.HTML
		if brQ > 0 && brQ >= gzipQ && p.brHTML != nil {
			body = p.brHTML
			h.Set("Content-Encoding", "br")
		} else if gzipQ > 0 && p.gzipHTML != nil {
			body = p.gzipHTML
			h.Set("Content-Encoding", "gzip")
		}
		h.Set("Content-Length", strconv.Itoa(len(body)))
		if _, err := w.Write(body); err != nil {
			return
		}
		return
	}
	var open func(string) (http.File, error)
	cache := "public, max-age=0, must-revalidate"
	switch {
	case runtimePath.MatchString(name) && p.in.AssetRoot != "":
		cache = immutable
		open = func(suffix string) (http.File, error) { return os.OpenInRoot(p.in.AssetRoot, name[1:]+suffix) }
	case strings.HasPrefix(name, "/storage/") && p.in.StorageRoot != "":
		switch strings.ToLower(path.Ext(name)) {
		case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif", ".svg", ".ico", ".woff2", ".woff", ".ttf", ".mp4", ".webm", ".mp3", ".ogg":
		default:
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if immutableMedia.MatchString(name) {
			cache = immutable
		}
		gzipQ, brQ = 0, 0
		open = func(suffix string) (http.File, error) {
			return os.OpenInRoot(p.in.StorageRoot, strings.TrimPrefix(name, "/storage/")+suffix)
		}
	case strings.HasPrefix(name, "/static/") && p.in.Static != nil:
		cache = "no-cache, must-revalidate"
		brQ = 0
		open = func(suffix string) (http.File, error) {
			return p.in.Static.Open(strings.TrimPrefix(name, "/static") + suffix)
		}
	case name == "/favicon.ico":
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		w.WriteHeader(http.StatusForbidden)
		return
	}
	file, err := open("")
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if stat.Size() > 32<<20 || p.bytes.Add(stat.Size()) > 128<<20 {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	// 复用发布物的真实预压缩副本，缺少相应编码时退回其他可用表示。
	for _, enc := range encodings(gzipQ, brQ) {
		encoded, err := open(enc.suffix)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		defer encoded.Close()
		info, err := encoded.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 32<<20 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		h.Set("Content-Encoding", enc.name)
		h.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		h.Set("Vary", "Accept-Encoding")
		file, stat = encoded, info
		break
	}
	h.Set("Content-Type", publish.AssetContentType(name))
	h.Set("Cache-Control", cache)
	http.ServeContent(w, r, name, stat.ModTime(), file)
}

type encoding struct{ name, suffix string }

func encodings(gzipQ, brQ float64) []encoding {
	var result []encoding
	if brQ > 0 {
		result = append(result, encoding{"br", ".br"})
	}
	if gzipQ > 0 {
		result = append(result, encoding{"gzip", publish.PrecompressedSuffix})
	}
	if len(result) == 2 && gzipQ > brQ {
		result[0], result[1] = result[1], result[0]
	}
	return result
}
