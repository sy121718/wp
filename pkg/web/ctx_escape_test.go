package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// 本文件是「Ctx 不得逃逸出请求生命周期」这条约束的文档性测试。
//
// Router 把 Ctx、statusWriter 与动态路由参数缓冲打包成 pooledCtx 一起池化
// （见 context.go 的 acquireCtx / releaseCtx）：ServeHTTP 一返回，对象即被清空
// 并交给下一个请求。因此「请求结束后仍持有 *Ctx」不是性能问题，而是正确性问题：
// 逃逸指针读到的是别人的 Params / values / assigned。
//
// 两个测试各钉一半：
//   - TestPooledCtxStateDoesNotSurviveRelease 用真实的 acquire/release 复现串号现象；
//   - TestServeHTTPCtxDoesNotEscapeUnderConcurrency 在 -race 下跑并发请求，
//     固定合规写法——同步段取值，协程只捕获局部变量。

// reacquirePooledCtx 在归池后把同一个 pooledCtx 取回来，用于演示「同一块内存被下一个请求复用」。
//
// 第二个返回值表示池是否复用了同一对象：sync.Pool 在 GC 后可能给新对象，
// 那时串号演示不成立，但清空断言仍然有效，所以调用方按「跳过演示」处理而不是失败。
func reacquirePooledCtx(t *testing.T, first *pooledCtx) (*pooledCtx, bool) {
	t.Helper()
	for i := 0; i < 64; i++ {
		pc := acquireCtx(httptest.NewRecorder(),
			httptest.NewRequest(http.MethodGet, "/second", nil), ProtocolHTMLPage, nil)
		if pc == first {
			return pc, true
		}
		releaseCtx(pc)
	}
	return nil, false
}

// TestPooledCtxStateDoesNotSurviveRelease 断言归池即清空，并复现「生命周期外读 Ctx」的后果。
func TestPooledCtxStateDoesNotSurviveRelease(t *testing.T) {
	first := acquireCtx(httptest.NewRecorder(),
		httptest.NewRequest(http.MethodGet, "/first", nil), ProtocolHTMLPage, nil)
	if first.paramBuf == nil {
		first.paramBuf = make(map[string]string, 4)
	}
	first.paramBuf["id"] = "first"
	first.ctx.Params = first.paramBuf
	first.ctx.Set("actor", "alice")
	first.ctx.Assign("title", "first-page")

	// 违规持有：把一个 *Ctx 留到请求之外（协程、回调、队列 payload 都是这个形状）。
	escaped := &first.ctx

	releaseCtx(first)

	// 归池即清空：逃逸指针读不到上一个请求的任何事实。
	if got := escaped.Param("id"); got != "" {
		t.Fatalf("归池后仍读到上一个请求的 Params：id=%q", got)
	}
	if v, ok := escaped.Get("actor"); ok {
		t.Fatalf("归池后仍读到上一个请求的 values：actor=%v", v)
	}
	if got := escaped.Assigned(); got != nil {
		t.Fatalf("归池后仍读到上一个请求的 assigned：%v", got)
	}

	second, reused := reacquirePooledCtx(t, first)
	if !reused {
		t.Log("池未复用同一对象（GC 后属正常），跳过「同一块内存被下一个请求覆盖」的串号演示")
		return
	}
	defer releaseCtx(second)

	if second.paramBuf == nil {
		second.paramBuf = make(map[string]string, 4)
	}
	second.paramBuf["id"] = "second"
	second.ctx.Params = second.paramBuf
	second.ctx.Set("actor", "bob")

	// 合规读法：第二个请求只看到自己的事实，看不到第一个请求的。
	if got := second.ctx.Param("id"); got != "second" {
		t.Fatalf("第二个请求的参数被污染：id=%q，期望 second", got)
	}
	if got := second.ctx.GetString("actor"); got != "bob" {
		t.Fatalf("第二个请求的 values 被污染：actor=%q，期望 bob", got)
	}

	// 违规读法的后果：逃逸指针与第二个请求共用同一块内存，
	// 它在请求生命周期外读到的是别人的参数——这就是「串号」。
	// 断言它此刻确实读到 second，是为了让「不许逃逸」这条约束可执行、可复现。
	if got := escaped.Param("id"); got != "second" {
		t.Fatalf("逃逸指针应读到后一个请求的参数（串号现象），got %q", got)
	}
}

// TestServeHTTPCtxDoesNotEscapeUnderConcurrency 在 -race 下并发跑真实请求链路。
//
// 处理器在协程里只使用同步段取出的局部值（id / tag / assigned），绝不捕获 *Ctx；
// 一旦有人改成在协程里读 c.*，这里会同时暴露数据竞争与串号的响应体。
func TestServeHTTPCtxDoesNotEscapeUnderConcurrency(t *testing.T) {
	r := New(nil)
	r.Use(func(c *Ctx) {
		// 同步段取值：这条 tag 是当前请求私有的事实。
		c.Set("tag", c.Param("id")+"@"+c.Request().URL.Path)
		c.Assign("tag", c.GetString("tag"))
		c.Next()
	})
	r.GET("/items/{id}", func(c *Ctx) Result {
		// 合规写法：需要异步处理时，同步段先取值，闭包只捕获局部变量。
		id := c.Param("id")
		tag := c.GetString("tag")
		assigned, _ := c.Assigned()["tag"].(string)

		done := make(chan string, 1)
		go func() {
			done <- fmt.Sprintf("id=%s tag=%s assigned=%s", id, tag, assigned)
		}()
		_, _ = c.Writer().Write([]byte(<-done))
		return nil
	})

	const workers, rounds = 16, 40
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func(w int) {
			defer wg.Done()
			for i := 0; i < rounds; i++ {
				id := fmt.Sprintf("w%d-r%d", w, i)
				path := "/items/" + id
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

				want := fmt.Sprintf("id=%s tag=%s@%s assigned=%s@%s", id, id, path, id, path)
				if got := rec.Body.String(); got != want {
					t.Errorf("worker %d 第 %d 轮：响应体=%q，期望 %q", w, i, got, want)
				}
			}
		}(w)
	}
	wg.Wait()
}
