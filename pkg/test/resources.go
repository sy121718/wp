package test

import (
	"os"
	"runtime"
	"testing"
)

// Resources 是静止点采样，不把进程 RSS 或累计分配当成存活对象。
type Resources struct {
	HeapBytes, Objects      int64
	Goroutines, Descriptors int
}

// SampleResources 仅在串行耐久测试使用；非 Linux 平台以 -1 表示无描述符读数。
func SampleResources(t testing.TB) Resources {
	t.Helper()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	r := Resources{HeapBytes: int64(m.HeapAlloc), Objects: int64(m.HeapObjects), Goroutines: runtime.NumGoroutine(), Descriptors: -1}
	if runtime.GOOS == "linux" {
		files, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Fatal(err)
		}
		r.Descriptors = len(files)
	}
	return r
}
