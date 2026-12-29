// Package risk 提供请求内业务动作检查与短期行为检测。
package risk

import (
	"context"
	"sync/atomic"
)

type Action string

const (
	AdminLogin  Action = "admin_login"
	SiteLogin   Action = "site_login"
	Register    Action = "register"
	Checkout    Action = "checkout"
	CreateOrder Action = "create_order"
)

// Subject 只供当前请求计算匿名关联键，禁止将其写入日志。
type Subject struct {
	Project, Site, Account, Session string
	VisitorChallenge                bool
}

type checkKey struct{}

func WithCheck(ctx context.Context, check func(Action, Subject) error) context.Context {
	return context.WithValue(ctx, checkKey{}, check)
}

// Check 由业务服务在副作用前调用。非 HTTP 任务没有请求信号，仍执行原业务校验。
func Check(ctx context.Context, action Action, subject Subject) error {
	if check, ok := ctx.Value(checkKey{}).(func(Action, Subject) error); ok && check != nil {
		err := check(action, subject)
		if err == nil {
			if state, ok := ctx.Value(challengeKey{}).(*challengeState); ok {
				state.checked.Or(challengeBit(action))
			}
		}
		return err
	}
	return nil
}

// Mode 在实例启动时固定。灰度模式只对登录执行，其余动作继续观察。
type Mode string

const (
	Off       Mode = "off"
	Observe   Mode = "observe"
	LoginOnly Mode = "login"
	Enforce   Mode = "enforce"
)

func (m Mode) Enforces(action Action) bool {
	return m == Enforce || m == LoginOnly && (action == AdminLogin || action == SiteLogin)
}

// 仅在当前请求传递登录检查结果。未装配、未检查及检查失败均不免除挑战。
type challengeKey struct{}
type challengeState struct {
	checked, required atomic.Uint32
}

func WithChallenge(ctx context.Context) context.Context {
	return context.WithValue(ctx, challengeKey{}, &challengeState{})
}

func challengeBit(action Action) uint32 {
	switch action {
	case AdminLogin:
		return 1
	case SiteLogin:
		return 2
	case Register:
		return 4
	}
	return 0
}

func RequireChallengeFor(ctx context.Context, action Action) {
	if state, ok := ctx.Value(challengeKey{}).(*challengeState); ok {
		state.required.Or(challengeBit(action))
	}
}

func ChallengeRequiredFor(ctx context.Context, action Action) bool {
	state, ok := ctx.Value(challengeKey{}).(*challengeState)
	bit := challengeBit(action)
	return !ok || state.checked.Load()&bit == 0 || state.required.Load()&bit != 0
}
