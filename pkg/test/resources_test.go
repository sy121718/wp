package test_test

import (
	"net/http"
	"testing"

	"go_wp/pkg/test"
)

// 串行开关独立服务器，按批次比较完全清理后的低水位，避开一次性的初始化分配。
func TestHTTPResourcePlateau(t *testing.T) {
	test.CheckGoroutines(t)
	var samples []test.Resources
	for round := range 5 {
		t.Run("batch", func(t *testing.T) {
			for range 10 {
				h := test.New(t, test.WithHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusNoContent)
				})))
				for range 10 {
					h.Get("/").ExpectStatus(http.StatusNoContent)
				}
			}
		})
		r := test.SampleResources(t)
		t.Logf("resource batch=%d %+v", round, r)
		samples = append(samples, r)
	}
	base := samples[0]
	// 连续两批越界才按异常留存处理；预算只适用于此固定大小的夹具。
	over := func(s test.Resources) bool {
		return s.HeapBytes-base.HeapBytes > 2<<20 || s.Objects-base.Objects > 10000 || s.Descriptors-base.Descriptors > 4
	}
	if over(samples[3]) && over(samples[4]) {
		t.Fatalf("HTTP 资源未回落：%+v", samples)
	}
}
