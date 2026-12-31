package middleware

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"mime"
	"net/http"
	"slices"
	"strings"

	"go_wp/pkg/enums"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
)

// HeaderIdempotencyStatus 说明当前回执与本次后台操作的关系。身份、权限等前置拒绝不带此标记。
const HeaderIdempotencyStatus = "Idempotency-Status"

// AdminIdempotencyMiddleware 在后台身份、CSRF 和路由权限检查全部完成后执行。
// 仅处理显式携带幂等键的后台写入。一个账号的一次意图不能被换路径、工程、站点或输入复用。
func AdminIdempotencyMiddleware(store IdempotencyStore) web.Middleware {
	return func(c *web.Ctx) {
		req := c.Request()
		keys := req.Header.Values(IdempotencyKeyHeader)
		if len(keys) == 0 || req.Method != http.MethodPost || (c.Protocol != web.ProtocolAction && c.Protocol != web.ProtocolHTMLFragment) {
			c.Next()
			return
		}
		actor := GetUserID(c)
		if actor <= 0 {
			view.FailScene(c, "idempotency", enums.AuthError(enums.ErrUnauthorized))
			c.Abort()
			return
		}
		key := strings.TrimSpace(keys[0])
		if len(keys) != 1 || key == "" || len(key) > idempotencyKeyMaxLen || strings.ContainsAny(key, ", \t\r\n") {
			view.FailScene(c, "idempotency", enums.Err(enums.ErrInvalidParams))
			c.Abort()
			return
		}
		if store == nil {
			refuseIntent(c, "unavailable")
			return
		}
		digest, err := adminRequestDigest(c)
		if err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				view.FailScene(c, "idempotency", enums.Err(enums.ErrRequestEntityTooLarge))
			} else {
				view.FailScene(c, "idempotency", enums.Err(enums.ErrInvalidParams))
			}
			c.Abort()
			return
		}
		// 后台键在账号内唯一。实际目标进入请求摘要，令牌 API 仍按其路由和令牌独立裁决。
		rec, claimed, err := store.Claim(req.Context(), actor, req.Method, "admin:write", idemDigest(nil, "admin", key), digest)
		switch {
		case err != nil || rec.ID <= 0:
			refuseIntent(c, "unavailable")
		case claimed:
			runIdempotent(c, store, rec.ID, c.Protocol)
		case rec.RequestHash != digest:
			refuseIntent(c, "conflict")
		case !ReplayableStatus(rec.StatusCode):
			refuseIntent(c, "pending")
		case c.Protocol == web.ProtocolHTMLFragment && rec.StatusCode >= 400:
			markIntent(c.Header(), rec.StatusCode)
			view.FailStatus(c, rec.StatusCode, "idempotency", enums.Err(enums.ErrInvalidParams))
			c.Abort()
		case c.Protocol == web.ProtocolHTMLFragment:
			// 片段含当时的权限、页面内容和令牌，绝不向新页面交换旧 HTML。
			refuseIntent(c, "completed")
		default:
			action, ok := savedAction(rec.StatusCode, rec.ResponseBody)
			if !ok {
				refuseIntent(c, "unavailable")
				return
			}
			c.SetHeader(HeaderIdempotencyReplayed, "true")
			markIntent(c.Header(), rec.StatusCode)
			response.Action(c, rec.StatusCode, action)
			c.Abort()
		}
	}
}

func savedAction(status int, body []byte) (response.UIMessage, bool) {
	var a response.ActionResponse
	if len(body) == 0 || jsonx.Unmarshal(body, &a, jsonx.RejectUnknownMembers(true)) != nil || a.Code != status || strings.TrimSpace(a.Message) == "" {
		return response.UIMessage{}, false
	}
	if a.Data == nil {
		return response.UIMessage{Message: a.Message}, true
	}
	a.Data.Message = a.Message
	return *a.Data, true
}

func markIntent(h http.Header, status int) {
	if !ReplayableStatus(status) {
		h.Set(HeaderIdempotencyStatus, "pending")
	} else if status >= 400 {
		h.Set(HeaderIdempotencyStatus, "rejected")
	} else {
		h.Set(HeaderIdempotencyStatus, "accepted")
	}
}

func refuseIntent(c *web.Ctx, state string) {
	c.SetHeader(HeaderIdempotencyStatus, state)
	if state == "unavailable" {
		view.FailStatus(c, http.StatusServiceUnavailable, "idempotency", enums.Err(enums.ErrSystemError))
	} else {
		view.FailStatus(c, http.StatusConflict, "idempotency", enums.Err(enums.ErrIdemKeyConflict))
	}
	c.Abort()
}

// adminRequestDigest 与绑定器复用已解析的表单（CSRF 可能先读过），只排除轮换的表单令牌。
// URL 编码按字段名排序，保留重复值的顺序。文件重新打开并流式取摘要，不依赖 multipart 边界。
func adminRequestDigest(c *web.Ctx) (string, error) {
	req := c.Request()
	mt := req.Header.Get("Content-Type")
	if mt != "" {
		media, _, err := mime.ParseMediaType(mt)
		if err != nil {
			return "", err
		}
		mt = media
	}
	fields := []string{c.Protocol.String(), req.Host, req.URL.EscapedPath(), req.URL.RawQuery, mt}
	switch mt {
	case "application/x-www-form-urlencoded", "multipart/form-data":
		// 与 Form 和 FormMultipart 共用同一解析入口、内存上限及临时文件。
		if _, err := c.HasFormField(CSRFContextKey); err != nil {
			return "", err
		}
		values := maps.Clone(req.PostForm)
		delete(values, CSRFContextKey)
		fields = append(fields, values.Encode())
		if form := req.MultipartForm; form != nil {
			for _, name := range slices.Sorted(maps.Keys(form.File)) {
				for _, file := range form.File[name] {
					reader, err := file.Open()
					if err != nil {
						return "", err
					}
					hash := sha256.New()
					_, readErr := io.Copy(hash, reader)
					if err := errors.Join(readErr, reader.Close()); err != nil {
						return "", err
					}
					fields = append(fields, name, file.Filename, file.Header.Get("Content-Type"), hex.EncodeToString(hash.Sum(nil)))
				}
			}
		}
		return idemDigest(nil, fields...), nil
	default:
		// 请求上限由路由的 MaxBytesReader 保证；不能用截断后的摘要放行完整正文。
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			return "", err
		}
		req.Body = io.NopCloser(bytes.NewReader(raw))
		return idemDigest(raw, fields...), nil
	}
}
