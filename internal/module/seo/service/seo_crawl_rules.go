package seoservice

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

type crawlRuleFinding struct {
	PageRequestedURL string
	RuleID           string
	Category         string
	Severity         string
	Detail           string
}

func evaluateCrawlPage(parsed *crawlParsedPage, finalURL string, headerRobots []string,
	status, redirects int, responseMS int64, errCode string) (crawlCanonicalEvidence, []crawlRuleFinding) {
	findings := make([]crawlRuleFinding, 0, 8)
	canonical := resolveCanonicalEvidence(parsed, finalURL)

	if errCode != "" {
		rule := "seoFetchFail"
		switch errCode {
		case "timeout":
			rule = "seoTimeout"
		case "connection_error":
			rule = "seoConnect"
		case "unsupported_content_type":
			rule = "seoSkipped"
		case "robots_disallowed":
			rule = "seoRobotsNo"
		}
		findings = append(findings, crawlRuleFinding{
			RuleID: rule, Category: "response", Severity: severityOfErr(errCode), Detail: errCode,
		})
		return canonical, findings
	}

	switch {
	case status >= 500:
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoHttp5xx", Category: "response", Severity: "high",
			Detail: fmt.Sprintf("status=%d", status),
		})
	case status >= 400:
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoHttp4xx", Category: "response", Severity: "high",
			Detail: fmt.Sprintf("status=%d", status),
		})
	}
	if redirects > 0 {
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoRedirect", Category: "response", Severity: "low",
			Detail: fmt.Sprintf("hops=%d", redirects),
		})
	}
	if responseMS > 2000 {
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoSlowPage", Category: "response", Severity: "low",
			Detail: fmt.Sprintf("ms=%d", responseMS),
		})
	}

	titleLength := utf8.RuneCountInString(parsed.Title)
	switch {
	case !parsed.TitlePresent || strings.TrimSpace(parsed.Title) == "":
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoNoTitle", Category: "metadata", Severity: "high",
		})
	case titleLength > 60:
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoTitleLong", Category: "metadata", Severity: "medium",
			Detail: fmt.Sprintf("length=%d", titleLength),
		})
	case titleLength < 10:
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoTitleShort", Category: "metadata", Severity: "low",
			Detail: fmt.Sprintf("length=%d", titleLength),
		})
	}
	descriptionLength := utf8.RuneCountInString(parsed.Description)
	switch {
	case strings.TrimSpace(parsed.Description) == "":
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoNoDesc", Category: "metadata", Severity: "medium",
		})
	case descriptionLength > 160:
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoDescLong", Category: "metadata", Severity: "medium",
			Detail: fmt.Sprintf("length=%d", descriptionLength),
		})
	}
	switch {
	case parsed.H1Count == 0:
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoNoH1", Category: "content", Severity: "medium",
		})
	case parsed.H1Count > 1:
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoMultiH1", Category: "content", Severity: "low",
			Detail: fmt.Sprintf("count=%d", parsed.H1Count),
		})
	}
	if !parsed.HasLang {
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoNoLang", Category: "metadata", Severity: "low",
		})
	}
	if !parsed.Viewport {
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoNoViewport", Category: "metadata", Severity: "low",
		})
	}
	if parsed.TextCharacters < 50 && parsed.ScriptCount > 0 {
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoJsContent", Category: "render", Severity: "medium",
			Detail: fmt.Sprintf("text=%d", parsed.TextCharacters),
		})
	}

	switch canonical.Status {
	case "missing":
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoNoCanonical", Category: "canonical", Severity: "low",
		})
	case "conflicting", "invalid":
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoCanonBad", Category: "canonical", Severity: "high",
			Detail: canonical.Status,
		})
	case "outside-head-only":
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoCanonBad", Category: "canonical", Severity: "medium",
			Detail: canonical.Status,
		})
	case "single", "duplicate":
		if canonical.URL != "" && !sameCrawlURL(canonical.URL, finalURL) {
			findings = append(findings, crawlRuleFinding{
				RuleID: "seoCanonOther", Category: "canonical", Severity: "medium",
				Detail: canonical.URL,
			})
		}
	}

	noindex, nofollow := splitCrawlDirectives(append(append([]string{}, parsed.MetaRobots...), headerRobots...))
	if noindex {
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoNoIndex", Category: "index", Severity: "low",
		})
	}
	if nofollow {
		findings = append(findings, crawlRuleFinding{
			RuleID: "seoNoFollow", Category: "index", Severity: "low",
		})
	}
	return canonical, findings
}

func severityOfErr(code string) string {
	switch code {
	case "timeout", "connection_error", "target_blocked":
		return "high"
	case "robots_disallowed":
		return "low"
	default:
		return "medium"
	}
}

func resolveCanonicalEvidence(parsed *crawlParsedPage, finalURL string) crawlCanonicalEvidence {
	evidence := crawlCanonicalEvidence{Status: "missing"}
	base, err := url.Parse(finalURL)
	if err != nil {
		base = &url.URL{}
	}
	valid := make([]string, 0, len(parsed.Canonicals))
	bodyOnly := false
	for _, candidate := range parsed.Canonicals {
		evidence.Candidates = append(evidence.Candidates, candidate)
		if candidate.Source == "html-body" {
			bodyOnly = true
			continue
		}
		resolved, ok := resolveCanonicalURL(base, candidate.Raw)
		if !ok {
			evidence.Status = "invalid"
			continue
		}
		valid = append(valid, resolved)
	}
	distinct := make(map[string]bool, len(valid))
	for _, item := range valid {
		distinct[item] = true
	}
	switch {
	case len(distinct) > 1:
		evidence.Status = "conflicting"
	case len(distinct) == 1:
		evidence.Status = "single"
		if len(valid) > 1 {
			evidence.Status = "duplicate"
		}
		for item := range distinct {
			evidence.URL = item
		}
	case bodyOnly:
		evidence.Status = "outside-head-only"
	case evidence.Status == "invalid":
	default:
		evidence.Status = "missing"
	}
	return evidence
}

func resolveCanonicalURL(base *url.URL, raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	resolved, err := base.Parse(raw)
	if err != nil || (resolved.Scheme != "http" && resolved.Scheme != "https") || resolved.Host == "" {
		return "", false
	}
	if resolved.Fragment != "" {
		return "", false
	}
	resolvedStr := resolved.String()
	if utf8.RuneCountInString(resolvedStr) > crawlMaxURLLen {
		return "", false
	}
	return resolvedStr, true
}

func sameCrawlURL(left, right string) bool {
	a, errA := url.Parse(left)
	b, errB := url.Parse(right)
	if errA != nil || errB != nil {
		return false
	}
	a.Fragment, b.Fragment = "", ""
	return a.String() == b.String()
}
