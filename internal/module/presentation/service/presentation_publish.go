package presentationservice

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"go_wp/internal/builder/publish"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
	"gorm.io/gorm"
	"strings"
	"time"
)

const publishAttempts = 3

var errPublishStateMoved = errors.New("实例状态已被并发的发布批次推进")

var errInputVersionMoved = errors.New("实例的编译输入代次已被推进")

var errPublishInputSuperseded = errors.New("改 URL 的输入意图已持久化，但本次产物基于过期输入")

var errPublishTargetDisabled = facing.WithStatus(errors.New("该站点投放已取消，拒绝激活"), 409)

type publishInputError struct{ err error }

func (e *publishInputError) Error() string { return e.err.Error() }
func (e *publishInputError) Unwrap() error { return e.err }

func publishFailedErr(err error) error {
	if errors.Is(err, errPublishTargetDisabled) {
		return err
	}
	if fact, ok := facing.FactOf(err); ok && (fact.Key == presentationenums.ErrAccessPending || fact.Key == presentationenums.ErrDraftClash) {
		return err
	}
	var inputErr *publishInputError
	if errors.As(err, &inputErr) {
		return inputErr.err
	}
	return presentationenums.ErrDetail(presentationenums.ErrBuildFailed, err.Error())
}

type beginReceiptInput struct {
	inst                 *presentationmodel.InstanceEntity
	path                 string
	oldPath              string
	redirect             bool
	lang                 string
	fromArtifactID       string
	toArtifactID         string
	capturedInputVersion int64
	action               string

	oldPaths []string

	successfulReceipts map[string]string

	fromReceiptID string
}

type oldPathIntent struct {
	lang    string
	oldPath string

	newPath string

	fromArtifactID string

	newArtifactID string
	redirect      bool
}

type publishIntent struct {
	resolveDoc func(ctx context.Context, inst *presentationmodel.InstanceEntity) (*contenttemplatecontract.ResolvedTemplate, error)

	logicalPath string

	oldPaths []oldPathIntent

	inputPath string

	trigger string

	mode *instanceModePending
}

// 各语言共用同一站点外观及其结构引用。实例历史仍保存未合并外观的原始模板。
type frozenDetailRender struct {
	site       *projectcontract.SiteResp
	tpl        *contenttemplatecontract.ResolvedTemplate
	references *pipeline.ReferenceSnapshot
}

type publishFreeze struct {
	render *frozenDetailRender

	langs []string

	rule publish.LangURLRule

	logicalPath string

	defaultLang string

	tpl *contenttemplatecontract.ResolvedTemplate

	mode *instanceModePending

	inputVersion int64

	fingerprint instanceStateFingerprint

	inputPersisted   bool
	pendingInputPath string

	// routes 是本批冻结的「实例 + 语种 → 规范路径」。
	// 本地化 slug 一经审核就按它发布；未装配 l10n 时为 nil，回退站点语言规则。
	routes *publish.RouteMapSnapshot
}

// pathForLang 解析本批某语种的访问路径：冻结路由优先，未覆写回退规则拼接。
func (f *publishFreeze) pathForLang(inst *presentationmodel.InstanceEntity, lang string) (string, error) {
	if f != nil && f.routes != nil && inst != nil {
		if p, ok := f.routes.Path(l10n.EntityPresentation, inst.ID, lang); ok && strings.TrimSpace(p) != "" {
			return p, nil
		}
	}
	return pipeline.SitePath(f.rule, lang, f.logicalPath)
}

func (s *Service) freezePublish(ctx context.Context, inst *presentationmodel.InstanceEntity,
	intent publishIntent) (frozen *publishFreeze, timing phaseTiming, err error) {
	if inst == nil || strings.TrimSpace(inst.ID) == "" {
		return nil, timing, presentationenums.Err(presentationenums.ErrNotFound)
	}
	lock := s.lockInstance(inst.EntityType, inst.EntityID)
	waitStart := time.Now()
	lock.Lock()
	timing.lockWait = time.Since(waitStart)
	workStart := time.Now()

	defer lock.Unlock()
	defer func() { timing.work = time.Since(workStart) }()

	if inst.EntityType == entityTypeProduct && intent.trigger == presentationmodel.PublishTriggerCreate {
		frozen, err = s.freezeDetailInputs(ctx, inst, intent)
		return frozen, timing, err
	}
	fresh, gerr := s.m.GetInstance(ctx, inst.ProjectID, inst.ID)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, timing, presentationenums.Err(presentationenums.ErrNotFound)
		}
		return nil, timing, gerr
	}
	*inst = *fresh

	// 不在投放校验与编译完成前独立提交 url_path，避免失败后污染数据库并阻塞重试。
	frozen, err = s.freezeDetailInputs(ctx, inst, intent)
	if err == nil {
		frozen.pendingInputPath = strings.TrimSpace(intent.inputPath)
	}
	return frozen, timing, err
}

// 单篇与批次共用编译输入；批次中的新实例在此阶段仅存在于内存中。
func (s *Service) freezeDetailInputs(ctx context.Context, inst *presentationmodel.InstanceEntity, intent publishIntent) (*publishFreeze, error) {
	if disabled, derr := s.m.IsPublishTargetDisabled(ctx, inst.ProjectID, inst.SiteID, inst.EntityType, inst.EntityID); derr != nil {
		return nil, fmt.Errorf("校验站点投放状态失败: %w", derr)
	} else if disabled {
		logger.Scene("publication").With("instanceId", inst.ID).With("siteId", inst.SiteID).
			With("entityType", inst.EntityType).With("entityId", inst.EntityID).
			Warn("站点投放已停用，拒绝冻结发布输入与编译激活")
		return nil, errPublishTargetDisabled
	}
	langs, lerr := s.publishLangsOf(ctx, inst.ProjectID)
	if lerr != nil {
		return nil, fmt.Errorf("站点语言清单不可读，多语言整批发布中止: %w", lerr)
	}
	tpl, terr := intent.resolveDoc(ctx, inst)
	if terr != nil {

		return nil, &publishInputError{err: terr}
	}
	render, refErr := s.freezeDetailRender(ctx, inst, tpl)
	if refErr != nil {
		return nil, refErr
	}
	logicalPath := pipeline.LogicalPathOf(ctx, s.project, inst.ProjectID, intent.logicalPath)
	if logicalPath == "" {
		logicalPath = s.instanceLogicalPath(ctx, inst)
	}
	var routes *publish.RouteMapSnapshot
	if routesReader, ok := s.l10n.(l10ncontract.RouteReader); ok && routesReader != nil {
		own, rerr := routesReader.RoutesFor(ctx, inst.ProjectID,
			l10n.EntityRef{Type: l10n.EntityPresentation, ID: inst.ID}, logicalPath, langs)
		if rerr != nil {
			return nil, fmt.Errorf("读取多语言发布路由失败: %w", rerr)
		}
		if merged := publish.MergeRouteEntries(s.activeRouteEntriesForSite(ctx, inst.ProjectID, inst.SiteID, langs), own); len(merged) > 0 {
			routes = publish.NewRouteMapSnapshot(merged)
		}
	}
	return &publishFreeze{
		render:      render,
		langs:       langs,
		rule:        pipeline.LangURLRuleForProject(ctx, s.project, inst.ProjectID),
		logicalPath: logicalPath,
		routes:      routes,
		defaultLang: projectcontract.DefaultLocale(ctx, s.project, inst.ProjectID),
		tpl:         tpl,
		mode:        intent.mode,

		inputVersion: inst.InputVersion,
		fingerprint:  fingerprintOfInstance(inst),
	}, nil
}

func (s *Service) freezeDetailRender(ctx context.Context, inst *presentationmodel.InstanceEntity, tpl *contenttemplatecontract.ResolvedTemplate) (*frozenDetailRender, error) {
	site, effective, err := s.effectiveTemplateForSite(ctx, inst.ProjectID, inst.SiteID, tpl)
	if err != nil {
		return nil, err
	}
	references, err := s.freezeReferences(ctx, inst.ProjectID, inst.EntityType, inst.EntityID, effective.Document)
	if err != nil {
		return nil, err
	}
	return &frozenDetailRender{site: site, tpl: effective, references: references}, nil
}

func (s *Service) compileLangs(ctx context.Context, inst *presentationmodel.InstanceEntity,
	frozen *publishFreeze) (results []langBuildResult, work time.Duration, err error) {
	start := time.Now()
	defer func() { work = time.Since(start) }()
	ctx = pipeline.WithReferenceSnapshot(ctx, frozen.render.references)
	if frozen.routes != nil {
		ctx = withFrozenRouteMap(ctx, frozen.routes)
	}
	results = make([]langBuildResult, 0, len(frozen.langs))
	for _, lang := range frozen.langs {
		accessPath, perr := frozen.pathForLang(inst, lang)
		if perr != nil {
			return nil, work, perr
		}

		built, berr := s.buildArtifact(ctx, inst, accessPath, lang, frozen.langs, frozen.render)
		if berr != nil {
			return nil, work, berr
		}
		results = append(results, langBuildResult{lang: lang, accessPath: accessPath, built: built})
	}
	return results, work, nil
}

func (s *Service) commitPublish(ctx context.Context, inst *presentationmodel.InstanceEntity,
	frozen *publishFreeze, results []langBuildResult, oldPathPlan []oldPathIntent) (primaryArtifactID string, timing phaseTiming, err error) {
	lock := s.lockInstance(inst.EntityType, inst.EntityID)
	waitStart := time.Now()
	lock.Lock()
	timing.lockWait = time.Since(waitStart)
	workStart := time.Now()

	defer lock.Unlock()
	defer func() { timing.work = time.Since(workStart) }()

	current, gerr := s.m.GetInstance(ctx, inst.ProjectID, inst.ID)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return "", timing, presentationenums.Err(presentationenums.ErrNotFound)
		}
		return "", timing, gerr
	}
	if !frozen.fingerprint.equal(fingerprintOfInstance(current)) {
		return "", timing, errPublishStateMoved
	}

	if current.InputVersion != frozen.inputVersion {

		if frozen.inputPersisted {
			return "", timing, errPublishInputSuperseded
		}
		return "", timing, errInputVersionMoved
	}

	if disabled, derr := s.m.IsPublishTargetDisabled(ctx, current.ProjectID, current.SiteID, current.EntityType, current.EntityID); derr != nil {
		return "", timing, fmt.Errorf("校验站点投放状态失败: %w", derr)
	} else if disabled {
		logger.Scene("publication").With("instanceId", current.ID).With("siteId", current.SiteID).
			With("entityType", current.EntityType).With("entityId", current.EntityID).
			Warn("站点投放已停用，拒绝提交发布激活")
		return "", timing, errPublishTargetDisabled
	}

	previousArtifacts := s.publishedArtifactsByLang(ctx, inst.ID)

	currentReceiptIDs := s.publishedReceiptIDsByLang(ctx, inst.ID, results)

	for i := range results {
		b := &results[i]
		if b.artifactID != "" {
			continue
		}
		existingID, aerr := s.m.FindArtifactIDByHash(ctx, inst.ID, b.built.Hash)
		switch {
		case aerr == nil:
			b.artifactID = existingID
		case errors.Is(aerr, gorm.ErrRecordNotFound):
			b.artifactID = uuid.NewString()
		default:
			return "", timing, fmt.Errorf("解析 %s 的产物身份失败（未切换访问面）: %w", b.accessPath, aerr)
		}
	}

	receipts := make(map[string]string, len(results))
	for i := range results {
		b := &results[i]

		id, berr := s.beginPublishReceipt(ctx, beginReceiptInput{
			inst: inst,
			path: b.accessPath, lang: b.lang, fromArtifactID: previousArtifacts[b.lang],
			toArtifactID: b.artifactID, capturedInputVersion: frozen.inputVersion,
			fromReceiptID: currentReceiptIDs[b.lang],
		})
		if berr != nil {

			for _, rid := range receipts {
				s.abortPublishReceipt(ctx, rid, "同批次前序回执登记失败")
			}
			return "", timing, fmt.Errorf("登记 %s 的发布回执失败（未切换访问面）: %w", b.accessPath, berr)
		}
		receipts[b.lang] = id
	}

	oldPathReceiptID := ""
	if len(oldPathPlan) > 0 {
		first := oldPathPlan[0]
		paths := make([]string, 0, len(oldPathPlan))
		for _, plan := range oldPathPlan {
			paths = append(paths, plan.oldPath)
		}

		id, oerr := s.beginPublishReceipt(ctx, beginReceiptInput{
			inst: inst,
			path: first.newPath, oldPath: first.oldPath, redirect: first.redirect,
			oldPaths: paths, successfulReceipts: receipts,
			lang: first.lang, fromArtifactID: first.fromArtifactID, toArtifactID: first.newArtifactID,
			capturedInputVersion: frozen.inputVersion, action: pubcontract.ReceiptActionUpdateURL,

			fromReceiptID: currentReceiptIDs[first.lang],
		})
		if oerr != nil {
			for _, rid := range receipts {
				s.abortPublishReceipt(ctx, rid, "同批次旧路径处置回执登记失败")
			}
			return "", timing, fmt.Errorf("登记 %s 的旧路径处置失败（未切换访问面）: %w", first.oldPath, oerr)
		}
		oldPathReceiptID = id
	}

	now := time.Now().UTC()
	var primaryArtifactID2, snapID string

	txErr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		locked, lerr := s.m.LockInstanceForActivationTx(ctx, tx, inst.ProjectID, inst.ID)
		if lerr != nil {
			if errors.Is(lerr, gorm.ErrRecordNotFound) {
				return presentationenums.Err(presentationenums.ErrNotFound)
			}
			return lerr
		}

		if locked.InputVersion != frozen.inputVersion {
			return errInputVersionMoved
		}
		if disabled, derr := s.m.IsPublishTargetDisabledTx(ctx, tx, locked.ProjectID, locked.SiteID, locked.EntityType, locked.EntityID); derr != nil {
			return fmt.Errorf("校验站点投放状态失败: %w", derr)
		} else if disabled {
			logger.Scene("publication").With("instanceId", locked.ID).With("siteId", locked.SiteID).
				With("entityType", locked.EntityType).With("entityId", locked.EntityID).
				Warn("站点投放已在激活事务前停用，拒绝提交发布账本")
			return errPublishTargetDisabled
		}

		expectVersion := frozen.inputVersion
		if in := strings.TrimSpace(frozen.pendingInputPath); in != "" {
			newV, perr := s.m.PersistPublishInputURLTx(tx, locked.ProjectID, locked.ID, in, now)
			if perr != nil {
				return perr
			}
			inst.URLPath = in
			inst.InputVersion = newV
			expectVersion = newV
		}

		primaryID, ssid, perr := s.persistMultiLangArtifactsTx(ctx, tx, inst, frozen.tpl, results,
			now, frozen.logicalPath, frozen.defaultLang, frozen.mode)
		if perr != nil {
			return perr
		}
		primaryArtifactID2, snapID = primaryID, ssid

		for i := range results {
			b := &results[i]
			if rerr := s.registerRouteTx(ctx, tx, inst, b.accessPath, b.artifactID); rerr != nil {
				return fmt.Errorf("登记 %s 的路由占用失败: %w", b.accessPath, rerr)
			}

			if merr := s.m.MarkPublishedLangTx(tx, presentationmodel.PublicationRecord{
				PresentationID: inst.ID, Lang: b.lang, ActivePath: b.accessPath,
				ArtifactID: b.artifactID, ArtifactHash: b.built.Hash,
				ReceiptID: receipts[b.lang], PublishedAt: now,
			}); merr != nil {
				return fmt.Errorf("写入 %s 的发布账本失败: %w", b.accessPath, merr)
			}
		}

		if disabled, derr := s.m.IsPublishTargetDisabledTx(ctx, tx, inst.ProjectID, inst.SiteID, inst.EntityType, inst.EntityID); derr != nil {
			return fmt.Errorf("提交发布账本前校验站点投放状态失败: %w", derr)
		} else if disabled {
			logger.Scene("publication").With("instanceId", inst.ID).With("siteId", inst.SiteID).
				With("entityType", inst.EntityType).With("entityId", inst.EntityID).
				Warn("站点投放已停用，回滚发布账本与回执")
			return errPublishTargetDisabled
		}
		return s.finalizeMultiLangBatchTx(ctx, tx, inst, snapID, primaryArtifactID2, now, expectVersion)
	})
	if txErr != nil {

		s.abortBatchAfterFailure(ctx, inst, receipts, txErr, frozen.inputPersisted)

		if oldPathReceiptID != "" || frozen.inputPersisted {
			s.NotifyPendingReceipt()
		}
		return "", timing, txErr
	}

	// 先账本后切链：数据库事务已提交（路由、语言账本、回执均为待收敛事实），
	// 之后才切换磁盘软链；中途异常时回执保持 pending，由收敛例程补齐访问面。
	for i := range results {
		b := &results[i]
		if aerr := s.activate(inst, b.accessPath, b.built); aerr != nil {
			logger.Scene("build").With("instanceId", inst.ID).With("url", b.accessPath).
				Error(aerr, "多语言发布账本已提交，访问面切换失败（回执保留待收敛）")
			s.NotifyPendingReceipt()
			return "", timing, fmt.Errorf("发布账本已提交但访问面切换失败（%s）: %w", b.accessPath, aerr)
		}
	}

	for _, rid := range receipts {
		if cerr := s.completePublishReceipt(ctx, rid); cerr != nil {
			logger.Scene("build").With("instanceId", inst.ID).
				Warn("多语言发布回执结案失败（状态已一致，留待收敛幂等补齐）: " + cerr.Error())
			s.NotifyPendingReceipt()
		}
	}

	oldPathPending := 0
	if oldPathReceiptID != "" {

		pending, derr := s.runOldPathDisposal(ctx, pubcontract.PendingReceiptResp{
			ID: oldPathReceiptID, SourceType: pubcontract.ReceiptSourcePresentation,
			SourceID: inst.ID, ProjectID: inst.ProjectID, SiteID: inst.SiteID,
			Path: inst.URLPath, OldPath: firstOldPath(oldPathPlan), OldPaths: oldPathList(oldPathPlan),
			Redirect:     len(oldPathPlan) > 0 && oldPathPlan[0].redirect,
			ToArtifactID: primaryArtifactID2, Action: pubcontract.ReceiptActionUpdateURL,
		}, primaryArtifactID2, receipts)
		if !pending {
			oldPathPending++
			s.lastOldPathPending.Store(time.Now().Unix())
			s.NotifyPendingReceipt()
			if derr != nil {
				logger.Scene("build").With("instanceId", inst.ID).With("receiptId", oldPathReceiptID).
					Warn("旧路径处置未完成（新路径已生效，回执保留待收敛重放）: " + derr.Error())
			}
		}
	}
	pinged := make([]string, 0, len(results))
	for i := range results {
		pinged = append(pinged, results[i].accessPath)
	}
	s.notifyIndexNow(ctx, inst, pinged...)
	s.scheduleSiteFilesRefresh(ctx, inst.ProjectID)
	return primaryArtifactID2, timing, nil
}

func (s *Service) abortBatchAfterFailure(ctx context.Context, inst *presentationmodel.InstanceEntity,
	receipts map[string]string, cause error, inputPersisted bool) {
	if inputPersisted {
		return
	}
	if errors.Is(cause, errInputVersionMoved) || errors.Is(cause, errPublishStateMoved) || errors.Is(cause, errPublishTargetDisabled) {

		for _, rid := range receipts {
			s.abortPublishReceipt(ctx, rid, "版本、状态或投放资格复验未通过，未切换访问面")
		}
		return
	}
	s.markBatchUnconverged(ctx, inst, cause)
	s.NotifyPendingReceipt()
}

func (s *Service) registerRouteTx(ctx context.Context, tx *gorm.DB,
	inst *presentationmodel.InstanceEntity, urlPath, artifactID string) error {
	if s.routes == nil {
		return nil
	}
	_, err := s.routes.ActivateTx(ctx, tx, &pubcontract.ActivateReq{
		ProjectID:      inst.ProjectID,
		SiteID:         inst.SiteID,
		Path:           urlPath,
		PresentationID: inst.ID,
		ArtifactID:     artifactID,
	})
	return err
}

func (s *Service) finalizeMultiLangBatchTx(ctx context.Context, tx *gorm.DB,
	inst *presentationmodel.InstanceEntity, snapID, primaryArtifactID string,
	now time.Time, expectInputVersion int64) error {
	if strings.TrimSpace(primaryArtifactID) == "" || strings.TrimSpace(snapID) == "" {
		return errors.New("多语言发布缺少默认语言产物或快照，无法推进实例指针")
	}
	inst.CurrentSnapshotID = &snapID
	inst.StagedSnapshotID = &snapID
	inst.StagedArtifactID = &primaryArtifactID
	inst.ActiveArtifactID = &primaryArtifactID
	inst.Stale = false
	inst.PublishedAt = &now
	inst.UpdatedAt = now
	if err := s.m.WriteInstanceActivationTx(tx, inst.ProjectID, inst, expectInputVersion); err != nil {
		if errors.Is(err, presentationmodel.ErrInputVersionMoved) {
			return errInputVersionMoved
		}
		return err
	}
	return nil
}

type instanceStateFingerprint struct {
	templateID        string
	urlPath           string
	renderMode        string
	overrideDocument  string
	currentSnapshotID string
	stagedSnapshotID  string
	stagedArtifactID  string
	activeArtifactID  string
	stale             bool
	publishedAt       time.Time
}

func fingerprintOfInstance(e *presentationmodel.InstanceEntity) instanceStateFingerprint {
	if e == nil {
		return instanceStateFingerprint{}
	}
	f := instanceStateFingerprint{
		templateID:        e.TemplateID,
		urlPath:           e.URLPath,
		renderMode:        presentationmodel.NormalizeRenderMode(e.RenderMode),
		overrideDocument:  string(e.OverrideDocument),
		currentSnapshotID: derefString(e.CurrentSnapshotID),
		stagedSnapshotID:  derefString(e.StagedSnapshotID),
		stagedArtifactID:  derefString(e.StagedArtifactID),
		activeArtifactID:  derefString(e.ActiveArtifactID),
		stale:             e.Stale,
	}
	if e.PublishedAt != nil {
		f.publishedAt = e.PublishedAt.UTC()
	}
	return f
}

func (f instanceStateFingerprint) equal(o instanceStateFingerprint) bool {
	return f.templateID == o.templateID &&
		f.urlPath == o.urlPath &&
		f.renderMode == o.renderMode &&
		f.overrideDocument == o.overrideDocument &&
		f.currentSnapshotID == o.currentSnapshotID &&
		f.stagedSnapshotID == o.stagedSnapshotID &&
		f.stagedArtifactID == o.stagedArtifactID &&
		f.activeArtifactID == o.activeArtifactID &&
		f.stale == o.stale &&
		f.publishedAt.Equal(o.publishedAt)
}

type phaseTiming struct {
	lockWait time.Duration
	work     time.Duration
}

type publishSessionMetrics struct {
	startedAt      time.Time
	attempts       int
	langs          int
	lockWaitFreeze time.Duration
	freeze         time.Duration
	compile        time.Duration
	lockWaitCommit time.Duration
	commit         time.Duration
}

func (m publishSessionMetrics) retried() bool { return m.attempts > 1 }

func (m publishSessionMetrics) total() time.Duration { return time.Since(m.startedAt) }

const (
	publishOutcomeOK     = "ok"
	publishOutcomeFailed = "failed"
)

func publishOutcomeOf(cause error) string {
	if cause != nil {
		return publishOutcomeFailed
	}
	return publishOutcomeOK
}

func publishSessionFields(instanceID string, m publishSessionMetrics, outcome string) []any {
	return []any{
		"instanceId", instanceID,
		"langs", m.langs,
		"attempts", m.attempts,
		"retried", m.retried(),
		"lockWaitFreezeMs", m.lockWaitFreeze.Milliseconds(),
		"freezeMs", m.freeze.Milliseconds(),
		"compileMs", m.compile.Milliseconds(),
		"lockWaitCommitMs", m.lockWaitCommit.Milliseconds(),
		"commitMs", m.commit.Milliseconds(),
		"totalMs", m.total().Milliseconds(),
		"outcome", outcome,
	}
}

func (s *Service) logPublishSession(inst *presentationmodel.InstanceEntity, m publishSessionMetrics, cause error) {
	if s == nil {
		return
	}
	instanceID := ""
	if inst != nil {
		instanceID = inst.ID
	}
	fields := publishSessionFields(instanceID, m, publishOutcomeOf(cause))
	entry := logger.Scene("publication")
	for i := 0; i+1 < len(fields); i += 2 {
		key, _ := fields[i].(string)
		entry = entry.With(key, fields[i+1])
	}
	if cause != nil {
		entry = entry.With("error", cause.Error())
	}
	entry.Info("发布会话分阶段耗时")
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Service) Rebuild(ctx context.Context, req *presentationdto.RebuildReq) (res *presentationdto.InstanceResp, err error) {
	if req == nil || req.EntityID == "" {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}

	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}

	role, kind := strings.TrimSpace(req.InstanceRole), strings.TrimSpace(req.EntityType)
	if role == "" && kind != "" {
		role = presentationmodel.InstanceRoleDetail
	}
	if role != "" && !presentationmodel.IsValidInstanceRole(role) {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	inst, err := s.m.UniqueInstance(ctx, projectID, strings.TrimSpace(req.SiteID), kind, req.EntityID, role)
	if err != nil {
		return nil, instanceLookupError(err)
	}

	switching := strings.TrimSpace(req.TemplateID) != ""
	return s.rebuildInstance(ctx, inst, publishIntent{
		resolveDoc: func(ctx context.Context, fresh *presentationmodel.InstanceEntity) (*contenttemplatecontract.ResolvedTemplate, error) {
			tpl, rerr := s.resolveBoundTemplate(ctx, fresh, req.TemplateID)
			if rerr != nil {
				return nil, rerr
			}

			if !switching {
				tpl = instanceDocumentFor(fresh, tpl)
			}
			return tpl, nil
		},

		trigger: rebuildTrigger(switching),
	})
}

func (s *Service) ListArtifactHashes(ctx context.Context) (hashes []string, err error) {
	return s.m.ListArtifactHashes(ctx)
}

func (s *Service) rebuildInstance(ctx context.Context, inst *presentationmodel.InstanceEntity,
	intent publishIntent) (res *presentationdto.InstanceResp, err error) {
	if _, err = s.publishAllLangs(ctx, inst, intent); err != nil {
		return nil, publishFailedErr(err)
	}
	return s.toResp(ctx, inst)
}

type builtArtifact struct {
	Hash     string
	Loc      publish.Locator
	Manifest publish.Manifest
}

func (s *Service) recordArtifactTx(ctx context.Context, tx *gorm.DB, inst *presentationmodel.InstanceEntity,
	snapID string, built builtArtifact, lang string, version int64, presetID string, now time.Time) (artifactID string, err error) {
	if existing, gerr := s.m.GetArtifactByHashTx(tx, inst.ID, built.Hash); gerr == nil {
		if curReg := builder.RegistryVersion(); existing.RegistryVersion != curReg {
			if uerr := s.m.UpdateArtifactRegistryVersionTx(tx, existing.ID, curReg); uerr != nil {
				return "", uerr
			}
		}
		return existing.ID, nil
	} else if !errors.Is(gerr, gorm.ErrRecordNotFound) {
		return "", gerr
	}

	manifestJSON, err := json.Marshal(built.Manifest)
	if err != nil {
		return "", err
	}
	artifactUUID := strings.TrimSpace(presetID)
	if artifactUUID == "" {
		artifactUUID = uuid.NewString()
	}
	e := &presentationmodel.ArtifactEntity{
		ID: artifactUUID, PresentationInstanceID: inst.ID, SnapshotID: snapID,
		Version: version, Lang: strings.TrimSpace(lang), SourceHash: built.Manifest.SourceHash,
		BuildInputHash:   built.Manifest.BuildInputHash,
		ArtifactProvider: "local", ArtifactKey: built.Loc.Key, ArtifactHash: built.Hash,
		CompilerVersion: built.Manifest.CompilerVersion,

		RegistryVersion: builder.RegistryVersion(),
		Manifest:        manifestJSON, PayloadState: "available", Note: "",
		CreatedBy: systemCreator, CreatedAt: now,
	}
	if err = s.m.CreateArtifactTx(tx, e); err != nil {
		return "", err
	}
	return e.ID, nil
}

func (s *Service) persistDependenciesTx(tx *gorm.DB, instanceID, artifactID string, deps []publish.Dependency, now time.Time) error {
	if strings.TrimSpace(instanceID) == "" || strings.TrimSpace(artifactID) == "" {
		return nil
	}
	rows := make([]presentationmodel.DependencyEntity, 0, len(deps))
	seen := map[[2]string]bool{}
	for _, d := range deps {
		kind, key := strings.TrimSpace(d.Kind), strings.TrimSpace(d.Key)
		if kind == "" || key == "" {
			continue
		}
		if seen[[2]string{kind, key}] {
			continue
		}
		seen[[2]string{kind, key}] = true
		row := presentationmodel.DependencyEntity{
			PresentationID: instanceID, ArtifactID: artifactID,
			DependencyKind: kind, DependencyKey: key, LastChecked: now,
		}
		if rev := strings.TrimSpace(d.Revision); rev != "" {
			r := rev
			row.Revision = &r
		}
		rows = append(rows, row)
	}
	return s.m.ReplaceDependenciesTx(tx, artifactID, rows)
}
