package reference

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go_wp/pkg/httpclient"
	_ "golang.org/x/image/webp"
)

const (
	snapshotLimit = 12 << 20
	htmlLimit     = 3 << 20
	cssLimit      = 3 << 20
	imageLimit    = 3 << 20
)

var (
	versionQuery  = regexp.MustCompile(`^ver=[A-Za-z0-9_.-]{1,64}$`)
	errArchive    = errors.New("单文件归档无效、超限或与参考页不一致")
	errCaptureURL = errors.New("只允许公开且不含账号、查询或片段的 HTTPS 页面")
	assetClient   = httpclient.New(httpclient.Config{MaxRedirects: -1, MaxBodyBytes: imageLimit, Timeout: 5 * time.Second, Retry: httpclient.RetryPolicy{MaxAttempts: 1}})
)

type archive struct {
	candidate bool
	origin    *url.URL
	base      *url.URL
	html      []byte
	styles    map[string]string
	aliases   map[string]string
	images    map[string]ImageAsset
	pixels    int
	bytes     int
	cssBytes  int
	inline    int
	links     map[string]bool
	refs      []string
	ids       map[string]int
}

func captureBase(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || !publicLink(raw) || privateText.MatchString(u.Path) || u.Scheme != "https" || u.RawQuery != "" || u.ForceQuery || strings.ContainsAny(raw, "#") {
		return nil, errCaptureURL
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

func (a *archive) samePage(raw string) bool {
	u, e := captureBase(raw)
	return e == nil && strings.EqualFold(u.Hostname(), a.base.Hostname()) && u.EscapedPath() == a.base.EscapedPath()
}

// 样式和图片只接受页面同源静态文件。Chrome 的内联样式引用采用 cid:，仅查本份归档。
func (a *archive) asset(base *url.URL, raw string, css bool) string {
	raw = strings.TrimSpace(raw)
	if len(raw) == 0 || len(raw) > 1536 || strings.ContainsAny(raw, "\r\n\\#") {
		return ""
	}
	if strings.HasPrefix(raw, "cid:") {
		if alias := a.aliases[raw]; alias != "" {
			raw = alias
		} else if css {
			return raw
		} else {
			return ""
		}
	}
	u, err := base.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || !strings.EqualFold(u.Hostname(), a.base.Hostname()) || u.Port() != "" && u.Port() != "443" || u.ForceQuery || u.RawQuery != "" && !versionQuery.MatchString(u.RawQuery) || privateText.MatchString(u.Path) || strings.ContainsAny(u.Path, "\\\x00\r\n") {
		return ""
	}
	ext := strings.ToLower(path.Ext(u.Path))
	if (css && ext != ".css") || (!css && ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp") {
		return ""
	}
	u.Host = a.base.Host
	u.RawPath = ""
	return u.String()
}

func (a *archive) addAsset(key, typ string, data []byte) {
	if key == "" || len(data) == 0 || a.bytes+len(data) > snapshotLimit {
		return
	}
	if typ == "text/css" {
		if len(a.styles) >= 128 || a.cssBytes+len(data) > cssLimit || !utf8.Valid(data) {
			return
		}
		a.styles[key] = string(data)
		a.cssBytes += len(data)
	} else {
		if len(a.images) >= 64 || len(data) > imageLimit {
			return
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || typ != "image/"+format || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || config.Width*config.Height > 16e6 || a.pixels+config.Width*config.Height > 80e6 {
			return
		}
		a.images[key] = ImageAsset{Data: data, MIME: typ, Width: config.Width, Height: config.Height}
		a.pixels += config.Width * config.Height
	}
	a.bytes += len(data)
}

func openArchive(base *url.URL, data []byte) (*archive, error) {
	if len(data) == 0 || len(data) > snapshotLimit {
		return nil, errArchive
	}
	a := &archive{origin: base, base: base, aliases: map[string]string{}, styles: map[string]string{}, images: map[string]ImageAsset{}, ids: map[string]int{}}
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if bytes.HasPrefix(data, []byte("<")) {
		if len(data) > htmlLimit || !utf8.Valid(data) {
			return nil, errArchive
		}
		a.html = data
		return a, nil
	}
	msg, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		return nil, errArchive
	}
	typ, opts, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || typ != "multipart/related" || opts["boundary"] == "" || len(opts["boundary"]) > 128 {
		return nil, errArchive
	}
	if loc := msg.Header.Get("Snapshot-Content-Location"); loc != "" && !a.samePage(loc) {
		return nil, errArchive
	}
	reader := multipart.NewReader(msg.Body, opts["boundary"])
	for i := 0; ; i++ {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil || i >= 256 {
			return nil, errArchive
		}
		loc := part.Header.Get("Content-Location")
		typ, p, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if err != nil {
			return nil, errArchive
		}
		key := ""
		switch typ {
		case "text/html":
			if i != 0 || !a.samePage(loc) || p["charset"] != "" && !strings.EqualFold(p["charset"], "utf-8") {
				return nil, errArchive
			}
		case "text/css", "image/jpeg", "image/png", "image/webp":
			key = a.asset(base, loc, typ == "text/css")
			if key == "" {
				continue
			}
		default:
			continue
		}
		var body io.Reader = part
		switch strings.ToLower(part.Header.Get("Content-Transfer-Encoding")) {
		case "quoted-printable":
			body = quotedprintable.NewReader(part)
		case "base64":
			body = base64.NewDecoder(base64.StdEncoding, part)
		case "", "binary", "7bit", "8bit":
		default:
			return nil, errArchive
		}
		payload, err := io.ReadAll(io.LimitReader(body, htmlLimit+1))
		if err != nil || len(payload) > htmlLimit {
			return nil, errArchive
		}
		if typ == "text/html" {
			if !utf8.Valid(payload) {
				return nil, errArchive
			}
			a.html = payload
		} else {
			a.addAsset(key, typ, payload)
			if cid := strings.Trim(part.Header.Get("Content-ID"), "<>"); cid != "" && len(cid) < 160 && !strings.HasPrefix(key, "cid:") {
				a.aliases["cid:"+cid] = key
			}
		}
	}
	if len(a.html) == 0 {
		return nil, errArchive
	}
	return a, nil
}

// 联网读取资源与浏览器重放完全分离。调用方只交付已经校验过的有限静态资源键。
func (a *archive) load(ctx context.Context, client *httpclient.Client, keys []string, css bool) {
	var mu sync.Mutex
	jobs := make(chan string)
	var group sync.WaitGroup
	for range min(len(keys), 5) {
		group.Go(func() {
			for key := range jobs {
				if ctx.Err() != nil {
					return
				}
				mu.Lock()
				remain := snapshotLimit - a.bytes
				if css {
					remain = min(remain, cssLimit-a.cssBytes)
				}
				mu.Unlock()
				if remain <= 0 {
					continue
				}
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, key, nil)
				if err != nil {
					continue
				}
				resp, err := client.Do(ctx, req)
				if err != nil {
					continue
				}
				typ, _, e := mime.ParseMediaType(resp.Header.Get("Content-Type"))
				if e != nil || resp.StatusCode != 200 || css && typ != "text/css" || !css && typ != "image/webp" && typ != "image/png" && typ != "image/jpeg" {
					resp.Body.Close()
					continue
				}
				data, err := io.ReadAll(io.LimitReader(resp.Body, int64(min(remain, imageLimit))+1))
				resp.Body.Close()
				if err == nil && len(data) <= remain {
					mu.Lock()
					a.addAsset(key, typ, data)
					mu.Unlock()
				}
			}
		})
	}
	seen := map[string]bool{}
loop:
	for _, key := range keys {
		if key == "" || strings.HasPrefix(key, "cid:") || seen[key] {
			continue
		}
		if len(seen) >= 64 {
			break
		}
		seen[key] = true
		select {
		case jobs <- key:
		case <-ctx.Done():
			break loop
		}
	}
	close(jobs)
	group.Wait()
}
