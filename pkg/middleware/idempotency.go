package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"

	"go_wp/pkg/enums"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// IdempotencyRecord 是一条写请求幂等记录。
type IdempotencyRecord struct {
	RequestHash  string
	StatusCode   int
	ResponseBody []byte
}

// IdempotencyStore 是幂等台账端口（表归 ai 模块 / api_idempotency；横切中间件只认这个接口）。
type IdempotencyStore interface {
	// Lookup 查同键记录；未命中或超过 24h 窗口返回 ok=false。
	Lookup(ctx context.Context, actor int64, method, route, key string) (IdempotencyRecord, bool, error)
	// Save 落首次响应；同键已存在时静默忽略（唯一约束冲突由调用方按既有记录回放）。
	Save(ctx context.Context, actor int64, method, route, key, requestHash string, status int, body []byte) error
}

// IdempotencyKeyHeader 是写请求幂等键请求头。
const IdempotencyKeyHeader = "Idempotency-Key"

// HeaderIdempotencyReplayed 标记本次响应为幂等回放。
const HeaderIdempotencyReplayed = "Idempotency-Replayed"

const idempotencyKeyMaxLen = 128

// idempotencyWriter 捕获处理器写出的状态码与响应体，待成功后与幂等记录一起落库。
type idempotencyWriter struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (w *idempotencyWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *idempotencyWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.body.Len()+len(b) <= 1<<20 {
		_, _ = w.body.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

func (w *idempotencyWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *idempotencyWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// HTTPIdempotencyMiddleware 对 Open API v1 的写请求做 Idempotency-Key 幂等控制。
//
// required=true 时缺 Idempotency-Key 返回 400；同 key 同摘要（请求体 SHA-256）直接回放并加
// Idempotency-Replayed: true；同 key 异摘要返回 409。只有 2xx 落台账。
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
			response.OpenAPIInvalidParams(c, "读取请求体失败", nil)
			c.Abort()
			return
		}
		c.Request().Body = io.NopCloser(bytes.NewReader(raw))
		sum := sha256.Sum256(raw)
		hash := hex.EncodeToString(sum[:])

		route := c.FullPath()
		if route == "" {
			route = c.Request().URL.Path
		}
		actor := GetUserID(c)
		if store != nil {
			rec, ok, err := store.Lookup(c.Request().Context(), actor, method, route, key)
			if err != nil {
				response.OpenAPIError(c, http.StatusServiceUnavailable, enums.ErrDBQueryError, "idempotency store unavailable", nil)
				c.Abort()
				return
			}
			if ok {
				if rec.RequestHash != hash {
					response.OpenAPIError(c, http.StatusConflict, enums.ErrIdemKeyConflict, "same Idempotency-Key with a different request payload", []response.FieldDetail{
						{Field: IdempotencyKeyHeader, Code: "conflict", Message: "Idempotency-Key reused with a different request body"},
					})
					c.Abort()
					return
				}
				c.SetHeader(HeaderIdempotencyReplayed, "true")
				c.SetHeader("Content-Type", "application/json; charset=utf-8")
				c.Writer().WriteHeader(rec.StatusCode)
				_, _ = c.Writer().Write(rec.ResponseBody)
				c.Abort()
				return
			}
		}

		// 包装写出器捕获响应；若处理器中止（鉴权/校验失败已写出），不落台账。
		capture := &idempotencyWriter{ResponseWriter: c.Writer()}
		c.SetWriter(capture)
		c.Next()

		if store == nil || c.Aborted() || !c.Written() {
			return
		}
		status := capture.status
		if status == 0 {
			status = http.StatusOK
		}
		if status < 200 || status >= 300 {
			return
		}
		_ = store.Save(c.Request().Context(), actor, method, route, key, hash, status, capture.body.Bytes())
	}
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
