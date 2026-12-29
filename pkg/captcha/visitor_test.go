package captcha

import (
	"net/http"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestVisitorTurnstileScope(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, hosts := range [][]string{nil, {""}, {"*.test"}, {"a.test", "A.test"}, {"a.test:80"}} {
		if _, err := NewVisitorChallenge("site", "private", hosts, true, false, client); err == nil {
			t.Fatal("接受无效站点列表", hosts)
		}
	}
	hosts := []string{"one.test", "two.test"}
	v, err := NewVisitorChallenge("site", "private", hosts, true, true, client)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range hosts {
		v.hosts[host].client = turnstileClient(turnstileTransport(func(*http.Request) (*http.Response, error) {
			return turnstileReply(200, `{"success":true,"action":"site_login","hostname":"one.test"}`), nil
		}))
	}
	for _, tc := range []struct {
		host, action string
		pass         bool
	}{{"two.test", "site_login", false}, {"one.test", "register", false}, {"one.test", "admin_login", false}, {"one.test", "site_login", true}, {"one.test", "site_login", false}} {
		if err := v.Verify(t.Context(), tc.host, tc.action, "token", ""); (err == nil) != tc.pass {
			t.Fatal(tc, err)
		}
	}
}
