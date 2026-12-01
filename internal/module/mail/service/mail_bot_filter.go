package mailservice

import (
	"regexp"
	"strings"
)

// botUAPatterns 是邮件安全扫描 / 隐私代理的常见 User-Agent 特征。
var botUAPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)googleimageproxy`),
	regexp.MustCompile(`(?i)ggpht\.com`),
	regexp.MustCompile(`(?i)yahoomailproxy`),
	regexp.MustCompile(`(?i)barracuda`),
	regexp.MustCompile(`(?i)mimecast`),
	regexp.MustCompile(`(?i)proofpoint`),
	regexp.MustCompile(`(?i)outlook-image-proxy`),
	regexp.MustCompile(`(?i)microsoft office`),
	regexp.MustCompile(`(?i)apple mail privacy`),
	regexp.MustCompile(`(?i)mail\.ru`),
	regexp.MustCompile(`(?i)bot\b`),
	regexp.MustCompile(`(?i)crawler|spider|scanner|monitor`),
}

// botClickWindow 是「邮件发出后 3 秒内点击」的机器人判定窗口。
const botClickWindow = 3

// IsBotOpen 判断一次打开是否是邮件安全代理/隐私代理扫描（按 User-Agent）。
func IsBotOpen(userAgent string) bool {
	ua := strings.TrimSpace(userAgent)
	if ua == "" {
		// 空 UA 多为脚本/预取，按机器人处理。
		return true
	}
	for _, re := range botUAPatterns {
		if re.MatchString(ua) {
			return true
		}
	}
	return false
}

// IsBotClick 判断一次点击是否是机器人：已知代理 UA，或邮件发出后 3 秒内发生。
// sentAgoSeconds 为负数/未知时只看 UA。
func IsBotClick(userAgent string, sentAgoSeconds int64) bool {
	if IsBotOpen(userAgent) {
		return true
	}
	return sentAgoSeconds >= 0 && sentAgoSeconds < botClickWindow
}
