package web

import (
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

const (
	cloudflareEdge = "cloudflare"
	edgeOne        = "edgeone"
)

type trustedEdge struct {
	prefix   netip.Prefix
	provider string
}

// SetTrustedEdges 仅在装配时调用。直连网关须先认证本站回源并清洗或覆盖各信号头。
// 公共 CDN 地址段本身不能证明请求经过本站策略。更新失败保留原配置。
func (r *Router) SetTrustedEdges(cloudflare, edgeone []string) error {
	var edges []trustedEdge
	for _, group := range []struct {
		provider string
		cidrs    []string
	}{{cloudflareEdge, cloudflare}, {edgeOne, edgeone}} {
		for _, raw := range group.cidrs {
			p, err := netip.ParsePrefix(strings.TrimSpace(raw))
			if err != nil || p.Bits() == 0 || p.Addr().Is4In6() || p != p.Masked() {
				return fmt.Errorf("web: %s 回源网段无效 %q", group.provider, raw)
			}
			for _, other := range edges {
				if p.Overlaps(other.prefix) {
					return fmt.Errorf("web: 回源网段 %s 与 %s 重叠", p, other.prefix)
				}
			}
			edges = append(edges, trustedEdge{p, group.provider})
		}
	}
	if r.hooks == nil {
		r.hooks = &routerHooks{}
	}
	r.hooks.trustedEdges = edges
	return nil
}

func (c *Ctx) edgeProvider(peer netip.Addr) string {
	for _, edge := range c.hooks.trustedEdges {
		if edge.prefix.Contains(peer) {
			return edge.provider
		}
	}
	return ""
}

func edgeHeader(h http.Header, key string) string {
	values := h.Values(key)
	if len(values) != 1 || len(values[0]) > 128 {
		return ""
	}
	return strings.TrimSpace(values[0])
}

func edgeClientIP(h http.Header, provider string) (netip.Addr, bool) {
	key := "CF-Connecting-IP"
	if provider == edgeOne {
		key = "EO-Connecting-IP"
	}
	ip, err := netip.ParseAddr(edgeHeader(h, key))
	return ip.Unmap(), err == nil && ip.Zone() == "" && ip.Unmap().IsGlobalUnicast()
}

// EdgeSignals 只提供风险线索，不代表鉴权结果。指纹仅供短期聚合，禁止原样持久化。
// BotScore 为 Cloudflare 的 1–99，EdgeOne 仅把明确的 evil_bot 归入 1，0 表示无可用评级。
type EdgeSignals struct {
	Provider, Fingerprint, TraceID string
	BotScore                       int
}

var (
	edgeTrace = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	edgeJA3   = regexp.MustCompile(`^[a-f0-9]{32}$`)
	edgeJA4   = regexp.MustCompile(`^[a-z0-9]{10}_[a-f0-9]{12}_[a-f0-9]{12}$`)
	edgeScore = regexp.MustCompile(`^[1-9][0-9]?$`)
)

// TrustedEdge 仅在直连来源和对应客户端地址均有效时返回服务商。静态读取不解析指纹。
func (c *Ctx) TrustedEdge() string {
	if c.req == nil || c.hooks == nil || len(c.hooks.trustedEdges) == 0 {
		return ""
	}
	peer, ok := parsePeerIP(c.req.RemoteAddr)
	if !ok {
		return ""
	}
	provider := c.edgeProvider(peer)
	if provider == "" {
		return ""
	}
	h := c.req.Header
	if _, ok := edgeClientIP(h, provider); !ok {
		return ""
	}
	return provider
}

// EdgeSignals 仅对可信来源读取信号。
func (c *Ctx) EdgeSignals() EdgeSignals {
	provider := c.TrustedEdge()
	if provider == "" {
		return EdgeSignals{}
	}
	h := c.req.Header
	s := EdgeSignals{Provider: provider}
	if provider == cloudflareEdge {
		s.TraceID = edgeHeader(h, "CF-Ray")
		if fp := edgeHeader(h, "X-Gowp-JA4"); edgeJA4.MatchString(fp) {
			s.Fingerprint = fp
		}
		if score := edgeHeader(h, "X-Gowp-Bot-Score"); edgeScore.MatchString(score) {
			if n, err := strconv.Atoi(score); err == nil {
				s.BotScore = n
			}
		}
	} else {
		s.TraceID = edgeHeader(h, "EO-LOG-UUID")
		s.Fingerprint = edgeOneFingerprint(edgeHeader(h, "EO-Bot-Fingerprint"))
		if edgeHeader(h, "EO-Bot-Intelligence") == `bot_rating="evil_bot"` {
			s.BotScore = 1
		}
	}
	if !edgeTrace.MatchString(s.TraceID) {
		s.TraceID = ""
	}
	return s
}

// 仅接受 EdgeOne 已声明的 JA3、JA4 引号字典子集。重复键、异常值均丢弃。
func edgeOneFingerprint(raw string) string {
	var ja3, ja4 string
	for member := range strings.SplitSeq(raw, ",") {
		key, v, ok := strings.Cut(strings.TrimSpace(member), `="`)
		if !ok || len(v) < 2 || v[len(v)-1] != '"' {
			return ""
		}
		v = v[:len(v)-1]
		switch {
		case key == "ja3" && ja3 == "" && edgeJA3.MatchString(v):
			ja3 = v
		case key == "ja4" && ja4 == "" && edgeJA4.MatchString(v):
			ja4 = v
		default:
			return ""
		}
	}
	if ja4 != "" {
		return ja4
	}
	return ja3
}
