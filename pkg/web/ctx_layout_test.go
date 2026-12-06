package web

import (
	"testing"
	"unsafe"
)

func TestCtxStructAlignmentAndSize(t *testing.T) {
	// 验证指针集中在前、bool 紧凑排在尾部，不退化回含对齐空洞的 224 字节布局。
	if got := unsafe.Sizeof(Ctx{}); got > 216 {
		t.Fatalf("web.Ctx Sizeof=%d 超过最优紧凑布局上限 216（请检查布尔/标量字段是否引入对齐空洞）", got)
	}
}
