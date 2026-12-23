package publish

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestProcessPathLockerReadAllowsConcurrencyAndExcludesWriter(t *testing.T) {
	locker := NewProcessPathLocker()
	const p = "site-1:/contact"

	// 多个读锁必须可并行进入同一路径。
	var inRead atomic.Int32
	bothInside := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			_ = WithPathReadLock(locker, []string{p}, func() error {
				if inRead.Add(1) == 2 {
					close(bothInside)
				}
				<-bothInside
				return nil
			})
		}()
	}
	select {
	case <-bothInside:
	case <-time.After(2 * time.Second):
		t.Fatal("WithPathReadLock 未能允许同路径读并发")
	}
	wg.Wait()

	// 写锁必须与读锁互斥。
	writeEntered := make(chan struct{})
	releaseRead := make(chan struct{})
	readEntered := make(chan struct{})
	go func() {
		_ = WithPathReadLock(locker, []string{p}, func() error {
			close(readEntered)
			<-releaseRead
			return nil
		})
	}()
	<-readEntered
	go func() {
		_ = WithPathLock(locker, []string{p}, func() error {
			close(writeEntered)
			return nil
		})
	}()
	select {
	case <-writeEntered:
		t.Fatal("读锁未释放前写锁不应进入")
	case <-time.After(60 * time.Millisecond):
	}
	close(releaseRead)
	select {
	case <-writeEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("读锁释放后写锁未能进入")
	}
}
