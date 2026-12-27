//go:build uitest

package aiservice

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go_wp/pkg/test/browser"
)

func TestReplicaMotionBrowser(t *testing.T) {
	doc := compileReplicaMotion(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(doc))
	}))
	defer server.Close()
	tab, e := browser.Open(t.Context(), browser.Options{Base: server.URL, Headless: true, Hover: true})
	if e != nil {
		t.Fatal(e)
	}
	defer tab.Close()
	if e = tab.Navigate(server.URL); e != nil {
		t.Fatal(e)
	}
	check := func(expr string) {
		t.Helper()
		if err := tab.WaitFor(expr, 3*time.Second); err != nil {
			t.Fatal(expr, err)
		}
	}
	check(`!!document.querySelector("section article")`)
	for _, pct := range []float64{0, .5, 1} {
		if _, e := browser.Eval[bool](tab, fmt.Sprintf(`(()=>{const s=document.querySelector("section");scrollTo({top:s.getBoundingClientRect().top+scrollY+%v*(s.offsetHeight-innerHeight),behavior:'instant'});return true})()`, pct)); e != nil {
			t.Fatal(e)
		}
		check(fmt.Sprintf(`Math.abs(Number(getComputedStyle(document.querySelector("section article")).opacity)-%v)<.02`, pct))
	}
	const card = "section + section article"
	if e = tab.Hover(card, 3*time.Second); e != nil {
		t.Fatal(e)
	}
	check(`getComputedStyle(document.querySelector("section + section article"),'::after').opacity==='1' && getComputedStyle(document.querySelector("section + section article img")).transform.startsWith('matrix(1.05,')`)
	if e = tab.MoveMouse(0, 0); e != nil {
		t.Fatal(e)
	}
	check(`getComputedStyle(document.querySelector("section + section article"),'::after').opacity==='0' && getComputedStyle(document.querySelector("section + section article img")).transform==='none'`)
}
