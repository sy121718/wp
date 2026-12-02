package mailservice

import (
	"errors"
	"net/textproto"
	"regexp"
	"strings"

	"go_wp/pkg/mailer"
)

// BounceClass 是退信三分类：Hard 立即退信、SoftCount 累计后转退信、SoftIgnore 不归咎收件人。
// 本任务先用于发送期错误分类；M3 的 webhook 退信分类复用同一枚举。
type BounceClass string

const (
	BounceClassNone       BounceClass = ""
	BounceClassHard       BounceClass = "hard"
	BounceClassSoftCount  BounceClass = "soft_count"
	BounceClassSoftIgnore BounceClass = "soft_ignore"
)

// userUnknownRe 匹配「收件人不存在」类 5xx 响应，判定为硬退信。
var userUnknownRe = regexp.MustCompile(`(?i)(user unknown|unknown user|no such user|recipient not found|mailbox unavailable|does not exist|invalid recipient|5\.1\.1)`)

// softIgnoreRe 匹配「邮箱满 / 内容过大 / 策略拒绝」等不归咎收件人的软退信。
var softIgnoreRe = regexp.MustCompile(`(?i)(mailbox full|quota exceeded|message too large|content rejected|spam policy|policy rejected|5\.2\.2|5\.3\.1|5\.7\.)`)

// classifyDeliveredOutcome 把发送错误收敛成一次发送的结论：
// 临时错误交给队列重试，永久错误落 failed；硬退信写抑制，软退信不写。
func classifyDeliveredOutcome(err error) DeliveredOutcome {
	if err == nil {
		return DeliveredOutcome{}
	}
	e := mailer.AsError("smtp", err)
	out := DeliveredOutcome{}
	if e == nil {
		return out
	}
	out.Kind = string(e.Kind)
	out.Message = e.Message
	if out.Message == "" && e.Err != nil {
		out.Message = e.Err.Error()
	}
	// 永久错误与配置错误都是终态：落 failed，不交给队列重试（配置错误重试也不会好）。
	out.Permanent = e.Kind == mailer.KindPermanent || e.Kind == mailer.KindConfiguration
	if e.Kind == mailer.KindPermanent {
		out.Bounce = classifyBounceClass(out.Message, e.Err)
	}
	return out
}

// classifyBounceClass 依据 5xx 文案判定退信类别：看到用户不存在类才算硬退信；
// 内容拒绝 / 邮箱满等软退信不写抑制；其余未知 5xx 默认 Hard（SMTP 永久错误本身已说明地址不可用）。
func classifyBounceClass(message string, err error) BounceClass {
	text := message
	var protoErr *textproto.Error
	if errors.As(err, &protoErr) {
		text += " " + protoErr.Msg
	}
	if softIgnoreRe.MatchString(text) {
		return BounceClassSoftIgnore
	}
	if userUnknownRe.MatchString(text) {
		return BounceClassHard
	}
	// 无 5xx 语义细节（例如普通配置错误）时不写抑制，交给上层按错误类别处理。
	return BounceClassNone
}

// IsHardBounce 判断这次发送失败是否应写抑制名单。
func (o DeliveredOutcome) IsHardBounce() bool {
	return o.Permanent && o.Bounce == BounceClassHard
}

// IsSoftIgnore 判断这次永久失败是否属于不该归咎收件人的软退信。
func (o DeliveredOutcome) IsSoftIgnore() bool {
	return o.Permanent && o.Bounce == BounceClassSoftIgnore
}

// DeliveredOutcome 是一次发送的结论。
type DeliveredOutcome struct {
	Delivered bool
	Permanent bool
	Kind      string
	Message   string
	Bounce    BounceClass
}

type temporarySendError struct{ msg string }

func (e *temporarySendError) Error() string {
	if e == nil || e.msg == "" {
		return "临时发送失败，稍后重试"
	}
	return e.msg
}

// trimText 仅在日志写入时裁剪过长错误信息，避免超出列宽。
func trimText(s string) string {
	s = strings.TrimSpace(s)
	const limit = 1000
	if len(s) > limit {
		return s[:limit]
	}
	return s
}
