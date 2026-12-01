package mailservice

import (
	"strings"
	"time"
)

// RiskPolicy 是发送风控的账号级阈值；零值表示该项不启用。
type RiskPolicy struct {
	// DailyLimit 是账号日发送上限（0 = 不启用）。
	DailyLimit int
	// BounceBreakPct 是 24 小时退信率熔断阈值（百分比，0 = 不启用）。
	BounceBreakPct int
	// BounceMinSample 是熔断生效的最小样本量（默认 50）。
	BounceMinSample int
	// DomainGap 是同一收件域的最小发送间隔（营销默认 0 = 不启用）。
	DomainGap time.Duration
}

// RiskInput 是风控判定的输入（纯数据，便于表驱动测试）。
type RiskInput struct {
	// SentToday 是账号当天的发送量。
	SentToday int
	// Sent24h / Bounced24h 是近 24 小时的发送量与退信量。
	Sent24h    int
	Bounced24h int
	// LastSentToDomain 是同一收件域最近一次发送时刻；零值表示没发过。
	LastSentToDomain time.Time
	// To 是本次收件地址（取域名）。
	To string
	// Duplicate 表示本次（账号+收件人+规范化主题）在窗口内已发过。
	Duplicate bool
	// Now 是判定基准时刻。
	Now time.Time
	// Policy 是账号级阈值。
	Policy RiskPolicy
}

// RiskDecision 是风控判定结论：Allow 或 Deny + 原因 key（文案由模板取词）。
type RiskDecision struct {
	Allow  bool
	Reason string
}

// 风控原因 key：只存 key，不存成品句。
const (
	RiskReasonDailyLimit  = "mailRiskDailyLimit"
	RiskReasonBounceBreak = "mailRiskBounceBreak"
	RiskReasonDomainGap   = "mailRiskDomainGap"
	RiskReasonDuplicate   = "mailRiskDuplicate"
)

// CheckRisk 是纯函数：按账号阈值与统计事实判定本次发送放行或拒绝。
func CheckRisk(in RiskInput) RiskDecision {
	p := in.Policy
	if p.BounceBreakPct > 0 {
		minSample := p.BounceMinSample
		if minSample <= 0 {
			minSample = 50
		}
		if in.Sent24h >= minSample {
			// 退信率 = 退信数 / 发送数 * 100，用整数比较避免浮点误差。
			if in.Bounced24h*100 >= p.BounceBreakPct*in.Sent24h {
				return RiskDecision{Reason: RiskReasonBounceBreak}
			}
		}
	}
	if in.Duplicate {
		return RiskDecision{Reason: RiskReasonDuplicate}
	}
	if p.DailyLimit > 0 && in.SentToday >= p.DailyLimit {
		return RiskDecision{Reason: RiskReasonDailyLimit}
	}
	if p.DomainGap > 0 && !in.LastSentToDomain.IsZero() {
		if in.Now.Sub(in.LastSentToDomain) < p.DomainGap {
			return RiskDecision{Reason: RiskReasonDomainGap}
		}
	}
	return RiskDecision{Allow: true}
}

// NormalizeSubject 是去重键的规范化主题：去 Re:/Fwd:/FW: 前缀并小写、压缩空白。
func NormalizeSubject(subject string) string {
	s := strings.TrimSpace(strings.ToLower(subject))
	for {
		trimmed := s
		for _, prefix := range []string{"re:", "fw:", "fwd:"} {
			if strings.HasPrefix(trimmed, prefix) {
				trimmed = strings.TrimSpace(trimmed[len(prefix):])
			}
		}
		if trimmed == s {
			break
		}
		s = trimmed
	}
	return strings.Join(strings.Fields(s), " ")
}

// EmailDomain 取收件地址的域名（小写）；无 @ 时返回空串。
func EmailDomain(email string) string {
	at := strings.LastIndex(strings.TrimSpace(email), "@")
	if at < 0 || at == len(email)-1 {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(email[at+1:]))
}

// RiskDuplicateKey 是去重键：account|to|规范化主题。
func RiskDuplicateKey(accountID uint64, to, subject string) string {
	return strings.Join([]string{uintToString(accountID), strings.ToLower(strings.TrimSpace(to)), NormalizeSubject(subject)}, "|")
}

func uintToString(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
