package riskredis

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"go_wp/pkg/risk"
)

var now = time.Unix(1800000000, 0)
var secret = []byte(strings.Repeat("k", 32))
var subject = risk.Subject{Project: "private-project", Site: "private-site", Account: "alice@example.com", Session: "secret-cookie"}
var signals = risk.Signals{IP: "192.0.2.15", UserAgent: "sensitive-agent", Fingerprint: "sensitive-ja4"}

func client(t *testing.T, srv *miniredis.Miniredis) *redis.Client {
	t.Helper()
	c := redis.NewClient(&redis.Options{Addr: srv.Addr(), MaxRetries: -1, ContextTimeoutEnabled: true})
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	return c
}

func TestSharedIsolationAndTTL(t *testing.T) {
	srv := miniredis.RunT(t)
	first := risk.NewSharedDetector(secret, New(client(t, srv)))
	second := risk.NewSharedDetector(secret, New(client(t, srv)))
	for i := range 5 {
		r := []*risk.Detector{first, second}[i%2].BeginContext(t.Context(), now, risk.SiteLogin, subject, signals)
		if r.Throttle {
			t.Fatal(i, r.Reasons)
		}
		r.Finish(401)
		r.Finish(401)
	}
	r := second.Begin(now, risk.SiteLogin, subject, signals)
	if !r.Throttle || !slices.Contains(r.Reasons, "actor_failures") {
		t.Fatal(r.Reasons, first.StoreFailures(), second.StoreFailures())
	}
	other := subject
	other.Site = "other-site"
	if second.Begin(now, risk.SiteLogin, other, signals).Throttle {
		t.Fatal("跨站点误伤")
	}
	other = subject
	other.Project = "other-project"
	if second.Begin(now, risk.SiteLogin, other, signals).Throttle || second.Begin(now, risk.AdminLogin, subject, signals).Throttle {
		t.Fatal("跨工程或动作误伤")
	}
	if risk.NewSharedDetector([]byte(strings.Repeat("z", 32)), New(client(t, srv))).Begin(now, risk.SiteLogin, subject, signals).Throttle {
		t.Fatal("密钥未隔离")
	}
	newer := second.Begin(now.Add(time.Minute), risk.SiteLogin, subject, signals)
	if newer.Throttle || newer.Fingerprint == r.Fingerprint {
		t.Fatal("跨分钟没有清空")
	}
	if first.StoreFailures()+second.StoreFailures() != 0 || len(srv.Keys()) == 0 {
		t.Fatal("未用共享存储")
	}
	for _, key := range srv.Keys() {
		if ttl := srv.TTL(key); ttl <= 0 || ttl > 90*time.Second {
			t.Fatal(key, ttl)
		}
		fields, err := srv.HKeys(key)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range fields {
			for _, raw := range []string{subject.Project, subject.Site, subject.Account, subject.Session, signals.IP, signals.UserAgent, signals.Fingerprint} {
				if strings.Contains(key+field+srv.HGet(key, field), raw) {
					t.Fatal("原始标识不应进入共享存储")
				}
			}
		}
	}
	srv.FastForward(91 * time.Second)
	newer.Finish(401)
	if len(srv.Keys()) != 0 {
		t.Fatal("迟到的回填重建已过期状态")
	}
}

func TestSharedCrossSourceObservation(t *testing.T) {
	srv := miniredis.RunT(t)
	a, b := risk.NewSharedDetector(secret, New(client(t, srv))), risk.NewSharedDetector(secret, New(client(t, srv)))
	for i := range 5 {
		in := signals
		in.IP = fmt.Sprintf("192.0.2.%d", i+1)
		a.Begin(now, risk.SiteLogin, subject, in).Finish(401)
	}
	for i := range 4 {
		in := signals
		in.UserAgent = fmt.Sprint(i)
		d := []*risk.Detector{a, b}[i%2].Begin(now, risk.SiteLogin, subject, in)
		if d.Throttle || !slices.Contains(d.Reasons, "account_sources") || i == 3 && !slices.Contains(d.Reasons, "ip_profiles") {
			t.Fatal(d.Reasons)
		}
	}
}

func TestAtomicReceipts(t *testing.T) {
	srv := miniredis.RunT(t)
	stores := []*Store{New(client(t, srv)), New(client(t, srv))}
	b := risk.Bucket{Scope: "scope", Actor: "actor", Account: "account", Network: "network", Source: "source"}
	for _, key := range keys(b) {
		if !strings.Contains(key, "{scope}") {
			t.Fatal("不在同一哈希槽", key)
		}
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			request := b
			request.Token = fmt.Sprint(i)
			for _, store := range stores {
				if _, err := store.Attempt(t.Context(), request); err != nil {
					t.Error(err)
					return
				}
				if err := store.Failure(t.Context(), request); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	b.Token = "last"
	final, err := stores[0].Attempt(t.Context(), b)
	if err != nil || final.Attempts != 21 || final.Failures != 20 || final.ActorFailures != 20 || final.AccountFailures != 20 {
		t.Fatal(final, err)
	}
}

func TestDegradedUsesLocalOnly(t *testing.T) {
	srv := miniredis.RunT(t)
	c := client(t, srv)
	d := risk.NewSharedDetector(secret, New(c))
	for range 4 {
		d.Begin(now, risk.AdminLogin, subject, signals).Finish(401)
	}
	last := d.Begin(now, risk.AdminLogin, subject, signals)
	if last.Throttle || d.StoreFailures() != 0 {
		t.Fatal("本地镜像被重复累计")
	}
	srv.SetError("ERR simulated outage")
	last.Finish(401)
	if !d.Begin(now, risk.AdminLogin, subject, signals).Throttle || d.StoreFailures() != 2 {
		t.Fatal("故障没有使用本地镜像或未计数", d.StoreFailures())
	}
	srv.SetError("")
	if d.Begin(now, risk.AdminLogin, subject, signals).Throttle {
		t.Fatal("恢复后不应叠加本地及共享计数")
	}
}

func TestDeadlineAndSaturation(t *testing.T) {
	srv := miniredis.RunT(t)
	s := New(client(t, srv))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Attempt(ctx, risk.Bucket{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for range cap(s.slots) {
		s.slots <- struct{}{}
	}
	if _, err := s.Attempt(t.Context(), risk.Bucket{}); err == nil {
		t.Fatal("满载不应继续排队")
	}
	if len(srv.Keys()) != 0 {
		t.Fatal("不应产生远端副作用")
	}
}

func TestLocalAndSharedClassifySameSequence(t *testing.T) {
	srv := miniredis.RunT(t)
	shared := risk.NewSharedDetector(secret, New(client(t, srv)))
	local := risk.NewDetector()
	for _, action := range []risk.Action{risk.Register, risk.Checkout, risk.SiteLogin} {
		for i := range 23 {
			sub := subject
			if i < 10 {
				sub.Account = fmt.Sprint(i)
				sub.Session = fmt.Sprint(i)
			}
			in := signals
			in.CRS = i%2 == 1
			a, b := shared.Begin(now, action, sub, in), local.Begin(now, action, sub, in)
			if a.Throttle != b.Throttle || !slices.Equal(a.Reasons, b.Reasons) {
				t.Fatal(action, i, a.Reasons, b.Reasons)
			}
			a.Finish(401)
			b.Finish(401)
		}
	}
	if shared.StoreFailures() != 0 {
		t.Fatal("共享存储意外降级")
	}
}
