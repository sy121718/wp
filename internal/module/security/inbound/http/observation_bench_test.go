package securityhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/risk"
	"go_wp/pkg/waf"
	"go_wp/pkg/web"
)

type discardWriter struct{ header http.Header }

func (w discardWriter) WriteHeader(int)             {}
func (w discardWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w discardWriter) Header() http.Header         { return w.header }

// 固定同一观察引擎，仅切换行为检测。计量路由和安全链，排除静态文件 IO。
func BenchmarkSecurityRead(b *testing.B) {
	engine, err := waf.New(waf.DefaultConfig())
	if err != nil {
		b.Fatal(err)
	}
	for _, mode := range []risk.Mode{risk.Off, risk.Enforce} {
		r := web.New(nil)
		observer := NewObserver(engine, nil)
		if err := observer.Link(securityservice.NewService(nil, engine, nil, nil, mode)); err != nil {
			b.Fatal(err)
		}
		r.Use(observer.Middleware())
		for _, prefix := range []string{"/static", "/site"} {
			r.GET(prefix+"/{path...}", func(c *web.Ctx) { c.AbortWithStatus(204) })
			b.Run(string(mode)+prefix, func(b *testing.B) {
				req := httptest.NewRequest("GET", prefix+"/index.html", nil)
				w := discardWriter{make(http.Header)}
				b.ReportAllocs()
				for b.Loop() {
					r.ServeHTTP(w, req)
				}
			})
		}
	}
}
