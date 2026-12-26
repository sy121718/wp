package response

import (
	"errors"
	"net/http"
	"strings"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/web"
)

// UIMessage 是界面可展示的消息，字段和明细均只保留已完成取词的文本。
type UIMessage struct {
	Message string            `json:"-"`
	Fields  map[string]string `json:"fields,omitempty"`
	Items   []UIItem          `json:"items,omitempty"`
}

type UIItem struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Message string `json:"message"`
}

func ResolveSuccess(c *web.Ctx, key, fallback string, args ...string) string {
	if key != "" || fallback != "" {
		if out := resolveText(c, "success", facing.Msg{Key: key, Fallback: fallback, Args: args}); out != "" {
			return out
		}
	}
	if out := resolveText(c, "success", facing.Msg{Key: enums.MsgOperationSuccess, Fallback: "操作成功"}); out != "" {
		return out
	}
	return "操作成功"
}

func statusMessageKey(status int) string {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return enums.ErrInvalidParams
	case http.StatusUnauthorized:
		return enums.ErrUnauthorized
	case http.StatusForbidden:
		return enums.ErrPermissionDenied
	case http.StatusNotFound:
		return enums.ErrNotFound
	case http.StatusConflict:
		return "httpConflict"
	case http.StatusRequestEntityTooLarge:
		return enums.ErrRequestEntityTooLarge
	case http.StatusTooManyRequests:
		return enums.ErrRateLimited
	default:
		return InternalKey
	}
}

func statusMessage(c *web.Ctx, status int) string {
	key := statusMessageKey(status)
	if key == InternalKey {
		return InternalText(c)
	}
	if out := resolveText(c, "http", facing.Msg{Key: key, Fallback: web.FallbackMessage(status)}); out != "" {
		return out
	}
	return web.FallbackMessage(status)
}

// FailureText 供已写入响应头的流式协议提取安全错误消息，与界面失败出口使用同一份错误事实。
func FailureText(c *web.Ctx, scene string, err error) string {
	return ResolveFailure(c, web.ErrorStatus(err), scene, err).Message
}

// ResolveFailure 供整页、片段和操作回执复用。未知错误仅按状态取词，禁止把诊断文本交给界面。
func ResolveFailure(c *web.Ctx, status int, scene string, err error) UIMessage {
	fact, ok := facing.FactOf(err)
	if !ok || !fact.Business {
		if err != nil && status >= 500 {
			logInternalError(c, scene, "handler 内部错误", err)
		}
		return UIMessage{Message: statusMessage(c, status)}
	}
	resolve := func(m facing.Msg) string {
		if text := resolveText(c, scene, m); text != "" {
			return text
		}
		// 带参消息无法安全填充时保留参数协议的归口文案，不显示原始编码和占位符。
		if strings.Contains(m.Key, "|") || len(m.Args) > 0 || len(m.Named) > 0 {
			return InternalText(c)
		}
		return statusMessage(c, status)
	}
	var out UIMessage
	if text, ok := facing.MessageTextOf(err); ok {
		out.Message = text
	} else {
		out.Message = resolve(facing.Msg{Key: fact.Key, Fallback: fact.Fallback})
	}
	var fields facing.FieldError
	if errors.As(err, &fields) {
		out.Fields = make(map[string]string)
		for name, msg := range fields.FieldMessages() {
			if name != "" {
				out.Fields[name] = resolve(msg)
			}
		}
	}
	var blocked facing.BlockedError
	if errors.As(err, &blocked) {
		for _, row := range blocked.BlockedItems() {
			out.Items = append(out.Items, UIItem{ID: row.ID, Name: row.Name, Message: resolve(facing.Msg{Key: row.ReasonKey, Fallback: row.Fallback})})
		}
	}
	if details, ok := i18n.ParseErrorDetails(fact.Tail); ok {
		for _, part := range details {
			out.Items = append(out.Items, UIItem{Message: resolve(facing.Msg{Key: part.Key, Named: part.Args})})
		}
	}
	return out
}

// ActionResponse 是操作回执实际写出的信封。没有明细时省略 data。
type ActionResponse struct {
	Code    int        `json:"code"`
	Message string     `json:"message"`
	Data    *UIMessage `json:"data,omitempty"`
}

// Action 只接受 UIMessage，不能把业务数据、导航或未解析的消息键写入回执。
func Action(c *web.Ctx, status int, msg UIMessage) {
	c.SetHeader("X-UI-Action", "1")
	c.SetHeader("Cache-Control", "no-store")
	body := ActionResponse{Code: status, Message: msg.Message}
	if len(msg.Fields) > 0 || len(msg.Items) > 0 {
		body.Data = &msg
	}
	c.JSON(status, body)
}

func resolveText(c *web.Ctx, scene string, m facing.Msg) string {
	if base, tail, ok := strings.Cut(m.Key, "|"); ok {
		if m.Fallback == m.Key {
			m.Fallback = ""
		}
		m.Key = base
		m.Args = strings.Split(tail, "|")
	}
	text, ok := lookupTextOrEmpty(c, m.Key, m.Fallback)
	if !ok || strings.TrimSpace(text) == "" {
		logMissingMessage(c, scene, m.Key)
		return ""
	}
	if len(m.Named) > 0 || i18n.HasNamedPlaceholders(text) {
		if out, ok := i18n.FillNamedPlaceholders(text, m.Named); ok && strings.TrimSpace(out) != "" {
			return out
		}
		return ""
	}
	if out := formatArgs(text, m.Args); strings.TrimSpace(out) != "" {
		return out
	}
	return ""
}
