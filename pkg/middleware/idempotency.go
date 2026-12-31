package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go_wp/pkg/enums"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// IdempotencyRecord 是一条写请求幂等记录。
type IdempotencyRecord struct {
	ID           int64
	RequestHash  string
	StatusCode   int
	ResponseBody []byte
}

// IdempotencyStore 是幂等台账端口（表归 ai 模块 / api_idempotency；横切中间件只认这个接口）。
type IdempotencyStore interface {
	// Claim 返回当前记录和是否取得执行权。
	Claim(ctx context.Context, actor int64, method, route, key, requestHash string) (IdempotencyRecord, bool, error)
	Finish(ctx context.Context, id int64, status int, body []byte) error
}

// IdempotencyKeyHeader 是写请求幂等键请求头。
const IdempotencyKeyHeader = "Idempotency-Key"

// HeaderIdempotencyReplayed 标记本次响应为幂等回放。
const HeaderIdempotencyReplayed = "Idempotency-Replayed"

const idempotencyKeyMaxLen = 128

// idempotencyWriter 捕获处理器写出的状态码与响应体，待成功后与幂等记录一起落库。
type idempotencyWriter struct {
	http.ResponseWriter
	status   int
	body     bytes.Buffer
	overflow bool
	protocol web.Protocol
}

func (w *idempotencyWriter) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
	switch w.protocol {
	case web.ProtocolAction:
		// 先校验和确认回执再发出状态标记，避免客户端将未知结果当成已拒绝并换键。
		return
	case web.ProtocolHTMLFragment:
		markIntent(w.Header(), code)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *idempotencyWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if w.protocol == web.ProtocolHTMLFragment || w.overflow {
		return w.ResponseWriter.Write(b)
	}
	if w.body.Len()+len(b) > 1<<20 {
		w.overflow = true
		if w.protocol == web.ProtocolAction {
			w.Header().Set(HeaderIdempotencyStatus, "unavailable")
			w.ResponseWriter.WriteHeader(w.status)
			if _, err := w.body.WriteTo(w.ResponseWriter); err != nil {
				return 0, err
			}
		}
		w.body.Reset()
	} else {
		if _, err := w.body.Write(b); err != nil {
			return 0, err
		}
		if w.protocol == web.ProtocolAction {
			return len(b), nil
		}
	}
	return w.ResponseWriter.Write(b)
}

func (w *idempotencyWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *idempotencyWriter) Flush() {
	if w.protocol == web.ProtocolAction && !w.overflow {
		return
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// HTTPIdempotencyMiddleware 对 Open API v1 的写请求做 Idempotency-Key 幂等控制。
//
// required=true 时缺 Idempotency-Key 返回 400；在当前令牌和工程内同 key 同目标与正文直接回放并加
// Idempotency-Replayed: true；同 key 异摘要返回 409。写入前必须取得持久占位，仅回放可确认的响应。
func HTTPIdempotencyMiddleware(store IdempotencyStore, required bool) web.Middleware {

	return func(c *web.Ctx) {
		method := c.Request().Method
		if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
			c.Next()
			return
		}
		// 预演请求（?dryRun=true，忽略大小写）：只允许声明了 SupportsDryRun=true 的端点放行，
		// 避免未实现 dryRun 语义的写端点把预演请求当成真实写入执行。
		// 合法预演不要求幂等键、不查不写台账，避免污染后续真实写提交的幂等记录。
		meta, hasMeta := web.APIMetaOf(c)
		if isDryRunQuery(c) {
			if !hasMeta || !meta.SupportsDryRun {
				response.OpenAPIInvalidParams(c, "该端点不支持 dryRun 预演", []response.FieldDetail{
					{Field: "dryRun", Code: "unsupported", Message: "endpoint does not support dryRun"},
				})
				c.Abort()
				return
			}
			c.Next()
			return
		}
		key := strings.TrimSpace(c.GetHeader(IdempotencyKeyHeader))
		requireKey := required || meta.RequiresIdem
		if key == "" {
			if requireKey {
				response.OpenAPIInvalidParams(c, "Idempotency-Key 请求头必填", []response.FieldDetail{
					{Field: IdempotencyKeyHeader, Code: "required", Message: "Idempotency-Key is required on write requests"},
				})
				c.Abort()
				return
			}
			c.Next()
			return
		}
		if len(key) > idempotencyKeyMaxLen {
			response.OpenAPIInvalidParams(c, "Idempotency-Key 过长", []response.FieldDetail{
				{Field: IdempotencyKeyHeader, Code: "max", Message: "Idempotency-Key exceeds 128 characters"},
			})
			c.Abort()
			return
		}

		raw, rerr := io.ReadAll(c.Request().Body)
		if rerr != nil {
			var maxErr *http.MaxBytesError
			if errors.As(rerr, &maxErr) {
				response.OpenAPIError(c, http.StatusRequestEntityTooLarge, enums.ErrRequestEntityTooLarge, "request body too large", nil)
				c.Abort()
				return
			}
			response.OpenAPIInvalidParams(c, "读取请求体失败", nil)
			c.Abort()
			return
		}
		c.Request().Body = io.NopCloser(bytes.NewReader(raw))
		identity := OpenAPIIdentityOf(c)
		if identity == nil || identity.UserID <= 0 || identity.TokenID <= 0 || identity.UserID != GetUserID(c) {
			openAPIAuthFail(c, http.StatusUnauthorized, enums.ErrUnauthorized)
			return
		}
		if store == nil {
			response.OpenAPIError(c, http.StatusServiceUnavailable, enums.ErrDBQueryError, "idempotency store unavailable", nil)
			c.Abort()
			return
		}
		// 身份与请求意图分开编码，不保存令牌、幂等键或请求原文。保留重复查询参数的顺序。
		key = idemDigest(nil, strconv.FormatInt(identity.TokenID, 10), identity.ProjectID, key)
		hash := idemDigest(raw, c.Request().URL.EscapedPath(), c.Request().URL.RawQuery, c.GetHeader("Content-Type"))
		route := c.FullPath()
		if route == "" {
			route = c.Request().URL.Path
		}
		rec, acquired, err := store.Claim(c.Request().Context(), identity.UserID, method, route, key, hash)
		if err != nil || rec.ID <= 0 {
			response.OpenAPIError(c, http.StatusServiceUnavailable, enums.ErrDBQueryError, "idempotency store unavailable", nil)
			c.Abort()
			return
		}
		if !acquired {
			switch {
			case rec.RequestHash != hash:
				response.OpenAPIError(c, http.StatusConflict, enums.ErrIdemKeyConflict, "same Idempotency-Key with a different request", []response.FieldDetail{{Field: IdempotencyKeyHeader, Code: "conflict", Message: "Idempotency-Key reused with a different request"}})
			case !ReplayableStatus(rec.StatusCode):
				response.OpenAPIError(c, http.StatusConflict, enums.ErrIdemKeyConflict, "request pending confirmation", []response.FieldDetail{{Field: IdempotencyKeyHeader, Code: "in_progress", Message: "Idempotency-Key is already being processed"}})
			case rec.StatusCode != http.StatusNoContent && !jsonx.Valid(rec.ResponseBody):
				response.OpenAPIError(c, http.StatusConflict, enums.ErrIdemKeyConflict, "completed response unavailable", nil)
			default:
				c.SetHeader(HeaderIdempotencyReplayed, "true")
				c.SetHeader("Content-Type", "application/json; charset=utf-8")
				c.Writer().WriteHeader(rec.StatusCode)
				if len(rec.ResponseBody) > 0 {
					if _, err := c.Writer().Write(rec.ResponseBody); err != nil {
						c.AddError(err)
					}
				}
			}
			c.Abort()
			return
		}
		runIdempotent(c, store, rec.ID, web.ProtocolJSON)
	}
}

func runIdempotent(c *web.Ctx, store IdempotencyStore, id int64, protocol web.Protocol) {
	capture := &idempotencyWriter{ResponseWriter: c.Writer(), protocol: protocol}
	if protocol == web.ProtocolAction {
		capture.Header().Set(HeaderIdempotencyStatus, "pending")
	}
	c.WithWriter(capture, func() {
		c.Next()
		// 返回 Result 的处理器在链结束后才渲染，台账需要先取得真实响应。
		c.RenderPending()
	})
	if capture.status == 0 {
		return
	}
	status := capture.status
	body := capture.body.Bytes()
	terminal := ReplayableStatus(status)
	if protocol == web.ProtocolAction && !capture.overflow {
		_, valid := savedAction(status, body)
		terminal = terminal && valid && capture.Header().Get("X-UI-Action") == "1"
	} else if protocol == web.ProtocolJSON && !jsonx.Valid(body) {
		body = nil
	}
	if terminal {
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(c.Request().Context()), 3*time.Second)
		defer cancel()
		if err := store.Finish(saveCtx, id, status, body); err != nil {
			logger.Scene("middleware").With("route", c.FullPath()).With("recordID", id).Warn("幂等台账未能确认结果，保留占位等待核对")
		}
	}
	if protocol == web.ProtocolAction && !capture.overflow {
		if terminal {
			markIntent(capture.Header(), status)
		}
		capture.ResponseWriter.WriteHeader(status)
		if _, err := capture.body.WriteTo(capture.ResponseWriter); err != nil {
			c.AddError(err)
		}
	}
}

func idemDigest(body []byte, fields ...string) string {
	h := sha256.New()
	for _, field := range fields {
		fmt.Fprintf(h, "%d:%s", len(field), field)
	}
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// IsDryRun 判断请求是否为 ?dryRun=true 预演（参数名与值均忽略大小写）。
func IsDryRun(c *web.Ctx) bool {
	return isDryRunQuery(c)
}

// isDryRunQuery 判断请求是否为 ?dryRun=true 预演（参数名与值均忽略大小写）。
func isDryRunQuery(c *web.Ctx) bool {
	req := c.Request()
	if req == nil || req.URL == nil {
		return false
	}
	for k, vals := range req.URL.Query() {
		if !strings.EqualFold(strings.TrimSpace(k), "dryRun") {
			continue
		}
		for _, v := range vals {
			if strings.EqualFold(strings.TrimSpace(v), "true") {
				return true
			}
		}
	}
	return false
}

// ReplayableStatus 判定可登记的 HTTP 结果，超时、重定向与服务错误保留待核。
func ReplayableStatus(status int) bool {
	return (status >= 200 && status < 300) || (status >= 400 && status < 500 && status != http.StatusRequestTimeout)
}
