package main

import "testing"

func TestGeneratedVisitorChain(t *testing.T) {
	for _, tt := range []struct {
		label, change, assignment string
		want                      bool
	}{
		{"正常注入", "", "d.PublicMiddleware = w.writes", true},
		{"换成只读链", "", "d.PublicMiddleware = w.reads", false},
		{"源字段覆盖", "w.writes = nil", "d.PublicMiddleware = w.writes", false},
		{"链成员覆盖", "w.writes[0] = nil", "d.PublicMiddleware = w.writes", false},
		{"接收字段覆盖", "", "d.PublicMiddleware = w.writes; d.PublicMiddleware = nil", false},
		{"局部同名", "", "{w:=other;d.PublicMiddleware = w.writes}", false},
		{"调用后赋值", "", "a.NewCartModule(d); d.PublicMiddleware = w.writes", false},
	} {
		t.Run(tt.label, func(t *testing.T) {
			got := csrfBindings(map[string]string{
				"provider.go": `package routers
 import u "go_wp/internal/module/user/http"
 func(w *moduleWiring) ready(){w.writes=[]web.Middleware{u.VisitorCSRFMiddleware()};` + tt.change + `}`,
				"wire.go": `package routers
 import a "go_wp/internal/module/cart/http"
 import b "go_wp/internal/module/user/http"
 func(w *moduleWiring) wireCart(){ var d a.CartDeps; ` + tt.assignment + `; a.NewCartModule(d) }
 func(w *moduleWiring) wireUser(){var d b.UserDeps; d.PublicMiddleware=w.reads; b.NewUserModule(d)}`,
			})
			if got["internal/module/cart/http"]["PublicMiddleware"] != tt.want || got["internal/module/user/http"]["PublicMiddleware"] {
				t.Fatalf("意外的访客链 %v", got)
			}
		})
	}
}
