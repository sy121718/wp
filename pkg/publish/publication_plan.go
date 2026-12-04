package publish

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"
)

// PublicationPlan 是本次发布冻结的站点语言与引用快照。
type PublicationPlan struct {
	SiteLangs []string `json:"siteLangs"`

	DefaultLang string `json:"defaultLang"`

	References *ReferenceSnapshot `json:"references,omitempty"`

	// I18n 冻结本次发布的系统词条版本；L10n 冻结实体译文（只含已审生效值）。
	I18n *I18nSnapshot `json:"i18n,omitempty"`
	L10n *L10nSnapshot `json:"l10n,omitempty"`

	// Routes 冻结本批「实体 + 语种 → 规范完整路径」，编译全程只读它。
	Routes *RouteMapSnapshot `json:"routes,omitempty"`

	// Redirects 冻结本批激活要写出的 301 集合；激活期只读，不再现算。
	Redirects *RedirectPlan `json:"redirects,omitempty"`
}

func (p PublicationPlan) Empty() bool {
	return len(p.normalizedLangs()) == 0 && strings.TrimSpace(p.DefaultLang) == ""
}

func (p PublicationPlan) Normalize() PublicationPlan {
	return PublicationPlan{
		SiteLangs:   p.normalizedLangs(),
		DefaultLang: strings.TrimSpace(p.DefaultLang),
		References:  p.References.Clone(),
		I18n:        p.I18n.Clone(),
		L10n:        p.L10n.Clone(),
		Routes:      p.Routes.Clone(),
		Redirects:   p.Redirects.Clone(),
	}
}

func (p PublicationPlan) normalizedLangs() []string {
	if len(p.SiteLangs) == 0 {
		return nil
	}
	out := make([]string, 0, len(p.SiteLangs))
	seen := make(map[string]bool, len(p.SiteLangs))
	for _, raw := range p.SiteLangs {
		lang := strings.TrimSpace(raw)
		if lang == "" || seen[lang] {
			continue
		}
		seen[lang] = true
		out = append(out, lang)
	}
	return out
}

func (p PublicationPlan) Hash() string {
	data, err := json.Marshal(p.Normalize())
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (p PublicationPlan) String() string {
	n := p.Normalize()
	if n.Empty() {
		return "(未冻结)"
	}
	return fmt.Sprintf("siteLangs=%s default=%s", strings.Join(n.SiteLangs, ","), n.DefaultLang)
}
