package aiservice

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	aimodel "go_wp/internal/module/ai/model"
)

const (
	defaultSuggestedPromptLimit = 4
	suggestHistoryFetchLimit    = 40
	suggestMemoryFetchLimit     = 30
	suggestMaxFrequentGoals     = 2
	suggestMaxPreferredMemories = 2
	suggestMinGoalRunes         = 4
	suggestMaxGoalRunes         = 48
	suggestMinMemKeyRunes       = 2
	suggestMaxMemKeyRunes       = 24
	suggestMaxMemTotalRunes     = 42
)

var (
	suggestSpaceRe = regexp.MustCompile(`\s+`)
	suggestUUIDRe  = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	suggestLongHex = regexp.MustCompile(`(?i)\b[0-9a-f]{24,}\b`)
)

func normalizeSuggestionText(raw string) string {
	return strings.TrimSpace(suggestSpaceRe.ReplaceAllString(raw, " "))
}

func isFilteredSuggestionCommand(s string) bool {
	switch strings.ToLower(s) {
	case "查看记忆", "查看计划", "停止计划", "view memories", "view schedules", "stop schedule":
		return true
	default:
		return false
	}
}

func isValidGoalSuggestion(s string) bool {
	rlen := len([]rune(s))
	if rlen < suggestMinGoalRunes || rlen > suggestMaxGoalRunes {
		return false
	}
	if isFilteredSuggestionCommand(s) {
		return false
	}
	lower := strings.ToLower(s)
	if strings.Contains(lower, "http://") || strings.Contains(lower, "https://") {
		return false
	}
	if suggestUUIDRe.MatchString(s) || suggestLongHex.MatchString(s) {
		return false
	}
	if RedactSensitiveText(s) != s {
		return false
	}
	return true
}

func formatMemorySuggestion(r aimodel.Memory) (string, bool) {
	if isProjectBackground(r) {
		return "", false
	}
	rawKey := normalizeSuggestionText(r.MemoryKey)
	rawContent := normalizeSuggestionText(r.Content)
	if rawKey == "" || rawContent == "" {
		return "", false
	}
	if RedactSensitiveText(rawKey+" = "+rawContent) != rawKey+" = "+rawContent {
		return "", false
	}
	key := rawKey
	if strings.HasPrefix(key, "经验/") {
		key = strings.TrimSpace(strings.TrimPrefix(key, "经验/"))
	} else if strings.HasPrefix(key, "事实/") {
		key = strings.TrimSpace(strings.TrimPrefix(key, "事实/"))
	}
	keyRunes := []rune(key)
	if len(keyRunes) < suggestMinMemKeyRunes || len(keyRunes) > suggestMaxMemKeyRunes {
		return "", false
	}
	const sep = "："
	avail := suggestMaxMemTotalRunes - len(keyRunes) - len([]rune(sep))
	if avail < 2 {
		return "", false
	}
	contentRunes := []rune(rawContent)
	if len(contentRunes) > avail {
		if avail <= 1 {
			return "", false
		}
		rawContent = string(contentRunes[:avail-1]) + "…"
	}
	return key + sep + rawContent, true
}

// SuggestPrompts 基于当前用户在同工程、同站点作用域下的历史提问与个人记忆本地生成快捷建议，
// 不调用模型、不产生额外费用，也不跨账号/工程/站点回退。不足 limit 条时由模板默认胶囊补齐。
func (s *TaskService) SuggestPrompts(ctx context.Context, ownerID int64, projectID, siteID string, limit int) ([]string, error) {
	if s == nil || s.model == nil {
		return nil, nil
	}
	projectID = strings.TrimSpace(projectID)
	siteID = strings.TrimSpace(siteID)
	if ownerID <= 0 || (siteID != "" && projectID == "") {
		return nil, nil
	}
	if limit <= 0 || limit > defaultSuggestedPromptLimit {
		limit = defaultSuggestedPromptLimit
	}

	tasks, err := s.model.RecentGoalsByScope(ctx, ownerID, projectID, siteID, suggestHistoryFetchLimit)
	if err != nil {
		return nil, err
	}

	type goalAgg struct {
		text   string
		count  int
		latest time.Time
	}
	byKey := make(map[string]*goalAgg, len(tasks))
	for _, t := range tasks {
		norm := normalizeSuggestionText(t.Goal)
		if !isValidGoalSuggestion(norm) {
			continue
		}
		k := strings.ToLower(norm)
		if existing, ok := byKey[k]; ok {
			existing.count++
			if t.UpdateTime.After(existing.latest) {
				existing.latest = t.UpdateTime
				existing.text = norm
			}
			continue
		}
		byKey[k] = &goalAgg{text: norm, count: 1, latest: t.UpdateTime}
	}

	var frequentGoals, recentGoals []goalAgg
	for _, g := range byKey {
		if g.count >= 2 {
			frequentGoals = append(frequentGoals, *g)
		} else {
			recentGoals = append(recentGoals, *g)
		}
	}
	slices.SortFunc(frequentGoals, func(a, b goalAgg) int {
		if c := cmp.Compare(b.count, a.count); c != 0 {
			return c
		}
		if b.latest.After(a.latest) {
			return 1
		}
		if a.latest.After(b.latest) {
			return -1
		}
		return cmp.Compare(a.text, b.text)
	})
	slices.SortFunc(recentGoals, func(a, b goalAgg) int {
		if b.latest.After(a.latest) {
			return 1
		}
		if a.latest.After(b.latest) {
			return -1
		}
		return cmp.Compare(a.text, b.text)
	})

	var preferredMemories, otherMemories []string
	if s.assistant != nil {
		mems, merr := s.assistant.listScopeMemories(ctx, aimodel.MemoryScope{
			OwnerID:   ownerID,
			ProjectID: projectID,
			SiteID:    siteID,
		}, suggestMemoryFetchLimit)
		if merr != nil {
			return nil, merr
		}
		for _, m := range mems {
			line, ok := formatMemorySuggestion(m)
			if !ok {
				continue
			}
			if m.Category == "preference" || m.Category == "experience" {
				preferredMemories = append(preferredMemories, line)
			} else {
				otherMemories = append(otherMemories, line)
			}
		}
	}

	out := make([]string, 0, limit)
	seen := make(map[string]bool, limit)
	add := func(text string) bool {
		if len(out) >= limit {
			return false
		}
		k := strings.ToLower(strings.TrimSpace(text))
		if k == "" || seen[k] {
			return false
		}
		seen[k] = true
		out = append(out, text)
		return true
	}

	addedFreq := 0
	for _, g := range frequentGoals {
		if addedFreq >= suggestMaxFrequentGoals {
			break
		}
		if add(g.text) {
			addedFreq++
		}
	}
	addedPref := 0
	for _, m := range preferredMemories {
		if addedPref >= suggestMaxPreferredMemories {
			break
		}
		if add(m) {
			addedPref++
		}
	}
	for _, g := range recentGoals {
		if len(out) >= limit {
			break
		}
		add(g.text)
	}
	for _, g := range frequentGoals {
		if len(out) >= limit {
			break
		}
		add(g.text)
	}
	for _, m := range preferredMemories {
		if len(out) >= limit {
			break
		}
		add(m)
	}
	for _, m := range otherMemories {
		if len(out) >= limit {
			break
		}
		add(m)
	}
	return out, nil
}
