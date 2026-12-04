package publish

import (
	"fmt"
	"sort"
	"strings"
)

// 语言前缀保留字：slug 不得与站点语言短码撞车，否则 all_prefix 方案下
// 会出现 /en/en/... 这种无法区分语言与内容的路径。
func reservedSlugSegments() map[string]bool {
	segs := map[string]bool{
		"index": true,
	}
	for _, rp := range reservedPrefixes {
		segs[strings.TrimPrefix(rp, "/")] = true
	}
	return segs
}

// SlugPolicy 是 slug 归一化与保留前缀校验的上下文。
//
// 路径所有权仍归 page_routes(project_id, path)：本策略只做语法、保留字与
// 语言前缀的**编辑态**校验，不做任何唯一性裁决。
type SlugPolicy struct {
	Rule  LangURLRule
	Langs []string
}

// Validate 归一化 slug 并返回局部片段（不含首尾斜杠，多段用 "/" 分隔）。
//
// 归一化：去首尾空白与斜杠、连续斜杠折叠、整段小写。校验：至少一段、
// 每段仅 [a-z0-9_-]、段数上限、首段不得是系统保留字或站点语言短码。
func (p SlugPolicy) Validate(raw string) (string, error) {
	slug := strings.TrimSpace(raw)
	slug = strings.Trim(slug, "/")
	if slug == "" {
		return "", fmt.Errorf("slug 不能为空")
	}
	parts := strings.Split(slug, "/")
	if len(parts) > maxSlugSegments {
		return "", fmt.Errorf("slug 段数超过上限 %d: %q", maxSlugSegments, raw)
	}
	reserved := reservedSlugSegments()
	langCodes := p.langCodes()
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		seg := strings.ToLower(strings.TrimSpace(part))
		if seg == "" {
			continue
		}
		if len([]rune(seg)) > maxSlugSegmentLen {
			return "", fmt.Errorf("slug 单段超过 %d 字符: %q", maxSlugSegmentLen, seg)
		}
		for _, r := range seg {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			default:
				return "", fmt.Errorf("slug 含非法字符 %q: %q（仅允许字母、数字、- 与 _）", r, raw)
			}
		}
		out = append(out, seg)
	}
	if len(out) == 0 {
		return "", fmt.Errorf("slug 不能为空")
	}
	head := out[0]
	if reserved[head] {
		return "", fmt.Errorf("slug 首段 %q 是系统保留路径", head)
	}
	if langCodes[head] {
		return "", fmt.Errorf("slug 首段 %q 与站点语言短码冲突", head)
	}
	// 返回局部片段（不含首尾斜杠），与 sys_localization 的 slug 槽位取值一致；
	// URLResolver.Logical 负责补前导斜杠。
	return strings.Join(out, "/"), nil
}

const (
	maxSlugSegments   = 6
	maxSlugSegmentLen = 80
)

func (p SlugPolicy) langCodes() map[string]bool {
	inPolicy := make(map[string]bool, len(p.Langs)+1)
	for _, lang := range p.Langs {
		if code := p.Rule.URLCode(lang); code != "" {
			inPolicy[code] = true
		}
	}
	if p.Rule.DefaultLang != "" {
		if code := p.Rule.URLCode(p.Rule.DefaultLang); code != "" {
			inPolicy[code] = true
		}
	}
	return inPolicy
}

// URLResolver 按站点语言 URL 方案与多语种 slug 覆写解析规范完整路径。
//
// 未覆写某语种的 slug 时回退主语言逻辑路径（defaultPath），
// 这就是「主语言 slug 是默认值、译文只覆写自己那一份」的落点。
type URLResolver struct {
	Rule LangURLRule

	DefaultLang string

	// Slugs 是 lang → 逻辑路径（"about-us" 或 "/about-us"）的覆写表。
	//
	// 只装已审生效值：草稿 slug 绝不参与构建。
	Slugs map[string]string
}

// NewURLResolver 构造解析器；slugs 会被复制，调用方后续修改不影响解析。
func NewURLResolver(rule LangURLRule, defaultLang string, slugs map[string]string) URLResolver {
	out := URLResolver{Rule: rule, DefaultLang: strings.TrimSpace(defaultLang), Slugs: nil}
	if out.DefaultLang == "" {
		out.DefaultLang = strings.TrimSpace(rule.DefaultLang)
	}
	if len(slugs) > 0 {
		out.Slugs = make(map[string]string, len(slugs))
		for k, v := range slugs {
			out.Slugs[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

// Logical 返回某语种生效的逻辑路径：有覆写用覆写，否则回退主语言路径。
func (r URLResolver) Logical(lang, defaultPath string) string {
	if slug := strings.TrimSpace(r.Slugs[strings.TrimSpace(lang)]); slug != "" {
		if !strings.HasPrefix(slug, "/") {
			slug = "/" + slug
		}
		return slug
	}
	return strings.TrimSpace(defaultPath)
}

// Resolve 解析某语种的规范完整路径（含语言前缀策略）。
func (r URLResolver) Resolve(lang, defaultPath string) (string, error) {
	return r.Rule.Path(lang, r.Logical(lang, defaultPath))
}

// IsTranslated 报告该语种是否覆写了 slug（用于判定是否需要 hreflang 互链）。
func (r URLResolver) IsTranslated(lang string) bool {
	return strings.TrimSpace(r.Slugs[strings.TrimSpace(lang)]) != ""
}

// Alternatives 返回参与解析的全部语种路径（语种升序），供 canonical 之外的
// hreflang 与语言切换器使用；主语言在前，其余按字典序。
func (r URLResolver) Alternatives(langs []string, defaultPath string) ([]RouteEntry, error) {
	out := make([]RouteEntry, 0, len(langs))
	seen := make(map[string]bool, len(langs))
	for _, raw := range langs {
		lang := strings.TrimSpace(raw)
		if lang == "" || seen[lang] {
			continue
		}
		seen[lang] = true
		path, err := r.Resolve(lang, defaultPath)
		if err != nil {
			return nil, err
		}
		out = append(out, RouteEntry{Lang: lang, Path: path})
	}
	sort.SliceStable(out, func(i, j int) bool {
		di := strings.EqualFold(out[i].Lang, r.DefaultLang)
		dj := strings.EqualFold(out[j].Lang, r.DefaultLang)
		if di != dj {
			return di
		}
		return out[i].Lang < out[j].Lang
	})
	return out, nil
}
