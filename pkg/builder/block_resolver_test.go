package builder

import (
	"errors"

	"go_wp/pkg/builder/core"
)

// errBlockUnavailable 表示全局引用目标块不存在，用于解析器桩。
var errBlockUnavailable = errors.New("块不可用")

// blockResolverFunc 把函数适配成 core.BlockResolver，供测试注入。
type blockResolverFunc func(blockID string) ([]*core.Node, error)

func (f blockResolverFunc) ResolveBlockRoot(blockID string) ([]*core.Node, error) {
	return f(blockID)
}
