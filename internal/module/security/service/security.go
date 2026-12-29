package securityservice

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	securitycontract "go_wp/internal/module/security/contract"
	securitydto "go_wp/internal/module/security/dto"
	securityenums "go_wp/internal/module/security/enums"
	securitymodel "go_wp/internal/module/security/model"
	"go_wp/pkg/geoip"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/queue/spool"
	"go_wp/pkg/risk"
	"go_wp/pkg/waf"
	"gorm.io/gorm"
)

const (
	queueCapacity  = 1024
	batchSize      = 128
	eventRetention = 7 * 24 * time.Hour
	eventMaximum   = 100000
)

type store interface {
	CreateReviews(context.Context, []securitymodel.ReviewEntity) error
	CountReviewsTx(*gorm.DB, time.Time) (securitymodel.ReviewCounts, error)
	ListReviewsTx(*gorm.DB, time.Time, int, int) ([]securitymodel.ReviewEntity, error)
	PatchReview(context.Context, string, uint64, uint64, string, time.Time) (bool, error)
	DeleteExpiredReviews(context.Context, time.Time, int) (int64, error)
	Settings(context.Context) (*securitymodel.SettingsEntity, error)
	PatchSettings(context.Context, securitymodel.SettingsEntity, int64) (bool, error)
	CreateBatch(context.Context, []securitymodel.EventEntity) error
	Count(context.Context, securitymodel.EventFilter) (int64, error)
	List(context.Context, securitymodel.EventFilter, int, int) ([]securitymodel.EventEntity, error)
	DeleteExpired(context.Context, time.Time, int, int) error
	StatisticsTx(context.Context, *gorm.DB, securitymodel.StatisticsScope) (securitymodel.StatisticsRows, error)
}

type Service struct {
	risk            riskControl
	edgeReads       atomic.Uint64
	model           store
	db              *gorm.DB
	engine          *waf.Engine
	admins          securitycontract.AdminReader
	geo             *geoip.Reader
	configMu        sync.Mutex
	version         int64
	flushMu         sync.Mutex
	queue           chan securitymodel.EventEntity
	journal         *spool.Queue
	dropped         atomic.Uint64
	persistFailures atomic.Uint64
	cleanupFailures atomic.Uint64
	syncFailures    atomic.Uint64
	syncHealthy     atomic.Bool
	started         atomic.Bool
}

func NewService(db *gorm.DB, engine *waf.Engine, admins securitycontract.AdminReader, geo *geoip.Reader, mode risk.Mode, detector *risk.Detector) *Service {
	if mode == "" {
		mode = risk.Observe
	}
	shared := detector != nil && detector.Shared()
	if detector == nil {
		detector = risk.NewDetector()
	}
	return &Service{risk: riskControl{mode: mode, detector: detector, shared: shared}, model: securitymodel.New(db), db: db, engine: engine, admins: admins, geo: geo, queue: make(chan securitymodel.EventEntity, queueCapacity)}
}

// Initialize 在接收业务请求前装载并编译已持久化的观察策略。
func (s *Service) Initialize(ctx context.Context) error { return s.Refresh(ctx) }

func (s *Service) requireSuper(ctx context.Context, userID uint64) error {
	if userID == 0 || s.admins == nil {
		return securityenums.Err(securityenums.ErrSuperOnly)
	}
	ok, err := s.admins.IsSuperAdmin(ctx, userID)
	if err != nil {
		return err
	}
	if !ok {
		return securityenums.Err(securityenums.ErrSuperOnly)
	}
	return nil
}

func settingsConfig(row *securitymodel.SettingsEntity) waf.Config {
	return waf.Config{Enabled: row.Enabled, BodyLimit: row.BodyLimit, ParanoiaLevel: row.ParanoiaLevel}
}

// Refresh 在同一实例的配置锁内读取版本，避免迟到快照覆盖刚保存的新策略。
func (s *Service) Refresh(ctx context.Context) error {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	if s.engine == nil {
		return securityenums.Err(securityenums.ErrNotReady)
	}
	row, err := s.model.Settings(ctx)
	if err != nil {
		s.syncHealthy.Store(false)
		s.syncFailures.Add(1)
		return err
	}
	if row.Version <= s.version {
		s.syncHealthy.Store(true)
		return nil
	}
	prepared, err := waf.Prepare(settingsConfig(row))
	if err != nil {
		s.syncHealthy.Store(false)
		s.syncFailures.Add(1)
		return err
	}
	s.engine.Install(prepared)
	s.version = row.Version
	s.syncHealthy.Store(true)
	return nil
}

// SaveSettings 先编译候选策略，再以数据库版本比较交换成功为前提切换运行快照。
func (s *Service) SaveSettings(ctx context.Context, userID uint64, req *securitydto.SettingsReq) error {
	if err := s.requireSuper(ctx, userID); err != nil {
		return err
	}
	if s.engine == nil {
		return securityenums.Err(securityenums.ErrNotReady)
	}
	if req == nil || req.Version < 1 {
		return securityenums.Err(securityenums.ErrConfig)
	}
	cfg := waf.Config{Enabled: req.Enabled, BodyLimit: req.BodyLimit, ParanoiaLevel: req.ParanoiaLevel}
	prepared, err := waf.Prepare(cfg)
	if err != nil {
		return securityenums.Err(securityenums.ErrConfig)
	}
	s.configMu.Lock()
	defer s.configMu.Unlock()
	row, err := s.model.Settings(ctx)
	if err != nil {
		return err
	}
	if row.Version != req.Version {
		return securityenums.Err(securityenums.ErrConflict)
	}
	row.Version++
	row.Enabled = cfg.Enabled
	row.BodyLimit = cfg.BodyLimit
	row.ParanoiaLevel = cfg.ParanoiaLevel
	row.UpdateBy = userID
	row.UpdateTime = time.Now().UTC()
	ok, err := s.model.PatchSettings(ctx, *row, req.Version)
	if err != nil {
		return err
	}
	if !ok {
		return securityenums.Err(securityenums.ErrConflict)
	}
	s.engine.Install(prepared)
	s.version = row.Version
	s.syncHealthy.Store(true)
	return nil
}

// Record 只接脱敏事实，可选同步提交本机持久队列，不连接控制库。
func (s *Service) Record(result waf.Result) {
	if result.BodyInspection == waf.BodyInspectionDisabled {
		return
	}
	if len(result.Matches) == 0 && !result.Error && (result.BodyInspection == waf.BodyInspectionNone || result.BodyInspection == waf.BodyInspectionFull) {
		return
	}
	when := result.Time
	if when.IsZero() {
		when = time.Now().UTC()
	}
	matched := result.Matches
	if len(matched) > 64 {
		matched = matched[:64]
	}
	matches := append([]waf.Match{}, matched...)
	row := securitymodel.EventEntity{ID: uuid.NewString(), RequestID: bounded(result.RequestID, 128), Route: bounded(result.Route, 512), Method: bounded(result.Method, 16), ClientIP: bounded(result.ClientIP, 64), CountryCode: validCountryCode(result.CountryCode), BodyInspection: result.BodyInspection, Matches: matches, InspectionError: result.Error, CreateTime: when, UpdateTime: when}
	if s.journal != nil {
		if err := appendRecord(s.journal, row); err != nil {
			if lost := s.dropped.Add(1); lost == 1 || lost%1024 == 0 {
				logger.Scene("security").With("dropped", lost).Error(err, "观察事件未写入持久队列")
			}
		}
		return
	}
	select {
	case s.queue <- row:
	default:
		if lost := s.dropped.Add(1); lost == 1 || lost%1024 == 0 {
			logger.Scene("security").With("dropped", lost).Warn("观察事件队列已满，已丢弃记录")
		}
	}
}

func bounded(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")
}

func validCountryCode(code string) string {
	if len(code) == 2 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z' {
		return code
	}
	return ""
}

// Flush 冲刷一批观察记录；持久模式失败保留待确认记录，内存模式失败计数。
func (s *Service) Flush(ctx context.Context) error {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()
	if s.journal != nil {
		return s.flushSpool(ctx)
	}
	var joined error
	remaining := len(s.queue)
	for remaining > 0 {
		rows := make([]securitymodel.EventEntity, 0, batchSize)
		for len(rows) < batchSize && remaining > 0 {
			select {
			case row := <-s.queue:
				rows = append(rows, row)
				remaining--
			default:
				goto drained
			}
		}
	drained:
		if len(rows) == 0 {
			break
		}
		writeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := s.model.CreateBatch(writeCtx, rows)
		cancel()
		if err != nil {
			s.persistFailures.Add(uint64(len(rows)))
			joined = errors.Join(joined, err)
		}
		if ctx.Err() != nil {
			return errors.Join(joined, ctx.Err())
		}
	}
	// 原有观察队列优先，复核存储故障不会消耗它的写入预算。
	return errors.Join(joined, s.flushReviews(ctx))
}

// Cleanup 处理独立的观察记录保留策略，不影响当前冲刷批次的持久化结果。
func (s *Service) Cleanup(ctx context.Context) error {
	// 已写入的保留期在关闭新采集后仍生效。
	now := time.Now().UTC()
	err := s.model.DeleteExpired(ctx, now.Add(-eventRetention), eventMaximum, batchSize*2)
	err = errors.Join(err, s.cleanupReviews(ctx, now))
	if err != nil {
		s.cleanupFailures.Add(1)
		return err
	}
	return nil
}

// Start 沿共享生命周期分别调度冲刷、配置刷新与保留清理；停止等待在途任务和尾批。
func (s *Service) Start(parent context.Context) func() {
	if !s.started.CompareAndSwap(false, true) {
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	panicLog := func(value any) {
		logger.Scene("security").With("panic", value).Error(nil, "观察后台任务异常，下轮继续")
	}
	finishFlush := lifecycle.PeriodicTask{Interval: time.Second, Timeout: 3 * time.Second, OnPanic: panicLog, Round: func(ctx context.Context) {
		if err := s.Flush(ctx); err != nil {
			logger.Scene("security").Error(err, "观察事件写入失败")
		}
	}}.Start(ctx)
	finishRefresh := lifecycle.PeriodicTask{Interval: 15 * time.Second, Timeout: 5 * time.Second, OnPanic: panicLog, Round: func(ctx context.Context) {
		if err := s.Refresh(ctx); err != nil {
			logger.Scene("security").Error(err, "观察策略刷新失败")
		}
	}}.Start(ctx)
	finishCleanup := lifecycle.PeriodicTask{Interval: time.Minute, Timeout: 3 * time.Second, OnPanic: panicLog, Round: func(ctx context.Context) {
		if err := s.Cleanup(ctx); err != nil {
			logger.Scene("security").Error(err, "观察事件清理失败")
		}
	}}.Start(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		finishFlush()
		finishRefresh()
		finishCleanup()
		finalCtx, finalCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer finalCancel()
		if err := s.Flush(finalCtx); err != nil {
			logger.Scene("security").Error(err, "观察事件停止冲刷失败")
		}
		s.started.Store(false)
	}()
	var once sync.Once
	return func() { once.Do(func() { cancel(); <-done }) }
}

// State 包含策略与本实例运行事实，不触发观察事件列表或聚合查询。
type State struct {
	SpoolEnabled    bool
	EdgeReads       uint64
	Risk            RiskState
	Settings        securitymodel.SettingsEntity
	Runtime         waf.Status
	QueueSize       int
	Dropped         uint64
	PersistFailures uint64
	CleanupFailures uint64
	SyncFailures    uint64
	SyncHealthy     bool
	RuntimeVersion  int64
	GeoIP           geoip.Status
	// 统计页和事件页按需加载各自的数据，其他标签只取运行状态。
	Statistics *Statistics
	Events     *pagination.Result[securitymodel.EventEntity]
	Filter     securitydto.EventQuery
}

func (s *Service) State(ctx context.Context, userID uint64) (*State, error) {
	if err := s.requireSuper(ctx, userID); err != nil {
		return nil, err
	}
	return s.state(ctx)
}

func (s *Service) state(ctx context.Context) (*State, error) {
	if s.engine == nil {
		return nil, securityenums.Err(securityenums.ErrNotReady)
	}
	settings, err := s.model.Settings(ctx)
	if err != nil {
		return nil, err
	}
	s.configMu.Lock()
	runtime, version := s.engine.Snapshot(), s.version
	s.configMu.Unlock()
	var geoStatus geoip.Status
	if s.geo != nil {
		geoStatus = s.geo.Status()
	}
	queued := len(s.queue)
	if s.journal != nil {
		queued = s.journal.Len()
	}
	return &State{SpoolEnabled: s.journal != nil, EdgeReads: s.edgeReads.Load(), Risk: s.risk.snapshot(), Settings: *settings, Runtime: runtime, RuntimeVersion: version, QueueSize: queued, Dropped: s.dropped.Load(), PersistFailures: s.persistFailures.Load(), CleanupFailures: s.cleanupFailures.Load(), SyncFailures: s.syncFailures.Load(), SyncHealthy: s.syncHealthy.Load(), GeoIP: geoStatus}, nil
}

func (s *Service) Events(ctx context.Context, userID uint64, q *securitydto.EventQuery) (*State, error) {
	if err := s.requireSuper(ctx, userID); err != nil {
		return nil, err
	}
	if q == nil {
		q = &securitydto.EventQuery{}
	}
	filter := *q
	filter.RequestID = strings.TrimSpace(filter.RequestID)
	switch filter.Coverage {
	case "", waf.BodyInspectionNone, waf.BodyInspectionFull, waf.BodyInspectionMultipart, waf.BodyInspectionTooLarge, waf.BodyInspectionUnsupported, waf.BodyInspectionReadError, waf.BodyInspectionEngineError, waf.BodyInspectionMetadataLimit:
	default:
		return nil, securityenums.Err(securityenums.ErrConfig)
	}
	f := securitymodel.EventFilter{RequestID: filter.RequestID, RuleID: filter.RuleID, Coverage: filter.Coverage}
	state, err := s.state(ctx)
	if err != nil {
		return nil, err
	}
	total, err := s.model.Count(ctx, f)
	if err != nil {
		return nil, err
	}
	page, limit := pagination.ParsePageParams(filter.Page, filter.Limit)
	page, limit = pagination.NormalizePageParams(page, limit, 20, 100)
	paging := pagination.NewPage(total, page, limit)
	rows, err := s.model.List(ctx, f, pagination.PageOffset(paging.Page, paging.Limit), paging.Limit)
	if err != nil {
		return nil, err
	}
	state.Events = &pagination.Result[securitymodel.EventEntity]{Items: rows, PageFacts: paging}
	state.Filter = filter
	return state, nil
}

// RecordEdgeRead 只记录节省的本地检查次数，不产生请求事件。
func (s *Service) RecordEdgeRead() { s.edgeReads.Add(1) }
