package pathkit

import (
	"errors"
	"fmt"
	"strings"
)

// MaxRoutePathLen 是已发布路由路径的长度上限。
const MaxRoutePathLen = 500

// MaxPatternLen 是站点 URL 规则（详情页路径模式）自身的长度上限。
const MaxPatternLen = 120

// 站点详情路径模式里的占位符。
const (
	PlaceholderSlug = "{slug}"
	PlaceholderID   = "{id}"
)

// ValidatePattern 的错误码。错误句归词条，上层按错误码映射成业务错误键。
var (
	ErrPatternEmpty         = errors.New("路径模式不能为空")
	ErrPatternTooLong       = errors.New("路径模式过长")
	ErrPatternNotAbsolute   = errors.New("路径模式必须以 / 开头")
	ErrPatternHasQuery      = errors.New("路径模式不能包含 ? 或 #")
	ErrPatternBadChar       = errors.New("路径模式只能包含字母、数字与 - _ . / { }")
	ErrPatternNoPlaceholder = errors.New("路径模式必须包含 {slug} 或 {id}")
)

// NormalizeRoutePath 校验并归一已发布路由路径：以 / 开头、无重复分隔符、无尾斜杠，
// 拒绝空白、控制字符、查询串、引号与路径穿越。
func NormalizeRoutePath(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("路径不能为空")
	}
	if !strings.HasPrefix(raw, "/") {
		return "", fmt.Errorf("路径必须以 / 开头: %q", raw)
	}
	for _, r := range raw {
		switch {
		case r == '\\':
			return "", fmt.Errorf("路径含非法字符: %q", raw)
		case r < 0x20 || r == 0x7f:
			return "", fmt.Errorf("路径含控制字符: %q", raw)
		case r == ' ':
			return "", fmt.Errorf("路径含空格: %q", raw)
		case r == '?' || r == '#':
			return "", fmt.Errorf("路径含查询串或锚点: %q", raw)
		case r == '"' || r == '\'':
			return "", fmt.Errorf("路径含引号: %q", raw)
		}
	}

	if raw == "/" {
		return "/", nil
	}
	p := strings.TrimSuffix(raw, "/")
	if p == "" {
		return "", fmt.Errorf("路径含重复分隔符: %q", raw)
	}
	if len(p) > MaxRoutePathLen {
		return "", fmt.Errorf("路径过长（最大 %d 字符）: %q", MaxRoutePathLen, raw)
	}

	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for _, seg := range segs {
		if seg == "" {
			return "", fmt.Errorf("路径含重复分隔符: %q", raw)
		}
		if seg == "." || seg == ".." || strings.Contains(strings.ToLower(seg), "%2e") {
			return "", fmt.Errorf("路径含非法段 %q（拒绝路径穿越）: %q", seg, raw)
		}
	}

	if p == "/index" || p == "/index.html" {
		return "/", nil
	}
	return p, nil
}

// MatchKey 把路由路径归一成查表键：去空白与尾斜杠。
func MatchKey(p string) string {
	return strings.TrimRight(strings.TrimSpace(p), "/")
}

// NormalizeSitePath 把站点 URL 路径归一成「以 / 开头、无重复斜杠、无尾斜杠」。
//
// 纯字符串处理：不判站点语义、不读工程配置。空串原样返回空串，
// 调用方可据此判断「未填写」与「已填写但归一后为空」的区别。
func NormalizeSitePath(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	return strings.TrimRight(p, "/")
}

// ValidatePattern 校验站点 URL 规则（详情页路径模式）。
//
// 只容纳 ASCII 字母数字与 - _ . / 与占位符花括号：中文、空格、查询串都不接受，
// 因为它们要进已发布路由路径。模式必须含 {slug} 或 {id}，否则所有内容指向同一路径。
func ValidatePattern(pattern string) error {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return ErrPatternEmpty
	}
	if len(p) > MaxPatternLen {
		return ErrPatternTooLong
	}
	if !strings.HasPrefix(p, "/") {
		return ErrPatternNotAbsolute
	}
	if strings.ContainsAny(p, "?#") {
		return ErrPatternHasQuery
	}
	for _, r := range p {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '/' || r == '-' || r == '_' || r == '.':
		case r == '{' || r == '}':
		default:
			return ErrPatternBadChar
		}
	}
	if !strings.Contains(p, PlaceholderSlug) && !strings.Contains(p, PlaceholderID) {
		return ErrPatternNoPlaceholder
	}
	return nil
}

// RenderPattern 把 slug / id 填进路径模式并归一为站点路径；slug 为空时退用 id。
// 模式为空返回空串（调用方据此判断该种类没有公开详情页）。
func RenderPattern(pattern, slug, id string) string {
	if strings.TrimSpace(pattern) == "" {
		return ""
	}
	slug = strings.TrimSpace(slug)
	id = strings.TrimSpace(id)
	if slug == "" {
		slug = id
	}
	out := strings.ReplaceAll(pattern, PlaceholderSlug, slug)
	out = strings.ReplaceAll(out, PlaceholderID, id)
	return NormalizeSitePath(out)
}
