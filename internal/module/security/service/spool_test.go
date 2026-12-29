package securityservice

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go_wp/pkg/waf"
)

type spoolStore struct {
	*memoryStore
	reviewErr error
	reviews   []RiskEvent
}

func (m *spoolStore) CreateReviews(_ context.Context, rows []RiskEvent) error {
	if m.reviewErr != nil {
		return m.reviewErr
	}
	m.reviews = append(m.reviews, rows...)
	return nil
}

func durableService(t *testing.T, dir string, enable bool) (*Service, *spoolStore) {
	t.Helper()
	s := NewService(nil, nil, nil, nil, "observe", nil)
	m := &spoolStore{memoryStore: &memoryStore{}}
	s.model = m
	if enable {
		s.ConfigureRisk(true, false, true)
		s.ConfigureReviewRetention(2)
	}
	if err := s.OpenSpool(dir, 8); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.CloseSpool(); err != nil {
			t.Error(err)
		}
	})
	return s, m
}

func recordPair(s *Service, at time.Time) {
	s.Record(waf.Result{Time: at, BodyInspection: waf.BodyInspectionFull, Matches: []waf.Match{{ID: 930001}}})
	s.risk.record(RiskEvent{At: at, Reasons: "edge_bot", RequestID: "untrusted-request", TraceID: "untrusted-trace"})
}

func TestSpoolRecoversUncleanExitAndDrainsDisabledReviews(t *testing.T) {
	if dir := os.Getenv("GOWP_TEST_SPOOL_CHILD"); dir != "" {
		s, _ := durableService(t, dir, true)
		recordPair(s, time.Now().UTC())
		os.Exit(23)
	}
	dir := filepath.Join(t.TempDir(), "private")
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSpoolRecoversUncleanExitAndDrainsDisabledReviews$")
	child.Env = append(os.Environ(), "GOWP_TEST_SPOOL_CHILD="+dir)
	output, err := child.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 23 {
		t.Fatalf("子进程异常 %v %s", err, output)
	}
	s, m := durableService(t, dir, false)
	batch, err := s.risk.journal.Peek(1)
	if err != nil || len(batch.Items) != 1 || bytes.Contains(batch.Items[0], []byte("untrusted")) {
		t.Fatal("复核数据缺失或保留了外部追踪值", err)
	}
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(m.saved) != 1 || len(m.reviews) != 1 || s.journal.Len() != 0 || s.risk.journal.Len() != 0 {
		t.Fatal("退出后未恢复两类记录")
	}
}

func TestSpoolFailuresRetainRecordsAndIsolateSinks(t *testing.T) {
	s, m := durableService(t, filepath.Join(t.TempDir(), "private"), true)
	recordPair(s, time.Now().UTC())
	m.writeErr = errors.New("事件不可写")
	m.reviewErr = errors.New("复核不可写")
	for range 4 {
		if err := s.Flush(t.Context()); !errors.Is(err, m.writeErr) || !errors.Is(err, m.reviewErr) {
			t.Fatal(err)
		}
	}
	state := s.risk.snapshot()
	if s.journal.Len() != 1 || state.ReviewQueue != 1 || state.ReviewFailures != 4 || state.ReviewDropped != 0 || s.persistFailures.Load() != 4 {
		t.Fatal(state)
	}
	m.reviewErr = nil
	if err := s.Flush(t.Context()); err == nil || len(m.reviews) != 1 || s.journal.Len() != 1 {
		t.Fatal(err)
	}
	m.writeErr = nil
	if err := s.Flush(t.Context()); err != nil || len(m.saved) != 1 || len(m.reviews) != 1 {
		t.Fatal(err)
	}
	recordPair(s, time.Now().Add(-9*24*time.Hour))
	if err := s.Flush(t.Context()); err != nil || len(m.saved) != 1 || len(m.reviews) != 1 || s.journal.Len() != 0 || s.risk.journal.Len() != 0 {
		t.Fatal("过期记录不应重新入库", err)
	}
}

func TestSpoolExceedsMemoryQueueAndBoundsEachFlush(t *testing.T) {
	s, m := durableService(t, filepath.Join(t.TempDir(), "private"), true)
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			for range 33 {
				recordPair(s, time.Now().UTC())
			}
		})
	}
	wg.Wait()
	if s.journal.Len() != 1056 || s.risk.journal.Len() != 1056 || s.dropped.Load() != 0 || s.risk.snapshot().ReviewDropped != 0 {
		t.Fatal("内存队列上限不应限制持久队列", s.journal.Len(), s.risk.journal.Len())
	}
	for _, want := range []int{queueCapacity, 1056} {
		if err := s.Flush(t.Context()); err != nil || len(m.saved) != want || len(m.reviews) != want {
			t.Fatal(err, len(m.saved), len(m.reviews))
		}
	}
}

func TestSpoolSkipsNormalReads(t *testing.T) {
	s, _ := durableService(t, filepath.Join(t.TempDir(), "private"), true)
	s.Record(waf.Result{BodyInspection: waf.BodyInspectionNone})
	s.Record(waf.Result{BodyInspection: waf.BodyInspectionFull})
	s.risk.record(RiskEvent{Status: 200})
	if s.journal.Len() != 0 || s.risk.journal.Len() != 0 {
		t.Fatal("正常读取应跳过持久队列")
	}
}

func BenchmarkDurableRecord(b *testing.B) {
	for _, concurrent := range []bool{false, true} {
		name := "serial"
		if concurrent {
			name = "parallel"
		}
		b.Run(name, func(b *testing.B) {
			s := NewService(nil, nil, nil, nil, "observe", nil)
			if err := s.OpenSpool(filepath.Join(b.TempDir(), "records"), 256); err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() {
				if err := s.CloseSpool(); err != nil {
					b.Error(err)
				}
			})
			input := waf.Result{Metadata: waf.Metadata{RequestID: "request-1", ClientIP: "192.0.2.20", Route: "/entry"}, BodyInspection: waf.BodyInspectionFull, Matches: []waf.Match{{ID: 930001, Severity: 2}}, Method: "POST"}
			b.ReportAllocs()
			b.ResetTimer()
			if concurrent {
				b.RunParallel(func(p *testing.PB) {
					for p.Next() {
						s.Record(input)
					}
				})
			} else {
				for range b.N {
					s.Record(input)
				}
			}
			b.StopTimer()
			if s.journal.Len() != b.N {
				b.Fatal("入队未完整提交")
			}
		})
	}
}

func TestClosedSpoolNeverFallsBackToMemory(t *testing.T) {
	s, _ := durableService(t, filepath.Join(t.TempDir(), "private"), true)
	recordPair(s, time.Now().UTC())
	if err := s.CloseSpool(); err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(t.Context()); err == nil {
		t.Fatal("已关闭的待写积压不能假成功")
	}
	recordPair(s, time.Now().UTC())
	if s.dropped.Load() != 1 || s.risk.snapshot().ReviewDropped != 1 || len(s.queue) != 0 || len(s.risk.reviews) != 0 {
		t.Fatal("关闭后错误地回退内存")
	}
}
