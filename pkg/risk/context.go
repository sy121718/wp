// Package risk 提供请求内业务动作检查与短期行为检测。
package risk

import "context"

type Action string

const (
	AdminLogin  Action = "admin_login"
	SiteLogin   Action = "site_login"
	Register    Action = "register"
	Checkout    Action = "checkout"
	CreateOrder Action = "create_order"
)

// Subject 只供当前请求计算匿名关联键，禁止将其写入日志。
type Subject struct{ Project, Site, Account, Session string }

type checkKey struct{}

func WithCheck(ctx context.Context, check func(Action, Subject) error) context.Context {
	return context.WithValue(ctx, checkKey{}, check)
}

// Check 由业务服务在副作用前调用。非 HTTP 任务没有请求信号，仍执行原业务校验。
func Check(ctx context.Context, action Action, subject Subject) error {
	if check, ok := ctx.Value(checkKey{}).(func(Action, Subject) error); ok && check != nil {
		return check(action, subject)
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
