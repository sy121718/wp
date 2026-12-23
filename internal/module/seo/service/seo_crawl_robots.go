package seoservice

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type robotsRule struct {
	allow   bool
	pattern *regexp.Regexp
	raw     string
	length  int
}

type robotsGroup struct {
	agents []string
	rules  []robotsRule
	delay  time.Duration
}

type robotsRules struct {
	groups   []robotsGroup
	status   int
	deferred bool
}

type robotsDecision struct {
	allowed bool
	matched string
	delay   time.Duration
}

func parseRobotsTxt(text string) []robotsGroup {
	var groups []robotsGroup
	current := -1
	seenRule := false
	for _, rawLine := range strings.Split(text, "\n") {
		line := rawLine
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if current == -1 || seenRule {
				groups = append(groups, robotsGroup{})
				current = len(groups) - 1
				seenRule = false
			}
			groups[current].agents = append(groups[current].agents, strings.ToLower(value))
		case "allow", "disallow":
			if current == -1 {
				continue
			}
			// RFC 9309：空 Disallow/Allow 同样属于当前组规则，必须结束 User-agent 合并窗口。
			seenRule = true
			if value == "" {
				continue
			}
			rule, ok := compileRobotsRule(key == "allow", value)
			if ok {
				groups[current].rules = append(groups[current].rules, rule)
			}
		case "crawl-delay":
			if current == -1 {
				continue
			}
			if seconds, err := strconv.ParseFloat(value, 64); err == nil && seconds > 0 {
				delay := time.Duration(seconds * float64(time.Second))
				if delay > groups[current].delay {
					groups[current].delay = delay
				}
			}
		}
	}
	return groups
}

func compileRobotsRule(allow bool, pattern string) (robotsRule, bool) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return robotsRule{}, false
	}
	if !strings.HasPrefix(pattern, "/") {
		pattern = "/" + pattern
	}
	anchored := strings.HasSuffix(pattern, "$")
	if anchored {
		pattern = strings.TrimSuffix(pattern, "$")
	}
	expr := "^" + strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*")
	if anchored {
		expr += "$"
	} else {
		expr += ".*$"
	}
	compiled, err := regexp.Compile(expr)
	if err != nil {
		return robotsRule{}, false
	}
	return robotsRule{allow: allow, pattern: compiled, raw: pattern, length: len(pattern)}, true
}

func (r *robotsRules) evaluate(userAgent string, target *url.URL) robotsDecision {
	if r == nil || r.deferred {
		return robotsDecision{allowed: r != nil && r.deferred == false}
	}
	agent := strings.ToLower(strings.TrimSpace(strings.Split(userAgent, "/")[0]))
	var selected []robotsGroup
	for _, group := range r.groups {
		for _, item := range group.agents {
			if item == agent && item != "*" {
				selected = append(selected, group)
				break
			}
		}
	}
	if len(selected) == 0 {
		for _, group := range r.groups {
			for _, item := range group.agents {
				if item == "*" {
					selected = append(selected, group)
					break
				}
			}
		}
	}
	path := target.EscapedPath()
	if path == "" {
		path = "/"
	}
	if target.RawQuery != "" {
		path += "?" + target.RawQuery
	}
	decision := robotsDecision{allowed: true}
	bestLength := -1
	for _, group := range selected {
		if group.delay > decision.delay {
			decision.delay = group.delay
		}
		for _, rule := range group.rules {
			if !rule.pattern.MatchString(path) {
				continue
			}
			if rule.length > bestLength || (rule.length == bestLength && rule.allow) {
				bestLength = rule.length
				decision.allowed = rule.allow
				decision.matched = rule.raw
			}
		}
	}
	return decision
}

func robotsOrigin(target string) string {
	parsed, err := url.Parse(target)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return fmt.Sprintf("%s://%s", parsed.Scheme, parsed.Host)
}

func (d robotsDecision) String() string {
	if d.allowed {
		return "allow"
	}
	return "disallow:" + d.matched
}
