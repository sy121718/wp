package risk

import (
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"
)

var instant = time.Unix(1800000000, 0)

func TestDetectorIsolation(t *testing.T) {
	d := NewDetector()
	in := Signals{IP: "192.0.2.1", UserAgent: "browser", Language: "zh", Fingerprint: "edge"}
	s := Subject{Project: "1", Site: "23", Account: "Alice"}
	for i := 0; i < 5; i++ {
		r := d.Begin(instant, SiteLogin, s, in)
		if r.Throttle {
			t.Fatal("提前限流")
		}
		r.Finish(400)
		r.Finish(401)
	}
	s.Account = " alice "
	r := d.Begin(instant, SiteLogin, s, in)
	if !r.Throttle || !slices.Contains(r.Reasons, "actor_failures") || len(r.Fingerprint) != 32 {
		t.Fatal(r.Reasons)
	}
	otherIP, otherBrowser := in, in
	otherIP.IP = "192.0.2.2"
	otherBrowser.UserAgent = "other"
	for _, x := range []Decision{
		d.Begin(instant, SiteLogin, Subject{Project: "12", Site: "3", Account: "Alice"}, in),
		d.Begin(instant, SiteLogin, Subject{Project: "1", Site: "3", Account: "Alice"}, in),
		d.Begin(instant, SiteLogin, Subject{Project: "1", Site: "23", Account: "Bob"}, in),
		d.Begin(instant, SiteLogin, s, otherIP),
		d.Begin(instant, SiteLogin, s, otherBrowser),
		d.Begin(instant, AdminLogin, s, in),
	} {
		if x.Throttle {
			t.Fatal("越界限流", x.Reasons)
		}
	}
	for _, x := range []Decision{NewDetector().Begin(instant, SiteLogin, s, in), d.Begin(instant.Add(time.Minute), SiteLogin, s, in)} {
		if x.Throttle || len(x.Reasons) > 0 || x.Fingerprint == r.Fingerprint {
			t.Fatal("状态或指纹未更新")
		}
	}
}

func TestDetectorObserveOnly(t *testing.T) {
	d := NewDetector()
	in := Signals{IP: "192.0.2.1"}
	s := Subject{Account: "alice"}
	for i := 0; i < 5; i++ {
		in.IP = "192.0.2." + strconv.Itoa(i+1)
		d.Begin(instant, AdminLogin, s, in).Finish(401)
	}
	for i := 0; i < 4; i++ {
		in.UserAgent = strconv.Itoa(i)
		r := d.Begin(instant, AdminLogin, s, in)
		if r.Throttle || !slices.Contains(r.Reasons, "account_sources") || (i == 3 && !slices.Contains(r.Reasons, "ip_profiles")) {
			t.Fatal(r.Reasons)
		}
	}
	for i := 0; i < 30; i++ {
		r := d.Begin(instant, SiteLogin, s, in)
		if r.Throttle {
			t.Fatal("限流或故障不应放大")
		}
		r.Finish([]int{200, 429, 500, 503, 409, 422}[i%6])
	}
}

func TestDetectorEvidence(t *testing.T) {
	for _, tc := range []struct {
		provider  string
		score     int
		crs, want bool
	}{
		{"cloudflare", 1, false, true}, {"cloudflare", 10, false, true},
		{"cloudflare", 11, false, false}, {"cloudflare", 0, false, false},
		{"edgeone", 1, false, true}, {"", 1, false, false}, {"", 0, true, true},
	} {
		d := NewDetector()
		in := Signals{IP: "192.0.2.1", Provider: tc.provider, BotScore: tc.score, CRS: tc.crs}
		for i := 1; i <= 12; i++ {
			r := d.Begin(instant, Checkout, Subject{Session: "a"}, in)
			if r.Throttle != (i == 12 && tc.want) {
				t.Fatal(i, tc, r.Reasons)
			}
		}
		if d.Begin(instant, Checkout, Subject{Session: "b"}, in).Throttle {
			t.Fatal("共享出口误伤")
		}
	}
}

func TestDetectorFanout(t *testing.T) {
	d := NewDetector()
	in := Signals{IP: "192.0.2.1"}
	for i := 0; i < 8; i++ {
		d.Begin(instant, Register, Subject{Account: strconv.Itoa(i)}, in).Finish(409)
	}
	s := Subject{Account: "new"}
	r := d.Begin(instant, Register, s, in)
	if r.Throttle || !slices.Contains(r.Reasons, "actor_fanout") {
		t.Fatal(r.Reasons)
	}
	in.CRS = true
	if !d.Begin(instant, Register, s, in).Throttle {
		t.Fatal("缺少跨账号异常限流")
	}
}

func TestDetectorConcurrent(t *testing.T) {
	d := NewDetector()
	in := Signals{IP: "192.0.2.1"}
	s := Subject{Account: "account"}
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Go(func() {
			r := d.Begin(instant, Checkout, s, in)
			wg.Go(func() { r.Finish(422) })
			r.Finish(403)
		})
	}
	wg.Wait()
	if !d.Begin(instant, Checkout, s, in).Throttle {
		t.Fatal("并发失败未计数")
	}
}

func TestDetectorBounded(t *testing.T) {
	var b shard
	first := b.get(1, digest{})
	for i := 1; i <= sourceLimit*2; i++ {
		b.get(1, digest{byte(i), byte(i >> 8)})
	}
	if len(b.sources) != sourceLimit || len(b.order) != sourceLimit || b.sources[digest{}] != nil {
		t.Fatal("容量或驱逐异常")
	}
	cur := b.get(2, digest{})
	if first == cur || b.get(1, digest{}) == cur || b.get(2, digest{}) != cur || len(b.sources) != 1 {
		t.Fatal("迟到请求回滚状态")
	}
}

func TestRegistrationNeedsIndependentEvidence(t *testing.T) {
	d := NewDetector()
	in := Signals{IP: "192.0.2.5"}
	for i := range 4 {
		d.Begin(instant, Register, Subject{Account: strconv.Itoa(i), Session: "guest"}, in).Finish(409)
	}
	check := func(session string) bool {
		return d.Begin(instant, Register, Subject{Account: "next", Session: session}, in).Throttle
	}
	if check("guest") {
		t.Fatal("只有失败历史，不应拒绝")
	}
	in.CRS = true
	if !check("guest") || check("other") {
		t.Fatal("注册限流应限定在当前异常访客")
	}
}
