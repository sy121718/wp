package routers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	securityhttp "go_wp/internal/module/security/inbound/http"
	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/risk"
	"go_wp/pkg/waf"
	"go_wp/pkg/web"
)

type discardWriter struct{ header http.Header }

func (w discardWriter) WriteHeader(int)             {}
func (w discardWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w discardWriter) Header() http.Header         { return w.header }

type forbiddenReadStore struct{}

func (forbiddenReadStore) Attempt(context.Context, risk.Bucket) (risk.Counts, error) {
	panic("静态读取不应访问共享行为计数")
}
func (forbiddenReadStore) Finish(context.Context, risk.Bucket, bool) error {
	panic("静态读取不应回填共享失败数")
}

// 固定同一观察引擎，仅切换行为检测。计量路由和安全链，排除静态文件 IO。
func BenchmarkSecurityRead(b *testing.B) {
	engine, err := waf.New(waf.DefaultConfig())
	if err != nil {
		b.Fatal(err)
	}
	for _, scenario := range []struct {
		name    string
		mode    risk.Mode
		offload bool
	}{{"off", risk.Off, false}, {"enforce", risk.Enforce, false}, {"edge", risk.Enforce, true}} {
		mode := scenario.mode
		r := web.New(nil)
		observer := securityhttp.NewObserver(engine, nil)
		var detector *risk.Detector
		if mode != risk.Off {
			detector = risk.NewSharedDetector(make([]byte, 32), forbiddenReadStore{})
			detector.Configure(risk.Features{Reputation: true, ReputationDays: 30, Windows: true, Correlation: true, Scoring: true})
		}
		svc := securityservice.NewService(nil, engine, nil, nil, mode, detector)
		svc.ConfigureRisk(mode != risk.Off, mode != risk.Off, mode != risk.Off)
		if mode != risk.Off {
			svc.ConfigureReviewRetention(90)
			if err := svc.OpenSpool(b.TempDir()+"/queue", 8); err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() {
				if err := svc.CloseSpool(); err != nil {
					b.Error(err)
				}
			})
			svc.ConfigureVisitorChallenge(true, true)
		}
		if err := observer.Link(svc); err != nil {
			b.Fatal(err)
		}
		var pub func(*web.Ctx) bool
		if scenario.offload {
			if err := r.SetTrustedEdges([]string{"192.0.2.1/32"}, nil); err != nil {
				b.Fatal(err)
			}
			pub = isPublicationRead
		}
		r.Use(observer.Middleware(pub))
		for _, prefix := range []string{"/static", "/site"} {
			r.GET(prefix+"/{path...}", func(c *web.Ctx) { c.AbortWithStatus(204) })
			b.Run(scenario.name+prefix, func(b *testing.B) {
				req := httptest.NewRequest("GET", prefix+"/index.html", nil)
				req.Header.Set("CF-Connecting-IP", "198.51.100.7")
				w := discardWriter{make(http.Header)}
				b.ReportAllocs()
				for b.Loop() {
					r.ServeHTTP(w, req)
				}
			})
		}
	}
}
