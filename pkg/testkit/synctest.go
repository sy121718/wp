package testkit

import (
	"net/url"
	"testing"
	"testing/synctest"
	"time"
)

// Sync 在 synctest 虚拟时间气泡中运行 fn。
//
// 气泡内的 time.Sleep、time.After、timer 都由虚拟时钟驱动，不会真实等待；
// 气泡结束前所有协程必须结束。用于确定性验证超时、退避、心跳与并发时序。
func Sync(t *testing.T, fn func(t *testing.T)) {
	t.Helper()
	synctest.Test(t, fn)
}

// Wait 阻塞到气泡内所有协程都进入持久阻塞状态。
//
// 只能在 Sync 的回调里调用。
func Wait() { synctest.Wait() }

// Eventually 轮询 cond 直到成立或超时；用于没有虚拟时钟的异步场景。
func Eventually(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !cond() {
		t.Fatalf("%s 内条件未成立", timeout)
	}
}

// QueryEscape 是 url.QueryEscape 的测试便捷包装。
func QueryEscape(value string) string { return url.QueryEscape(value) }
