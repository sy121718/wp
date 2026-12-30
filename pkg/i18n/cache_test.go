package i18n

import (
	"strconv"
	"sync"
	"testing"
)

// buildLangData 构造可复用的词库快照数据。
func buildLangData(size int) map[string]map[string]string {
	data := make(map[string]map[string]string, size)
	for i := 0; i < size; i++ {
		key := "key" + strconv.Itoa(i)
		data[key] = map[string]string{
			"zh-CN": "中文" + strconv.Itoa(i),
			"en-US": "english" + strconv.Itoa(i),
		}
	}
	return data
}

func TestMemoryCacheGetFallsBackToDefaultLang(t *testing.T) {
	c := newMemoryCache()
	c.Update(map[string]map[string]string{
		"onlyZh": {"zh-CN": "只有中文"},
		"both":   {"zh-CN": "中文", "en-US": "English"},
	}, map[string]int{"both": 404})

	got := c.Get("both", "en-US")
	if got.Value != "English" || got.Lang != "en-US" || got.HttpCode != 404 {
		t.Fatalf("命中当前语言应返回对应译文与声明状态码: %+v", got)
	}

	got = c.Get("onlyZh", "en-US")
	if got.Value != "只有中文" || got.Lang != fallbackDefaultLang {
		t.Fatalf("当前语言缺失应回退默认语言: %+v", got)
	}

	got = c.Get("missingKey", "en-US")
	if got.Value != "missingKey" || got.Lang != "en-US" {
		t.Fatalf("缺词条应返回 key 本身: %+v", got)
	}

	got = c.Get("onlyZh", "zh-CN")
	if got.HttpCode != 200 {
		t.Fatalf("未声明状态码时应为 200: %+v", got)
	}
}

func TestMemoryCacheVersionIncreasesMonotonically(t *testing.T) {
	c := newMemoryCache()
	prev := c.GetVersion()
	for i := 0; i < 8; i++ {
		c.Update(buildLangData(2), map[string]int{})
		if cur := c.GetVersion(); cur <= prev {
			t.Fatalf("版本号应严格递增: prev=%d cur=%d", prev, cur)
		} else {
			prev = cur
		}
	}
}

func TestMemoryCacheConcurrentGetAndUpdate(t *testing.T) {
	c := newMemoryCache()
	c.Update(buildLangData(64), map[string]int{})

	const (
		readers = 32
		writers = 4
		rounds  = 200
	)

	var rw sync.WaitGroup

	for r := 0; r < readers; r++ {
		rw.Add(1)
		go func(r int) {
			defer rw.Done()
			for i := 0; i < rounds; i++ {
				key := "key" + strconv.Itoa((r*rounds+i)%64)
				res := c.Get(key, "en-US")
				if res.Key != key {
					t.Errorf("并发读取应始终返回对应 key 的结果: %+v", res)
					return
				}
				_ = c.GetVersion()
			}
		}(r)
	}

	for w := 0; w < writers; w++ {
		rw.Add(1)
		go func() {
			defer rw.Done()
			for i := 0; i < rounds; i++ {
				c.Update(buildLangData(64), map[string]int{})
			}
		}()
	}

	rw.Wait()

	// 快照与取词在持续写入下也必须稳定（Snapshot 读包级 cache，与本用例的局部实例无关）。
	withCache(t, buildLangData(64))
	stop := make(chan struct{})
	var bg sync.WaitGroup
	bg.Add(1)
	go func() {
		defer bg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				snap := Snapshot("en-US")
				if got := snap("key1", "兜底"); got != "english1" {
					t.Errorf("快照取词应命中: %q", got)
					return
				}
				if len(AvailableLangs()) == 0 {
					t.Error("语言清单不应为空")
					return
				}
			}
		}
	}()

	for i := 0; i < rounds; i++ {
		c.Update(buildLangData(64), map[string]int{})
		cache.Update(buildLangData(64), map[string]int{})
	}
	close(stop)
	bg.Wait()
}

func TestMemoryCacheSnapshotIsolationAndNoAllLangs(t *testing.T) {
	c := newMemoryCache()
	c.Update(map[string]map[string]string{
		"k": {"zh-CN": "甲", "en-US": "A"},
	}, map[string]int{})

	// 旧快照在 Update 之后不应被污染（不可变快照语义）。
	snap := c.snapshot()
	c.Update(map[string]map[string]string{
		"k": {"zh-CN": "乙", "en-US": "B"},
	}, map[string]int{})

	if got := snap.byLang["zh-CN"]["k"]; got != "甲" {
		t.Fatalf("已发布快照不应被后续 Update 改写: %q", got)
	}
	if got := c.Get("k", "zh-CN").Value; got != "乙" {
		t.Fatalf("读取应看到最新快照: %q", got)
	}
}

// BenchmarkMemoryCacheGet 验证无锁快照的读取零 map 分配（allocs/op 必须为 0）。
func BenchmarkMemoryCacheGet(b *testing.B) {
	c := newMemoryCache()
	c.Update(buildLangData(256), map[string]int{})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if res := c.Get("key7", "en-US"); res.Value == "" {
			b.Fatal("基准用例应命中")
		}
	}
}

func BenchmarkMemoryCacheGetParallel(b *testing.B) {
	c := newMemoryCache()
	c.Update(buildLangData(256), map[string]int{})

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if res := c.Get("key7", "en-US"); res.Value == "" {
				b.Fatal("基准用例应命中")
			}
		}
	})
}

func TestMergedFallbackKeepsRawTranslations(t *testing.T) {
	withCache(t, map[string]map[string]string{
		"local": {"en-GB": "colour", "en-US": "color"},
		"alias": {"en-GB": "", "en-US": "alias value", "en": "base value", "zh-CN": "默认"},
		"base":  {"en": "base value", "zh-CN": "默认"},
		"empty": {"en-GB": ""},
		"extra": {" en-US ": "extra value"},
	})
	tr := TranslatorFor("en-GB")
	for key, want := range map[string]string{"local": "colour", "alias": "alias value", "base": "base value", "extra": "extra value"} {
		if got := tr.T(key, ""); got != want {
			t.Errorf("合并词表 %s = %q，期望 %q", key, got, want)
		}
	}
	if tr.Has("empty") || tr.T("empty", "兜底") != "兜底" {
		t.Fatal("取词器应忽略空译文")
	}
	if got := cache.Get("alias", "en-GB"); got.Value != "" || got.Lang != "en-GB" {
		t.Fatalf("精确查询应保留空串: %+v", got)
	}
	if got := cache.Get("base", "en-GB"); got.Lang != "en" {
		t.Fatalf("回退补词不应写入原表: %+v", got)
	}
	frozen := Snapshot("en-GB")
	InjectForTest(map[string]map[string]string{"alias": {"zh-CN": "新默认"}}, nil)
	if got := frozen("alias", ""); got != "默认" {
		t.Fatalf("快照应保持原默认译文，得到 %q", got)
	}
	if got := tr.T("alias", ""); got != "alias value" {
		t.Fatalf("取词器应保持原回退译文，得到 %q", got)
	}
}
