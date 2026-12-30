//go:build linux && !race

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Go 追踪默认约每秒换代。首轮生成调用栈字典会重新读取大量函数名和符号页，
// 启用追踪时给它留出时间，再一次性归还启动映射页。
const startupPageDelay = 1600 * time.Millisecond

type startupMapping struct {
	addr, size uintptr
}

// releaseStartupPages 在启动完成后只调用一次。只撤销当前进程对自身文件页的驻留，
// 文件映射和页缓存仍由内核管理，此后访问代码或常量时按需重新建立页表项。
func releaseStartupPages() error {
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return err
	}
	if !strings.Contains(string(status), "\nTracerPid:\t0\n") {
		return nil
	}
	var exe unix.Stat_t
	if err := unix.Stat("/proc/self/exe", &exe); err != nil {
		return err
	}
	f, err := os.Open("/proc/self/smaps")
	if err != nil {
		return err
	}
	regions, scanErr := startupMappings(f, &exe)
	if err := errors.Join(scanErr, f.Close()); err != nil {
		return err
	}
	for _, region := range regions {
		if _, _, errno := unix.Syscall(unix.SYS_MADVISE, region.addr, region.size, unix.MADV_DONTNEED); errno != 0 {
			return fmt.Errorf("归还启动映射页: %w", errno)
		}
	}
	return nil
}

// 私有映射发生写时复制后，改动页会记入 Anonymous 或 Swap。缺少任一项都跳过。
// 新链接的文件本身也可能仍待回写，Private_Dirty 不能用来判别写时复制。
func startupMappings(r io.Reader, exe *unix.Stat_t) ([]startupMapping, error) {
	var regions []startupMapping
	var current startupMapping
	var anon, swap, locked bool
	s := bufio.NewScanner(r)
	for s.Scan() {
		line := s.Text()
		name, value, _ := strings.Cut(line, ":")
		switch name {
		case "Anonymous":
			anon = strings.TrimSpace(value) == "0 kB"
		case "Swap":
			swap = strings.TrimSpace(value) == "0 kB"
		case "Locked":
			locked = strings.TrimSpace(value) == "0 kB"
		case "VmFlags":
			if current.size != 0 && anon && swap && locked {
				flags := strings.Fields(value)
				eligible := false
				for _, flag := range flags {
					switch flag {
					case "rd":
						eligible = true
					case "lo", "sh", "wr", "ht", "io", "pf":
						current.size = 0
					}
				}
				if eligible && current.size != 0 {
					regions = append(regions, current)
				}
			}
			current = startupMapping{}
		default:
			if strings.Contains(name, "-") {
				anon, swap, locked = false, false, false
				current = startupMappingHeader(line, exe)
			}
		}
	}
	return regions, s.Err()
}

func startupMappingHeader(line string, exe *unix.Stat_t) startupMapping {
	fields := strings.Fields(line)
	if len(fields) < 6 || (fields[1] != "r-xp" && fields[1] != "r--p") || exe.Ino == 0 || exe.Size <= 0 {
		return startupMapping{}
	}
	major, minor, _ := strings.Cut(fields[3], ":")
	lo, hi, _ := strings.Cut(fields[0], "-")
	start, e1 := strconv.ParseUint(lo, 16, strconv.IntSize)
	end, e2 := strconv.ParseUint(hi, 16, strconv.IntSize)
	offset, e3 := strconv.ParseUint(fields[2], 16, 64)
	maj, e4 := strconv.ParseUint(major, 16, 32)
	minorID, e5 := strconv.ParseUint(minor, 16, 32)
	ino, e6 := strconv.ParseUint(fields[4], 10, 64)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil ||
		ino != uint64(exe.Ino) || unix.Mkdev(uint32(maj), uint32(minorID)) != uint64(exe.Dev) {
		return startupMapping{}
	}
	page := uint64(os.Getpagesize())
	if start == 0 || end <= start || end-start < 8<<20 || start%page != 0 || end%page != 0 || offset%page != 0 ||
		offset >= uint64(exe.Size) || end-start > uint64(exe.Size)-offset {
		return startupMapping{}
	}
	return startupMapping{uintptr(start), uintptr(end - start)}
}
