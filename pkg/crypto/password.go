package crypto

import (
	"context"
	"runtime"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

const heavyBcryptCostThreshold = 8

var (
	bcryptSemOnce sync.Once
	bcryptSem     chan struct{}
)

// bcryptSemaphore 返回高成本密码运算的并发隔离信号量：
// 多核场景预留 1 个逻辑核给非认证请求，防止登录/注册尖峰通过 bcrypt 饿死全站读写与调度。
func bcryptSemaphore() chan struct{} {
	bcryptSemOnce.Do(func() {
		procs := runtime.GOMAXPROCS(0)
		limit := procs - 1
		if limit < 2 {
			limit = 2
		}
		bcryptSem = make(chan struct{}, limit)
	})
	return bcryptSem
}

func acquireBcryptSlot(ctx context.Context) (func(), error) {
	sem := bcryptSemaphore()
	if ctx == nil {
		sem <- struct{}{}
		return func() { <-sem }, nil
	}
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// HashPasswordContext 使用 bcrypt 生成口令哈希；当 cost >= 8 时进入并发隔离信号量并响应 ctx 取消。
func HashPasswordContext(ctx context.Context, password string, cost int) ([]byte, error) {
	if cost >= heavyBcryptCostThreshold {
		release, err := acquireBcryptSlot(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	return bcrypt.GenerateFromPassword([]byte(password), cost)
}

// ComparePasswordContext 校验 bcrypt 口令哈希；高成本哈希通过并发信号量隔离 CPU 并响应 ctx 取消。
func ComparePasswordContext(ctx context.Context, hashedPassword, password []byte) error {
	cost, err := bcrypt.Cost(hashedPassword)
	if err == nil && cost >= heavyBcryptCostThreshold {
		release, aerr := acquireBcryptSlot(ctx)
		if aerr != nil {
			return aerr
		}
		defer release()
	}
	return bcrypt.CompareHashAndPassword(hashedPassword, password)
}
