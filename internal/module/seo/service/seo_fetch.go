package seoservice

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	seoenums "go_wp/internal/module/seo/enums"
)

const (
	fetchRequestTimeout = 15 * time.Second
	fetchMaxRedirects   = 10
)

type redirectHop struct {
	From     string `json:"from"`
	Status   int    `json:"status"`
	Location string `json:"location"`
}

type fetchedPage struct {
	RequestedURL string
	FinalURL     string
	Status       int
	Header       http.Header
	Body         []byte
	Redirects    []redirectHop
	Duration     time.Duration
	ErrCode      string
	ErrMessage   string
}

// fetchTarget 请求一个 http(s) 地址，手动跟随重定向并在每一跳前做目标校验。
func (s *Service) fetchTarget(ctx context.Context, rawURL string, maxBody int64) (*fetchedPage, error) {
	current, ok := normalizeHTTPURL(rawURL)
	if !ok {
		return nil, seoenums.Err(seoenums.ErrCrawlInvalid)
	}
	page := &fetchedPage{RequestedURL: current}
	started := s.now()
	seen := map[string]bool{current: true}
	for hop := 0; hop <= fetchMaxRedirects; hop++ {
		if err := s.guardTarget(ctx, current); err != nil {
			return nil, err
		}
		reqCtx, cancel := context.WithTimeout(ctx, fetchRequestTimeout)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, current, nil)
		if err != nil {
			cancel()
			return nil, seoenums.Err(seoenums.ErrCrawlInvalid)
		}
		req.Header.Set("User-Agent", s.crawlUserAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.5")
		client := *s.httpClient
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		resp, err := client.Do(req)
		if err != nil {
			page.ErrCode = "connection_error"
			page.ErrMessage = "请求失败"
			if errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
				page.ErrCode = "timeout"
				page.ErrMessage = "请求超时"
			}
			cancel()
			page.Duration = s.now().Sub(started)
			page.FinalURL = current
			return page, nil
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBody))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			page.ErrCode = "read_error"
			page.ErrMessage = "响应读取失败"
			page.Duration = s.now().Sub(started)
			page.FinalURL = current
			return page, nil
		}
		page.Status = resp.StatusCode
		page.Header = resp.Header.Clone()
		page.Body = body
		page.FinalURL = current
		page.Duration = s.now().Sub(started)

		location := strings.TrimSpace(resp.Header.Get("Location"))
		if resp.StatusCode < 300 || resp.StatusCode >= 400 || location == "" {
			return page, nil
		}
		next, err := url.Parse(location)
		if err != nil {
			page.ErrCode = "redirect_invalid"
			page.ErrMessage = "重定向地址无效"
			return page, nil
		}
		base, err := url.Parse(current)
		if err != nil {
			page.ErrCode = "redirect_invalid"
			page.ErrMessage = "重定向地址无效"
			return page, nil
		}
		resolved, ok := normalizeHTTPURL(base.ResolveReference(next).String())
		if !ok {
			page.ErrCode = "redirect_invalid"
			page.ErrMessage = "重定向地址无效"
			return page, nil
		}
		page.Redirects = append(page.Redirects, redirectHop{
			From: current, Status: resp.StatusCode, Location: resolved,
		})
		if seen[resolved] {
			page.ErrCode = "redirect_loop"
			page.ErrMessage = "重定向回到已访问地址"
			return page, nil
		}
		if hop == fetchMaxRedirects {
			page.ErrCode = "too_many_redirects"
			page.ErrMessage = "重定向次数过多"
			return page, nil
		}
		seen[resolved] = true
		current = resolved
	}
	return page, nil
}

func (s *Service) guardTarget(ctx context.Context, target string) error {
	if s == nil || s.targetGuard == nil {
		return nil
	}
	if err := s.targetGuard(ctx, target); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return seoenums.Err(seoenums.ErrTargetBlocked)
	}
	return nil
}
