package aiservice

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
)

const defaultPendingActionTTL = 15 * time.Minute

const actingAsRevokeTimeout = 5 * time.Second

// ActingAsIssuer 签发并在同步调用完成后即时吊销会话级短期代调 Open API 令牌。
type ActingAsIssuer interface {
	IssueActingAs(ctx context.Context, userID int64, projectID string, sessionID int64) (string, *TokenIdentity, error)
	Revoke(ctx context.Context, id int64, ownerID int64) error
}

// revokeActingAs 用独立短超时上下文即时吊销已用毕的 acting_as 通配令牌（BUG-379/483）。
func revokeActingAs(ctx context.Context, tokens ActingAsIssuer, ident *TokenIdentity, userID int64) {
	if tokens == nil || ident == nil || ident.TokenID <= 0 {
		return
	}
	base := ctx
	if base == nil {
		base = context.Background()
	}
	rctx, cancel := context.WithTimeout(context.WithoutCancel(base), actingAsRevokeTimeout)
	defer cancel()
	if err := tokens.Revoke(rctx, ident.TokenID, userID); err != nil {
		logger.SceneCtx("ai", base).With("token_id", ident.TokenID).Error(err, "即时吊销 acting_as 代调令牌失败")
	}
}

// PendingCreateInput 描述一次待人工确认写动作的持久化入参。
type PendingCreateInput struct {
	SessionID             int64
	TaskID                string
	StepUID               string
	UserID                int64
	ProjectID             string
	SiteID                string
	CandidateVersion      int
	ExpectedTargetVersion int64
	TargetObjectsJSON     []byte
	Method                string
	Path                  string
	QueryJSON             []byte
	BodyJSON              []byte
	DryRunSummary         []byte
	TTL                   time.Duration
}

// PendingActionService 管理 AI 预演写动作的入库、确认执行与取消。
type PendingActionService struct {
	model       *aimodel.PendingActionModel
	tasks       *aimodel.TaskModel
	tokens      ActingAsIssuer
	adminStates admincontract.AdminStatusReader

	mu     sync.RWMutex
	router http.Handler
}

func NewPendingActionService(db *gorm.DB, tokens ActingAsIssuer) *PendingActionService {
	var m *aimodel.PendingActionModel
	if db != nil {
		m = aimodel.NewPendingActionModel(db)
	}
	return &PendingActionService{tasks: aimodel.NewTaskModel(db), model: m, tokens: tokens}
}

// SetAdminStatusReader 注入账号状态读口，确保撤权/禁用账号无法确认执行（R05）。
func (s *PendingActionService) SetAdminStatusReader(reader admincontract.AdminStatusReader) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.adminStates = reader
	s.mu.Unlock()
}

func (s *PendingActionService) SetRouter(h http.Handler) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.router = h
	s.mu.Unlock()
}

func (s *PendingActionService) getRouter() http.Handler {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	h := s.router
	s.mu.RUnlock()
	return h
}

func (s *PendingActionService) CreatePending(ctx context.Context, in PendingCreateInput) (*aimodel.AIPendingActionEntity, error) {
	if s == nil || s.model == nil {
		return nil, facing.WithStatus(errors.New("pending action store unavailable"), http.StatusServiceUnavailable)
	}
	if in.UserID <= 0 || strings.TrimSpace(in.Method) == "" || !strings.HasPrefix(in.Path, "/api/v1/") {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	ttl := in.TTL
	if ttl <= 0 {
		ttl = defaultPendingActionTTL
	}
	expires := time.Now().UTC().Add(ttl)
	qStr := normalizeJSONObjectText(in.QueryJSON)
	bStr := normalizeJSONObjectText(in.BodyJSON)
	var summaryPtr *string
	if len(in.DryRunSummary) > 0 {
		trimmed := strings.TrimSpace(string(in.DryRunSummary))
		if trimmed != "" {
			summaryPtr = &trimmed
		}
	}
	var taskIDPtr *string
	if tid := strings.TrimSpace(in.TaskID); tid != "" {
		taskIDPtr = &tid
	}
	targetObjs := normalizeJSONArrayText(in.TargetObjectsJSON)
	row := &aimodel.AIPendingActionEntity{
		ActionUID:             uuid.NewString(),
		SessionID:             in.SessionID,
		TaskID:                taskIDPtr,
		StepUID:               strings.TrimSpace(in.StepUID),
		UserID:                in.UserID,
		ProjectID:             strings.TrimSpace(in.ProjectID),
		SiteID:                strings.TrimSpace(in.SiteID),
		CandidateVersion:      in.CandidateVersion,
		ExpectedTargetVersion: in.ExpectedTargetVersion,
		TargetObjectsJSON:     targetObjs,
		Method:                strings.ToUpper(strings.TrimSpace(in.Method)),
		Path:                  strings.TrimSpace(in.Path),
		QueryJSON:             qStr,
		BodyJSON:              bStr,
		DryRunSummary:         summaryPtr,
		IdempotencyKey:        "ai-" + uuid.NewString(),
		Status:                "pending",
		ExpiresAt:             &expires,
	}
	if err := s.tasks.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		turn, linked := ctx.Value(turnKey{}).(taskTurn)
		if linked {
			row.TaskID = &turn.ID
			row.StepUID = turn.Run
			row.CandidateVersion = turn.Candidate
		}
		auto := row.TaskID == nil && row.SessionID > 0
		if auto {
			t, e := s.tasks.LatestBySessionTx(tx, row.UserID, row.SessionID)
			if e == nil {
				row.TaskID = &t.ID
			} else if !errors.Is(e, gorm.ErrRecordNotFound) {
				return e
			}
		}
		if row.TaskID != nil {
			if e := s.checkPendingTask(tx, row, turn, auto); e != nil {
				return e
			}
		}
		return s.model.CreateTx(tx, row)
	}); err != nil {
		return nil, err
	}
	return row, nil
}

// 与改稿共用同一个行锁，版本核对和确认抢占在同一事务内执行。
func (s *PendingActionService) checkPendingTask(tx *gorm.DB, row *aimodel.AIPendingActionEntity, turn taskTurn, infer bool) error {
	t, e := s.tasks.GetForUpdateTx(tx, *row.TaskID)
	if e != nil {
		return e
	}
	if t.OwnerID != row.UserID || (t.SessionID > 0 && row.SessionID > 0 && row.SessionID != t.SessionID) || (t.ProjectID != "" && row.ProjectID != "" && row.ProjectID != t.ProjectID) || (t.SiteID != "" && row.SiteID != "" && row.SiteID != t.SiteID) {
		return facing.WithStatus(facing.New(enums.ErrPermissionDenied), 403)
	}
	if row.ProjectID == "" {
		row.ProjectID = t.ProjectID
	}
	if row.SiteID == "" {
		row.SiteID = t.SiteID
	}
	conflict := facing.WithStatus(facing.New(enums.ErrInvalidParams), 409)
	if turn.Run != "" && turn.Run != t.ActiveRunID {
		return conflict
	}
	switch t.Status {
	case TaskStatusCancelled, TaskStatusPaused, TaskStatusFailed, TaskStatusTimedOut, TaskStatusReconciling:
		return conflict
	}
	version := 0
	c, e := s.tasks.GetLatestCandidateTx(tx, t.ID)
	if e == nil {
		version = c.CandidateVersion
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return e
	}
	if infer {
		row.CandidateVersion = version
	}
	if row.CandidateVersion != version {
		return conflict
	}
	return nil
}

// Confirm 校验归属与状态并原子抢占后，经进程内路由以本人身份 + Idempotency-Key 执行原写请求。
func (s *PendingActionService) Confirm(ctx context.Context, userID int64, actionUID string) (*aidto.PendingActionConfirmResp, error) {
	if s == nil || s.model == nil {
		return nil, facing.WithStatus(errors.New("pending action store unavailable"), http.StatusServiceUnavailable)
	}
	actionUID = strings.TrimSpace(actionUID)
	if actionUID == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	row, err := s.model.GetByUID(ctx, actionUID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, facing.WithStatus(facing.New(enums.ErrNotFound), http.StatusNotFound)
	}
	if err != nil {
		return nil, err
	}
	if row.UserID != userID {
		return nil, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}
	// R05：确认执行前复核账号实时启用状态，已被禁用或撤权则零写入拒绝。
	s.mu.RLock()
	stateReader := s.adminStates
	s.mu.RUnlock()
	if stateReader != nil && userID > 0 {
		active, serr := stateReader.AdminActive(ctx, uint64(userID))
		if serr != nil || !active {
			return nil, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
	}
	now := time.Now().UTC()
	if row.ExpiresAt != nil && !row.ExpiresAt.After(now) {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusGone)
	}
	if row.Status != "pending" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusConflict)
	}
	router := s.getRouter()
	if router == nil || s.tokens == nil {
		return nil, facing.WithStatus(errors.New("openapi runtime not linked"), http.StatusServiceUnavailable)
	}
	var claimed int64
	err = s.tasks.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if row.TaskID != nil {
			if e := s.checkPendingTask(tx, row, taskTurn{}, false); e != nil {
				return e
			}
		}
		var e error
		claimed, e = s.model.ClaimExecutingTx(tx, actionUID, userID, time.Now().UTC())
		return e
	})
	if err != nil {
		return nil, err
	}
	if claimed == 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusConflict)
	}

	finalStatus, statusCode, rawResp, execErr := s.executeConfirmedHTTP(ctx, router, userID, row)
	if execErr != nil {
		finalStatus = "failed"
		rawResp = *jsonErrorString(execErr.Error())
	}
	finCtx, finCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer finCancel()
	if merr := s.model.MarkFinished(finCtx, actionUID, finalStatus, &rawResp, time.Now().UTC()); merr != nil {
		logger.SceneCtx("ai", ctx).With("action_uid", actionUID).Error(merr, "记录 AI 待确认动作结果失败")
		return nil, merr
	} else if err := s.settleRun(finCtx, row); err != nil {
		return nil, err
	}
	if execErr != nil {
		return nil, execErr
	}
	return &aidto.PendingActionConfirmResp{
		ActionID:   actionUID,
		Status:     finalStatus,
		StatusCode: statusCode,
		Result:     json.RawMessage(rawResp),
	}, nil
}

func (s *PendingActionService) executeConfirmedHTTP(ctx context.Context, router http.Handler, userID int64, row *aimodel.AIPendingActionEntity) (string, int, string, error) {
	projScope := extractProjectScopeFromAction(row)
	tokenPlain, ident, err := s.tokens.IssueActingAs(ctx, userID, projScope, row.SessionID)
	if err != nil {
		return "failed", 0, "", err
	}
	defer revokeActingAs(ctx, s.tokens, ident, userID)
	targetURL := buildTargetURLWithoutDryRun(row.Path, row.QueryJSON)
	bodyBytes := []byte(strings.TrimSpace(row.BodyJSON))
	if len(bodyBytes) == 0 {
		bodyBytes = []byte("{}")
	}
	httpReq, err := http.NewRequestWithContext(ctx, row.Method, targetURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return "failed", 0, "", err
	}
	httpReq.Header.Set("Authorization", "Bearer "+tokenPlain)
	httpReq.Header.Set("Idempotency-Key", row.IdempotencyKey)
	httpReq.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httpReq)

	rawResp := normalizeJSONObjectText(rec.Body.Bytes())
	finalStatus := "executed"
	if rec.Code < 200 || rec.Code >= 300 {
		finalStatus = "failed"
	}
	return finalStatus, rec.Code, rawResp, nil
}

// Cancel 校验归属并取消一条尚处于 pending 的待确认动作。
func (s *PendingActionService) Cancel(ctx context.Context, userID int64, actionUID string) (*aidto.PendingActionConfirmResp, error) {
	if s == nil || s.model == nil {
		return nil, facing.WithStatus(errors.New("pending action store unavailable"), http.StatusServiceUnavailable)
	}
	actionUID = strings.TrimSpace(actionUID)
	if actionUID == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	row, err := s.model.GetByUID(ctx, actionUID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, facing.WithStatus(facing.New(enums.ErrNotFound), http.StatusNotFound)
	}
	if err != nil {
		return nil, err
	}
	if row.UserID != userID {
		return nil, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
	}
	// R05：确认执行前复核账号实时启用状态，已被禁用或撤权则零写入拒绝。
	s.mu.RLock()
	stateReader := s.adminStates
	s.mu.RUnlock()
	if stateReader != nil && userID > 0 {
		active, serr := stateReader.AdminActive(ctx, uint64(userID))
		if serr != nil || !active {
			return nil, facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
	}
	if row.Status != "pending" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusConflict)
	}
	affected, err := s.model.CancelPending(ctx, actionUID, userID, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusConflict)
	}
	if err := s.settleRun(ctx, row); err != nil {
		return nil, err
	}
	return &aidto.PendingActionConfirmResp{ActionID: actionUID, Status: "cancelled"}, nil
}

func normalizeJSONObjectText(raw []byte) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		return "{}"
	}
	return trimmed
}

func jsonErrorString(code string) *string {
	b, _ := json.Marshal(map[string]string{"error": code})
	s := string(b)
	return &s
}

func extractProjectScopeFromAction(row *aimodel.AIPendingActionEntity) string {
	if row == nil {
		return ""
	}
	for _, raw := range []string{row.QueryJSON, row.BodyJSON} {
		var m map[string]any
		if json.Unmarshal([]byte(raw), &m) == nil {
			if p, ok := m["projectId"].(string); ok && strings.TrimSpace(p) != "" {
				return strings.TrimSpace(p)
			}
		}
	}
	return ""
}

func buildTargetURLWithoutDryRun(path, queryJSON string) string {
	vals := url.Values{}
	if strings.TrimSpace(queryJSON) != "" {
		var qm map[string]any
		if json.Unmarshal([]byte(queryJSON), &qm) == nil {
			for k, v := range qm {
				if strings.EqualFold(k, "dryRun") {
					continue
				}
				vals.Set(k, stringifyScalar(v))
			}
		}
	}
	if enc := vals.Encode(); enc != "" {
		return path + "?" + enc
	}
	return path
}

func runDecisionTx(tx *gorm.DB, actions *aimodel.PendingActionModel, t *aimodel.AITaskEntity) (string, error) {
	states, err := actions.RunActionStatusesTx(tx, t.ID, t.ActiveRunID)
	if err != nil || len(states) == 0 {
		return TaskStatusWaitingConfirm, err
	}
	result := TaskStatusCompleted
	for _, state := range states {
		switch state {
		case "pending", "executing":
			return TaskStatusWaitingConfirm, nil
		case "executed":
		default:
			result = TaskStatusPartialCompleted
		}
	}
	return result, nil
}

// settleRun 由最后一个决定收口，旧轮次不能终结新任务。
func (s *PendingActionService) settleRun(ctx context.Context, row *aimodel.AIPendingActionEntity) error {
	if row.TaskID == nil || row.StepUID == "" {
		return nil
	}
	return s.tasks.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		t, e := s.tasks.GetForUpdateTx(tx, *row.TaskID)
		if e != nil {
			return e
		}
		if t.ActiveRunID != row.StepUID || t.Status != TaskStatusWaitingConfirm {
			return nil
		}
		status, e := runDecisionTx(tx, s.model, t)
		if e != nil || status == t.Status {
			return e
		}
		if e = s.tasks.UpdateTaskStatusTx(tx, t.ID, status); e != nil {
			return e
		}
		_, e = s.tasks.AppendEventTx(tx, t.ID, "turn_"+status, "", t.PlanVersion, "{}", "")
		return e
	})
}
