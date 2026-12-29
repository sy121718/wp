package middleware

import (
	"errors"
	"fmt"
	"go_wp/pkg/logger"
	"net/url"
	"strings"
	"time"

	"go_wp/pkg/web"
)

var sensitiveQueryKeys = map[string]struct{}{
	"otp": {}, "challenge_token": {}, "cf-turnstile-response": {}, "captcha": {}, "captcha_id": {},
	"token": {}, "code": {}, "key": {}, "password": {}, "secret": {},
	"csrf_token": {}, "reset_token": {}, "activation_key": {},
}

// trackingPathKinds 是邮件追踪路由 `/_t/<kind>/:token` 的 kind 段取值。
var trackingPathKinds = map[string]struct{}{
	"o": {}, "c": {}, "u": {}, "p": {}, "v": {},
}

// redactRequestPath 对未命中路由的原始路径做兜底脱敏：邮件追踪与投递商回调把令牌
// 放在路径段里，命中已知形态时把令牌段换成 ":token"，其余路径原样返回。
func redactRequestPath(path string) string {
	if rest, ok := strings.CutPrefix(path, "/_t/"); ok {
		kind, tail, found := strings.Cut(rest, "/")
		if _, ok := trackingPathKinds[kind]; ok && found {
			token, suffix, hasMore := strings.Cut(tail, "/")
			if token != "" {
				path = "/_t/" + kind + "/:token"
				if hasMore {
					path += "/" + suffix
				}
			}
		}
		return path
	}
	if rest, ok := strings.CutPrefix(path, "/webhooks/mail/"); ok {
		token, suffix, hasMore := strings.Cut(rest, "/")
		if token != "" {
			path = "/webhooks/mail/:token"
			if hasMore {
				path += "/" + suffix
			}
		}
	}
	return path
}

func redactRawQuery(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	vals, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "[invalid-query]"
	}
	for k := range vals {
		if _, ok := sensitiveQueryKeys[strings.ToLower(k)]; ok {
			vals.Set(k, "[redacted]")
		}
	}
	return vals.Encode()
}

func RequestLogCaptureMiddleware(enabled bool) web.Middleware {
	if !enabled {
		return func(c *web.Ctx) {
			c.Next()
		}
	}

	const scene = "http"
	return func(c *web.Ctx) {
		start := time.Now()
		path := c.FullPath()
		if path == "" {
			path = redactRequestPath(c.Request().URL.Path)
		}
		method := c.Request().Method
		rawQuery := c.Request().URL.RawQuery

		c.Next()

		status := c.Status()
		latency := time.Since(start)

		entry := logger.SceneCtx(scene, c.Request().Context()).
			With("method", method).
			With("path", path).
			With("status", status).
			With("client_ip", c.ClientIP()).
			With("latency_ms", latency.Milliseconds())
		if rawQuery != "" {
			entry = entry.With("query", redactRawQuery(rawQuery))
		}
		if len(c.Errors()) > 0 {
			errParts := make([]string, 0, len(c.Errors()))
			for _, item := range c.Errors() {
				errParts = append(errParts, item.Error())
			}
			joined := strings.Join(errParts, "; ")
			entry.With("errors", errParts).Error(errors.New(joined), "http request error")
			return
		}

		if status >= 500 {
			entry.Error(fmt.Errorf("http status %d", status), "http request failed")
			return
		}

		if status >= 400 {
			entry.Warn("http request warning")
			return
		}

		entry.Info("http request")
	}
}
