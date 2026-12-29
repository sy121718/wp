// Package spool 为单进程单消费者提供同步提交的本机待写队列。
// 读取不出队，下游按稳定主键幂等提交后才确认，进程退出不丢失未确认记录。
package spool

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	bolt "go.etcd.io/bbolt"
)

var (
	records = []byte("records-v1")
	meta    = []byte("metadata")
	ErrFull = errors.New("本机持久队列达到容量上限")
)

type Queue struct {
	db      *bolt.DB
	count   atomic.Int64
	used    atomic.Uint64
	writers atomic.Int64
	limit   uint64
}

func Open(path string, maxBytes int) (*Queue, error) {
	if !filepath.IsAbs(path) || maxBytes < 4<<20 {
		return nil, errors.New("持久队列需要绝对路径且文件上限至少 4 MiB")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("持久队列需要私有目录")
	}
	if file, err := os.Lstat(path); err == nil {
		if !file.Mode().IsRegular() || file.Mode().Perm() != 0600 || file.Size() > int64(maxBytes) {
			return nil, errors.New("持久队列文件类型、权限或容量不符合要求")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	db, err := bolt.Open(path, 0600, &bolt.Options{Timeout: 250 * time.Millisecond, MaxSize: maxBytes})
	if err != nil {
		return nil, err
	}
	db.AllocSize = 64 << 10
	db.MaxBatchDelay = 200 * time.Microsecond
	db.MaxBatchSize = 128
	// 页面分裂、空闲页索引与确认事务也需要空间，正文和记录开销最多使用三分之一。
	q := &Queue{db: db, limit: uint64(maxBytes / 3)}
	err = db.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(records)
		if err != nil {
			return err
		}
		if _, err = tx.CreateBucketIfNotExists(meta); err != nil {
			return err
		}
		q.used.Store(tx.Bucket(meta).Sequence())
		if first, _ := b.Cursor().First(); first != nil {
			if len(first) != 8 || binary.BigEndian.Uint64(first) > b.Sequence() {
				return errors.New("持久队列序号异常")
			}
			q.count.Store(int64(b.Sequence() - binary.BigEndian.Uint64(first) + 1))
		}
		return nil
	})
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return q, nil
}

func (q *Queue) Close() error { return q.db.Close() }
func (q *Queue) Len() int     { return int(q.count.Load()) }

func cost(data []byte) uint64 { return uint64(len(data)) + 32 }

// Append 的并发调用可共享一次同步提交。Batch 的回调可能重试，禁止在回调内改变外部计数。
func (q *Queue) Append(data []byte) error {
	if len(data) == 0 {
		return errors.New("不允许空记录")
	}
	// 先原子预留空间，满载时直接拒绝，避免单条超限触发整个 Batch 反复回滚。
	n := cost(data)
	for {
		used := q.used.Load()
		if n > q.limit || used > q.limit-n {
			return ErrFull
		}
		if q.used.CompareAndSwap(used, used+n) {
			break
		}
	}
	// 单写直接同步，不承担聚合等待；并发写共享提交，避免每个请求都触发磁盘同步。
	commit := q.db.Batch
	if q.writers.Add(1) == 1 {
		commit = q.db.Update
	}
	defer q.writers.Add(-1)
	err := commit(func(tx *bolt.Tx) error {
		m := tx.Bucket(meta)
		if err := m.SetSequence(m.Sequence() + n); err != nil {
			return err
		}
		b := tx.Bucket(records)
		seq, err := b.NextSequence()
		if err != nil {
			return err
		}
		return b.Put(binary.BigEndian.AppendUint64(nil, seq), data)
	})
	if err == nil {
		q.count.Add(1)
	} else {
		q.used.Add(-n)
	}
	return err
}

type Batch struct {
	first uint64
	Items [][]byte
}

// Peek 复制当前批次，调用外部存储时不持有本机读事务。
func (q *Queue) Peek(limit int) (Batch, error) {
	var batch Batch
	err := q.db.View(func(tx *bolt.Tx) error {
		c := tx.Bucket(records).Cursor()
		for key, value := c.First(); key != nil && len(batch.Items) < limit; key, value = c.Next() {
			if len(key) != 8 {
				return errors.New("持久队列记录键损坏")
			}
			if len(batch.Items) == 0 {
				batch.first = binary.BigEndian.Uint64(key)
			}
			batch.Items = append(batch.Items, bytes.Clone(value))
		}
		return nil
	})
	return batch, err
}

func (q *Queue) Ack(batch Batch) error {
	if len(batch.Items) == 0 {
		return nil
	}
	var released uint64
	err := q.db.Update(func(tx *bolt.Tx) error {
		b, m := tx.Bucket(records), tx.Bucket(meta)
		first, _ := b.Cursor().First()
		if len(first) != 8 || binary.BigEndian.Uint64(first) != batch.first {
			return errors.New("持久队列确认批次已失效")
		}
		size := m.Sequence()
		for i, data := range batch.Items {
			key := binary.BigEndian.AppendUint64(nil, batch.first+uint64(i))
			if !bytes.Equal(b.Get(key), data) || size < cost(data) {
				return errors.New("持久队列确认数据不匹配")
			}
			if err := b.Delete(key); err != nil {
				return err
			}
			size -= cost(data)
		}
		released = m.Sequence() - size
		return m.SetSequence(size)
	})
	if err == nil {
		q.count.Add(-int64(len(batch.Items)))
		q.used.Add(-released)
	}
	return err
}
