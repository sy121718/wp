package seoservice

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// SiteSEOPolicy 是工程默认 + 站点覆盖解析后的生效 SEO 策略（S02）。
type SiteSEOPolicy struct {
	Mode                 string   `json:"mode"` // fast | standard | deep
	Source               string   `json:"source"` // site_override | project_default | factory_default
	ExternalCallsAllowed bool     `json:"externalCallsAllowed"`
	UnverifiedItems      []string `json:"unverifiedItems,omitempty"`
}

func ResolveSiteSEOPolicy(projectDefault, siteOverride string, externalPaidEnabled bool) SiteSEOPolicy {
	mode := "standard"
	source := "factory_default"
	switch strings.ToLower(strings.TrimSpace(projectDefault)) {
	case "fast", "standard", "deep":
		mode = strings.ToLower(strings.TrimSpace(projectDefault))
		source = "project_default"
	}
	switch strings.ToLower(strings.TrimSpace(siteOverride)) {
	case "fast", "standard", "deep":
		mode = strings.ToLower(strings.TrimSpace(siteOverride))
		source = "site_override"
	}
	p := SiteSEOPolicy{Mode: mode, Source: source, ExternalCallsAllowed: externalPaidEnabled && mode == "deep"}
	if mode == "deep" && !externalPaidEnabled {
		p.UnverifiedItems = []string{"serp_live_rank", "competitor_traffic", "search_volume"}
	}
	return p
}

// KeywordOwnershipResult 描述关键词归属与重复风险评估（S03）。
type KeywordOwnershipResult struct {
	Keyword         string `json:"keyword"`
	Intent          string `json:"intent"`
	ExistingURL     string `json:"existingUrl,omitempty"`
	DuplicateRisk   bool   `json:"duplicateRisk"`
	RecommendedType string `json:"recommendedType"`
	Advice          string `json:"advice"`
}

func CheckKeywordOwnership(existingURLs map[string]string, keyword, intent string) KeywordOwnershipResult {
	kw := strings.TrimSpace(keyword)
	it := strings.ToLower(strings.TrimSpace(intent))
	res := KeywordOwnershipResult{Keyword: kw, Intent: it}
	for k, u := range existingURLs {
		if strings.EqualFold(strings.TrimSpace(k), kw) && strings.TrimSpace(u) != "" {
			res.ExistingURL = u
			res.DuplicateRisk = true
			res.RecommendedType = "update_existing"
			res.Advice = "duplicate_risk_prefer_update_keep_user_choice"
			return res
		}
	}
	switch {
	case strings.Contains(it, "compar"):
		res.RecommendedType = "comparison_article"
	case strings.Contains(it, "tutorial") || strings.Contains(it, "how"):
		res.RecommendedType = "tutorial_article"
	default:
		res.RecommendedType = "landing_page"
	}
	res.Advice = "ok_to_create"
	return res
}

// ContentAuditInput 是独立只读内容审核器的输入（不含写作者自评、无写工具，S06）。
type ContentAuditInput struct {
	DraftText        string
	VerifiedSources  []string
	ForbiddenURLs    []string
	Attempt          int
	MaxAutoRevisions int
}

type ContentAuditFinding struct {
	Location   string `json:"location"`
	Reason     string `json:"reason"`
	Evidence   string `json:"evidence"`
	Suggestion string `json:"suggestion"`
}

type ContentAuditResult struct {
	Verdict           string                `json:"verdict"` // approved | needs_revision | rejected
	DraftHash         string                `json:"draftHash"`
	CanAIPublish      bool                  `json:"canAiPublish"`
	HandOffToHuman    bool                  `json:"handOffToHuman"`
	ReadOnlyEnforced  bool                  `json:"readOnlyEnforced"`
	Findings          []ContentAuditFinding `json:"findings"`
}

var unverifiedClaimKeywords = []string{"实测", "实验室数据", "提升300%", "销量第一", "全网最低", "包治"}

// AuditContentCandidate 执行独立只读审核：检测虚构实测/功效、禁引对象并控制自动修订上限（S06/S07）。
func AuditContentCandidate(in ContentAuditInput) ContentAuditResult {
	sum := sha256.Sum256([]byte(in.DraftText))
	hash := hex.EncodeToString(sum[:])
	sourcesJoined := strings.ToLower(strings.Join(in.VerifiedSources, "\n"))
	findings := make([]ContentAuditFinding, 0)

	for _, kw := range unverifiedClaimKeywords {
		if strings.Contains(in.DraftText, kw) && !strings.Contains(sourcesJoined, strings.ToLower(kw)) {
			findings = append(findings, ContentAuditFinding{
				Location:   "body:" + kw,
				Reason:     "unsupported_claim",
				Evidence:   "claim not present in verified sources",
				Suggestion: "remove_or_cite_verified_source",
			})
		}
	}
	for _, fu := range in.ForbiddenURLs {
		fu = strings.TrimSpace(fu)
		if fu != "" && strings.Contains(in.DraftText, fu) {
			findings = append(findings, ContentAuditFinding{
				Location:   "link:" + fu,
				Reason:     "forbidden_reference",
				Evidence:   "url is disabled, isolated or cross-site",
				Suggestion: "remove_forbidden_link",
			})
		}
	}

	maxRev := in.MaxAutoRevisions
	if maxRev <= 0 {
		maxRev = 3
	}
	res := ContentAuditResult{
		DraftHash:        hash,
		ReadOnlyEnforced: true,
		Findings:         findings,
	}
	if len(findings) == 0 {
		res.Verdict = "approved"
		res.CanAIPublish = true
		return res
	}
	if in.Attempt >= maxRev {
		res.Verdict = "needs_revision"
		res.CanAIPublish = false
		res.HandOffToHuman = true
		return res
	}
	res.Verdict = "needs_revision"
	res.CanAIPublish = false
	return res
}

// IsAuditStillValid 判断旧审核结论在草稿变更后是否仍有效（变更即失效，S06）。
func IsAuditStillValid(audit ContentAuditResult, currentDraftText string) bool {
	if audit.Verdict != "approved" || !audit.CanAIPublish {
		return false
	}
	sum := sha256.Sum256([]byte(currentDraftText))
	return audit.DraftHash == hex.EncodeToString(sum[:])
}

// SEOPanelItem 是 SEO 面板单项检查结果（S09/S10/S11）。
type SEOPanelItem struct {
	Key    string `json:"key"`
	Status string `json:"status"` // pass | suggest | block | unchecked | na
	Source string `json:"source"`
	Scope  string `json:"scope"` // draft | published
	Detail string `json:"detail,omitempty"`
}

type SEOPanelInput struct {
	Scope         string // draft | published
	Title         string
	Description   string
	DuplicateTit  bool
	Indexable     bool
	Canonical     string
	ExpectedHost  string
	JSONLDCount   int
	MissingAlt    int
	BrokenLinks   int
	HasHreflang   bool
	MultiLang     bool
	SitemapSynced bool
}

type SEOPanelReport struct {
	Scope   string         `json:"scope"`
	Version string         `json:"version"`
	Items   []SEOPanelItem `json:"items"`
}

func InspectSEOPanel(in SEOPanelInput) SEOPanelReport {
	scope := "draft"
	if in.Scope == "published" {
		scope = "published"
	}
	items := []SEOPanelItem{
		{Key: "title", Status: boolStatus(strings.TrimSpace(in.Title) != "" && !in.DuplicateTit, "block"), Source: "rules", Scope: scope},
		{Key: "description", Status: boolStatus(strings.TrimSpace(in.Description) != "", "suggest"), Source: "rules", Scope: scope},
		{Key: "image_alt", Status: boolStatus(in.MissingAlt == 0, "suggest"), Source: "rules", Scope: scope},
		{Key: "internal_links", Status: boolStatus(in.BrokenLinks == 0, "block"), Source: "rules", Scope: scope},
		{Key: "indexability", Status: func() string {
			if !in.Indexable {
				return "na"
			}
			return "pass"
		}(), Source: "rules", Scope: scope},
		{Key: "canonical", Status: func() string {
			if in.Canonical == "" {
				return "unchecked"
			}
			if in.ExpectedHost != "" && !strings.Contains(in.Canonical, in.ExpectedHost) {
				return "block"
			}
			return "pass"
		}(), Source: "rules", Scope: scope},
		{Key: "hreflang", Status: func() string {
			if !in.MultiLang {
				return "na"
			}
			return boolStatus(in.HasHreflang, "suggest")
		}(), Source: "rules", Scope: scope},
		{Key: "json_ld", Status: func() string {
			if in.JSONLDCount > 1 {
				return "block"
			}
			if in.JSONLDCount == 0 {
				return "suggest"
			}
			return "pass"
		}(), Source: "rules", Scope: scope},
		{Key: "sitemap", Status: func() string {
			if scope == "draft" {
				return "unchecked"
			}
			return boolStatus(in.SitemapSynced, "suggest")
		}(), Source: "published_patrol", Scope: scope},
	}
	return SEOPanelReport{Scope: scope, Version: "1.0.0", Items: items}
}

func boolStatus(ok bool, failStatus string) string {
	if ok {
		return "pass"
	}
	return failStatus
}
