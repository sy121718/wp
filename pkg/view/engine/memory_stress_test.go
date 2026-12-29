//go:build linux && jetstress

package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/metrics"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"text/template"
	"time"
)

type jmKey struct{}
type jmRow struct {
	Number            int
	Name, Description string
}
type jmData struct {
	Owner, Text, Large string
	Rows               []jmRow
	Maps               []map[string]any
}

const (
	jmEscape = iota
	jmStruct
	jmMap
	jmSlots
	jmFunctions
	jmFail
	jmRecover
	jmLarge
	jmKinds
)

// 失败后下一次执行走无插槽的卡片，用于检验上次未完成的捕获和待分配插槽是否泄漏。
var jmMix = [...]int{
	jmEscape, jmFunctions, jmEscape, jmStruct, jmSlots, jmEscape, jmFail, jmRecover,
	jmFunctions, jmEscape, jmSlots, jmEscape, jmEscape, jmFunctions, jmEscape, jmMap,
	jmLarge, jmEscape, jmEscape, jmFunctions, jmEscape, jmSlots, jmEscape, jmFunctions,
	jmEscape, jmRecover, jmEscape, jmEscape, jmFunctions, jmEscape, jmFail, jmRecover,
}

type jmWorker struct {
	templates [2][jmKinds]*Template
	data      *jmData
	want      [jmKinds][]byte
	buf       bytes.Buffer
	id        string
}
type jmResult struct {
	ops, failures, output int64
	err                   error
}

func jmFixture(t *testing.T, workers int) []*jmWorker {
	t.Helper()
	loader := NewInMemLoader()
	loader.Set("mem-blocks.jet", `{{block box()}}<section><header>{{yieldSlot("head","none")}}</header>{{yield content}}{{if hasSlot("tail")}}<footer>{{yieldSlot("tail")}}</footer>{{end}}</section>{{end}}`)
	set := NewSet(loader)
	set.AddGlobalFunc("memCtx", Func(func(a Arguments) reflect.Value { return reflect.ValueOf(a.Runtime().RequestContext().Value(jmKey{})) }))
	set.AddGlobal("memUpper", strings.ToUpper)
	set.AddGlobal("memJoin", func(sep string, v ...string) string { return strings.Join(v, sep) })
	set.AddGlobal("memChecked", func(s string) (string, error) {
		if s == "fail" {
			return "", errors.New("memory-fixture-reject")
		}
		return s, nil
	})
	bodies := [jmKinds]string{
		`<p>{{.Owner}} {{.Text}}</p>`,
		`{{.Owner}}<ul>{{range _, row := .Rows}}<li>{{row.Number}}:{{row.Name}}|{{row.Description}}</li>{{end}}</ul>`,
		`{{.Owner}}<ul>{{range _, row := .Maps}}<li>{{row.Number}}:{{row.Name}}|{{row.Description}}</li>{{end}}</ul>`,
		`{{slotOpen("head")}}<strong>{{.Text}}</strong>{{slotClose()}}{{slot("tail",.Owner)}}{{yield box() content}}{{slot("head",.Owner)}}{{yield box() content}}{{.Text}}{{end}}{{end}}`,
		`{{memJoin(":",memUpper(.Owner),memChecked(.Text),.Owner)}}`,
		`{{.Owner}}{{slot("head","leaked")}}{{slotOpen("lost")}}{{.Text}}{{memChecked("fail")}}{{slotClose()}}`,
		`{{yield box() content}}{{.Owner}}{{end}}`,
		`{{slotOpen("head")}}{{.Large}}{{slotClose()}}{{yield box() content}}{{.Owner}}{{end}}`,
	}
	var hot [2][jmKinds]*Template
	for variant, prefix := range []string{"", `{{memCtx()}}|{{ownerToken}}|`} {
		for k, body := range bodies {
			name := fmt.Sprintf("memory-%d-%d.jet", variant, k)
			loader.Set(name, `{{import "mem-blocks.jet"}}`+prefix+body)
			tpl, err := set.GetTemplate(name)
			if err != nil {
				t.Fatalf("解析 %s: %v", name, err)
			}
			hot[variant][k] = tpl
		}
	}
	// 所有轮次使用相同的不可变大列表。预期值由标准库独立生成，不拿第一次渲染当正确答案。
	esc := template.HTMLEscapeString
	var list strings.Builder
	var rows []jmRow
	var maps []map[string]any
	for n := 0; n < 256; n++ {
		r := jmRow{n, fmt.Sprintf("Jet-%d<&>", n), strings.Repeat("描述 <x> & \"文本\" / ", 3)}
		rows = append(rows, r)
		maps = append(maps, map[string]any{"Number": n, "Name": r.Name, "Description": r.Description})
		fmt.Fprintf(&list, "<li>%d:%s|%s</li>", n, esc(r.Name), esc(r.Description))
	}
	payload := strings.Repeat("0123456789abcdef", 16384)
	ws := make([]*jmWorker, workers)
	for i := range ws {
		owner := fmt.Sprintf("worker-%02d", i)
		value := "测试 <script> & \" ' / " + owner
		safe := esc(value)
		w := &jmWorker{id: owner, templates: hot, data: &jmData{owner, value, payload, rows, maps}}
		w.buf.Grow(len(payload) + 1024)
		w.want[jmEscape] = []byte("<p>" + owner + " " + safe + "</p>")
		w.want[jmStruct] = []byte(owner + "<ul>" + list.String() + "</ul>")
		w.want[jmMap] = w.want[jmStruct]
		w.want[jmSlots] = []byte("<section><header><strong>" + safe + "</strong></header><section><header>" + owner + "</header>" + safe + "</section><footer>" + owner + "</footer></section>")
		w.want[jmFunctions] = []byte(strings.ToUpper(owner) + ":" + safe + ":" + owner)
		w.want[jmFail] = []byte(owner)
		w.want[jmRecover] = []byte("<section><header>none</header>" + owner + "</section>")
		w.want[jmLarge] = []byte("<section><header>" + payload + "</header>" + owner + "</section>")
		ws[i] = w
	}
	return ws
}

func (w *jmWorker) execute(kind int, seq int64, fresh bool, stats *jmResult) error {
	w.buf.Reset()
	var ctx context.Context = context.Background()
	var vars VarMap
	var token string
	variant := 0
	if fresh {
		variant = 1
		token = w.id + "-" + strconv.FormatInt(seq, 10)
		ctx = context.WithValue(ctx, jmKey{}, token)
		vars = make(VarMap).Set("ownerToken", token)
	}
	err := w.templates[variant][kind].ExecuteContext(ctx, &w.buf, vars, w.data)
	stats.ops++
	stats.output += int64(w.buf.Len())
	if kind == jmFail {
		var te *TemplateError
		if !errors.As(err, &te) || !strings.Contains(err.Error(), "memory-fixture-reject") {
			return fmt.Errorf("错误路径未按预期恢复: %v", err)
		}
		stats.failures++
	} else if err != nil {
		return err
	}
	got := w.buf.Bytes()
	if fresh {
		n := len(token)
		if len(got) < 2*n+2 || string(got[:n]) != token || got[n] != '|' || string(got[n+1:2*n+1]) != token || got[2*n+1] != '|' {
			return fmt.Errorf("请求标记不匹配 %s: %.80q", token, got)
		}
		got = got[2*n+2:]
	}
	if !bytes.Equal(got, w.want[kind]) {
		return fmt.Errorf("输出不匹配 kind=%d worker=%s seq=%d got=%d %.100q want=%d %.100q", kind, w.id, seq, len(got), got, len(w.want[kind]), w.want[kind])
	}
	return nil
}

type jmStage struct {
	name            string
	kinds           []int
	fresh           bool
	threads, cycles int
}

func (s jmStage) run(ws []*jmWorker, offset int64) jmResult {
	var wg sync.WaitGroup
	result := make([]jmResult, s.threads)
	start := make(chan struct{})
	for i := range result {
		worker := ws[i]
		wg.Go(func() {
			<-start
			r := &result[i]
			for cycle := i; cycle < s.cycles; cycle += s.threads {
				for index, kind := range s.kinds {
					seq := offset + int64(cycle*len(s.kinds)+index)
					if err := worker.execute(kind, seq, s.fresh, r); err != nil {
						r.err = err
						return
					}
				}
			}
		})
	}
	close(start)
	wg.Wait()
	var combined jmResult
	for _, r := range result {
		if r.err != nil {
			return r
		}
		combined.ops += r.ops
		combined.failures += r.failures
		combined.output += r.output
	}
	return combined
}

// 用预先打开的 /proc/self/statm 读当前 RSS。VmHWM 用 Linux getrusage 获取进程自启动以来峰值。
type jmProbe struct {
	file               *os.File
	raw                [160]byte
	gauges             []metrics.Sample
	rss, heap, objects uint64
	samples            int
	err                error
}

func (m *jmProbe) resident() uint64 {
	n, err := m.file.ReadAt(m.raw[:], 0)
	if err != nil && !errors.Is(err, io.EOF) {
		m.err = err
		return 0
	}
	i := bytes.IndexByte(m.raw[:n], ' ')
	if i < 0 {
		m.err = errors.New("statm 无 resident 字段")
		return 0
	}
	var pages uint64
	for _, d := range m.raw[i+1 : n] {
		if d < '0' || d > '9' {
			break
		}
		pages = pages*10 + uint64(d-'0')
	}
	if pages == 0 {
		m.err = errors.New("statm RSS 无效")
	}
	return pages * uint64(os.Getpagesize())
}

func (m *jmProbe) sample() {
	metrics.Read(m.gauges)
	m.rss = max(m.rss, m.resident())
	m.heap = max(m.heap, m.gauges[0].Value.Uint64())
	m.objects = max(m.objects, m.gauges[1].Value.Uint64())
	m.samples++
}

func (m *jmProbe) monitor(every time.Duration) func() {
	m.rss, m.heap, m.objects, m.samples = 0, 0, 0, 0
	m.sample()
	tick := time.NewTicker(every)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-tick.C:
				m.sample()
			case <-stop:
				tick.Stop()
				m.sample()
				return
			}
		}
	}()
	return func() { close(stop); <-done }
}

func jmInt(t *testing.T, key string, max int) int {
	t.Helper()
	n, e := strconv.Atoi(os.Getenv(key))
	if e != nil || n < 1 || n > max {
		t.Fatalf("%s 应在 1..%d 之间", key, max)
	}
	return n
}
func jmCollect() runtime.MemStats {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m
}
func jmProfile(t *testing.T, name string) {
	t.Helper()
	dir := os.Getenv("JETMEM_PROFILES")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".pprof"))
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(pprof.Lookup("heap").WriteTo(f, 0), f.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestJetMemoryStress(t *testing.T) {
	out := os.Getenv("JETMEM_OUT")
	if out == "" {
		t.Fatal("请通过 scripts/jet-memory.sh 启动")
	}
	rounds := jmInt(t, "JETMEM_ROUNDS", 100)
	workers := jmInt(t, "JETMEM_WORKERS", 64)
	scale := jmInt(t, "JETMEM_SCALE", 10000)
	interval := time.Duration(jmInt(t, "JETMEM_SAMPLE_MS", 1000)) * time.Millisecond
	rss, err := os.Open("/proc/self/statm")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rss.Close(); err != nil {
			t.Error(err)
		}
	}()
	probe := &jmProbe{file: rss, gauges: []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/objects:objects"}}}
	csv, err := os.Create(filepath.Join(out, "stages.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := csv.Close(); err != nil {
			t.Error(err)
		}
	}()
	record := func(format string, args ...any) {
		if _, err := fmt.Fprintf(csv, format+"\n", args...); err != nil {
			t.Fatal(err)
		}
	}
	record("stage,round,threads,ops,errors_expected,output_B,elapsed_ns,ns_per_op,allocated_B,B_per_op,allocs_per_op,gc,pause_ns,rss_before_B,rss_after_B,rss_peak_B,rss_hwm_B,heap_peak_B,objects_peak,samples,heap_before_B,objects_before,heap_after_B,objects_after,heap_2gc_B,objects_2gc,rss_2gc_B,heap_inuse_2gc_B,heap_released_2gc_B,goroutines_2gc")
	snapshot := func(label string) {
		m := jmCollect()
		t.Logf("%s HeapAlloc=%d HeapObjects=%d RSS=%d goroutines=%d", label, m.HeapAlloc, m.HeapObjects, probe.resident(), runtime.NumGoroutine())
		jmProfile(t, label)
	}
	snapshot("before-fixture")
	ws := jmFixture(t, workers)
	var warm jmResult
	for i, w := range ws {
		for k := 0; k < jmKinds; k++ {
			for _, fresh := range []bool{false, true} {
				if err := w.execute(k, -int64(i+1), fresh, &warm); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	snapshot("warm")
	live := runtime.NumGoroutine()
	baseline := jmCollect().HeapAlloc
	t.Logf("Go=%s P=%d 并发=%d 比例=%d%% 轮次=%d 采样间隔=%s 预热=%d", runtime.Version(), runtime.GOMAXPROCS(0), workers, scale, rounds, interval, warm.ops)
	stages := []jmStage{
		{"escape", []int{jmEscape}, false, 1, 10000},
		{"struct-256", []int{jmStruct}, false, 1, 1200},
		{"map-256", []int{jmMap}, false, 1, 1200},
		{"slots", []int{jmSlots}, false, 1, 6000},
		{"functions", []int{jmFunctions}, false, 1, 10000},
		{"fail-recover", []int{jmFail, jmRecover}, false, 1, 2500},
		{"slot-256KiB", []int{jmLarge}, false, 1, 160},
		{"mixed-serial", jmMix[:], true, 1, 500},
		{"mixed-parallel", jmMix[:], true, workers, 1000},
	}
	var total int64
	measure := func(s jmStage, round int) {
		before := jmCollect()
		r0 := probe.resident()
		stop := probe.monitor(interval)
		start := time.Now()
		run := s.run(ws, total)
		elapsed := time.Since(start).Nanoseconds()
		stop()
		var end runtime.MemStats
		runtime.ReadMemStats(&end)
		r1 := probe.resident()
		if run.err != nil {
			t.Fatal(run.err)
		}
		if run.ops != int64(s.cycles*len(s.kinds)) {
			t.Fatal("执行数错误")
		}
		var usage syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
			t.Fatal(err)
		}
		after := jmCollect()
		r2 := probe.resident()
		if probe.err != nil {
			t.Fatal(probe.err)
		}
		total += run.ops
		alloc := end.TotalAlloc - before.TotalAlloc
		gcs := end.NumGC - before.NumGC
		pauses := end.PauseTotalNs - before.PauseTotalNs
		n := float64(run.ops)
		record("%s,%d,%d,%d,%d,%d,%d,%.2f,%d,%.2f,%.3f,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d",
			s.name, round, s.threads, run.ops, run.failures, run.output, elapsed, float64(elapsed)/n, alloc, float64(alloc)/n, float64(end.Mallocs-before.Mallocs)/n,
			gcs, pauses, r0, r1, max(probe.rss, r1), usage.Maxrss*1024, max(probe.heap, end.HeapAlloc), max(probe.objects, end.HeapObjects), probe.samples,
			before.HeapAlloc, before.HeapObjects, end.HeapAlloc, end.HeapObjects, after.HeapAlloc, after.HeapObjects, r2, after.HeapInuse, after.HeapReleased, runtime.NumGoroutine())
		t.Logf("%s #%d %d 次 %d 预期错误 %.1f ns/op %.1f B/op GC=%d pause=%.3f ms RSS峰值=%d 双GC heap=%d objects=%d", s.name, round, run.ops, run.failures, float64(elapsed)/n, float64(alloc)/n, gcs, float64(pauses)/1e6, max(probe.rss, r1), after.HeapAlloc, after.HeapObjects)
		if round == rounds || s.name == "steady" {
			jmProfile(t, s.name)
		}
	}
	for _, s := range stages {
		s.cycles = max(s.threads, s.cycles*scale/100)
		for round := 1; round <= rounds; round++ {
			measure(s, round)
		}
	}
	// 无中途强制 GC 的单段长跑，覆盖多轮负载的运行时自然回收行为。
	measure(jmStage{"steady", jmMix[:], true, workers, max(workers, 3200*scale/100)}, 1)
	snapshot("held")
	// 保留相同工作集，双 GC 后留出 8 MiB 给采样、运行时和缓存波动。
	if held := jmCollect().HeapAlloc; held > baseline+(8<<20) {
		t.Errorf("同工作集双 GC 后堆占用增长过大，预热 %d，结束 %d", baseline, held)
	}
	if n := runtime.NumGoroutine(); n > live+2 {
		t.Errorf("工作协程未退出，预热 %d，结束 %d", live, n)
	}
	runtime.KeepAlive(ws)
	ws = nil
	measure = nil
	snapshot("released")
	if probe.err != nil {
		t.Fatal(probe.err)
	}
	t.Logf("校验完成，共 %d 次 ExecuteContext（不含预热）", total)
}
