package maildto

import (
	"net/url"
	"strings"

	json "go_wp/pkg/jsonx"
)

// SaveTemplateReq 是模板编辑器保存正文时的请求。
type SaveTemplateReq struct {
	TemplateKey string `json:"templateKey"`
	Locale      string `json:"locale"`
	Name        string `json:"name"`
	Subject     string `json:"subject"`
	BodyHTML    string `json:"bodyHtml"`
	BodyText    string `json:"bodyText"`

	BodyJSON json.RawMessage `json:"bodyJson"`

	Variables  []string `json:"variables"`
	OperatorID uint64   `json:"-" form:"-"`

	// BaseVersion 是编辑时的基线版本；>0 时做乐观锁，不一致返回 409。
	BaseVersion int64 `json:"baseVersion"`
}

func (r *SaveTemplateReq) BindForm(v url.Values) error {
	raw := strings.TrimSpace(v.Get("body_json"))
	if raw == "" {
		return nil
	}
	r.BodyJSON = json.RawMessage(raw)
	return nil
}

type SendTemplateReq struct {
	Subject     string
	TemplateKey string
	Locale      string
	To          string
	Vars        map[string]any

	AccountID uint64

	// Purpose 显式声明业务用途：营销（注入追踪与退订）或事务（不注入）。
	// 空值按事务处理，不让调用方靠账号猜测。
	Purpose string

	CampaignID uint64
	ContactID  uint64
	OperatorID uint64
}
