//go:build !linux || race

package main

const startupPageDelay = 0

// 只在普通 Linux 进程上执行启动页回收。
func releaseStartupPages() error { return nil }
