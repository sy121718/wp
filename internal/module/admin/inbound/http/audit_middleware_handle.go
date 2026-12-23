package adminhttp

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"go_wp/internal/middleware/builtin"
	admindto "go_wp/internal/module/admin/dto"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
)

// AuditRecorder 接收控制面操作审计记录（由 adminservice.Service 实现）。
type AuditRecorder interface {
	RecordAudit(ctx context.Context, rec admindto.AuditLogRecord)
}

var auditUUIDRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

var sensitiveAuditKeys = map[string]bool{
	"password":      true,
	"passwd":        true,
	"pwd":           true,
	"token":         true,
	"csrf_token":    true,
	"access_token":  true,
	"refresh_token": true,
	"secret":        true,
	"client_secret": true,
	"api_key":       true,
	"apikey":        true,
	"key":           true,
	"authorization": true,
	"cookie":        true,
	"code":          true,
	"signature":     true,
}

// AuditMiddleware 记录后台与受控 API 的写操作（POST/PUT/PATCH/DELETE）、登录登出及导出下载。
func AuditMiddleware(rec AuditRecorder) web.Middleware {
	return func(c *web.Ctx) {
		if rec == nil || c == nil || c.Request() == nil {
			c.Next()
			return
		}
		req := c.Request()
		method, path := strings.ToUpper(req.Method), req.URL.Path
		if !shouldAuditRequest(method, path) {
			c.Next()
			return
		}
		// 退出登录会在 handler 内清除会话，提前快照操作人信息；JSON 登录提前探测账号名（不消费请求体、不记录密码）。
		opIDBefore := int64(builtin.CurrentUserID(c))
		opNameBefore := strings.TrimSpace(builtin.OperatorName(c))
		if opNameBefore == "" && method == http.MethodPost && (path == "/admin/login" || path == "/api/admin/login") {
			opNameBefore = peekLoginIdentifier(req)
		}
		start := time.Now()
		c.Next()
		rec.RecordAudit(req.Context(), buildAuditRecord(c, method, path, opIDBefore, opNameBefore, start))
	}
}

const maxAuditLoginPeekBytes = 64 << 10

func peekLoginIdentifier(req *http.Request) string {
	if req == nil || req.Body == nil {
		return ""
	}
	ct := strings.ToLower(req.Header.Get("Content-Type"))
	if !strings.Contains(ct, "application/json") {
		return ""
	}
	origBody := req.Body
	buf, err := io.ReadAll(io.LimitReader(origBody, maxAuditLoginPeekBytes+1))
	req.Body = struct {
		io.Reader
		io.Closer
	}{
		Reader: io.MultiReader(bytes.NewReader(buf), origBody),
		Closer: origBody,
	}
	if err != nil || len(buf) == 0 || len(buf) > maxAuditLoginPeekBytes {
		return ""
	}
	var payload struct {
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := json.Unmarshal(buf, &payload); err != nil {
		return ""
	}
	if u := strings.TrimSpace(payload.Username); u != "" {
		return u
	}
	return strings.TrimSpace(payload.Email)
}

func buildAuditRecord(c *web.Ctx, method, path string, opIDBefore int64, opNameBefore string, start time.Time) admindto.AuditLogRecord {
	req := c.Request()
	opID, opName := int64(builtin.CurrentUserID(c)), strings.TrimSpace(builtin.OperatorName(c))
	if opID == 0 && opIDBefore != 0 {
		opID = opIDBefore
	}
	if opName == "" && opNameBefore != "" {
		opName = opNameBefore
	}
	if opName == "" && (path == "/admin/login" || path == "/api/admin/login") {
		if !strings.Contains(strings.ToLower(req.Header.Get("Content-Type")), "application/json") {
			if opName = strings.TrimSpace(req.PostFormValue("username")); opName == "" {
				opName = strings.TrimSpace(req.PostFormValue("email"))
			}
		}
	}
	status := 200
	if w := c.Writer(); w != nil {
		if sw, ok := w.(interface{ Status() int }); ok && sw.Status() > 0 {
			status = sw.Status()
		}
	}
	mod, act := classifyAuditTarget(method, path)
	q := req.URL.Query()
	pid := strings.TrimSpace(q.Get("project"))
	if pid == "" {
		pid = strings.TrimSpace(q.Get("projectId"))
	}
	if !auditUUIDRe.MatchString(pid) {
		pid = ""
	}
	return admindto.AuditLogRecord{
		ProjectID:    pid,
		OperatorID:   opID,
		OperatorName: opName,
		Method:       method,
		Path:         path,
		Module:       mod,
		Action:       act,
		StatusCode:   status,
		LatencyMs:    time.Since(start).Milliseconds(),
		ClientIP:     c.ClientIP(),
		UserAgent:    req.UserAgent(),
		QuerySummary: redactQuery(q),
	}
}

func shouldAuditRequest(method, path string) bool {
	if path == "" || strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/storage/") {
		return false
	}
	switch path {
	case "/livez", "/readyz", "/analytics/collect", "/admin/dev-login":
		return false
	}
	switch method {
	case "POST", "PUT", "PATCH", "DELETE":
		return true
	case "GET":
		return strings.HasSuffix(path, "/export")
	default:
		return false
	}
}

func classifyAuditTarget(method, path string) (module, action string) {
	trimmed := strings.Trim(path, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) > 0 && (parts[0] == "admin" || parts[0] == "api") {
		parts = parts[1:]
	}
	if len(parts) == 0 {
		return "system", strings.ToLower(method)
	}
	if parts[0] == "login" || parts[0] == "logout" {
		return "admin", parts[0]
	}
	module = parts[0]
	if len(parts) == 1 {
		return module, strings.ToLower(method)
	}
	action = parts[len(parts)-1]
	if action == "" {
		action = strings.ToLower(method)
	}
	return module, action
}

func redactQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		lk := strings.ToLower(strings.TrimSpace(k))
		if sensitiveAuditKeys[lk] || strings.Contains(lk, "secret") || strings.Contains(lk, "password") || strings.Contains(lk, "token") {
			parts = append(parts, k+"=***")
			continue
		}
		vals := q[k]
		if len(vals) == 0 {
			continue
		}
		v := strings.Join(vals, ",")
		if len([]rune(v)) > 48 {
			v = string([]rune(v)[:48]) + "…"
		}
		parts = append(parts, k+"="+v)
	}
	out := strings.Join(parts, "&")
	if len([]rune(out)) > 480 {
		out = string([]rune(out)[:480]) + "…"
	}
	return out
}
