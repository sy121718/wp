package i18n

import (
	"strconv"
	"testing"
)

// 取词与默认语言都是无锁读路径（atomic.Pointer 快照），争用点不在锁上，
// 因此基准统一用 b.RunParallel；串行基准只能测到单核延迟，测不到争用。

// BenchmarkGetDefaultLang 测「读默认语言」这个动作：快照加载 + 返回字段。
//
// 前提：不需要 Init。currentDefaults() 在快照为空时回落到代码内常量 zh-CN，
// 装配层 Init 之后走的是同一条路径（只是快照非空），所以基准不初始化也能代表热路径。
func BenchmarkGetDefaultLang(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var lang string
		for pb.Next() {
			lang = GetDefaultLang()
		}
		_ = lang
	})
}

// BenchmarkGetText 测取词命中当前语言（zh-CN）的完整成本：
// Get → 快照加载 → httpCodes 命中 → data[key] 命中 → 语言直取。
//
// 词库用 InjectForTest 注入（256 key × 2 语言，与 cache_test.go 的 buildLangData 同形状），
// 不走 Init —— Init 会连数据库装载 sys_i18n，基准不依赖 PG。
func BenchmarkGetText(b *testing.B) {
	InjectForTest(buildLangData(256), map[string]int{})
	b.Cleanup(func() { InjectForTest(nil, nil) })

	keys := make([]string, 256)
	for i := range keys {
		keys[i] = "key" + strconv.Itoa(i)
	}

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var got string
		i := 0
		for pb.Next() {
			got = GetText(keys[i&255], "zh-CN")
			i++
		}
		_ = got
	})
}

// BenchmarkParallelHarnessFloor 量的是空转的 b.RunParallel 循环本身。
//
// 存在的理由：并发基准的每 op 数字里含测试框架调度开销，量出这个地板，
// 上面三个数字才读得准 —— 地板以下的部分才是被测代码。
func BenchmarkParallelHarnessFloor(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
		}
	})
}

// BenchmarkGetTextEmptyLang 测传入空语言（""）走默认语言回落的完整取词成本：
// 相比 BenchmarkGetText，这条路径每次都会调 GetDefaultLang()，直接反映无锁化对常见调用形态的收益。
func BenchmarkGetTextEmptyLang(b *testing.B) {
	InjectForTest(buildLangData(256), map[string]int{})
	b.Cleanup(func() { InjectForTest(nil, nil) })

	keys := make([]string, 256)
	for i := range keys {
		keys[i] = "key" + strconv.Itoa(i)
	}

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var got string
		i := 0
		for pb.Next() {
			got = GetText(keys[i&255], "")
			i++
		}
		_ = got
	})
}

// BenchmarkGetTextFallback 测回退链：请求语言 ja-JP 在词库里不存在，
// 走 fallbackChain 落到默认语言 zh-CN。多语言站点上这是常态路径，成本高于直取。
func BenchmarkGetTextFallback(b *testing.B) {
	InjectForTest(buildLangData(256), map[string]int{})
	b.Cleanup(func() { InjectForTest(nil, nil) })

	keys := make([]string, 256)
	for i := range keys {
		keys[i] = "key" + strconv.Itoa(i)
	}

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		var got string
		i := 0
		for pb.Next() {
			got = GetText(keys[i&255], "ja-JP")
			i++
		}
		_ = got
	})
}
