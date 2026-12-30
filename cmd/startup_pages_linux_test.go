//go:build linux && !race

package main

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"golang.org/x/sys/unix"
)

const startupSmapsEntry = `00400000-00c00000 r-xp 00000000 103:02 12345 /opt/my app
Size:               8192 kB
Private_Dirty:        16 kB
Anonymous:             0 kB
Swap:                  0 kB
Locked:                0 kB
VmFlags: rd ex mr mw me sd
`

func TestStartupMappingEligibility(t *testing.T) {
	exe := unix.Stat_t{Ino: 12345, Dev: unix.Mkdev(0x103, 2), Size: 16 << 20}
	readonly := strings.NewReplacer("r-xp", "r--p", "00400000-00c00000", "00c00000-01400000", "00000000 ", "00800000 ", "rd ex", "rd").Replace(startupSmapsEntry)
	got, err := startupMappings(strings.NewReader(startupSmapsEntry+readonly), &exe)
	want := []startupMapping{{4 << 20, 8 << 20}, {12 << 20, 8 << 20}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("应匹配两个完整的自身文件段，得到 %+v 和 %v", got, err)
	}
	for _, tc := range []struct{ from, to string }{
		{"r-xp", "rw-p"}, {"r-xp", "r--s"}, {"r-xp", "r-xs"},
		{"103:02", "103:03"}, {"103:02", "104:02"}, {"12345", "12346"}, {"12345", "0"},
		{"12345", "12345x"}, {"103:02", "zz:02"},
		{"00c00000", "00b00000"}, {"00400000", "00400001"}, {"00c00000", "00c00001"}, {"00c00000", "00300000"},
		{"00c00000", "10000000000000000"}, {"00000000 ", "00c00000 "}, {"00000000 ", "fffffffffffff000 "}, {"00000000 ", "00000001 "},
		{"Anonymous:", "Missing:"}, {"Swap:", "SwapPss:"}, {"Locked:", "Missing:"}, {"VmFlags:", "Missing:"},
		{"Anonymous:             0 kB", "Anonymous: 4 kB"}, {"Swap:                  0 kB", "Swap: 8 kB"}, {"Locked:                0 kB", "Locked: 4 kB"},
		{"rd ex", "rd lo"}, {"rd ex", "rd sh"}, {"rd ex", "rd wr"}, {"rd ex", "rd ht"}, {"rd ex", "rd io"}, {"rd ex", "rd pf"}, {"rd ex", "ex"},
	} {
		line := strings.Replace(startupSmapsEntry, tc.from, tc.to, 1)
		if line == startupSmapsEntry {
			t.Fatalf("用例未产生变化 %q", tc.from)
		}
		got, err := startupMappings(strings.NewReader(line), &exe)
		if err != nil || len(got) > 0 {
			t.Errorf("不应接受 %q 改为 %q 的记录，得到 %+v 和 %v", tc.from, tc.to, got, err)
		}
	}
	// 残缺记录的字段不能填补下一条映射的缺项。
	partial, _, _ := strings.Cut(startupSmapsEntry, "VmFlags:")
	got, err = startupMappings(strings.NewReader(partial+strings.Replace(readonly, "Swap:", "Missing:", 1)), &exe)
	if err != nil || len(got) > 0 {
		t.Fatalf("错误拼接了两条记录，得到 %+v 和 %v", got, err)
	}
	if _, err := startupMappings(io.MultiReader(strings.NewReader(startupSmapsEntry), iotest.ErrReader(io.ErrUnexpectedEOF)), &exe); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("未传递读取失败，得到 %v", err)
	}
}

func TestStartupMappingsSelf(t *testing.T) {
	var exe unix.Stat_t
	if err := unix.Stat("/proc/self/exe", &exe); err != nil {
		t.Skipf("没有可用的自身映像信息，%v", err)
	}
	sm, err := os.Open("/proc/self/smaps")
	if err != nil {
		t.Skipf("系统未开放 smaps，%v", err)
	}
	segments, scanErr := startupMappings(sm, &exe)
	if err := errors.Join(scanErr, sm.Close()); err != nil {
		t.Fatal(err)
	}
	t.Logf("本测试进程有 %d 段符合条件的映射", len(segments))
	if err := releaseStartupPages(); err != nil {
		if errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOSYS) {
			t.Skipf("系统不支持回收，%v", err)
		}
		t.Fatal(err)
	}
	// 回收后再次从自身只读常量构造记录，验证映射依然可读、代码可继续执行。
	if strings.Count(startupSmapsEntry, "12345") != 1 {
		t.Fatal("回收后常量不可读")
	}
}
