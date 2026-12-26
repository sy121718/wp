package fxservice

import (
	"context"
	"errors"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	fxcontract "go_wp/internal/module/fx/contract"
	fxenums "go_wp/internal/module/fx/enums"
	fxmodel "go_wp/internal/module/fx/model"
	projectcontract "go_wp/internal/module/project/contract"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/database"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
)

const (
	defaultLimit      = 100
	maxStaleAlertDays = 3650
	maxRateIntDigits  = 10
	maxRateFracDigits = 8
)

type Service struct {
	m           *fxmodel.Model
	project     projectcontract.ProjectResolver
	sysconfig   sysconfigcontract.ConfigReader
	dict        sysconfigcontract.DictReader
	providers   map[string]fxcontract.RateProvider
	defaultBase string

	pageProjects PageProjectLister
}

// Deps 是构造依赖：主币种读取依赖 sysconfig（基础层内部互相依赖是允许的）。
type Deps struct {
	DB        *gorm.DB
	Projects  projectcontract.ProjectResolver
	SysConfig sysconfigcontract.ConfigReader
	// Dict 提供币种候选（币对切换器只用它，不再自造一份币种清单）。
	Dict      sysconfigcontract.DictReader
	Providers []fxcontract.RateProvider
}

func NewService(d Deps) *Service {
	providers := make(map[string]fxcontract.RateProvider, len(d.Providers))
	for _, p := range d.Providers {
		if p != nil {
			providers[p.Name()] = p
		}
	}
	return &Service{
		m: fxmodel.NewModel(d.DB), project: d.Projects, sysconfig: d.SysConfig, dict: d.Dict,
		providers: providers, defaultBase: "CNY",
	}
}

var _ fxcontract.Service = (*Service)(nil)

func (s *Service) BaseCurrency(ctx context.Context, projectID string) (string, error) {
	if s.sysconfig != nil {
		if g, err := s.sysconfig.GetGroup(ctx, "trade"); err == nil && g != nil {
			if v, ok := g.Data["default_currency"].(string); ok {
				if code := strings.ToUpper(strings.TrimSpace(v)); code != "" {
					return code, nil
				}
			}
		}
	}
	return s.defaultBase, nil
}

func normalizeCode(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if code == "" || len(code) > 8 {
		return "", fxenums.Err(fxenums.ErrCodeInvalid)
	}
	for _, r := range code {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return "", fxenums.Err(fxenums.ErrCodeInvalid)
		}
	}
	return code, nil
}

// validateRate 严格校验汇率字符串匹配 numeric(18,8) 且 > 0（拒绝分数、科学计数法、负号、超精度和会舍入为 0 的极小值）。
func validateRate(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fxenums.Err(fxenums.ErrRateInvalid)
	}
	dotIdx := -1
	for i := 0; i < len(trimmed); i++ {
		ch := trimmed[i]
		if ch == '.' {
			if dotIdx >= 0 {
				return "", fxenums.Err(fxenums.ErrRateInvalid)
			}
			dotIdx = i
			continue
		}
		if ch < '0' || ch > '9' {
			return "", fxenums.Err(fxenums.ErrRateInvalid)
		}
	}
	intPart, fracPart := trimmed, ""
	if dotIdx >= 0 {
		intPart = trimmed[:dotIdx]
		fracPart = trimmed[dotIdx+1:]
		if intPart == "" || fracPart == "" {
			return "", fxenums.Err(fxenums.ErrRateInvalid)
		}
	}
	intPart = strings.TrimLeft(intPart, "0")
	if intPart == "" {
		intPart = "0"
	}
	fracPart = strings.TrimRight(fracPart, "0")
	if len(intPart) > maxRateIntDigits || len(fracPart) > maxRateFracDigits {
		return "", fxenums.Err(fxenums.ErrRateInvalid)
	}
	if intPart == "0" && fracPart == "" {
		return "", fxenums.Err(fxenums.ErrRateInvalid)
	}
	if fracPart == "" {
		return intPart, nil
	}
	return intPart + "." + fracPart, nil
}

func (s *Service) RateAt(ctx context.Context, req *fxcontract.RateAtReq) (*fxcontract.Rate, error) {
	if req == nil {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}
	base, err := normalizeCode(req.Base)
	if err != nil {
		return nil, err
	}
	quote, err := normalizeCode(req.Quote)
	if err != nil {
		return nil, err
	}
	at := time.Now().UTC()
	if rawAt := strings.TrimSpace(req.At); rawAt != "" {
		parsed, perr := time.Parse(time.RFC3339, rawAt)
		if perr != nil {
			return nil, fxenums.Err(fxenums.ErrCodeInvalid)
		}
		at = parsed.UTC()
	}
	row, gerr := s.m.LatestRateAt(ctx, base, quote, at)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			// 绝静默按 1 处理：缺失汇率必须让调用方知道。
			return nil, fxenums.Err(fxenums.ErrRateNotFound)
		}
		return nil, gerr
	}
	settings, err := s.settingsFor(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	stale := false
	// StaleAlertDays == 0 表示关闭过期告警；并按查询目标时刻 at 判定而非 time.Since，防止历史查价被误判过期。
	if settings != nil && settings.StaleAlertDays > 0 && settings.StaleAlertDays <= maxStaleAlertDays {
		if at.Sub(row.EffectiveAt) > time.Duration(settings.StaleAlertDays)*24*time.Hour {
			stale = true
		}
	}
	if stale && settings != nil && settings.BlockOnStale {
		return nil, fxenums.Err(fxenums.ErrRateStale)
	}
	return &fxcontract.Rate{
		RateID: row.ID, BaseCode: row.BaseCode, QuoteCode: row.QuoteCode,
		Rate: trimRate(row.Rate), EffectiveAt: row.EffectiveAt.Format(time.RFC3339),
		Source: row.Source, StaleWarning: stale,
	}, nil
}

func (s *Service) settingsFor(ctx context.Context, projectID string) (*fxcontract.Settings, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" || s.project == nil {
		return nil, nil
	}
	resolved, err := s.project.ResolveProjectID(ctx, pid)
	if err != nil {
		return nil, err
	}
	got, gerr := s.m.GetSettings(ctx, resolved)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return defaultSettings(resolved), nil
		}
		return nil, gerr
	}
	return toSettings(got), nil
}

func defaultSettings(projectID string) *fxcontract.Settings {
	return &fxcontract.Settings{
		ProjectID: projectID, AutoSyncEnabled: true, Provider: "ecb",
		DeviationThresholdPct: 20, StaleAlertDays: 3, BlockOnStale: false,
	}
}

func toSettings(e *fxmodel.SettingsEntity) *fxcontract.Settings {
	return &fxcontract.Settings{
		ProjectID: e.ProjectID, AutoSyncEnabled: e.AutoSyncEnabled, Provider: e.Provider,
		DeviationThresholdPct: e.DeviationThresholdPct, StaleAlertDays: e.StaleAlertDays,
		BlockOnStale: e.BlockOnStale,
	}
}

func (s *Service) ListRates(ctx context.Context, req *fxcontract.ListRatesReq) ([]*fxcontract.Rate, error) {
	if req == nil {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}
	base, err := normalizeCode(req.Base)
	if err != nil {
		return nil, err
	}
	quote, err := normalizeCode(req.Quote)
	if err != nil {
		return nil, err
	}
	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = defaultLimit
	}
	rows, lerr := s.m.ListRates(ctx, base, quote, limit)
	if lerr != nil {
		return nil, lerr
	}
	out := make([]*fxcontract.Rate, 0, len(rows))
	for _, r := range rows {
		out = append(out, &fxcontract.Rate{
			RateID: r.ID, BaseCode: r.BaseCode, QuoteCode: r.QuoteCode,
			Rate: trimRate(r.Rate), EffectiveAt: r.EffectiveAt.Format(time.RFC3339), Source: r.Source,
		})
	}
	return out, nil
}

func (s *Service) AddManualRate(ctx context.Context, req *fxcontract.AddManualRateReq) (*fxcontract.Rate, error) {
	if req == nil {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}
	base, err := normalizeCode(req.Base)
	if err != nil {
		return nil, err
	}
	quote, err := normalizeCode(req.Quote)
	if err != nil {
		return nil, err
	}
	rate, err := validateRate(req.Rate)
	if err != nil {
		return nil, err
	}
	effectiveAt := time.Now().UTC()
	if raw := strings.TrimSpace(req.EffectiveAt); raw != "" {
		if parsed, perr := time.Parse(time.RFC3339, raw); perr == nil {
			effectiveAt = parsed.UTC()
		} else {
			return nil, fxenums.Err(fxenums.ErrRateInvalid)
		}
	}
	row := &fxmodel.RateEntity{
		BaseCode: base, QuoteCode: quote, Rate: rate, EffectiveAt: effectiveAt,
		Source: fxenums.SourceManual, OperatorID: strings.TrimSpace(req.OperatorID),
		OperatorName: strings.TrimSpace(req.OperatorName), CreateTime: time.Now().UTC(),
	}
	if ierr := s.m.InsertRate(ctx, row); ierr != nil {
		return nil, ierr
	}
	return &fxcontract.Rate{
		RateID: row.ID, BaseCode: base, QuoteCode: quote, Rate: rate,
		EffectiveAt: effectiveAt.Format(time.RFC3339), Source: fxenums.SourceManual,
	}, nil
}

func (s *Service) GetSettings(ctx context.Context, projectID string) (*fxcontract.Settings, error) {
	got, err := s.settingsFor(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if got == nil {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}
	return got, nil
}

func (s *Service) SaveSettings(ctx context.Context, req *fxcontract.SaveSettingsReq) (*fxcontract.Settings, error) {
	if req == nil {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}
	pid := strings.TrimSpace(req.ProjectID)
	if pid == "" || s.project == nil {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}
	resolved, err := s.project.ResolveProjectID(ctx, pid)
	if err != nil {
		return nil, err
	}
	if req.DeviationThresholdPct <= 0 || req.DeviationThresholdPct > 100 {
		return nil, fxenums.Err(fxenums.ErrRateInvalid)
	}
	if req.StaleAlertDays < 0 || req.StaleAlertDays > maxStaleAlertDays {
		return nil, fxenums.Err(fxenums.ErrRateInvalid)
	}
	now := time.Now().UTC()
	provider := strings.TrimSpace(req.Provider)
	if provider == "" {
		provider = "ecb"
	}
	if _, ok := s.providers[provider]; !ok {
		return nil, fxenums.Err(fxenums.ErrCodeInvalid)
	}
	row := &fxmodel.SettingsEntity{
		ID: uuid.NewString(), ProjectID: resolved,
		AutoSyncEnabled: req.AutoSyncEnabled, Provider: provider,
		DeviationThresholdPct: req.DeviationThresholdPct, StaleAlertDays: req.StaleAlertDays,
		BlockOnStale: req.BlockOnStale, CreateTime: now, UpdateTime: now,
	}
	if uerr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		prevEntity, werr := s.m.UpsertSettingsWithPrevTx(ctx, tx, row)
		if werr != nil {
			return werr
		}
		var prev *fxcontract.Settings
		if prevEntity != nil {
			prev = toSettings(prevEntity)
		}
		return s.m.InsertSettingAuditTx(ctx, tx, settingAuditDiffs(resolved, prev, toSettings(row),
			strings.TrimSpace(req.OperatorID), strings.TrimSpace(req.OperatorName), now))
	}); uerr != nil {
		return nil, uerr
	}
	return toSettings(row), nil
}

func (s *Service) ListSyncLogs(ctx context.Context, req *fxcontract.ListSyncLogsReq) ([]*fxcontract.SyncLog, error) {
	limit := defaultLimit
	if req != nil && req.Limit > 0 && req.Limit <= 500 {
		limit = req.Limit
	}
	status := ""
	if req != nil {
		status = strings.TrimSpace(req.Status)
	}
	projectID := ""
	if req != nil {
		projectID = strings.TrimSpace(req.ProjectID)
	}
	rows, err := s.m.ListSyncLogs(ctx, projectID, status, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*fxcontract.SyncLog, 0, len(rows))
	for _, r := range rows {
		out = append(out, &fxcontract.SyncLog{
			CanResolve: canResolveSyncLog(r, projectID),
			ID:         r.ID, BaseCode: r.BaseCode, QuoteCode: r.QuoteCode,
			Rate: ptrStr(r.Rate), PreviousRate: ptrStr(r.PreviousRate), DeviationPct: ptrStr(r.DeviationPct),
			SyncDay: r.SyncDay.Format("2006-01-02"), Status: r.Status, Message: r.Message,
			RateID: ptrInt64(r.RateID), CreateTime: r.CreateTime.Format(time.RFC3339),
		})
	}
	return out, nil
}

// 列表已排除有结果行的待确认日志，写入时仍要复核是否已被处理。
func canResolveSyncLog(log *fxmodel.SyncLogEntity, projectID string) bool {
	owner := strings.TrimSpace(ptrStr(log.ProjectID))
	return log.Status == fxenums.SyncStatusPendingReview && (owner == "" || owner == projectID)
}

func (s *Service) ResolvePending(ctx context.Context, req *fxcontract.ResolvePendingReq) error {
	if req == nil || strings.TrimSpace(req.LogID) == "" {
		return fxenums.Err(fxenums.ErrCodeInvalid)
	}
	logID := strings.TrimSpace(req.LogID)
	if _, uerr := uuid.Parse(logID); uerr != nil {
		return fxenums.Err(fxenums.ErrCodeInvalid)
	}
	reqPID := strings.TrimSpace(req.ProjectID)
	pending, err := s.m.GetSyncLog(ctx, reqPID, logID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fxenums.Err(fxenums.ErrSyncFailed)
		}
		return err
	}
	if !canResolveSyncLog(pending, reqPID) {
		return fxenums.Err(fxenums.ErrSyncFailed)
	}
	// 已被处理过就不再处理（结果行的部分唯一索引是最后一道防线）。
	if done, derr := s.m.PendingResolved(ctx, reqPID, pending.ID); derr != nil {
		return derr
	} else if done {
		return fxenums.Err(fxenums.ErrSyncFailed)
	}
	now := time.Now().UTC()
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if reqPID != "" {
			if serr := rls.ScopeTx(tx, reqPID); serr != nil {
				return serr
			}
		}
		var rateID *int64
		status := fxenums.SyncStatusIgnored
		if req.Approve {
			rate, rerr := validateRate(ptrStr(pending.Rate))
			if rerr != nil {
				return rerr
			}
			row := &fxmodel.RateEntity{
				BaseCode: pending.BaseCode, QuoteCode: pending.QuoteCode, Rate: rate,
				EffectiveAt: now, Source: fxenums.SourceAuto, SyncDay: &pending.SyncDay,
				OperatorID:   strings.TrimSpace(req.OperatorID),
				OperatorName: strings.TrimSpace(req.OperatorName), CreateTime: now,
			}
			if ierr := s.m.InsertRateTx(ctx, tx, row); ierr != nil {
				if database.IsUniqueViolation(ierr) {
					return fxenums.Err(fxenums.ErrSyncFailed)
				}
				return ierr
			}
			id := row.ID
			rateID = &id
			status = fxenums.SyncStatusApproved
		}
		// 原行不可改（防改删触发器）：追加一条结果行，保持追加语义与完整审计链。
		result := &fxmodel.SyncLogEntity{
			ID: uuid.NewString(), ProjectID: pending.ProjectID,
			BaseCode: pending.BaseCode, QuoteCode: pending.QuoteCode,
			Rate: pending.Rate, PreviousRate: pending.PreviousRate, DeviationPct: pending.DeviationPct,
			Source: fxenums.SourceAuto, SyncDay: pending.SyncDay, Status: status,
			Message: "resolved from " + pending.ID, RateID: rateID,
			ReviewedBy: strings.TrimSpace(req.OperatorName), ReviewedAt: &now,
			ResolvedLogID: &pending.ID, CreateTime: now,
		}
		if ierr := s.m.InsertSyncLogTx(ctx, tx, result); ierr != nil {
			if database.IsUniqueViolation(ierr) {
				return fxenums.Err(fxenums.ErrSyncFailed)
			}
			return ierr
		}
		return nil
	})
}

// SyncOnce 执行一次同步（供后台任务与测试调用）。
// 规则：同日同源幂等；失败写 failed 日志；偏离超阈值写 pending_review 暂不入表。
func (s *Service) SyncOnce(ctx context.Context, projectID string, day time.Time) error {
	settings, err := s.settingsFor(ctx, projectID)
	if err != nil {
		return err
	}
	return s.syncOnceWithSettings(ctx, projectID, settings, day)
}

// syncOnceWithSettings 用已读出的设置执行同步，批量任务复用行数据避免逐工程重复查配置。
func (s *Service) syncOnceWithSettings(ctx context.Context, projectID string, settings *fxcontract.Settings, day time.Time) error {
	if settings == nil || !settings.AutoSyncEnabled {
		return nil
	}
	provider, ok := s.providers[settings.Provider]
	if !ok {
		return s.writeSyncFailure(ctx, projectID, "", "", day, "provider not registered: "+settings.Provider)
	}
	// 与页面/抽屉同一套解析：自动同步写下的币对必须就是页面上显示的那一对。
	base, quote := s.resolvePair(ctx, projectID, "", "")
	if base == "" {
		return s.writeSyncFailure(ctx, projectID, "", "", day, "base currency unresolved")
	}
	exists, eerr := s.m.RateExistsOnSyncDay(ctx, base, quote, fxenums.SourceAuto, day)
	if eerr != nil {
		return eerr
	}
	if exists {
		return nil // 同日幂等
	}
	hasPending, perr := s.m.HasPendingReviewOnSyncDay(ctx, base, quote, fxenums.SourceAuto, day)
	if perr != nil {
		return perr
	}
	if hasPending {
		return nil // 同日已有待确认记录，避免每小时重复拉取和重复待审批
	}
	rate, ferr := provider.Fetch(ctx, base, quote)
	if ferr != nil {
		if werr := s.writeSyncFailure(ctx, projectID, base, quote, day, ferr.Error()); werr != nil {
			return werr
		}
		// 日志已记，但仍向调用方回报失败事实（后台任务据此打错误日志）。
		return fxenums.Err(fxenums.ErrProviderFailed)
	}
	var verr error
	rate, verr = validateRate(rate)
	if verr != nil {
		if werr := s.writeSyncFailure(ctx, projectID, base, quote, day, "invalid rate"); werr != nil {
			return werr
		}
		return fxenums.Err(fxenums.ErrProviderFailed)
	}
	now := time.Now().UTC()
	prev, prevErr := s.m.PreviousRate(ctx, base, quote)
	dayOnly := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if prevErr == nil && prev != nil {
			if dev, ok := deviationPct(prev.Rate, rate); ok && dev > float64(settings.DeviationThresholdPct) {
				// 事务内再次去重，避免并发同步产生同日重复 pending_review。
				dup, derr := s.m.HasPendingReviewOnSyncDayTx(ctx, tx, base, quote, fxenums.SourceAuto, dayOnly)
				if derr != nil {
					return derr
				}
				if dup {
					return nil
				}
				// 偏离超阈值：暂不入表，转待人工确认。
				e := &fxmodel.SyncLogEntity{
					ID: uuid.NewString(), BaseCode: base, QuoteCode: quote,
					Rate: &rate, PreviousRate: &prev.Rate, DeviationPct: ptrFloat(dev),
					Source: fxenums.SourceAuto, SyncDay: dayOnly, Status: fxenums.SyncStatusPendingReview,
					Message: "deviation exceeds threshold", CreateTime: now,
				}
				return s.m.InsertSyncLogTx(ctx, tx, e)
			}
		}
		row := &fxmodel.RateEntity{
			BaseCode: base, QuoteCode: quote, Rate: rate, EffectiveAt: now,
			Source: fxenums.SourceAuto, SyncDay: &dayOnly, CreateTime: now,
		}
		if ierr := s.m.InsertRateTx(ctx, tx, row); ierr != nil {
			if database.IsUniqueViolation(ierr) {
				return nil
			}
			return ierr
		}
		id := row.ID
		e := &fxmodel.SyncLogEntity{
			ID: uuid.NewString(), BaseCode: base, QuoteCode: quote, Rate: &rate,
			Source: fxenums.SourceAuto, SyncDay: dayOnly, Status: fxenums.SyncStatusOK,
			RateID: &id, CreateTime: now,
		}
		if prev != nil {
			e.PreviousRate = &prev.Rate
		}
		return s.m.InsertSyncLogTx(ctx, tx, e)
	})
}

func (s *Service) writeSyncFailure(ctx context.Context, projectID, base, quote string, day time.Time, msg string) error {
	logger.Scene("fx").With("base", base).With("quote", quote).Warn("汇率同步失败：" + msg)
	dayOnly := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.m.InsertSyncLogTx(ctx, tx, &fxmodel.SyncLogEntity{
			ID: uuid.NewString(), BaseCode: orDash(base), QuoteCode: orDash(quote),
			Source: fxenums.SourceAuto, SyncDay: dayOnly, Status: fxenums.SyncStatusFailed,
			Message: msg, CreateTime: time.Now().UTC(),
		})
	})
}

func orDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "XXX"
	}
	return v
}

func deviationPct(prev, cur string) (float64, bool) {
	p, ok1 := new(big.Rat).SetString(strings.TrimSpace(prev))
	c, ok2 := new(big.Rat).SetString(strings.TrimSpace(cur))
	if !ok1 || !ok2 || p.Sign() <= 0 {
		return 0, false
	}
	diff := new(big.Rat).Sub(c, p)
	diff.Abs(diff)
	ratio := new(big.Rat).Quo(diff, p)
	f, _ := ratio.Float64()
	return f * 100, true
}

// trimRate 去掉 numeric 读回时补齐的尾随零。
func trimRate(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, ".") {
		return s
	}
	s = strings.TrimRight(s, "0")
	return strings.TrimRight(s, ".")
}

func ptrStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func ptrInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func ptrFloat(f float64) *string {
	s := strconv.FormatFloat(f, 'f', 2, 64)
	return &s
}

// SyncAllProjects 对所有工程的 settings 各跑一轮当日同步（后台任务入口）。
// fx_settings 开启了 FORCE RLS，必须按工程列表逐个切 rls.InProjectScope 读取配置。
func (s *Service) SyncAllProjects(ctx context.Context, day time.Time) error {
	var rows []*fxmodel.SettingsEntity
	if lister, ok := s.project.(projectcontract.ProjectIDs); ok {
		pids, err := lister.ListProjectIDs(ctx)
		if err != nil {
			return err
		}
		for _, pid := range pids {
			st, gerr := s.m.GetSettings(ctx, pid)
			if gerr != nil {
				if errors.Is(gerr, gorm.ErrRecordNotFound) {
					continue
				}
				return gerr
			}
			rows = append(rows, st)
		}
	} else {
		var err error
		rows, err = s.m.ListAllSettings(ctx)
		if err != nil {
			return err
		}
	}
	// 没有任何工程配置自动同步时直接结束（fx_settings 开启 FORCE RLS，空 projectID 无法写入）。
	if len(rows) == 0 {
		return nil
	}
	var firstErr error
	for _, r := range rows {
		if !r.AutoSyncEnabled {
			continue
		}
		if serr := s.syncOnceWithSettings(ctx, r.ProjectID, toSettings(r), day); serr != nil && firstErr == nil {
			firstErr = serr
		}
	}
	return firstErr
}

// settingAuditDiffs 比较新旧设置，只为真正变化的项各写一条审计。
func settingAuditDiffs(projectID string, before, after *fxcontract.Settings,
	operatorID, operatorName string, at time.Time) []*fxmodel.SettingAuditEntity {
	if after == nil {
		return nil
	}
	pid := projectID
	pair := func(key, oldV, newV string) *fxmodel.SettingAuditEntity {
		if oldV == newV {
			return nil
		}
		return &fxmodel.SettingAuditEntity{
			ID: uuid.NewString(), ProjectID: &pid, Module: "fx", SettingKey: key,
			OldValue: oldV, NewValue: newV,
			OperatorID: operatorID, OperatorName: operatorName, CreateTime: at,
		}
	}
	var out []*fxmodel.SettingAuditEntity
	add := func(e *fxmodel.SettingAuditEntity) {
		if e != nil {
			out = append(out, e)
		}
	}
	oldAuto, oldProv, oldDev, oldStale, oldBlock := "", "", "", "", ""
	if before != nil {
		oldAuto = strconv.FormatBool(before.AutoSyncEnabled)
		oldProv = before.Provider
		oldDev = strconv.Itoa(before.DeviationThresholdPct)
		oldStale = strconv.Itoa(before.StaleAlertDays)
		oldBlock = strconv.FormatBool(before.BlockOnStale)
	}
	add(pair("auto_sync_enabled", oldAuto, strconv.FormatBool(after.AutoSyncEnabled)))
	add(pair("provider", oldProv, after.Provider))
	add(pair("deviation_threshold_pct", oldDev, strconv.Itoa(after.DeviationThresholdPct)))
	add(pair("stale_alert_days", oldStale, strconv.Itoa(after.StaleAlertDays)))
	add(pair("block_on_stale", oldBlock, strconv.FormatBool(after.BlockOnStale)))
	return out
}

// ListSettingAudits 取本模块的设置变更记录（设置页「最近改动」用）。
func (s *Service) ListSettingAudits(ctx context.Context, projectID, key string, limit int) ([]*fxcontract.SettingAudit, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.m.ListSettingAudits(ctx, strings.TrimSpace(projectID), "fx", key, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*fxcontract.SettingAudit, 0, len(rows))
	for _, r := range rows {
		out = append(out, &fxcontract.SettingAudit{
			SettingKey: r.SettingKey, OldValue: r.OldValue, NewValue: r.NewValue,
			OperatorName: r.OperatorName, CreateTime: r.CreateTime.Format(time.RFC3339),
		})
	}
	return out, nil
}
