package spool

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestPrivateQueueCapacityAndRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "q.db")
	const limit = 4 << 20
	q, err := Open(path, limit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, limit); err == nil {
		t.Fatal("独占文件仍被二次打开")
	}
	data := bytes.Repeat([]byte("d"), 32<<10)
	for range 100 {
		err = q.Append(data)
		if errors.Is(err, ErrFull) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if !errors.Is(err, ErrFull) || q.Len() < 10 {
		t.Fatal(err, q.Len())
	}
	count := q.Len()
	if err := q.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Size() > limit || st.Mode().Perm() != 0600 {
		t.Fatal(st, err)
	}
	q, err = Open(path, limit)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := q.Close(); err != nil {
			t.Error(err)
		}
	}()
	if q.Len() != count || !errors.Is(q.Append(data), ErrFull) {
		t.Fatal("重启后容量不一致")
	}
	batch, err := q.Peek(count)
	if err != nil || len(batch.Items) != count {
		t.Fatal(err, len(batch.Items))
	}
	if err := q.Ack(batch); err != nil {
		t.Fatal(err)
	}
	if err := q.Append(data); err != nil {
		t.Fatal(err)
	}
	if err := q.Ack(batch); err == nil || q.Len() != 1 {
		t.Fatal("旧回执影响新数据")
	}
}

func TestRejectUnsafePath(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(filepath.Join(dir, "a"), 8<<20); err == nil {
		t.Fatal("接受了共享目录")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "symlink")
	if err := os.Symlink(filepath.Join(dir, "target"), path); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, 8<<20); err == nil {
		t.Fatal("接受了符号链接")
	}
}

func TestConcurrentBatch(t *testing.T) {
	q, err := Open(filepath.Join(t.TempDir(), "s", "q.db"), 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := q.Close(); err != nil {
			t.Error(err)
		}
	}()
	var wg sync.WaitGroup
	for i := range 256 {
		wg.Go(func() {
			if err := q.Append([]byte{byte(i)}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	batch, err := q.Peek(256)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[byte]bool{}
	for _, it := range batch.Items {
		seen[it[0]] = true
	}
	if len(seen) != 256 || q.Len() != 256 {
		t.Fatal(len(seen), q.Len())
	}
}

func BenchmarkSpoolAppend(b *testing.B) {
	q, err := Open(filepath.Join(b.TempDir(), "s", "q.db"), 128<<20)
	if err != nil {
		b.Fatal(err)
	}
	defer func() {
		if err := q.Close(); err != nil {
			b.Error(err)
		}
	}()
	data := bytes.Repeat([]byte("a"), 400)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(p *testing.PB) {
		for p.Next() {
			if err := q.Append(data); err != nil {
				b.Error(err)
				return
			}
		}
	})
}

func TestConcurrentCapacityReservations(t *testing.T) {
	q, err := Open(filepath.Join(t.TempDir(), "private", "queue.db"), 4<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := q.Close(); err != nil {
			t.Error(err)
		}
	}()
	data := bytes.Repeat([]byte("a"), 32<<10)
	var wg sync.WaitGroup
	for range 128 {
		wg.Go(func() {
			if err := q.Append(data); err != nil && !errors.Is(err, ErrFull) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	want := int(q.limit / cost(data))
	if q.Len() != want || !errors.Is(q.Append(data), ErrFull) {
		t.Fatal("并发预留超限或丢失记录", q.Len(), want)
	}
	batch, err := q.Peek(want)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Ack(batch); err != nil {
		t.Fatal(err)
	}
	if q.used.Load() != 0 || q.Len() != 0 {
		t.Fatal("批量确认未恢复容量")
	}
}
