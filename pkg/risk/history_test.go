package risk

import (
	"slices"
	"sync"
	"testing"
	"time"
)

var historyInput = Signals{IP: "192.0.2.10", Provider: "cloudflare", UserAgent: "browser"}
var historyUser = Subject{Project: "p", Site: "s", Account: "Alice"}

func TestScoringRequiresIndependentEvidence(t *testing.T) {
	for _, action := range []Action{AdminLogin, SiteLogin, Register, Checkout} {
		d := NewDetector()
		d.Configure(Features{Scoring: true})
		in := historyInput
		in.BotScore = 5
		for i := range 6 {
			r := d.Begin(instant, action, historyUser, in)
			deny := (action == AdminLogin || action == SiteLogin) && i >= 5 || action == Register && i >= 4
			challenge := action != Checkout && i >= 3 && !deny
			if r.Score != 25+min(60, i*15) || r.Challenge != challenge || r.Throttle != deny {
				t.Fatal(action, i, r)
			}
			normal := d.Begin(instant, action, historyUser, historyInput)
			if normal.Challenge {
				t.Fatal("缺少本次独立信号", normal)
			}
			r.Finish(401)
		}
	}
}

func TestWindowsDecayAndIsolation(t *testing.T) {
	d := NewDetector()
	d.Configure(Features{Windows: true, Scoring: true})
	for range 4 {
		d.Begin(instant, AdminLogin, historyUser, historyInput).Finish(401)
	}
	for _, status := range []int{200, 409, 422, 428, 429, 500, 503} {
		d.Begin(instant, AdminLogin, historyUser, historyInput).Finish(status)
	}
	for i, want := range []int{60, 45, 30, 15, 0} {
		r := d.Begin(instant.Add(time.Duration(i+1)*time.Minute), AdminLogin, historyUser, historyInput)
		if r.Score != want || r.Throttle || slices.Contains(r.Reasons, "window_failures") != (want > 0) {
			t.Fatal(i, r)
		}
	}
	for _, sub := range []Subject{{Project: "p", Site: "other", Account: "Alice"}, {Project: "other", Site: "s", Account: "Alice"}, {Project: "p", Site: "s", Account: "Bob"}} {
		if r := d.Begin(instant.Add(time.Minute), AdminLogin, sub, historyInput); r.Score != 0 {
			t.Fatal(sub, r)
		}
	}
}

func TestReputationRespectsSuccessfulLoginAndExpiry(t *testing.T) {
	for _, successes := range []int{0, 2} {
		d := NewDetector()
		d.Configure(Features{Reputation: true})
		for range 4 {
			d.Begin(instant, AdminLogin, historyUser, historyInput).Finish(401)
		}
		for range successes {
			d.Begin(instant, AdminLogin, historyUser, historyInput).Finish(200)
		}
		for _, age := range []int{1, 15, 30} {
			r := d.Begin(instant.Add(time.Duration(age)*time.Minute), AdminLogin, historyUser, historyInput)
			if slices.Contains(r.Reasons, "device_failures") != (age < 30 && successes == 0) || r.Score != 0 || r.Challenge || r.Throttle {
				t.Fatal(age, r)
			}
		}
	}
}

func TestCorrelationTracksFailedActors(t *testing.T) {
	d := NewDetector()
	d.Configure(Features{Correlation: true})
	for _, name := range []string{"a", "b", "c", "a", "b"} {
		d.Begin(instant, AdminLogin, Subject{Project: "p", Site: "s", Account: name}, historyInput).Finish(401)
	}
	r := d.Begin(instant, AdminLogin, historyUser, historyInput)
	if !slices.Contains(r.Reasons, "source_accounts") || r.Challenge || r.Throttle || r.Score != 0 {
		t.Fatal(r)
	}
	in := historyInput
	for i := range 3 {
		in.IP = []string{"192.0.2.1", "192.0.2.2"}[i%2]
		d.Begin(instant, AdminLogin, historyUser, in).Finish(401)
	}
	if !slices.Contains(d.Begin(instant, AdminLogin, historyUser, in).Reasons, "account_networks") {
		t.Fatal("未关联异地失败")
	}
	in.IP = "192.0.2.30"
	if slices.Contains(d.Begin(instant, AdminLogin, historyUser, in).Reasons, "account_networks") {
		t.Fatal("误伤干净来源")
	}
}

func TestConcurrentHistoryAndCapacity(t *testing.T) {
	d := NewDetector()
	d.Configure(Features{Windows: true, Reputation: true, Scoring: true, Correlation: true})
	var wg sync.WaitGroup
	for i := range 48 {
		wg.Go(func() { r := d.Begin(instant, AdminLogin, historyUser, historyInput); r.Finish(401); r.Finish(200) })
		d.outcomes(digest{0, byte(i)}, outcomes{bad: 1})
	}
	wg.Wait()
	if r := d.Begin(instant.Add(time.Minute), AdminLogin, historyUser, historyInput); r.Score != 60 {
		t.Fatal(r)
	}
	for i := range sourceLimit * 2 {
		d.outcomes(digest{0, byte(i), byte(i >> 8)}, outcomes{bad: 1})
	}
	if len(d.history[0].data) != sourceLimit {
		t.Fatal("历史镜像未限容")
	}
}
