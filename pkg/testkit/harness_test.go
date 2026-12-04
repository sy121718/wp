package testkit_test

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go_wp/pkg/testkit"
)

func TestHarnessIsolatesInstanceState(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	a := testkit.New(t)
	b := testkit.New(t)

	a.Cache().Set("shared", "a")
	if _, ok := b.Cache().Get("shared"); ok {
		t.Fatal("两个 Harness 的内存缓存不得共享")
	}

	if err := a.Queue().Enqueue("demo.task", map[string]string{"v": "a"}); err != nil {
		t.Fatalf("入队失败: %v", err)
	}
	if got := b.Queue().Count(""); got != 0 {
		t.Fatalf("另一个 Harness 不应看到任务: %d", got)
	}

	a.Clock().Advance(time.Hour)
	if b.Clock().Now().Equal(a.Clock().Now()) {
		t.Fatalf("两个 Harness 的假时钟不得共享: %s", b.Clock().Now())
	}

	if _, err := a.Storage().Put(ctx, "demo/key", strings.NewReader("a"), 1); err != nil {
		t.Fatalf("写存储失败: %v", err)
	}
	if ok, err := b.Storage().Exists(ctx, "demo/key"); err != nil || ok {
		t.Fatalf("两个 Harness 的存储不得共享: ok=%v err=%v", ok, err)
	}
}

// TestHarnessParallelIsolation 并发压两个 Harness，任何一个串态都会让计数翻倍。
func TestHarnessParallelIsolation(t *testing.T) {
	t.Parallel()

	const rounds = 200
	ctx := context.Background()

	write := func(h *testkit.Harness, tag string) {
		for i := range rounds {
			h.Cache().Set(tag+strconv.Itoa(i), tag)
			if err := h.Queue().Enqueue("round", map[string]string{"tag": tag}); err != nil {
				t.Errorf("入队失败: %v", err)
				return
			}
			if _, err := h.Storage().Put(ctx, tag+"/"+strconv.Itoa(i), strings.NewReader(tag), int64(len(tag))); err != nil {
				t.Errorf("写存储失败: %v", err)
				return
			}
		}
	}

	first, second := testkit.New(t), testkit.New(t)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); write(first, "a") }()
	go func() { defer wg.Done(); write(second, "b") }()
	wg.Wait()

	if got := first.Queue().Count(""); got != rounds {
		t.Fatalf("第一个 Harness 任务数不符: %d != %d", got, rounds)
	}
	if got := second.Queue().Count(""); got != rounds {
		t.Fatalf("第二个 Harness 任务数不符: %d != %d", got, rounds)
	}
	if got := first.Cache().Len(); got != rounds {
		t.Fatalf("第一个 Harness 缓存条目数不符: %d != %d", got, rounds)
	}
	if _, ok := first.Cache().Get("b0"); ok {
		t.Fatal("第一个 Harness 读到了第二个 Harness 的缓存键")
	}
}

func TestHarnessHTTPAssertions(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		name := r.URL.Query().Get("name")
		_, _ = w.Write([]byte(`{"code":0,"message":"ok","data":{"name":"` + name + `","trace":"` + r.Header.Get("X-Trace") + `"}}`))
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(append([]byte(`{"code":0,"message":"ok","data":`), body...))
	})
	mux.HandleFunc("/denied", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":403,"message":"forbidden"}`))
	})

	h := testkit.New(t, testkit.WithHandler(mux))

	if h.BaseURL() == "" {
		t.Fatal("挂了 handler 后应返回服务地址")
	}

	var hello struct {
		Data struct {
			Name  string `json:"name"`
			Trace string `json:"trace"`
		} `json:"data"`
	}
	h.Get("/hello", testkit.WithQuery("name", "wp"), testkit.WithHeader("X-Trace", "t-1")).
		ExpectStatus(http.StatusOK).
		JSON(&hello)
	if hello.Data.Name != "wp" || hello.Data.Trace != "t-1" {
		t.Fatalf("查询参数或请求头未生效: %+v", hello.Data)
	}

	h.PostJSON("/echo", map[string]string{"k": "v"}).
		ExpectStatus(http.StatusOK).
		Contains(`"k":"v"`)

	h.Get("/denied").ExpectStatus(http.StatusForbidden).Contains("forbidden")
}

func TestHarnessWithoutHandler(t *testing.T) {
	t.Parallel()

	h := testkit.New(t)
	if h.BaseURL() != "" || h.Server() != nil {
		t.Fatal("未挂 handler 时不应启动测试服务")
	}
	if h.DB() != nil {
		t.Fatal("未注入数据库时 DB() 应为 nil")
	}
}

func TestSyncUsesVirtualTime(t *testing.T) {
	t.Parallel()

	// 气泡内的 time.Now 也是虚拟时钟，只能在气泡外测量真实耗时。
	start := time.Now()
	testkit.Sync(t, func(t *testing.T) {
		done := make(chan struct{})
		go func() {
			time.Sleep(time.Hour)
			close(done)
		}()
		testkit.Wait()
		<-done
	})

	if elapsed := time.Since(start); elapsed > time.Minute {
		t.Fatalf("虚拟时钟未生效，实际耗时 %s", elapsed)
	}
}

func TestEventually(t *testing.T) {
	t.Parallel()

	var flag atomic.Bool
	go func() {
		time.Sleep(20 * time.Millisecond)
		flag.Store(true)
	}()
	testkit.Eventually(t, time.Second, flag.Load)
}
