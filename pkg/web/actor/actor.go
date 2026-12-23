package actor

import (
	"context"
	"sync"
)

type Actor struct {
	ID int64

	Name string
}

func (a Actor) System() bool { return a.ID == 0 && a.Name == "" }

type ctxKey struct{}

func WithActor(ctx context.Context, a Actor) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxKey{}, a)
}

func From(ctx context.Context) Actor {
	if ctx == nil {
		return Actor{}
	}
	if a, ok := ctx.Value(ctxKey{}).(Actor); ok {
		return a
	}
	return Actor{}
}

// RoleCodesFunc 由应用在装配期注入：按用户 id 返回角色码。
type RoleCodesFunc func(ctx context.Context, userID string) ([]string, error)

var (
	roleCodesMu       sync.RWMutex
	roleCodesProvider RoleCodesFunc
)

// SetRoleCodesProvider 注入角色码读口（装配期一次）。
func SetRoleCodesProvider(fn RoleCodesFunc) {
	roleCodesMu.Lock()
	roleCodesProvider = fn
	roleCodesMu.Unlock()
}

// RoleCodes 返回某用户的角色码；读口未注入时返回空。
func RoleCodes(ctx context.Context, userID string) ([]string, error) {
	roleCodesMu.RLock()
	fn := roleCodesProvider
	roleCodesMu.RUnlock()
	if fn == nil {
		return nil, nil
	}
	return fn(ctx, userID)
}
