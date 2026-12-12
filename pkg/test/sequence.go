package test

import "slices"

// ShrinkSequence 分块删除操作，返回预算内仍能复现相同故障的较短序列。
// replay 每次须从独立初始状态执行；返回稳定的故障类别，空串表示没有复现。
// 预算仅限制额外重放次数，不对环境错误或不同的业务错误做等价假设。
func ShrinkSequence[T any](steps []T, failure string, budget int, replay func([]T) string) []T {
	best := slices.Clone(steps)
	if failure == "" {
		return best
	}
	for size := len(best) / 2; size > 0 && budget > 0; size /= 2 {
		for at := 0; at+size <= len(best) && len(best) > 1 && budget > 0; {
			candidate := slices.Delete(slices.Clone(best), at, at+size)
			budget--
			if replay(slices.Clone(candidate)) == failure {
				best = candidate
				at = 0
			} else {
				at++
			}
		}
	}
	return best
}
