package securityservice

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/risk"
	"go_wp/pkg/waf"
)

// RiskState 与 CRS 的持久化报表分开，避免将行为异常计为规则发现。
type RiskState struct {
	Shared                     bool
	StoreFailures              uint64
	Mode                       risk.Mode
	Checked, Suggested, Denied uint64
	Recent                     []RiskEvent
}

type RiskEvent struct {
	At                                                 time.Time
	Action                                             risk.Action
	RequestID, Provider, TraceID, Fingerprint, Reasons string
	Suggested, Denied                                  bool
	Status                                             int
}

type riskControl struct {
	shared                     bool
	mode                       risk.Mode
	detector                   *risk.Detector
	mu                         sync.Mutex
	checked, suggested, denied uint64
	events                     [64]RiskEvent
	next, size                 int
}

func (r *riskControl) snapshot() RiskState {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := RiskState{Mode: r.mode, Checked: r.checked, Suggested: r.suggested, Denied: r.denied}
	state.Shared = r.shared
	if r.detector != nil {
		state.StoreFailures = r.detector.StoreFailures()
	}
	for i := 0; i < r.size; i++ {
		state.Recent = append(state.Recent, r.events[(r.next+len(r.events)-1-i)%len(r.events)])
	}
	return state
}

// riskRequest 在一次写请求内收集已检查动作，响应完成后只回填真实状态。
type riskRequest struct {
	ctx                context.Context
	control            *riskControl
	signals            risk.Signals
	requestID, traceID string
	mu                 sync.Mutex
	closed             bool
	checks             []pending
}

type pending struct {
	decision risk.Decision
	event    RiskEvent
}

func (s *Service) RiskEnabled() bool { return s.risk.mode != risk.Off && s.risk.detector != nil }

// Guard 只把高严重度的实际攻击类别作为联合信号，忽略汇总、协议告警及引擎错误。
func (s *Service) Guard(ctx context.Context, result waf.Result, signals risk.Signals, traceID string) (context.Context, func(int)) {
	if !s.RiskEnabled() {
		return ctx, func(int) {}
	}
	signals.UserAgent = bounded(signals.UserAgent, 512)
	signals.Language = bounded(signals.Language, 128)
	signals.IP = result.ClientIP
	signals.CRS = false
	if !result.Error {
		for _, match := range result.Matches {
			if match.Severity >= 0 && match.Severity <= 2 && match.ID >= 930000 && match.ID < 945000 {
				signals.CRS = true
				break
			}
		}
	}
	rr := &riskRequest{ctx: ctx, control: &s.risk, signals: signals, requestID: strings.Clone(bounded(result.RequestID, 128)), traceID: strings.Clone(bounded(traceID, 64))}
	return risk.WithCheck(ctx, rr.check), rr.finish
}

func (rr *riskRequest) check(action risk.Action, subject risk.Subject) error {
	rr.mu.Lock()
	defer rr.mu.Unlock()
	if rr.closed {
		return context.Canceled
	}
	now := time.Now().UTC()
	d := rr.control.detector.BeginContext(rr.ctx, now, action, subject, rr.signals)
	denied := d.Throttle && rr.control.mode.Enforces(action)
	event := RiskEvent{At: now, Action: action, Provider: rr.signals.Provider, TraceID: rr.traceID, RequestID: rr.requestID, Fingerprint: d.Fingerprint, Reasons: strings.Join(d.Reasons, ", "), Suggested: d.Throttle, Denied: denied}
	rr.checks = append(rr.checks, pending{d, event})
	if denied {
		return facing.WithStatus(facing.New(enums.ErrRateLimited), http.StatusTooManyRequests)
	}
	return nil
}

func (rr *riskRequest) finish(status int) {
	rr.mu.Lock()
	defer rr.mu.Unlock()
	rr.closed = true
	for _, p := range rr.checks {
		p.decision.Finish(status)
		p.event.Status = status
		rr.control.record(p.event)
	}
	rr.checks = nil
	rr.signals = risk.Signals{}
	rr.ctx = nil
}

func (r *riskControl) record(e RiskEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checked++
	if e.Suggested {
		r.suggested++
	}
	if e.Denied {
		r.denied++
	}
	if e.Reasons == "" && !e.Suggested {
		return
	}
	r.events[r.next] = e
	r.next = (r.next + 1) % len(r.events)
	r.size = min(r.size+1, len(r.events))
}
