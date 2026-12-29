package analyticsservice

import (
	"context"
	"errors"
	"strings"
	"time"

	analyticsmodel "go_wp/internal/module/analytics/model"
	"go_wp/pkg/logger"
)

const (
	analyticsBatchSize  = 200
	analyticsFlushEvery = 500 * time.Millisecond
	analyticsActiveTTL  = 10 * time.Second
)

// isActiveProject 校验 projectId 属于内存活跃工程集合，拦截随机 UUID 灌库。
// 热路径无锁读取原子快照；缓存过期时仅由单飞协程后台刷新，避免访客采集在全局锁内阻塞于数据库查询。
func (s *Service) isActiveProject(ctx context.Context, projectID string) bool {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || s.projects == nil {
		return false
	}
	now := time.Now()
	if snap := s.activeCache.Load(); snap != nil {
		if now.Before(snap.expires) {
			return snap.ids[projectID]
		}
		if s.activeRefreshMu.TryLock() {
			go func() {
				defer s.activeRefreshMu.Unlock()
				defer func() {
					if r := recover(); r != nil {
						logger.Scene("analytics").With("panic", r).Warn("刷新活跃工程缓存 panic 已恢复")
					}
				}()
				refreshCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				s.refreshActiveProjectsLocked(refreshCtx)
			}()
		}
		return snap.ids[projectID]
	}

	s.activeRefreshMu.Lock()
	defer s.activeRefreshMu.Unlock()
	if snap := s.activeCache.Load(); snap != nil && time.Now().Before(snap.expires) {
		return snap.ids[projectID]
	}
	snap := s.refreshActiveProjectsLocked(ctx)
	if snap == nil {
		return false
	}
	return snap.ids[projectID]
}

func (s *Service) refreshActiveProjectsLocked(ctx context.Context) *activeProjectsSnapshot {
	list, err := s.projects.List(ctx)
	if err != nil {
		return s.activeCache.Load()
	}
	next := make(map[string]bool, len(list))
	for i := range list {
		if id := strings.TrimSpace(list[i].ID); id != "" {
			next[id] = true
		}
	}
	snap := &activeProjectsSnapshot{
		ids:     next,
		expires: time.Now().Add(analyticsActiveTTL),
	}
	s.activeCache.Store(snap)
	return snap
}

// stopTimerLocked 在持有 collectMu 时安全停止定时器并平衡 flushWg。
// Stop() 返回 true 表示回调确定不会触发，由这里补齐 Done()；
// 返回 false 表示回调已经触发，由回调自身的 defer flushWg.Done() 收尾。
func (s *Service) stopTimerLocked() {
	if s.collectTimer == nil {
		return
	}
	if s.collectTimer.Stop() {
		s.flushWg.Done()
	}
	s.collectTimer = nil
}

// scheduleTimerLocked 在持有 collectMu 且缓冲未关闭时启动受 flushWg 管理的单次刷盘定时器。
func (s *Service) scheduleTimerLocked() {
	if s.collectClosed || s.collectTimer != nil {
		return
	}
	s.flushWg.Add(1)
	s.collectTimer = time.AfterFunc(analyticsFlushEvery, func() {
		defer s.flushWg.Done()
		defer func() {
			if r := recover(); r != nil {
				logger.Scene("analytics").With("panic", r).Warn("定时刷盘 panic 已恢复")
			}
		}()
		s.collectMu.Lock()
		s.collectTimer = nil
		batch := s.collectBuf
		s.collectBuf = nil
		batches := s.takeProjectBatchesLocked(batch)
		if len(batches) > 0 {
			s.flushWg.Add(len(batches))
		}
		s.collectMu.Unlock()
		s.dispatchProjectBatches(batches, "访问事件批量写入失败（已静默降级）")
	})
}

type collectEvent struct {
	view  *analyticsmodel.PageViewEntity
	vital *analyticsmodel.PageVitalEntity
}

func (e collectEvent) projectID() string {
	if e.view != nil {
		return e.view.ProjectID
	}
	return e.vital.ProjectID
}

// 两类事件共用排空、在途等待和重试上限，但分事务写入。只回放失败的子批，防止重复计入 PV。
func (s *Service) writeEvents(ctx context.Context, events []collectEvent) ([]collectEvent, error) {
	nViews := 0
	for _, e := range events {
		if e.view != nil {
			nViews++
		}
	}
	views := make([]*analyticsmodel.PageViewEntity, 0, nViews)
	vitals := make([]analyticsmodel.PageVitalEntity, 0, len(events)-nViews)
	for _, e := range events {
		if e.view != nil {
			views = append(views, e.view)
		} else {
			vitals = append(vitals, *e.vital)
		}
	}
	viewErr := s.m.InsertBatch(ctx, views)
	vitalErr := s.m.UpsertVitals(ctx, vitals)
	if viewErr == nil && vitalErr == nil {
		return nil, nil
	}
	var retry []collectEvent
	for _, e := range events {
		if (e.view != nil && viewErr != nil) || (e.vital != nil && vitalErr != nil) {
			retry = append(retry, e)
		}
	}
	return retry, errors.Join(viewErr, vitalErr)
}

func (s *Service) enqueueEvent(e collectEvent) {
	if s == nil {
		return
	}
	var batches []projectBatch
	s.collectMu.Lock()
	if s.collectClosed {
		s.collectMu.Unlock()
		return
	}
	s.collectBuf = append(s.collectBuf, e)
	if len(s.collectBuf) >= analyticsBatchSize {
		s.stopTimerLocked()
		ready := s.collectBuf
		s.collectBuf = nil
		batches = s.takeProjectBatchesLocked(ready)
		if len(batches) > 0 {
			s.flushWg.Add(len(batches))
		}
	} else {
		s.scheduleTimerLocked()
	}
	s.collectMu.Unlock()
	s.dispatchProjectBatches(batches, "访问事件异步批量写入失败（已静默降级）")
}

// Flush 把内存缓冲的访问事件按工程和类型分组后批量写入（读接口与关闭前也可主动调用）。
func (s *Service) Flush(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.collectMu.Lock()
	s.stopTimerLocked()
	batch := s.collectBuf
	s.collectBuf = nil
	batches := s.takeProjectBatchesLocked(batch)
	s.collectMu.Unlock()
	retry, err := s.flushProjectBatchesNoRequeue(ctx, batches)
	done := make(chan struct{})
	go func() {
		s.flushWg.Wait()
		close(done)
	}()
	var waitErr error
	select {
	case <-done:
	case <-ctx.Done():
		waitErr = ctx.Err()
	}
	// 必须在 Wait() 之后再 requeueBatch：requeueBatch 会重新 scheduleTimerLocked() 并 flushWg.Add(1)，
	// 若放在 Wait 之前，持续失败的批会让 timer 反复重排，Wait 永远归不了零。
	if len(retry) > 0 {
		s.requeueBatch(retry)
	}
	if err != nil {
		return err
	}
	return waitErr
}

// FlushProject 仅摘取并刷写指定工程的内存缓冲，并等待该工程在本查询前已取出的在途写入完成，
// 不等待其他工程的在途刷盘。超时或写入失败由读路径决定是否使用已落库快照。
func (s *Service) FlushProject(ctx context.Context, projectID string) error {
	if s == nil {
		return nil
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil
	}
	var (
		batch      []collectEvent
		selfFlight *projectFlight
		waiters    []*projectFlight
	)
	s.collectMu.Lock()
	// 仅快照本查询开始前已在途的同工程写入，避免后续无关流量拖长当前查询。
	if list := s.inFlightByProject[projectID]; len(list) > 0 {
		waiters = make([]*projectFlight, len(list))
		copy(waiters, list)
	}
	if len(s.collectBuf) > 0 {
		keep := make([]collectEvent, 0, len(s.collectBuf))
		for _, row := range s.collectBuf {
			if row.projectID() == projectID {
				batch = append(batch, row)
				continue
			}
			keep = append(keep, row)
		}
		if len(keep) == 0 {
			s.collectBuf = nil
			s.stopTimerLocked()
		} else {
			s.collectBuf = keep
		}
	}
	if len(batch) > 0 {
		selfFlight = s.registerInFlightLocked(projectID)
	}
	s.collectMu.Unlock()

	var writeErr error
	if len(batch) > 0 {
		func() {
			defer s.finishInFlight(projectID, selfFlight)
			if retry, err := s.writeEvents(ctx, batch); err != nil {
				selfFlight.err = err
				writeErr = err
				logger.Scene("analytics").With("project", projectID).Error(err, "访问事件批量写入失败（尝试回放缓冲）")
				s.requeueBatch(retry)
			}
		}()
	}

	for _, w := range waiters {
		select {
		case <-w.done:
			if w.err != nil {
				writeErr = errors.Join(writeErr, w.err)
			}
		case <-ctx.Done():
			return errors.Join(writeErr, ctx.Err())
		}
	}
	return writeErr
}

// Shutdown 停机时拒绝新定时器、等待全部在途异步/定时刷盘完成，并最终同步落盘缓冲中剩余事件。
func (s *Service) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.collectMu.Lock()
	s.collectClosed = true
	s.stopTimerLocked()
	s.collectMu.Unlock()
	s.flushWg.Wait()

	s.collectMu.Lock()
	batch := s.collectBuf
	s.collectBuf = nil
	batches := s.takeProjectBatchesLocked(batch)
	s.collectMu.Unlock()
	_, err := s.flushProjectBatchesNoRequeue(ctx, batches)
	return err
}

// StartAnalyticsBufferFlusher 接入生命周期管理，在服务停机时刷新访问采集内存缓冲。
func StartAnalyticsBufferFlusher(_ context.Context, svc *Service) func() {
	if svc == nil {
		return func() {}
	}
	return func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := svc.Shutdown(flushCtx); err != nil {
			logger.Scene("analytics").Error(err, "停机刷盘访问采集缓冲失败")
		}
	}
}

// 在途写入把结果先写入 err 再关闭 done，让已登记的读请求也能感知失败。
type projectFlight struct {
	done chan struct{}
	err  error
}

type projectBatch struct {
	projectID string
	rows      []collectEvent
	flight    *projectFlight
}

func (s *Service) registerInFlightLocked(projectID string) *projectFlight {
	if s.inFlightByProject == nil {
		s.inFlightByProject = make(map[string][]*projectFlight)
	}
	flight := &projectFlight{done: make(chan struct{})}
	s.inFlightByProject[projectID] = append(s.inFlightByProject[projectID], flight)
	return flight
}

func (s *Service) finishInFlight(projectID string, flight *projectFlight) {
	if flight == nil {
		return
	}
	s.collectMu.Lock()
	list := s.inFlightByProject[projectID]
	for i, ch := range list {
		if ch == flight {
			copy(list[i:], list[i+1:])
			list[len(list)-1] = nil
			list = list[:len(list)-1]
			break
		}
	}
	if len(list) == 0 {
		delete(s.inFlightByProject, projectID)
	} else {
		s.inFlightByProject[projectID] = list
	}
	s.collectMu.Unlock()
	close(flight.done)
}

func (s *Service) takeProjectBatchesLocked(batch []collectEvent) []projectBatch {
	if len(batch) == 0 {
		return nil
	}
	byProject := make(map[string][]collectEvent)
	order := make([]string, 0)
	for _, row := range batch {
		pid := row.projectID()
		if _, ok := byProject[pid]; !ok {
			order = append(order, pid)
		}
		byProject[pid] = append(byProject[pid], row)
	}
	out := make([]projectBatch, 0, len(order))
	for _, pid := range order {
		rows := byProject[pid]
		if len(rows) == 0 {
			continue
		}
		out = append(out, projectBatch{
			projectID: pid,
			rows:      rows,
			flight:    s.registerInFlightLocked(pid),
		})
	}
	return out
}

// dispatchProjectBatches 按工程并发落盘，保证某工程慢写不阻塞其他工程的在途完成信号。
// 调用方须在持有 collectMu 时提前执行 s.flushWg.Add(len(batches))。
func (s *Service) dispatchProjectBatches(batches []projectBatch, logMsg string) {
	for _, pb := range batches {
		go func(pb projectBatch) {
			defer s.flushWg.Done()
			defer s.finishInFlight(pb.projectID, pb.flight)
			defer func() {
				if r := recover(); r != nil {
					pb.flight.err = errors.New("访问事件异步批量落盘异常")
					logger.Scene("analytics").With("project", pb.projectID).With("panic", r).Warn("异步批量落盘 panic 已恢复")
				}
			}()
			bgCtx, bgCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer bgCancel()
			retry, err := s.writeEvents(bgCtx, pb.rows)
			pb.flight.err = err
			if err != nil {
				logger.Scene("analytics").With("project", pb.projectID).Error(err, logMsg)
				s.requeueBatch(retry)
			}
		}(pb)
	}
}

func (s *Service) requeueBatch(retry []collectEvent) {
	if len(retry) == 0 {
		return
	}
	const maxRetryBuf = analyticsBatchSize * 20
	s.collectMu.Lock()
	if len(s.collectBuf)+len(retry) <= maxRetryBuf {
		s.collectBuf = append(retry, s.collectBuf...)
		s.scheduleTimerLocked()
	} else {
		logger.Scene("analytics").With("dropped", len(retry)).Warn("访问事件缓冲已满，放弃本批回放")
	}
	s.collectMu.Unlock()
}

func (s *Service) flushProjectBatchesNoRequeue(ctx context.Context, batches []projectBatch) ([]collectEvent, error) {
	if len(batches) == 0 {
		return nil, nil
	}
	var firstErr error
	var retry []collectEvent
	for _, pb := range batches {
		if len(pb.rows) == 0 {
			s.finishInFlight(pb.projectID, pb.flight)
			continue
		}
		var err error
		var failed []collectEvent
		func() {
			defer s.finishInFlight(pb.projectID, pb.flight)
			failed, err = s.writeEvents(ctx, pb.rows)
			pb.flight.err = err
		}()
		if err != nil {
			logger.Scene("analytics").With("project", pb.projectID).Error(err, "访问事件批量写入失败（尝试回放缓冲）")
			retry = append(retry, failed...)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return retry, firstErr
}
