package main

import (
	"errors"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"testing"
)

func TestAssemblyGC(t *testing.T) {
	// 临时调整进程级设置，不与其他测试并行。
	t.Setenv("GOGC", "")
	if err := os.Unsetenv("GOGC"); err != nil {
		t.Fatal(err)
	}
	limit := debug.SetMemoryLimit(-1)
	current := func() int {
		samples := []metrics.Sample{{Name: "/gc/gogc:percent"}}
		metrics.Read(samples)
		return int(samples[0].Value.Uint64())
	}
	failed := errors.New("组装失败")
	for _, tc := range []struct {
		name, env      string
		before, during int
		err            error
		panics         bool
	}{
		{name: "成功", before: 100, during: 45},
		{name: "失败", before: 100, during: 45, err: failed},
		{name: "异常", before: 100, during: 45, panics: true},
		{name: "显式默认值", env: "100", before: 100, during: 100},
		{name: "关闭回收", env: "off", before: -1, during: -1},
		{name: "进程已调整", before: 65, during: 65},
		{name: "进程已关闭回收", before: -1, during: -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv("GOGC", tc.env)
			}
			defer debug.SetGCPercent(debug.SetGCPercent(tc.before))
			var buildErr error
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				withAssemblyGC(func() {
					if got := current(); got != tc.during || debug.SetMemoryLimit(-1) != limit {
						t.Fatalf("组装时 GOGC=%d，预期 %d，内存上限应保持不变", got, tc.during)
					}
					if tc.panics {
						panic(failed)
					}
					buildErr = tc.err
				})
			}()
			if (tc.panics && recovered != failed) || (!tc.panics && recovered != nil) || buildErr != tc.err {
				t.Fatalf("组装结果错误，错误=%v，异常=%v", buildErr, recovered)
			}
			if got := current(); got != tc.before || debug.SetMemoryLimit(-1) != limit {
				t.Fatalf("组装后 GOGC=%d，预期 %d，内存上限应保持不变", got, tc.before)
			}
		})
	}
}
