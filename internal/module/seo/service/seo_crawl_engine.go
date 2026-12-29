package seoservice

import (
	"context"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	json "go_wp/pkg/jsonx"
)

const (
	crawlMaxBody      = 2 << 20
	crawlMaxRobots    = 512 << 10
	crawlDelayCap     = 2 * time.Second
	crawlDefaultPages = 20
)

type crawlTask struct {
	URL   string
	Depth int
}

type crawlPageOutcome struct {
	RequestedURL    string
	FinalURL        string
	StatusCode      int
	ContentType     string
	Title           string
	MetaDescription string
	CanonicalURL    string
	CanonicalStatus string
	MetaRobots      string
	NoIndex         bool
	NoFollow        bool
	ResponseMS      int64
	ErrorCode       string
	ErrorMessage    string
	Evidence        []byte
}

type crawlLinkOutcome struct {
	FromRequestedURL string
	ToURL            string
	Internal         bool
	Anchor           string
}

type crawlOutcome struct {
	Status   string
	Error    string
	Pages    []crawlPageOutcome
	Links    []crawlLinkOutcome
	Findings []crawlRuleFinding
	Evidence []byte
}

type crawlFetcher func(context.Context, string, int64) (*fetchedPage, error)

type crawlEngine struct {
	fetch crawlFetcher
	delay time.Duration
	ua    string
	now   func() time.Time
}

func runCrawlEngine(ctx context.Context, fetch crawlFetcher, startURL string,
	maxPages, maxDepth int, delay time.Duration, userAgent string, now func() time.Time) crawlOutcome {
	start, ok := normalizeHTTPURL(startURL)
	if !ok {
		return crawlOutcome{Status: "failed", Error: "invalid_url"}
	}
	if maxPages <= 0 || maxPages > 20 {
		maxPages = crawlDefaultPages
	}
	if maxDepth < 0 {
		maxDepth = 0
	}
	if maxDepth > 3 {
		maxDepth = 3
	}
	if now == nil {
		now = time.Now
	}
	engine := &crawlEngine{fetch: fetch, delay: delay, ua: userAgent, now: now}
	return engine.run(ctx, start, maxPages, maxDepth)
}

func (e *crawlEngine) run(ctx context.Context, startURL string, maxPages, maxDepth int) crawlOutcome {
	out := crawlOutcome{Status: "completed"}
	start, _ := url.Parse(startURL)
	startHost := strings.ToLower(start.Host)
	queue := []crawlTask{{URL: startURL, Depth: 0}}
	visited := map[string]bool{startURL: true}
	robots := map[string]*robotsRules{}
	lastRequest := map[string]time.Time{}
	successes := 0
	hadError := false
	cancelled := false

	for len(queue) > 0 && len(out.Pages) < maxPages {
		if ctx.Err() != nil {
			cancelled = true
			break
		}
		task := queue[0]
		queue = queue[1:]
		target, err := url.Parse(task.URL)
		if err != nil {
			continue
		}
		rules := e.robotsFor(ctx, robots, target)
		if rules == nil {
			if ctx.Err() != nil {
				cancelled = true
				break
			}
			rules = &robotsRules{}
		}
		if rules.deferred {
			out.Pages = append(out.Pages, crawlPageOutcome{
				RequestedURL: task.URL, ErrorCode: "robots_unavailable",
				ErrorMessage: "robots.txt 暂不可用", Evidence: mustJSON(map[string]any{"robots_status": rules.status}),
			})
			out.Findings = append(out.Findings, crawlRuleFinding{
				PageRequestedURL: task.URL, RuleID: "seoRobotsNo", Category: "robots",
				Severity: "low", Detail: "robots_unavailable",
			})
			hadError = true
			continue
		}
		decision := rules.evaluate(e.ua, target)
		if !decision.allowed {
			out.Pages = append(out.Pages, crawlPageOutcome{
				RequestedURL: task.URL, ErrorCode: "robots_disallowed",
				ErrorMessage: "robots.txt 禁止抓取", Evidence: mustJSON(map[string]any{"matched": decision.matched}),
			})
			out.Findings = append(out.Findings, crawlRuleFinding{
				PageRequestedURL: task.URL, RuleID: "seoRobotsNo", Category: "robots",
				Severity: "low", Detail: decision.matched,
			})
			hadError = true
			continue
		}
		wait := e.delay
		if decision.delay > wait {
			wait = decision.delay
		}
		if wait > crawlDelayCap {
			wait = crawlDelayCap
		}
		if !e.waitHost(ctx, lastRequest, target.Host, wait) {
			cancelled = true
			break
		}

		page, fetchErr := e.fetch(ctx, task.URL, crawlMaxBody)
		if fetchErr != nil {
			if ctx.Err() != nil {
				cancelled = true
				break
			}
			out.Pages = append(out.Pages, crawlPageOutcome{
				RequestedURL: task.URL, ErrorCode: "target_blocked",
				ErrorMessage: "抓取目标被拒绝", Evidence: mustJSON(map[string]any{}),
			})
			out.Findings = append(out.Findings, crawlRuleFinding{
				PageRequestedURL: task.URL, RuleID: "seoFetchFail", Category: "response",
				Severity: "high", Detail: "target_blocked",
			})
			hadError = true
			continue
		}
		if page.ErrCode != "" {
			code := page.ErrCode
			if ctx.Err() != nil {
				code = "timeout"
			}
			safeFinal := page.FinalURL
			if utf8.RuneCountInString(safeFinal) > crawlMaxURLLen {
				safeFinal = ""
			}
			out.Pages = append(out.Pages, crawlPageOutcome{
				RequestedURL: task.URL, FinalURL: safeFinal, StatusCode: page.Status,
				ResponseMS: page.Duration.Milliseconds(), ErrorCode: code,
				ErrorMessage: page.ErrMessage,
				Evidence:     mustJSON(map[string]any{"redirects": page.Redirects}),
			})
			out.Findings = append(out.Findings, crawlRuleFinding{
				PageRequestedURL: task.URL, RuleID: ruleForError(code), Category: "response",
				Severity: severityOfErr(code), Detail: code,
			})
			hadError = true
			continue
		}

		contentType := headerValue(page.Header, "Content-Type")
		safeFinal := page.FinalURL
		if utf8.RuneCountInString(safeFinal) > crawlMaxURLLen {
			safeFinal = ""
		}
		if !isHTMLContentType(contentType) {
			out.Pages = append(out.Pages, crawlPageOutcome{
				RequestedURL: task.URL, FinalURL: safeFinal, StatusCode: page.Status,
				ContentType: contentType, ResponseMS: page.Duration.Milliseconds(),
				ErrorCode: "unsupported_content_type", ErrorMessage: "不是 HTML 页面",
				Evidence: mustJSON(map[string]any{"redirects": page.Redirects}),
			})
			out.Findings = append(out.Findings, crawlRuleFinding{
				PageRequestedURL: task.URL, RuleID: "seoSkipped", Category: "response",
				Severity: "medium", Detail: "unsupported_content_type",
			})
			hadError = true
			continue
		}

		parsed := parseCrawlHTML(string(page.Body), page.FinalURL, e.ua)
		headerRobots := crawlHeaderRobots(page.Header.Values("X-Robots-Tag"), e.ua)
		canonical, findings := evaluateCrawlPage(parsed, page.FinalURL, headerRobots,
			page.Status, len(page.Redirects), page.Duration.Milliseconds(), "")
		noindex, nofollow := splitCrawlDirectives(append(append([]string{}, parsed.MetaRobots...), headerRobots...))
		pageOut := crawlPageOutcome{
			RequestedURL: task.URL, FinalURL: safeFinal, StatusCode: page.Status,
			ContentType: contentType, Title: parsed.Title, MetaDescription: parsed.Description,
			CanonicalURL: canonical.URL, CanonicalStatus: canonical.Status,
			MetaRobots: strings.Join(parsed.MetaRobots, ", "), NoIndex: noindex, NoFollow: nofollow,
			ResponseMS: page.Duration.Milliseconds(),
			Evidence: mustJSON(map[string]any{
				"cache":     crawlCacheHeaders(page.Header),
				"canonical": canonical, "redirects": page.Redirects,
				"text_characters": parsed.TextCharacters, "script_count": parsed.ScriptCount,
				"link_count":        len(parsed.Links),
				"robots_user_agent": e.ua, "header_robots": page.Header.Values("X-Robots-Tag"),
			}),
		}
		out.Pages = append(out.Pages, pageOut)
		for i := range findings {
			findings[i].PageRequestedURL = task.URL
		}
		out.Findings = append(out.Findings, findings...)
		if page.Status >= 200 && page.Status < 400 {
			successes++
		} else {
			hadError = true
		}

		for _, link := range parsed.Links {
			out.Links = append(out.Links, crawlLinkOutcome{
				FromRequestedURL: task.URL, ToURL: link.Resolved,
				Internal: link.Internal, Anchor: link.Anchor,
			})
		}
		if task.Depth >= maxDepth || nofollow {
			continue
		}
		for _, link := range parsed.Links {
			if !link.Internal || link.NoFollow || visited[link.Resolved] {
				continue
			}
			linkURL, err := url.Parse(link.Resolved)
			if err != nil || !strings.EqualFold(linkURL.Host, startHost) {
				continue
			}
			visited[link.Resolved] = true
			queue = append(queue, crawlTask{URL: link.Resolved, Depth: task.Depth + 1})
		}
	}

	if cancelled || ctx.Err() != nil {
		out.Status = "cancelled"
	} else if successes == 0 {
		out.Status = "failed"
		if len(out.Pages) > 0 && out.Pages[0].ErrorCode != "" {
			out.Error = out.Pages[0].ErrorCode
		}
	} else if hadError {
		out.Status = "partial"
	}
	out.Evidence = mustJSON(map[string]any{
		"truncated": len(queue) > 0,
		"start_url": startURL,
	})
	return out
}

func (e *crawlEngine) robotsFor(ctx context.Context, cache map[string]*robotsRules, target *url.URL) *robotsRules {
	origin := robotsOrigin(target.String())
	if origin == "" {
		return &robotsRules{}
	}
	if existing, ok := cache[origin]; ok {
		return existing
	}
	rules := &robotsRules{}
	cache[origin] = rules
	page, err := e.fetch(ctx, origin+"/robots.txt", crawlMaxRobots)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return rules
	}
	rules.status = page.Status
	if page.ErrCode != "" {
		return rules
	}
	if page.Status == 429 || page.Status >= 500 {
		rules.deferred = true
		return rules
	}
	if page.Status >= 200 && page.Status < 300 {
		rules.groups = parseRobotsTxt(string(page.Body))
	}
	return rules
}

func (e *crawlEngine) waitHost(ctx context.Context, last map[string]time.Time, host string, wait time.Duration) bool {
	if wait <= 0 {
		return true
	}
	if previous, ok := last[host]; ok {
		remaining := wait - e.now().Sub(previous)
		if remaining > 0 {
			timer := time.NewTimer(remaining)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return false
			case <-timer.C:
			}
		}
	}
	last[host] = e.now()
	return true
}

func isHTMLContentType(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return true
	}
	if idx := strings.IndexByte(value, ';'); idx >= 0 {
		value = strings.TrimSpace(value[:idx])
	}
	return value == "text/html" || value == "application/xhtml+xml"
}

func headerValue(header map[string][]string, name string) string {
	for key, values := range header {
		if strings.EqualFold(key, name) && len(values) > 0 {
			return values[0]
		}
	}
	return ""
}

func ruleForError(code string) string {
	switch code {
	case "timeout":
		return "seoTimeout"
	case "connection_error":
		return "seoConnect"
	case "robots_disallowed":
		return "seoRobotsNo"
	default:
		return "seoFetchFail"
	}
}

func mustJSON(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		return []byte(`{}`)
	}
	return raw
}
