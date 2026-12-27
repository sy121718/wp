package l10nservice

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	l10nenums "go_wp/internal/module/l10n/enums"
	l10nmodel "go_wp/internal/module/l10n/model"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
)

// RunStats 是一次 worker 轮询的计数。
type RunStats struct {
	Claimed int
	Done    int
	Skipped int
	Failed  int
}

// wakeWorkers 通知后台循环有新作业；队列满时说明已有待处理信号，直接返回。
func (s *Service) wakeWorkers(projectID string) {
	if s == nil || s.wake == nil {
		return
	}
	if projectID != "" {
		s.mu.Lock()
		if s.projects == nil {
			s.projects = make(map[string]struct{})
		}
		s.projects[projectID] = struct{}{}
		s.mu.Unlock()
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// knownProjects 返回本进程已知的工程集合（含启动时的全量工程）。
func (s *Service) knownProjects(ctx context.Context) []string {
	set := make(map[string]struct{})
	s.mu.Lock()
	for id := range s.projects {
		set[id] = struct{}{}
	}
	s.mu.Unlock()
	if s.projectIDs != nil {
		if ids, err := s.projectIDs(ctx); err == nil {
			for _, id := range ids {
				set[id] = struct{}{}
			}
		}
	}
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	return out
}

// StartWorkers 启动 AI 预译循环；返回幂等停止函数。
func (s *Service) StartWorkers(ctx context.Context) func() {
	if s == nil {
		return func() {}
	}
	stop := make(chan struct{})
	var once sync.Once
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer func() {
			if r := recover(); r != nil {
				logger.Scene("l10n").With("panic", r).Error(nil, "AI 预译主循环 panic")
			}
		}()
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-s.wake:
			case <-ticker.C:
			}
			if _, err := s.RunOnce(ctx); err != nil && ctx.Err() == nil {
				logger.Scene("l10n").Error(err, "AI 预译 worker 轮询执行失败")
			}
		}
	}()
	return func() {
		once.Do(func() { close(stop) })
		wg.Wait()
	}
}

// RunOnce 同步跑一轮：先领取各工程待处理作业，再按工程轮询调度并发执行，避免单工程阻塞饿死其他工程。
func (s *Service) RunOnce(ctx context.Context) (RunStats, error) {
	var stats RunStats
	if s == nil || s.db == nil {
		return stats, nil
	}
	projects := s.knownProjects(ctx)
	queues := make(map[string][]l10nmodel.Job, len(projects))
	projCaps := make(map[string]int, len(projects))
	order := make([]string, 0, len(projects))

	for _, projectID := range projects {
		if strings.TrimSpace(projectID) == "" {
			continue
		}
		setting, err := s.settings.Get(ctx, projectID)
		if err != nil {
			logger.Scene("l10n").With("project_id", projectID).Error(err, "读取工程 AI 预译设置失败，跳过领取")
			continue
		}
		jobs, err := s.claim(ctx, projectID, setting)
		if err != nil {
			logger.Scene("l10n").With("project_id", projectID).Error(err, "领取 AI 预译作业失败")
			continue
		}
		if len(jobs) == 0 {
			continue
		}
		// 领取即把 status 从 pending 改成 running，领取事务已提交，这里直接广播进度。
		s.publishProgress(ctx, projectID)
		stats.Claimed += len(jobs)
		projCap := setting.MaxConcurrency
		if projCap <= 0 || projCap > s.maxConcurrency {
			projCap = s.maxConcurrency
		}
		queues[projectID] = jobs
		projCaps[projectID] = projCap
		order = append(order, projectID)
	}
	if len(order) == 0 {
		return stats, nil
	}

	var mu sync.Mutex
	cond := sync.NewCond(&mu)
	globalRunning := 0
	projRunning := make(map[string]int, len(order))
	var firstErr error
	pendingCount := stats.Claimed

	pickNext := func() (string, l10nmodel.Job, bool) {
		if globalRunning >= s.maxConcurrency {
			return "", l10nmodel.Job{}, false
		}
		for i := 0; i < len(order); i++ {
			p := order[0]
			// 轮转队尾，确保每次调度公平轮询各工程。
			order = append(order[1:], p)
			q := queues[p]
			if len(q) == 0 || projRunning[p] >= projCaps[p] {
				continue
			}
			job := q[0]
			queues[p] = q[1:]
			return p, job, true
		}
		return "", l10nmodel.Job{}, false
	}

	mu.Lock()
	for pendingCount > 0 || globalRunning > 0 {
		if pendingCount > 0 {
			if p, j, ok := pickNext(); ok {
				pendingCount--
				globalRunning++
				projRunning[p]++
				go func(projectID string, job l10nmodel.Job) {
					status := l10nmodel.JobFailed
					var eerr error
					defer func() {
						if r := recover(); r != nil {
							logger.Scene("l10n").With("job", job.ID).With("panic", r).Error(nil, "AI 预译任务 panic")
						}
						mu.Lock()
						globalRunning--
						projRunning[projectID]--
						switch status {
						case l10nmodel.JobDone:
							stats.Done++
						case l10nmodel.JobSkipped:
							stats.Skipped++
						default:
							stats.Failed++
						}
						if eerr != nil && firstErr == nil {
							firstErr = eerr
						}
						cond.Signal()
						mu.Unlock()
					}()
					status, eerr = s.executeJob(ctx, projectID, job)
				}(p, j)
				continue
			}
		}
		cond.Wait()
	}
	mu.Unlock()
	return stats, firstErr
}

// claim 在工程作用域内领取一批作业，并把过期租约判失败。
func (s *Service) claim(ctx context.Context, projectID string, setting l10nmodel.Setting) ([]l10nmodel.Job, error) {
	return rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) ([]l10nmodel.Job, error) {
		if _, err := s.jobs.ReclaimStaleTx(ctx, tx, projectID, 900); err != nil {
			return nil, err
		}
		return s.jobs.ClaimJobsTx(ctx, tx, projectID, setting.BatchLimit)
	})
}

// jobFacts 是调用模型前在同一事务内读到的事实。
type jobFacts struct {
	slot     l10n.SourceSlot
	source   string
	hash     string
	spec     l10n.FieldSpec
	row      l10n.Row
	hasRow   bool
	prevSrc  string
	prevText string
}

// executeJob 执行一条作业：读事实 → 调模型 → 校验 → 条件写入草稿 → 收尾。
func (s *Service) executeJob(ctx context.Context, projectID string, job l10nmodel.Job) (string, error) {
	// 排队后语言设置可能变化，先核对，避免向模型发送已失效的任务。
	langs, err := s.translationLangs(ctx, projectID)
	if err != nil {
		return l10nmodel.JobFailed, s.finish(ctx, projectID, job, l10nmodel.JobFailed, errorKeyOf(err))
	}
	if !slices.Contains(langs, job.Lang) {
		return l10nmodel.JobSkipped, s.finish(ctx, projectID, job, l10nmodel.JobSkipped, "l10nJobStale")
	}
	facts, err := s.readJobFacts(ctx, projectID, job)
	if err != nil {
		if errors.Is(err, errJobSkipped) {
			return l10nmodel.JobSkipped, s.finish(ctx, projectID, job, l10nmodel.JobSkipped, "l10nJobStale")
		}
		return l10nmodel.JobFailed, s.finish(ctx, projectID, job, l10nmodel.JobFailed, errorKeyOf(err))
	}
	if s.translator == nil {
		return l10nmodel.JobFailed, s.finish(ctx, projectID, job, l10nmodel.JobFailed, "l10nJobNoAI")
	}

	setting, serr := s.settings.Get(ctx, projectID)
	if serr != nil {
		logger.Scene("l10n").With("project_id", projectID).With("job_id", job.ID).Error(serr, "执行作业前读取工程 AI 预译设置失败")
		return l10nmodel.JobFailed, s.finish(ctx, projectID, job, l10nmodel.JobFailed, errorKeyOf(serr))
	}
	out, terr := s.translator.TranslateSlot(ctx, l10n.TranslateInput{
		ProjectID: projectID, EntityType: job.EntityType, EntityID: job.EntityID,
		SlotPath: job.SlotPath, Lang: job.Lang,
		FieldKind: l10n.FieldKind(job.FieldKind), MaxBytes: facts.spec.MaxBytes, MaxRunes: facts.spec.MaxRunes,
		SourceText: facts.source, PreviousSourceText: facts.prevSrc, PreviousText: facts.prevText,
		ProviderKey: setting.ProviderKey, Model: setting.Model,
	})
	if terr != nil {
		return l10nmodel.JobFailed, s.finish(ctx, projectID, job, l10nmodel.JobFailed, errorKeyOf(terr))
	}

	text, nerr := l10n.NormalizeAIText(facts.spec, out.Text)
	if nerr != nil {
		return l10nmodel.JobFailed, s.finish(ctx, projectID, job, l10nmodel.JobFailed, errorKeyOf(nerr))
	}
	text, verr := s.normalizeSlotValue(ctx, projectID, job.EntityType, job.SlotPath, job.Lang, text)
	if verr != nil {
		return l10nmodel.JobFailed, s.finish(ctx, projectID, job, l10nmodel.JobFailed, errorKeyOf(verr))
	}

	langs, err = s.translationLangs(ctx, projectID)
	if err != nil {
		return l10nmodel.JobFailed, s.finish(ctx, projectID, job, l10nmodel.JobFailed, errorKeyOf(err))
	}
	if !slices.Contains(langs, job.Lang) {
		return l10nmodel.JobSkipped, s.finish(ctx, projectID, job, l10nmodel.JobSkipped, "l10nJobStale")
	}
	return s.writeAIDraft(ctx, projectID, job, facts, text, out)
}

var errJobSkipped = errors.New("l10n job precondition no longer holds")

// readJobFacts 校验实体、槽位、原文哈希与既有草稿，返回调用模型所需事实。
func (s *Service) readJobFacts(ctx context.Context, projectID string, job l10nmodel.Job) (jobFacts, error) {
	return rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (jobFacts, error) {
		var facts jobFacts
		provider, ok := s.registry.ProviderOf(job.EntityType)
		if !ok {
			return facts, errJobSkipped
		}
		if err := provider.VerifyOwner(ctx, tx, projectID, job.EntityID); err != nil {
			return facts, errJobSkipped
		}
		slots, err := provider.Slots(ctx, tx, projectID, job.EntityID)
		if err != nil {
			return facts, errJobSkipped
		}
		found := false
		for _, slot := range slots {
			if slot.Path == job.SlotPath {
				facts.slot = slot
				found = true
				break
			}
		}
		if !found || facts.slot.Kind == l10n.KindMedia || string(facts.slot.Kind) != job.FieldKind {
			return facts, errJobSkipped
		}
		facts.source = facts.slot.Text
		facts.spec = facts.slot.Spec
		if facts.spec.Kind == "" {
			facts.spec = l10n.FieldSpec{Kind: facts.slot.Kind}
		}
		hash, herr := l10n.SourceHash(facts.source, facts.slot.Kind)
		if herr != nil {
			return facts, errJobSkipped
		}
		facts.hash = hash
		if hash != job.SourceHash {
			return facts, errJobSkipped
		}
		row, gerr := s.model.Store().GetTx(ctx, tx, projectID, l10n.Slot{
			EntityType: job.EntityType, EntityID: job.EntityID,
			SlotPath: job.SlotPath, Lang: job.Lang, FieldKind: facts.slot.Kind,
		})
		switch {
		case errors.Is(gerr, l10n.ErrNotFound):
			return facts, nil
		case gerr != nil:
			return facts, gerr
		}
		facts.row, facts.hasRow = row, true
		if !needsAIDraft(row, true, hash) {
			return facts, errJobSkipped
		}
		if row.ApprovedText != nil && row.ApprovedSourceText != nil {
			facts.prevSrc = *row.ApprovedSourceText
			facts.prevText = *row.ApprovedText
		}
		return facts, nil
	})
}

// writeAIDraft 在第二个事务里重新校验并写草稿；作业成功收尾与写入同事务。
// 写入或记录用量报错时立即回滚该事务，再开新事务把作业标为 failed，避免复用已中止的 PG 事务卡死 running。
func (s *Service) writeAIDraft(ctx context.Context, projectID string, job l10nmodel.Job, facts jobFacts, text string, out l10n.TranslateOutput) (string, error) {
	var writeCause error
	status, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (string, error) {
		provider, ok := s.registry.ProviderOf(job.EntityType)
		if !ok {
			return s.finishTx(ctx, tx, job, l10nmodel.JobSkipped, "l10nJobStale")
		}
		if err := provider.VerifyOwner(ctx, tx, projectID, job.EntityID); err != nil {
			return s.finishTx(ctx, tx, job, l10nmodel.JobSkipped, "l10nJobStale")
		}
		slots, err := provider.Slots(ctx, tx, projectID, job.EntityID)
		if err != nil {
			return s.finishTx(ctx, tx, job, l10nmodel.JobSkipped, "l10nJobStale")
		}
		var current l10n.SourceSlot
		found := false
		for _, slot := range slots {
			if slot.Path == job.SlotPath {
				current, found = slot, true
				break
			}
		}
		if !found || current.Kind == l10n.KindMedia || string(current.Kind) != job.FieldKind {
			return s.finishTx(ctx, tx, job, l10nmodel.JobSkipped, "l10nJobSlotGone")
		}
		hash, herr := l10n.SourceHash(current.Text, current.Kind)
		if herr != nil || hash != job.SourceHash {
			return s.finishTx(ctx, tx, job, l10nmodel.JobSkipped, "l10nJobSrcChg")
		}

		slot := l10n.Slot{
			EntityType: job.EntityType, EntityID: job.EntityID,
			SlotPath: job.SlotPath, Lang: job.Lang, FieldKind: current.Kind,
		}
		row, gerr := s.model.Store().GetTx(ctx, tx, projectID, slot)
		draft := l10n.Draft{Text: text, SourceText: current.Text, Engine: l10n.EngineAI, JobID: job.ID}
		switch {
		case errors.Is(gerr, l10n.ErrNotFound):
			if facts.hasRow {
				return s.finishTx(ctx, tx, job, l10nmodel.JobSkipped, "l10nJobSupersd")
			}
			if _, ierr := s.model.Store().InsertDraftTx(ctx, tx, projectID, slot, draft); ierr != nil {
				writeCause = ierr
				return l10nmodel.JobFailed, ierr
			}
		case gerr != nil:
			writeCause = gerr
			return l10nmodel.JobFailed, gerr
		default:
			// 版本被人工推进（保存/审核/清理）即视为人工已接手，丢弃迟到结果。
			if !facts.hasRow || row.Version != facts.row.Version || row.RowToken != facts.row.RowToken {
				return s.finishTx(ctx, tx, job, l10nmodel.JobSkipped, "l10nJobSupersd")
			}
			if !needsAIDraft(row, true, hash) {
				return s.finishTx(ctx, tx, job, l10nmodel.JobSkipped, "l10nJobManual")
			}
			if _, werr := s.model.Store().WriteDraftTx(ctx, tx, projectID, slot, l10n.Seq{
				RowToken: row.RowToken, Version: row.Version,
			}, draft); werr != nil {
				writeCause = werr
				return l10nmodel.JobFailed, werr
			}
		}
		if token := jobToken(job); token != "" {
			if rerr := s.jobs.RecordUsageTx(ctx, tx, job.ID, token, out.ProviderKey, out.Model, len(text)); rerr != nil {
				writeCause = rerr
				return l10nmodel.JobFailed, rerr
			}
		}
		return s.finishTx(ctx, tx, job, l10nmodel.JobDone, "")
	})
	if writeCause != nil {
		// 原事务已回滚，独立事务记录失败态，避免作业长期滞留 running。
		if ferr := s.finish(ctx, projectID, job, l10nmodel.JobFailed, errorKeyOf(writeCause)); ferr != nil {
			return l10nmodel.JobFailed, ferr
		}
		return l10nmodel.JobFailed, writeCause
	}
	return status, err
}

// finish 在独立事务中收尾（失败/跳过且没有可复用的写事务时用）。
func (s *Service) finish(ctx context.Context, projectID string, job l10nmodel.Job, status, errorKey string) error {
	_, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (struct{}, error) {
		_, ferr := s.finishTx(ctx, tx, job, status, errorKey)
		return struct{}{}, ferr
	})
	return err
}

var errJobLeaseLost = errors.New("l10n: 作业已取消或租约已失效，丢弃迟到结果")

func (s *Service) finishTx(ctx context.Context, tx *gorm.DB, job l10nmodel.Job, status, errorKey string) (string, error) {
	token := jobToken(job)
	if token == "" {
		return status, nil
	}
	updated, err := s.jobs.FinishJobTx(ctx, tx, job.ID, token, status, errorKey)
	if err != nil {
		return status, err
	}
	if !updated {
		return status, errJobLeaseLost
	}
	// 作业状态已变：快照在同一事务内取（看得见本次写入的效果），
	// 推送登记在提交之后 —— 回滚掉的中间态不会被播给客户端。
	if s.progress != nil {
		if snapshot, serr := s.progressTx(ctx, tx); serr == nil {
			PublishProgressAfterCommit(ctx, tx, s.progress, job.ProjectID, snapshot)
		}
	}
	return status, nil
}

func jobToken(job l10nmodel.Job) string {
	if job.JobToken == nil {
		return ""
	}
	return *job.JobToken
}

// errorKeyOf 把内部错误收敛成词条 key，不把 SQL 或供应商原文写进作业表。
func errorKeyOf(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, l10n.ErrMediaNotTranslatable):
		return "l10nJobMedia"
	case errors.Is(err, l10nenums.Err(l10nenums.ErrBadSlug)):
		return "l10nJobSlug"
	case errors.Is(err, l10n.ErrTranslatorUnavailable), errors.Is(err, l10nenums.Err(l10nenums.ErrNoAI)):
		return "l10nJobNoAI"
	case errors.Is(err, l10n.ErrInvalidKey):
		return "l10nJobBadOut"
	default:
		return "l10nJobFailed"
	}
}
