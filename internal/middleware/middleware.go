package middleware

import (
	"time"

	"go_wp/config"
	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/view"

	"go_wp/pkg/web"
)

func Setup(engine *web.Router) {
	if engine == nil {
		return
	}

	snap, err := config.Current()
	if err != nil {
		logger.Scene("init").With("err", err).Warn("中间件配置读取失败，使用默认值")
		snap = nil
	}

	engine.Use(mw.RequestIDMiddleware())
	engine.Use(view.FailureMiddleware(view.RenderFailure))
	engine.Use(mw.Recovery())
	engine.Use(builtin.CORS())
	engine.Use(mw.SecurityHeadersMiddleware(mw.WithCSPReportOnly(snap != nil && snap.Server.CSPReportOnly), mw.WithLoginTurnstile(snap != nil && snap.Server.TurnstileSiteKey != "")))
	engine.Use(buildBodyLimit(snap))
	if writeTimeout := resolveWriteTimeout(snap); writeTimeout > 0 {
		engine.Use(mw.RouteWriteDeadlineMiddleware(writeTimeout))
	}
	if isRateLimitEnabled(snap) {
		engine.Use(mw.RequestRateLimitMiddleware(getRateLimit(snap)))
	}
	if isLogCaptureEnabled(snap) {
		engine.Use(mw.RequestLogCaptureMiddleware(true))
	}
}

func buildBodyLimit(snap *config.Config) web.Middleware {
	requestLimit := int64(2 * 1024 * 1024)
	uploadLimit := int64(32 * 1024 * 1024)

	if snap != nil {
		if snap.Server.RequestBodyLimit > 0 {
			requestLimit = snap.Server.RequestBodyLimit
		}
		if snap.Server.UploadBodyLimit > 0 {
			uploadLimit = snap.Server.UploadBodyLimit
		}
	}

	return mw.RequestBodyLimitMiddleware(requestLimit, uploadLimit)
}

func resolveWriteTimeout(snap *config.Config) time.Duration {
	if snap != nil && snap.Server.WriteTimeout > 0 {
		return snap.Server.WriteTimeout
	}
	return 30 * time.Second
}

func isRateLimitEnabled(snap *config.Config) bool {
	if snap == nil {
		return true
	}
	return snap.Server.RateLimitEnabled
}

func getRateLimit(snap *config.Config) (int, time.Duration) {
	limit := 120
	window := time.Minute

	if snap != nil {
		if snap.Server.RateLimitLimit > 0 {
			limit = snap.Server.RateLimitLimit
		}
		if snap.Server.RateLimitWindow > 0 {
			window = snap.Server.RateLimitWindow
		}
	}

	return limit, window
}

func isLogCaptureEnabled(snap *config.Config) bool {
	return snap != nil && snap.Log.Capture.HTTP
}

func CloseComponents() error {
	return config.CloseComponents()
}

func ValidateReady() error {
	return config.ValidateReady()
}
