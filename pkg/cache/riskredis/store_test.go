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
				if err := store.Finish(t.Context(), request, false); err != nil {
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

func TestSharedHistory(t *testing.T) {
	srv := miniredis.RunT(t)
	checkSharedHistory(t, client(t, srv), client(t, srv))
	for _, k := range srv.Keys() {
		ttl := srv.TTL(k)
		maxTTL := 90 * time.Second
		if strings.Contains(k, ":w:") {
			maxTTL = 300 * time.Second
		}
		if strings.Contains(k, ":r:") {
			maxTTL = 1800 * time.Second
		}
		if ttl <= 0 || ttl > maxTTL {
			t.Fatal(k, ttl)
		}
		for _, raw := range []string{subject.Account, signals.IP, signals.UserAgent, signals.Fingerprint, subject.Session, subject.Site, subject.Project} {
			if strings.Contains(k, raw) {
				t.Fatal("泄露未脱敏字段")
			}
		}
	}
}

func checkSharedHistory(t *testing.T, a, b *redis.Client) {
	t.Helper()
	for i, f := range []risk.Features{{Windows: true, Scoring: true}, {Reputation: true, Scoring: true}, {Correlation: true, Scoring: true}, {Windows: true, Reputation: true, Correlation: true, Scoring: true}} {
		key := []byte(strings.Repeat(fmt.Sprint(i), 32))
		ds := []*risk.Detector{risk.NewSharedDetector(key, New(a)), risk.NewSharedDetector(key, New(b))}
		local := risk.NewDetector()
		for _, d := range append(ds, local) {
			d.Configure(f)
		}
		tick := 0
		act := func(minutes int, sub risk.Subject, status int) risk.Decision {
			tick++
			at := now.Add(time.Duration(minutes) * time.Minute)
			x, y := ds[tick%2].Begin(at, risk.AdminLogin, sub, signals), local.Begin(at, risk.AdminLogin, sub, signals)
			if !slices.Equal(x.Reasons, y.Reasons) || x.Score != y.Score || x.Challenge != y.Challenge || x.Throttle != y.Throttle {
				t.Fatal(i, minutes, x, y)
			}
			x.Finish(status)
			y.Finish(status)
			return x
		}
		for _, name := range []string{"one", "two", "three"} {
			sub := subject
			sub.Account = name
			act(0, sub, 401)
		}
		for range 4 {
			act(0, subject, 401)
		}
		if r := act(0, subject, 429); slices.Contains(r.Reasons, "source_accounts") != f.Correlation {
			t.Fatal(f, r)
		}
		if r := act(1, subject, 200); slices.Contains(r.Reasons, "window_failures") != f.Windows || slices.Contains(r.Reasons, "device_failures") != f.Reputation {
			t.Fatal(f, r)
		}
		other := subject
		other.Site = "other"
		if act(1, other, 503).Score != 0 {
			t.Fatal("跨站点继承设备历史")
		}
		act(2, subject, 200)
		if act(5, subject, 200).Score != 0 {
			t.Fatal("历史成功未计入")
		}
		if ds[0].StoreFailures()+ds[1].StoreFailures() != 0 {
			t.Fatal("意外降级")
		}
	}
}

func TestHistoryReceiptsAndDowngrade(t *testing.T) {
	srv := miniredis.RunT(t)
	s := New(client(t, srv))
	b := risk.Bucket{Token: "token", Scope: "scope", Receipts: "minute", Source: "source", Network: "net", Windows: [5]string{"1", "2", "3", "4", "5"}, Reputation: [2]string{"6", "7"}}
	for _, k := range keys(b) {
		if !strings.Contains(k, "{scope}") {
			t.Fatal(k)
		}
	}
	for range 2 {
		if _, err := s.Attempt(t.Context(), b); err != nil {
			t.Fatal(err)
		}
		if err := s.Finish(t.Context(), b, false); err != nil {
			t.Fatal(err)
		}
		if err := s.Finish(t.Context(), b, true); err != nil {
			t.Fatal(err)
		}
	}
	b.Windows[1] = "1"
	c, err := s.Attempt(t.Context(), b)
	if err != nil || c.Previous[0] != 1 || c.Bad != 1 || c.Good != 0 || c.Failures != 1 {
		t.Fatal(c, err)
	}
	d := risk.NewSharedDetector(secret, s)
	d.Configure(risk.Features{Windows: true, Reputation: true, Scoring: true})
	for range 4 {
		d.Begin(now, risk.AdminLogin, subject, signals).Finish(401)
	}
	srv.SetError("ERR test")
	r := d.Begin(now.Add(time.Minute), risk.AdminLogin, subject, signals)
	if d.StoreFailures() != 1 || r.Score != 60 || !slices.Contains(r.Reasons, "device_failures") {
		t.Fatal(r, d.StoreFailures())
	}
}

func TestDailyReputation(t *testing.T) {
	srv := miniredis.RunT(t)
	checkDailyReputation(t, client(t, srv), client(t, srv))
	found := false
	for _, key := range srv.Keys() {
		if !strings.Contains(key, ":day:") {
			continue
		}
		found = true
		if ttl := srv.TTL(key); ttl <= 0 || ttl > 30*24*time.Hour {
			t.Fatal("日桶留存异常", ttl)
		}
		fields, err := srv.HKeys(key)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range fields {
			for _, raw := range []string{signals.IP, signals.UserAgent, signals.Fingerprint, subject.Account, subject.Site, subject.Session} {
				if strings.Contains(key+field, raw) {
					t.Fatal("日桶存储原始标识")
				}
			}
		}
	}
	if !found {
		t.Fatal("未创建日桶")
	}
	srv.FastForward(30 * 24 * time.Hour)
	if len(srv.Keys()) > 0 {
		t.Fatal("过期未清理", srv.Keys())
	}
}

func checkDailyReputation(t *testing.T, a, b *redis.Client) {
	t.Helper()
	const day = 24 * time.Hour
	f := risk.Features{Windows: true, Reputation: true, ReputationDays: 30, Scoring: true}
	first := risk.NewSharedDetector(secret, New(a))
	first.Configure(f)
	start := time.Unix(1800000000, 0).UTC().Truncate(day)
	for range 9 {
		d := first.Begin(start, risk.SiteLogin, subject, signals)
		d.Finish(401)
		d.Finish(200)
	}
	second := risk.NewSharedDetector(secret, New(b))
	second.Configure(f)
	high := signals
	high.CRS = true
	for _, age := range []int{1, 15, 16, 29, 30} {
		r := second.Begin(start.Add(day*time.Duration(age)), risk.SiteLogin, subject, high)
		if r.Throttle || r.Challenge || slices.Contains(r.Reasons, "device_history") != (age <= 15) {
			t.Fatal(age, r)
		}
	}
	third := risk.NewSharedDetector(secret, New(b))
	third.Configure(f)
	next := start.Add(day)
	for _, other := range []risk.Subject{{Project: "other", Site: subject.Site, Account: subject.Account}, {Project: subject.Project, Site: "other", Account: subject.Account}, {Project: subject.Project, Site: subject.Site, Account: "other"}} {
		if r := third.Begin(next, risk.SiteLogin, other, signals); r.Score != 0 {
			t.Fatal("跨工程、站点或账号", r)
		}
	}
	if r := third.Begin(next, risk.AdminLogin, subject, signals); r.Score != 0 {
		t.Fatal("跨动作关联", r)
	}
	changed := signals
	changed.UserAgent = "other"
	if r := third.Begin(next, risk.SiteLogin, subject, changed); r.Score != 0 {
		t.Fatal("跨设备关联", r)
	}
	r := third.Begin(next, risk.SiteLogin, subject, high)
	if r.Score != 55 || r.Challenge || r.Throttle {
		t.Fatal("孤立旧信誉误伤", r)
	}
	r.Finish(401)
	if r = third.Begin(next, risk.SiteLogin, subject, signals); r.Score != 45 || r.Challenge || r.Throttle {
		t.Fatal("缺少独立证据", r)
	}
	r = third.Begin(next, risk.SiteLogin, subject, high)
	if !r.Challenge || r.Score != 70 || r.Throttle {
		t.Fatal("未关联当前失败", r)
	}
	for range 5 {
		third.Begin(next, risk.SiteLogin, subject, signals).Finish(200)
	}
	if r = third.Begin(next.Add(time.Hour), risk.SiteLogin, subject, signals); r.Score != 0 {
		t.Fatal("历史成功未缓解风险", r)
	}
	if first.StoreFailures()+second.StoreFailures()+third.StoreFailures() != 0 {
		t.Fatal("意外本机降级")
	}
}

func TestDayReceiptAndFallback(t *testing.T) {
	srv := miniredis.RunT(t)
	s := New(client(t, srv))
	b := risk.Bucket{Scope: "scope", Receipts: "r", Source: "source", Network: "net", Token: "t", Reputation: [2]string{"a", "b"}, Daily: []string{"today", "yesterday"}, Day: 2, Lifetime: 90000}
	if _, err := s.Attempt(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	for _, success := range []bool{false, false, true} {
		if err := s.Finish(t.Context(), b, success); err != nil {
			t.Fatal(err)
		}
	}
	c, err := s.Attempt(t.Context(), b)
	if err != nil || len(c.Daily) != 2 || c.Daily[0].Bad != 1 || c.Daily[0].Good != 0 || c.Daily[1].Bad != 0 {
		t.Fatal("日桶重复消费", c, err)
	}
	d := risk.NewSharedDetector(secret, s)
	d.Configure(risk.Features{Reputation: true, ReputationDays: 1, Scoring: true})
	start := now.UTC().Truncate(24 * time.Hour)
	for range 4 {
		d.Begin(start, risk.AdminLogin, subject, signals).Finish(401)
	}
	srv.SetError("ERR isolated")
	r := d.Begin(start.Add(3*time.Hour), risk.AdminLogin, subject, signals)
	if d.StoreFailures() != 1 || r.Score != 30 || r.Challenge || r.Throttle {
		t.Fatal(r, d.StoreFailures())
	}
	if r = d.Begin(start.Add(24*time.Hour), risk.AdminLogin, subject, signals); r.Score != 0 {
		t.Fatal("日桶已过期", r)
	}
}
