package adminservice

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"go_wp/pkg/pagination"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminmodel "go_wp/internal/module/admin/model"
	"go_wp/pkg/datarule"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
)

func (s *Service) RuleDetail(ctx context.Context, req *admindto.RuleDetailReq) (res *admindto.RuleDetailResp, err error) {

	entity, err := s.drm.GetByID(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, adminenums.Err(adminenums.ErrRuleNotFound)
	}

	remark := stringOrEmpty(entity.Remark)

	config, err := decodeRuleConfig(entity.Config)
	if err != nil {
		return nil, err
	}

	return &admindto.RuleDetailResp{
		ID:         entity.ID,
		RuleName:   entity.RuleName,
		Domain:     entity.Domain,
		Config:     config,
		Status:     entity.Status,
		Remark:     remark,
		CreateBy:   entity.CreateBy,
		CreateTime: utils.NewJSONTimePtr(entity.CreateTime),
		UpdateBy:   entity.UpdateBy,
		UpdateTime: utils.NewJSONTimePtr(entity.UpdateTime),
	}, nil
}

func (s *Service) RuleCreate(ctx context.Context, req *admindto.RuleCreateReq) error {

	validated, err := validateRuleConfig(req.Domain, req.Config.ToRuleConfig())
	if err != nil {
		return err
	}
	config, err := encodeRuleConfig(validated)
	if err != nil {
		return err
	}

	entity := &adminmodel.SysRuleEntity{
		RuleName: req.RuleName,
		Domain:   req.Domain,
		Config:   config,
		Status:   req.Status,
	}

	if req.Remark != "" {
		entity.Remark = &req.Remark
	}

	if err := s.drm.Create(ctx, entity); err != nil {
		return err
	}

	s.reloadDataRuleSnapshotAfterWrite("规则新建")
	return nil
}

func (s *Service) RuleUpdate(ctx context.Context, req *admindto.RuleUpdateReq) error {

	entity, err := s.drm.GetByID(ctx, req.ID)
	if err != nil {
		return err
	}
	if entity == nil {
		return adminenums.Err(adminenums.ErrRuleNotFound)
	}

	validated, err := validateRuleConfig(req.Domain, req.Config.ToRuleConfig())
	if err != nil {
		return err
	}
	config, err := encodeRuleConfig(validated)
	if err != nil {
		return err
	}

	entity.RuleName = req.RuleName
	entity.Domain = req.Domain
	entity.Config = config
	entity.Status = req.Status

	if req.Remark != "" {
		entity.Remark = &req.Remark
	} else {
		entity.Remark = nil
	}

	if err := s.drm.Update(ctx, entity); err != nil {
		return err
	}

	s.reloadDataRuleSnapshotAfterWrite("规则更新")
	return nil
}

func validateRuleConfig(domain string, cfg datarule.RuleConfig) (datarule.RuleConfig, error) {
	declared, ok := datarule.GetDomain(domain)
	if !ok {
		return datarule.RuleConfig{}, adminenums.Err(adminenums.ErrInvalidDomain)
	}

	allowed := make(map[string]datarule.FieldDef, len(declared.WhiteList))
	for _, field := range declared.WhiteList {
		allowed[field.Field] = field
	}

	omitFields := make([]string, 0, len(cfg.OmitFields))
	for _, field := range cfg.OmitFields {
		if _, ok := allowed[field]; !ok {
			return datarule.RuleConfig{}, fmt.Errorf("%w: %s", adminenums.Err(adminenums.ErrRuleFieldNotAllowed), field)
		}
		omitFields = append(omitFields, field)
	}

	groups := make([]datarule.ConditionGroup, 0, len(cfg.ConditionGroups))
	for _, group := range cfg.ConditionGroups {

		logic := strings.TrimSpace(group.Logic)
		if logic != datarule.LogicAnd && logic != datarule.LogicOr {
			return datarule.RuleConfig{}, fmt.Errorf("%w: %s", adminenums.Err(adminenums.ErrRuleLogicNotAllowed), group.Logic)
		}

		conditions := make([]datarule.Condition, 0, len(group.Conditions))
		for _, condition := range group.Conditions {
			field, ok := allowed[condition.Field]
			if !ok {
				return datarule.RuleConfig{}, fmt.Errorf("%w: %s", adminenums.Err(adminenums.ErrRuleFieldNotAllowed), condition.Field)
			}

			op := strings.TrimSpace(condition.Op)
			if strings.ToUpper(op) != op || !containsOperator(field.Operators, op) {
				return datarule.RuleConfig{}, fmt.Errorf("%w: %s.%s", adminenums.Err(adminenums.ErrRuleOpNotAllowed), field.Field, condition.Op)
			}
			conditions = append(conditions, datarule.Condition{
				Field: field.Field,
				Op:    op,
				Value: condition.Value,
			})
		}
		groups = append(groups, datarule.ConditionGroup{Logic: logic, Conditions: conditions})
	}

	return datarule.RuleConfig{OmitFields: omitFields, ConditionGroups: groups}, nil
}

func containsOperator(operators []string, op string) bool {
	for _, item := range operators {
		if strings.EqualFold(strings.TrimSpace(item), op) {
			return true
		}
	}
	return false
}

func encodeRuleConfig(config datarule.RuleConfig) (string, error) {
	data, err := json.Marshal(config)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func decodeRuleConfig(config string) (admindto.RuleConfigDTO, error) {
	var result admindto.RuleConfigDTO
	if err := json.Unmarshal([]byte(config), &result); err != nil {
		return admindto.RuleConfigDTO{}, err
	}
	return result, nil
}

func (s *Service) RuleList(ctx context.Context, req *admindto.RuleListReq) (res *admindto.RuleListResp, err error) {
	page, limit := pagination.NormalizePageParams(req.Page, req.Limit, 10, 100)
	filter := adminmodel.RuleListFilter{
		Domain: req.Domain,
		Status: req.Status,
	}
	total, err := s.drm.CountList(ctx, filter)
	if err != nil {
		return nil, err
	}
	paging := pagination.NewPage(total, page, limit)
	var rows []adminmodel.SysRuleEntity
	if total > 0 {
		rows, err = s.drm.ListPage(ctx, filter, paging.Start-1, paging.Limit)
		if err != nil {
			return nil, err
		}
	}

	list := make([]admindto.RuleItem, 0, len(rows))
	for _, r := range rows {
		list = append(list, admindto.RuleItem{
			ID:         r.ID,
			RuleName:   r.RuleName,
			Domain:     r.Domain,
			Status:     r.Status,
			Remark:     stringOrEmpty(r.Remark),
			CreateTime: utils.NewJSONTimePtr(r.CreateTime),
			UpdateTime: utils.NewJSONTimePtr(r.UpdateTime),
		})
	}

	// 反查列：本页规则的分配数一次性批量取。
	if len(list) > 0 && s.dram != nil {
		ids := make([]uint64, 0, len(list))
		for i := range list {
			ids = append(ids, list[i].ID)
		}
		if counts, cerr := s.dram.CountByRuleIDs(ctx, ids); cerr == nil {
			for i := range list {
				list[i].Assigned = counts[list[i].ID]
			}
		}
	}
	return &admindto.RuleListResp{Pagination: paging, Total: total, List: list}, nil
}

func (s *Service) RuleSchemaList(ctx context.Context) (res []admindto.RuleDomainItem, err error) {

	domains := datarule.GetRegisteredDomains()
	res = make([]admindto.RuleDomainItem, 0, len(domains))
	for _, d := range domains {
		res = append(res, admindto.RuleDomainItem{
			Domain:      d.Domain,
			DomainLabel: d.DomainLabel,
			TableName:   d.TableName,
		})
	}
	return res, nil
}

func (s *Service) RuleSchemaDetail(ctx context.Context, req *admindto.RuleSchemaDetailReq) (res *admindto.RuleDomainDetail, err error) {

	domains := datarule.GetRegisteredDomains()
	for _, d := range domains {
		if d.Domain == req.Domain {

			fields := make([]admindto.RuleFieldDef, 0, len(d.WhiteList))
			for _, f := range d.WhiteList {
				fields = append(fields, admindto.RuleFieldDef{
					Field:     f.Field,
					Label:     f.Label,
					Operators: f.Operators,
				})
			}
			return &admindto.RuleDomainDetail{
				Domain:      d.Domain,
				DomainLabel: d.DomainLabel,
				TableName:   d.TableName,
				Fields:      fields,
			}, nil
		}
	}

	return nil, nil
}

func (s *Service) GetRules(ctx context.Context, user *datarule.UserContext, domain string) ([]datarule.RuleConfig, error) {
	if user == nil || user.UserID == 0 {
		return nil, nil
	}

	snap := s.currentDataRuleSnapshot()
	if snap == nil {
		loaded, err := s.ensureDataRuleSnapshot(ctx)
		if err != nil {
			return nil, fmt.Errorf("加载数据权限规则快照失败: %w", err)
		}
		snap = loaded
	}

	domainRules, ok := snap.domains[domain]
	if !ok || domainRules == nil {
		return nil, nil
	}

	roleIDs := make([]uint64, 0, len(user.Roles))
	for _, code := range user.Roles {
		if id, ok := snap.roleIDs[code]; ok {
			roleIDs = append(roleIDs, id)
		}
	}

	matchedRuleIDs := matchAssignmentRuleIDs(domainRules.assignments, user.UserID, roleIDs)
	if len(matchedRuleIDs) == 0 {
		return nil, nil
	}

	configByID := make(map[uint64]string, len(domainRules.rules))
	for _, rule := range domainRules.rules {
		configByID[rule.id] = rule.config
	}

	result := make([]datarule.RuleConfig, 0, len(matchedRuleIDs))
	for _, ruleID := range matchedRuleIDs {
		configStr, ok := configByID[ruleID]
		if !ok {
			continue
		}
		var config datarule.RuleConfig
		if err := json.Unmarshal([]byte(configStr), &config); err != nil {
			return nil, fmt.Errorf("解析数据规则 %d 配置失败: %w", ruleID, err)
		}
		result = append(result, config)
	}

	return result, nil
}

func (s *Service) RuleAssignmentList(ctx context.Context, req *admindto.RuleAssignmentListReq) (res *admindto.RuleAssignmentListResp, err error) {

	entities, err := s.dram.ListByRuleID(ctx, req.RuleID)
	if err != nil {
		return nil, err
	}

	list := make([]admindto.RuleAssignmentResp, 0, len(entities))
	for _, e := range entities {
		list = append(list, admindto.RuleAssignmentResp{
			ID:         e.ID,
			RuleID:     e.RuleID,
			TargetType: e.TargetType,
			TargetID:   e.TargetID,
			CreateTime: utils.NewJSONTimePtr(e.CreateTime),
		})
	}

	return &admindto.RuleAssignmentListResp{List: list}, nil
}

func (s *Service) RuleAssignmentSave(ctx context.Context, req *admindto.RuleAssignmentSaveReq) error {

	if rule, err := s.drm.GetByID(ctx, req.RuleID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return adminenums.Err(adminenums.ErrRuleNotFound)
		}
		return err
	} else if rule == nil {
		return adminenums.Err(adminenums.ErrRuleNotFound)
	}
	seen := make(map[[2]uint64]struct{}, len(req.Assignments))
	now := time.Now()
	entities := make([]adminmodel.SysRuleAssignmentEntity, 0, len(req.Assignments))
	for _, a := range req.Assignments {
		if a.TargetID == 0 {
			return adminenums.Err(adminenums.ErrInvalidAssignment)
		}

		switch a.TargetType {
		case adminmodel.AssignmentTargetTypeRole, adminmodel.AssignmentTargetTypeUser:
		default:
			return adminenums.Err(adminenums.ErrInvalidAssignment)
		}

		key := [2]uint64{uint64(a.TargetType), a.TargetID}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		entities = append(entities, adminmodel.SysRuleAssignmentEntity{
			RuleID:     req.RuleID,
			TargetType: a.TargetType,
			TargetID:   a.TargetID,
			CreateTime: &now,
		})
	}

	if err := s.drm.Transaction(ctx, func(tx *gorm.DB) error {
		locked, lerr := s.drm.LockByIDsTx(ctx, tx, []uint64{req.RuleID})
		if lerr != nil {
			return lerr
		}
		if len(locked) == 0 {
			return adminenums.Err(adminenums.ErrRuleNotFound)
		}
		return s.dram.ReplaceByRuleIDTx(ctx, tx, req.RuleID, entities)
	}); err != nil {
		return err
	}

	s.reloadDataRuleSnapshotAfterWrite("规则分配保存")
	return nil
}

const (
	DataRuleSnapshotRefreshInterval = 5 * time.Minute

	dataruleSnapshotLoadTimeout = 30 * time.Second
)

type dataruleRule struct {
	id     uint64
	config string
}

type dataruleAssignment struct {
	ruleID     uint64
	targetType int
	targetID   uint64
}

type dataruleDomain struct {
	rules       []dataruleRule
	assignments []dataruleAssignment
}

type dataruleSnapshot struct {
	domains map[string]*dataruleDomain

	roleIDs map[string]uint64

	loadedAt time.Time
}

type dataRuleSnapshotLoader func(ctx context.Context) (*dataruleSnapshot, error)

type dataruleSnapshotStore struct {
	current atomic.Pointer[dataruleSnapshot]
	mu      sync.Mutex
}

func (s *Service) currentDataRuleSnapshot() *dataruleSnapshot {
	if s == nil || s.ruleSnapshot == nil {
		return nil
	}
	return s.ruleSnapshot.current.Load()
}

func matchAssignmentRuleIDs(assignments []dataruleAssignment, userID uint64, roleIDs []uint64) []uint64 {
	if len(assignments) == 0 {
		return nil
	}
	seen := make(map[uint64]struct{}, len(assignments))
	result := make([]uint64, 0, len(assignments))
	for _, a := range assignments {
		if !assignmentMatches(a, userID, roleIDs) {
			continue
		}
		if _, ok := seen[a.ruleID]; ok {
			continue
		}
		seen[a.ruleID] = struct{}{}
		result = append(result, a.ruleID)
	}
	return result
}

func assignmentMatches(a dataruleAssignment, userID uint64, roleIDs []uint64) bool {
	switch a.targetType {
	case adminmodel.AssignmentTargetTypeUser:
		return a.targetID == userID
	case adminmodel.AssignmentTargetTypeRole:
		return len(roleIDs) > 0 && containsID(roleIDs, a.targetID)
	default:
		return false
	}
}

func containsID(ids []uint64, id uint64) bool {
	for _, item := range ids {
		if item == id {
			return true
		}
	}
	return false
}

func (s *Service) ensureDataRuleSnapshot(ctx context.Context) (*dataruleSnapshot, error) {
	if s == nil || s.ruleSnapshot == nil {
		return nil, errors.New("数据权限规则快照存储未初始化")
	}
	s.ruleSnapshot.mu.Lock()
	defer s.ruleSnapshot.mu.Unlock()

	if snap := s.ruleSnapshot.current.Load(); snap != nil {
		return snap, nil
	}

	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctxOrDefault(ctx)), dataruleSnapshotLoadTimeout)
	defer cancel()
	snap, err := s.buildAndStoreDataRuleSnapshot(loadCtx)
	if err != nil {
		logger.Scene("admin").
			With("err", err).
			Error(err, "数据权限快照首次加载失败：本次查询已拒绝（fail-closed），下次命中请求会重试")
		return nil, err
	}
	return snap, nil
}

func (s *Service) LoadDataRuleSnapshot(ctx context.Context) error {
	if s == nil || s.ruleSnapshot == nil {
		return nil
	}

	s.ruleSnapshot.mu.Lock()
	defer s.ruleSnapshot.mu.Unlock()

	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctxOrDefault(ctx)), dataruleSnapshotLoadTimeout)
	defer cancel()
	_, err := s.buildAndStoreDataRuleSnapshot(loadCtx)
	return err
}

func (s *Service) buildAndStoreDataRuleSnapshot(ctx context.Context) (*dataruleSnapshot, error) {
	start := time.Now()
	snap, err := s.loadDataRuleSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	s.ruleSnapshot.current.Store(snap)
	logger.Scene("admin").
		With("domains", len(snap.domains)).
		With("roles", len(snap.roleIDs)).
		With("cost_ms", time.Since(start).Milliseconds()).
		Info("数据权限快照加载完成")
	return snap, nil
}

// 返回的 stop 等待循环退出：调用方必须在关闭数据库之前调用它。
func (s *Service) StartDataRuleSnapshotAutoRefresh(ctx context.Context) func() {
	if s == nil || s.ruleSnapshot == nil {
		return func() {}
	}
	if utils.IsTestProcess() {
		return func() {}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(DataRuleSnapshotRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				logger.Scene("admin").Info("数据权限快照定时刷新已停止")
				return
			case <-ticker.C:
				if s.currentDataRuleSnapshot() == nil {
					continue
				}
				s.reloadDataRuleSnapshot(runCtx, "定时兜底刷新")
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func (s *Service) reloadDataRuleSnapshot(ctx context.Context, trigger string) {
	if err := s.LoadDataRuleSnapshot(ctx); err != nil {
		logger.Scene("admin").
			With("trigger", trigger).
			With("err", err).
			Error(err, "数据权限快照重建失败：沿用上一份快照（查询期继续按旧规则拦截，定时兜底会再试）")
	}
}

func (s *Service) reloadDataRuleSnapshotAfterWrite(trigger string) {
	if s == nil || s.ruleSnapshot == nil {
		return
	}
	s.reloadDataRuleSnapshot(context.Background(), trigger)
}

func ctxOrDefault(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func (s *Service) loadDataRuleSnapshot(ctx context.Context) (*dataruleSnapshot, error) {
	if s.ruleSnapshotLoader != nil {
		return s.ruleSnapshotLoader(ctx)
	}
	return s.loadDataRuleSnapshotFromDB(ctx)
}

func (s *Service) loadDataRuleSnapshotFromDB(ctx context.Context) (*dataruleSnapshot, error) {
	var (
		ruleRows []adminmodel.RuleSnapshotRow
		roleRows []adminmodel.RoleSnapshotRow
	)

	// 一致性快照的隔离级别是 service 的决定，不是 model 的：
	// 规则→分配→角色 id 要被同一时点读到。READ COMMITTED 下每句都看最新提交，
	// 会出现「规则指向的角色刚被删掉」这种半截视图；REPEATABLE READ 让两条查询共用同一个快照。
	err := s.drm.TransactionWithOptions(ctx, sql.TxOptions{Isolation: sql.LevelRepeatableRead}, func(tx *gorm.DB) error {
		var err error
		if ruleRows, err = s.drm.ListSnapshotRowsTx(ctx, tx); err != nil {
			return err
		}
		roleRows, err = s.rm.ListEnabledRolesTx(ctx, tx)
		return err
	})
	if err != nil {
		return nil, err
	}

	domains := make(map[string]*dataruleDomain)
	seenRules := make(map[string]map[uint64]struct{})
	for _, row := range ruleRows {
		domain, ok := domains[row.Domain]
		if !ok {
			domain = &dataruleDomain{}
			domains[row.Domain] = domain
			seenRules[row.Domain] = make(map[uint64]struct{})
		}

		if _, ok := seenRules[row.Domain][row.ID]; !ok {
			seenRules[row.Domain][row.ID] = struct{}{}
			domain.rules = append(domain.rules, dataruleRule{id: row.ID, config: row.Config})
		}
		if row.TargetType == nil || row.TargetID == nil {
			continue
		}
		domain.assignments = append(domain.assignments, dataruleAssignment{
			ruleID:     row.ID,
			targetType: *row.TargetType,
			targetID:   *row.TargetID,
		})
	}

	roleIDs := make(map[string]uint64, len(roleRows))
	for _, row := range roleRows {
		roleIDs[row.RoleCode] = row.ID
	}

	return &dataruleSnapshot{
		domains:  domains,
		roleIDs:  roleIDs,
		loadedAt: time.Now(),
	}, nil
}
