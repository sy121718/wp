package publish

import (
	"bytes"
	"fmt"
	"testing"
)

func TestPrecompressBatchMatchesIndependentFiles(t *testing.T) {
	entries := map[string][]byte{
		"index.html": bytes.Repeat([]byte("<p>重复正文</p>"), 8000),
		"page.js":    bytes.Repeat([]byte("function show(){}\n"), 4096),
		"theme.css":  bytes.Repeat([]byte("a{color:red}"), 200),
		"small.html": bytes.Repeat([]byte("a"), PrecompressMinSize),
	}
	// 利用整批调用前逐份生成的参照，检查不同长度、顺序及前一个文件的内容互不污染。
	want := make(map[string][]byte)
	for name, data := range entries {
		encoded, err := GzipDeterministic(data)
		if err != nil {
			t.Fatal(err)
		}
		want[name+PrecompressedSuffix] = encoded
	}
	for range 3 {
		if err := PrecompressEntries(entries); err != nil {
			t.Fatal(err)
		}
		for name, encoded := range want {
			if !bytes.Equal(entries[name], encoded) {
				t.Errorf("%s 的批量压缩结果与独立编码不一致", name)
			}
		}
	}
}

func BenchmarkPrecompressBatch(b *testing.B) {
	for _, count := range []int{1, 2, 8} {
		b.Run(fmt.Sprintf("files=%d", count), func(b *testing.B) {
			entries := map[string][]byte{"index.html": bytes.Repeat([]byte("<p>页面正文</p>"), 4096)}
			for i := 1; i < count; i++ {
				entries[fmt.Sprintf("page-%d.js", i)] = bytes.Repeat([]byte("function show(){}\n"), 1600)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := PrecompressEntries(entries); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
