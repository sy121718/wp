package securityservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	securitydto "go_wp/internal/module/security/dto"
	securityenums "go_wp/internal/module/security/enums"
	securitymodel "go_wp/internal/module/security/model"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/risk"
	"go_wp/pkg/queue/spool"
	"go_wp/pkg/waf"
)

// RiskState 与 CRS 的持久化报表分开，避免将行为异常计为规则发现。
type RiskState struct {
	ReviewDays, ReviewQueue               int
	ReviewDropped, ReviewFailures         uint64
	ReviewPaging                          pagination.Page
	Scoring, FeedbackEnabled              bool
	FalsePositives, Malicious             int
	ChallengeSuggested, ChallengeRequired uint64
	Shared                                bool
	StoreFailures                         uint64
	Mode                                  risk.Mode
	Checked, Suggested, Denied            uint64
	Recent                                []RiskEvent
}

type RiskEvent = securitymodel.ReviewEntity

type riskControl struct {
	visitorLogin, visitorRegister         bool
	reviewDays                            int
	reviews                               chan RiskEvent
	journal                               *spool.Queue
	reviewDropped, reviewFailures         uint64
	scoring, adaptive, feedback           bool
	challengeSuggested, challengeRequired uint64
	shared                                bool
	mode                                  risk.Mode
	detector                              *risk.Detector
	mu                                    sync.Mutex
	checked, suggested, denied            uint64
	events                                [64]RiskEvent
	next, size                            int
}

// ConfigureRisk 仅在组合根启动、接收请求前调用，各开关独立于现有限流。
func (s *Service) ConfigureRisk(scoring, adaptive, feedback bool) {
	s.risk.scoring, s.risk.adaptive, s.risk.feedback = scoring, adaptive, feedback
}

func (s *Service) ConfigureVisitorChallenge(login, register bool) {
	s.risk.visitorLogin, s.risk.visitorRegister = login, register
}

func (r *riskControl) snapshot() RiskState {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := RiskState{Mode: r.mode, Checked: r.checked, Suggested: r.suggested, Denied: r.denied}
	state.Shared = r.shared
	state.ReviewDays, state.ReviewQueue = r.reviewDays, len(r.reviews)
	if r.journal != nil {
		state.ReviewQueue = r.journal.Len()
	}
	state.ReviewDropped, state.ReviewFailures = r.reviewDropped, r.reviewFailures
	state.Scoring, state.FeedbackEnabled = r.scoring, r.feedback
	state.ChallengeSuggested, state.ChallengeRequired = r.challengeSuggested, r.challengeRequired
	if r.detector != nil {
		state.StoreFailures = r.detector.StoreFailures()
	}
	for i := 0; i < r.size; i++ {
		e := r.events[(r.next+len(r.events)-1-i)%len(r.events)]
		state.Recent = append(state.Recent, e)
		switch e.Verdict {
		case "false_positive":
			state.FalsePositives++
		case "malicious":
			state.Malicious++
		}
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
	if s.risk.adaptive || s.risk.visitorLogin || s.risk.visitorRegister {
		ctx = risk.WithChallenge(ctx)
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
	event.Score = d.Score
	if action == risk.AdminLogin || action == risk.SiteLogin || action == risk.Register {
		enabled := action == risk.AdminLogin && rr.control.adaptive ||
			action == risk.SiteLogin && rr.control.visitorLogin && subject.VisitorChallenge ||
			action == risk.Register && rr.control.visitorRegister && subject.VisitorChallenge
		event.ChallengeSuggested = d.Challenge
		if enabled && !denied && rr.control.mode.Enforces(action) && (d.Challenge || d.Fingerprint == "") {
			if d.Fingerprint == "" {
				event.Reasons = "unknown_source"
				event.ChallengeSuggested = true
			}
			event.ChallengeRequired = true
			risk.RequireChallengeFor(rr.ctx, action)
		}
	}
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
	r.checked++
	if e.Suggested {
		r.suggested++
	}
	if e.Denied {
		r.denied++
	}
	if e.ChallengeSuggested {
		r.challengeSuggested++
	}
	if e.ChallengeRequired {
		r.challengeRequired++
	}
	if e.Reasons == "" && !e.Suggested && !e.ChallengeSuggested {
		r.mu.Unlock()
		return
	}
	if r.feedback {
		var id [16]byte
		rand.Read(id[:])
		e.ID, e.Version = hex.EncodeToString(id[:]), 1
	}
	if r.reviews != nil {
		e.UpdateTime = e.At
		e.ExpiresAt = e.At.AddDate(0, 0, r.reviewDays)
		e.RequestID, e.TraceID = "", ""
		if r.journal != nil {
			r.mu.Unlock()
			// 磁盘同步期间不持有计数锁，其他请求可合并提交。
			if err := appendRecord(r.journal, e); err != nil {
				r.mu.Lock()
				r.reviewDropped++
				lost := r.reviewDropped
				r.mu.Unlock()
				if lost == 1 || lost%1024 == 0 {
					logger.Scene("security").With("dropped", lost).Error(err, "异常复核记录未写入持久队列")
				}
			}
			return
		}
		select {
		case r.reviews <- e:
		default:
			r.reviewDropped++
		}
		r.mu.Unlock()
		return
	}
	r.events[r.next] = e
	r.next = (r.next + 1) % len(r.events)
	r.size = min(r.size+1, len(r.events))
	r.mu.Unlock()
}

// Feedback 只修正有效期内异常事件的人工判定。反馈和检测器相互隔离，避免误标影响放行。
func (s *Service) Feedback(ctx context.Context, userID uint64, req *securitydto.FeedbackReq) error {
	if err := s.requireSuper(ctx, userID); err != nil {
		return err
	}
	r := &s.risk
	if !r.feedback || !s.RiskEnabled() {
		return securityenums.Err(securityenums.ErrFeedbackOff)
	}
	if req == nil || len(req.EventID) != 32 || req.Version == 0 ||
		(req.Verdict != "false_positive" && req.Verdict != "malicious" && req.Verdict != "clear") {
		return securityenums.Err(securityenums.ErrVerdict)
	}
	if _, err := hex.DecodeString(req.EventID); err != nil || req.Version >= 1<<63-1 {
		return securityenums.Err(securityenums.ErrVerdict)
	}
	verdict := req.Verdict
	if verdict == "clear" {
		verdict = ""
	}
	if r.reviews != nil {
		ok, err := s.model.PatchReview(ctx, req.EventID, req.Version, userID, verdict, time.Now().UTC())
		if err != nil {
			return err
		}
		if !ok {
			return securityenums.Err(securityenums.ErrEventStale)
		}
		return nil
	}
	// 在同一临界区验证本实例编号和版本，避免已淘汰的旧表单或并发编辑覆盖新结论。
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := 0; i < r.size; i++ {
		e := &r.events[i]
		if e.ID != req.EventID {
			continue
		}
		if e.Version != req.Version {
			break
		}
		if verdict != e.Verdict {
			e.Verdict = verdict
			e.Version++
			e.ReviewedAt, e.ReviewedBy = time.Now().UTC(), userID
		}
		return nil
	}
	return securityenums.Err(securityenums.ErrEventStale)
}
