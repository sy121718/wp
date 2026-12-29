package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"weak"
)

func executionTemplate(t testing.TB, src string) *Template {
	t.Helper()
	loader := NewInMemLoader()
	loader.Set("box.jet", `{{block box()}}{{yieldSlot("header","none")}}[{{yield content}}]{{end}}`)
	loader.Set("page.jet", src)
	tpl, err := NewSet(loader).GetTemplate("page.jet")
	if err != nil {
		t.Fatal(err)
	}
	return tpl
}

func BenchmarkExecutionMemory(b *testing.B) {
	const n = 10000
	m := make(map[int]int, n)
	for i := range n {
		m[i] = i
	}
	seq := iter.Seq[int](func(yield func(int) bool) {
		for i := range n {
			if !yield(i) {
				return
			}
		}
	})
	for _, tc := range []struct {
		name, src string
		data      any
	}{
		{"slice", `{{range .}}x{{end}}`, make([]int, n)},
		{"discard", `{{range _, v := .}}x{{end}}`, make([]int, n)},
		{"map", `{{range .}}x{{end}}`, m},
		{"seq", `{{range .}}x{{end}}`, seq},
		{"slot", `{{import "box.jet"}}{{slotOpen("header")}}{{.}}{{slotClose()}}{{yield box()}}`, strings.Repeat("a", 256<<10)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			tpl := executionTemplate(b, tc.src)
			b.ReportAllocs()
			for b.Loop() {
				if err := tpl.Execute(io.Discard, nil, tc.data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

type retainedInput struct {
	Slice   []int
	Array   [1]int
	Map     map[int]int
	Channel chan int
}

func executeOnce(t *testing.T, tpl *Template) weak.Pointer[retainedInput] {
	input := &retainedInput{Slice: []int{1}, Array: [1]int{1}, Map: map[int]int{1: 1}, Channel: make(chan int, 1)}
	input.Channel <- 1
	close(input.Channel)
	ref := weak.Make(input)
	var out bytes.Buffer
	if err := tpl.Execute(&out, nil, input); err != nil || out.String() != "1" {
		t.Fatalf("遍历失败 %q %v", out.String(), err)
	}
	return ref
}

// 反射取得的字段也可能间接持有整个请求。第一次 GC 后就应释放，不能等 sync.Pool 的第二轮。
func TestRangeReleasesRequest(t *testing.T) {
	for _, field := range []string{"Slice", "Array", "Map", "Channel"} {
		tpl := executionTemplate(t, "{{range ."+field+"}}{{.}}{{end}}")
		ref := executeOnce(t, tpl)
		runtime.GC()
		if ref.Value() != nil {
			t.Errorf("%s 遍历后仍持有请求对象", field)
		}
	}
}

func TestRenderCancellation(t *testing.T) {
	tpl := executionTemplate(t, `{{block first()}}first{{end}}{{block second()}}second{{end}}`)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out bytes.Buffer
	if err := tpl.ExecuteContext(ctx, &out, nil, nil); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("已取消的入口 %q %v", out.String(), err)
	}
	if err := tpl.ExecuteBlocksContext(ctx, &out, []string{"first", "second"}, nil, nil); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("已取消的块入口 %q %v", out.String(), err)
	}
	for _, src := range []string{
		`{{try}}{{range .}}{{stop()}}{{end}}{{catch err}}caught{{end}}after`,
		`{{try}}{{stop()}}{{end}}after`,
		`{{block first()}}{{stop()}}{{end}}{{block second()}}second{{end}}`,
	} {
		page := executionTemplate(t, src)
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		vars := make(VarMap).Set("stop", func() string { calls++; cancel(); return "" })
		out.Reset()
		var err error
		if strings.Contains(src, "block first") {
			err = page.ExecuteBlocksContext(ctx, &out, []string{"first", "second"}, vars, nil)
		} else {
			err = page.ExecuteContext(ctx, &out, vars, make([]int, 100000))
		}
		cancel()
		if !errors.Is(err, context.Canceled) || calls != 1 || out.Len() != 0 {
			t.Fatalf("取消后仍执行 %q: 次数=%d 输出=%q 错误=%v", src, calls, out.String(), err)
		}
	}
}

func TestRangeBlockedChannelDeadline(t *testing.T) {
	page := executionTemplate(t, `{{try}}{{range .}}{{.}}{{else}}empty{{end}}{{catch err}}caught{{end}}`)
	ch := make(chan int)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	var out bytes.Buffer
	go func() { done <- page.ExecuteContext(ctx, &out, nil, ch) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) || out.Len() != 0 {
			t.Fatalf("未传递截止时间 %v %q", err, out.String())
		}
	case <-time.After(2 * time.Second):
		close(ch)
		<-done
		t.Fatal("等待通道时未响应取消")
	}
}

func TestRangeSeqStreaming(t *testing.T) {
	tpl := executionTemplate(t, `{{range value := .}}{{value}}{{else}}empty{{end}}`)
	var out bytes.Buffer
	seq := iter.Seq[int](func(yield func(int) bool) {
		for i := range 4 {
			if !yield(i) {
				t.Errorf("第 %d 项提前中断", i)
				return
			}
			if out.Len() != i+1 {
				t.Errorf("第 %d 项返回前尚未渲染", i)
			}
		}
	})
	if err := tpl.Execute(&out, nil, seq); err != nil || out.String() != "0123" {
		t.Fatalf("顺序错误 %q %v", out.String(), err)
	}
}

func TestRangeSeqCancelAndRecover(t *testing.T) {
	page := executionTemplate(t, `{{try}}{{range k,v := .}}{{check(k,v)}}{{else}}empty{{end}}{{catch err}}caught{{end}}`)
	for _, interrupt := range []bool{true, false} {
		ctx, cancel := context.WithCancel(t.Context())
		calls, produced := 0, 0
		stopped, cleaned := false, false
		seq := iter.Seq2[int, int](func(yield func(int, int) bool) {
			defer func() { cleaned = true }()
			for i := range 100000 {
				produced++
				if !yield(i, i*2) {
					stopped = true
					return
				}
			}
		})
		vars := make(VarMap).Set("check", func(k, v int) (string, error) {
			calls++
			if k*2 != v || k != calls-1 {
				t.Fatalf("迭代值错误 %d %d", k, v)
			}
			if calls == 7 {
				if interrupt {
					cancel()
				} else {
					return "", errors.New("打断")
				}
			}
			return "x", nil
		})
		var out bytes.Buffer
		err := page.ExecuteContext(ctx, &out, vars, seq)
		cancel()
		if !stopped || !cleaned || produced != 7 || calls != 7 {
			t.Fatalf("未终止序列，已生成%d项，消费%d项，停止=%t 清理=%t", produced, calls, stopped, cleaned)
		}
		if interrupt {
			if !errors.Is(err, context.Canceled) || out.Len() != 0 {
				t.Fatalf("取消被捕获 %q %v", out.String(), err)
			}
		} else if err != nil || out.String() != "caught" {
			t.Fatalf("异常恢复错误 %q %v", out.String(), err)
		}
	}
}

type executionBadWriter struct{ err error }

func (w executionBadWriter) Write([]byte) (int, error) { return 0, w.err }

func TestSlotWritesReportErrors(t *testing.T) {
	sentinel := errors.New("写入失败")
	for _, src := range []string{
		`{{import "box.jet"}}{{slot("header","test")}}{{yield box()}}`,
		`{{import "box.jet"}}{{yield box()}}`,
		`{{try}}text{{catch err}}caught{{end}}`,
	} {
		page := executionTemplate(t, src)
		for _, cause := range []error{sentinel, nil} {
			want := cause
			if cause == nil {
				want = io.ErrShortWrite
			}
			if err := page.Execute(executionBadWriter{cause}, nil, nil); !errors.Is(err, want) {
				t.Errorf("未传递写入错误 %s：%v", src, err)
			}
		}
	}
}

func TestNestedCapturedSlotIsolation(t *testing.T) {
	tpl := executionTemplate(t, `{{import "box.jet"}}{{slotOpen("header")}}A{{.}}{{slotOpen("header")}}B{{.}}{{slotClose()}}{{yield box()}}C{{.}}{{slotClose()}}{{yield box()}}`)
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			raw := fmt.Sprintf("<w%d>", i)
			safe := fmt.Sprintf("&lt;w%d&gt;", i)
			want := "A" + safe + "B" + safe + "[]C" + safe + "[]"
			for range 50 {
				var out strings.Builder
				if err := tpl.ExecuteContext(t.Context(), &out, nil, raw); err != nil || out.String() != want {
					t.Errorf("插槽串值 %q %v", out.String(), err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestRangeLargeIndexAndDot(t *testing.T) {
	const n = 100000
	rows := make([]int, n)
	rows[256], rows[n-1] = 47, 52
	page := executionTemplate(t, `{{range k := rows}}{{if k == 256 || k == 99999}}{{k}}={{.}};{{end}}{{end}}{{.}}`)
	var out strings.Builder
	if err := page.Execute(&out, make(VarMap).Set("rows", &rows), "outer"); err != nil || out.String() != "256=47;99999=52;outer" {
		t.Fatalf("索引或点值错误 %q %v", out.String(), err)
	}
}

func TestRangeRetainedYield(t *testing.T) {
	var retained func(string) bool
	seq := iter.Seq[string](func(yield func(string) bool) {
		retained = yield
		yield("ok")
	})
	page := executionTemplate(t, `{{range .}}{{.}}{{end}}`)
	var out strings.Builder
	if err := page.Execute(&out, nil, seq); err != nil || out.String() != "ok" {
		t.Fatalf("序列执行错误 %q %v", out.String(), err)
	}
	if retained == nil || retained("late") || out.String() != "ok" {
		t.Fatalf("过期回调仍能执行 %q", out.String())
	}
}

func TestRangeBinding(t *testing.T) {
	ch := make(chan int, 1)
	ch <- 9
	close(ch)
	for _, tc := range []struct {
		src  string
		data any
		want string
	}{
		{`{{range k, _ := rows}}{{k}}{{.}}{{end}}`, map[string]int{"x": 9}, "xouter"},
		{`{{range k := rows}}{{k}}{{.}}{{end}}`, map[string]int{"x": 9}, "x9"},
		{`{{range v := rows}}{{v}}{{.}}{{end}}`, ch, "9outer"},
		{`{{range rows}}{{.}}{{else}}{{.}}{{end}}`, (chan int)(nil), "outer"},
		{`{{range k, v := rows}}{{k}}{{v}}{{.}}{{end}}`, iter.Seq2[string, int](func(yield func(string, int) bool) { yield("x", 9) }), "x9outer"},
	} {
		page := executionTemplate(t, tc.src)
		var out strings.Builder
		if err := page.ExecuteContext(t.Context(), &out, make(VarMap).Set("rows", tc.data), "outer"); err != nil || out.String() != tc.want {
			t.Errorf("绑定 %s 得 %q %v", tc.src, out.String(), err)
		}
	}
}

func TestNestedSlotTryRestoresWriter(t *testing.T) {
	page := executionTemplate(t, `{{import "box.jet"}}{{slotOpen("header")}}start:{{try}}{{slotOpen("inner")}}bad{{slotClose()}}discard{{missingValue}}{{catch err}}recovered{{end}}:end{{slotClose()}}{{yield box()}}`)
	var out strings.Builder
	if err := page.Execute(&out, nil, nil); err != nil || out.String() != "start:recovered:end[]" {
		t.Fatalf("嵌套捕获错误 %q %v", out.String(), err)
	}
}

func TestRenderCancelDuringCall(t *testing.T) {
	for _, src := range []string{`{{stop()}}`, `{{try}}{{if isset(stop().Missing)}}bad{{else}}bad{{end}}{{catch err}}caught{{end}}`} {
		page := executionTemplate(t, src)
		ctx, cancel := context.WithCancel(t.Context())
		var out strings.Builder
		err := page.ExecuteContext(ctx, &out, make(VarMap).Set("stop", func() string { cancel(); return "late" }), nil)
		cancel()
		if !errors.Is(err, context.Canceled) || out.Len() != 0 {
			t.Errorf("%s 取消后仍写出 %q %v", src, out.String(), err)
		}
	}
}

func TestRangeSeqReturn(t *testing.T) {
	page := executionTemplate(t, `{{range .}}{{.}}{{return .}}{{else}}empty{{end}}`)
	produced := 0
	seq := iter.Seq[int](func(yield func(int) bool) {
		for i := range 100000 {
			produced++
			if !yield(i) {
				return
			}
		}
	})
	var out strings.Builder
	if err := page.Execute(&out, nil, seq); err != nil || out.String() != "0" || produced != 1 {
		t.Fatalf("return 后继续消费了序列，生成%d项、输出%q、错误%v", produced, out.String(), err)
	}
}
