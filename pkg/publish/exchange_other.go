//go:build !linux

package publish

import (
	"context"
	"errors"
)

// 非 Linux 保留原有单路径写法，拒绝不具备目录交换能力的批次。
func withRootLock(_ context.Context, _ string, fn func() error) error { return fn() }
func exchangeActive(_, _ string, _ bool) error {
	return errors.New("当前平台不支持原子目录交换")
}
