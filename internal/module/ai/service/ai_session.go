package aiservice

import (
	"context"
	admincontract "go_wp/internal/module/admin/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/cache"
	"go_wp/pkg/database"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"strings"
)

var (
	ErrSessionNotFound = aienums.Err(aienums.ErrSessionNotFound)

	ErrSessionKeyMissing = aienums.Err(aienums.ErrSessionKeyMissing)

	ErrSessionArchived = aienums.Err(aienums.ErrSessionArchived)

	ErrSessionConflict = aienums.Err(aienums.ErrSessionConflict)

	ErrSessionProviderMismatch = aienums.Err(aienums.ErrSessionProviderMismatch)

	ErrEventKindInvalid = aienums.Err(aienums.ErrEventKindInvalid)

	ErrEventContentEmpty = aienums.Err(aienums.ErrEventContentEmpty)

	ErrFoldRangeInvalid = aienums.Err(aienums.ErrFoldRangeInvalid)

	ErrFoldSummaryEmpty = aienums.Err(aienums.ErrFoldSummaryEmpty)
)

const (
	DefaultKeepRecent = 12

	NudgeGrowthTokens = 50000

	MinFoldSegmentTokens = 12000

	summaryRatioPct = 10

	minSummaryTokens = 200
)

type SessionService struct {
	prefixes *cache.LocalCache[prefixKey, wirePrefix]
	model    *aimodel.SessionModel

	chat ChatPort

	callLog CallLogReader

	tools ToolProvider

	toolCalls *ToolCallRecorder

	// toolLog 是审计页的只读端口；与写入器共用同一个 ToolCallLogModel 实例。
	toolLog ToolCallLogReader

	// admins 是基础层管理员只读窄契约，用于批量解析会话创建人姓名。
	admins admincontract.AdminBasicReader
}

// SessionLinkDeps 汇总会话服务的可选跨模块只读依赖（由模块装配入口一次性接线）。
type SessionLinkDeps struct {
	Admins admincontract.AdminBasicReader
}

// Link 注入会话服务所需的跨模块只读依赖。
func (s *SessionService) Link(d SessionLinkDeps) {
	if s == nil {
		return
	}
	if d.Admins != nil {
		s.admins = d.Admins
	}
}

// NewSessionService 构造会话服务：对话端口、工具提供者、两类流水端口都是构造型依赖。
//
// 站内 Runner（tools）与对话端口（chat）由启动层装好后传入；流水端口可为 nil，
// 此时对应的列表 / 审计字段为空，业务写入不受影响。
func NewSessionService(db *gorm.DB, chat ChatPort, tools ToolProvider,
	callLog CallLogReader, toolCalls ToolCallLogWriter, toolLog ToolCallLogReader) *SessionService {
	s := &SessionService{
		prefixes: newPrefixes(),
		model:    aimodel.NewSessionModel(db),
		chat:     chat,
		tools:    tools,
		callLog:  callLog,
		toolLog:  toolLog,
	}
	if toolCalls != nil {
		s.toolCalls = NewToolCallRecorder(toolCalls)
	}
	return s
}

func (s *SessionService) EnsureSession(ctx context.Context, key, providerKey, modelID, title string, userID int64) (*aimodel.AISessionEntity, error) {
	return s.ensureSession(ctx, key, providerKey, modelID, title, userID, false)
}

func (s *SessionService) ensureSession(ctx context.Context, key, providerKey, modelID, title string, userID int64, allowModelSwitch bool) (*aimodel.AISessionEntity, error) {
	key = strings.TrimSpace(key)
	if !operationSessionWritable(ctx, key) {
		return nil, ErrSessionNotFound
	}
	if key == "" {
		return nil, ErrSessionKeyMissing
	}
	pk := strings.TrimSpace(providerKey)
	mid := strings.TrimSpace(modelID)
	resolveExisting := func(cur *aimodel.AISessionEntity) (*aimodel.AISessionEntity, error) {
		if cur.CreateBy != userID {
			return nil, ErrSessionNotFound
		}
		if allowModelSwitch {
			if (pk != "" && pk != cur.ProviderKey) || (mid != "" && mid != cur.ModelID) {
				nextPK, nextMID := cur.ProviderKey, cur.ModelID
				if pk != "" {
					nextPK = pk
				}
				if mid != "" {
					nextMID = mid
				}
				if err := s.model.Transaction(ctx, func(tx *gorm.DB) error {
					locked, err := s.model.LockSessionByIDTx(tx, cur.ID)
					if err != nil {
						return err
					}
					if locked == nil {
						return ErrSessionNotFound
					}
					if locked.CreateBy != userID {
						return ErrSessionNotFound
					}
					return s.model.UpdateSessionBindingTx(tx, locked.ID, nextPK, nextMID, userID)
				}); err != nil {
					return nil, err
				}
				cur.ProviderKey = nextPK
				cur.ModelID = nextMID
			}
			return cur, nil
		}
		if err := checkSessionBinding(cur, providerKey, modelID); err != nil {
			return nil, err
		}
		return cur, nil
	}
	if cur, err := s.model.FindSessionByKey(ctx, key); err != nil {
		return nil, err
	} else if cur != nil {
		return resolveExisting(cur)
	}

	title = strings.TrimSpace(title)
	if title == "" {
		title = key
	}

	e := &aimodel.AISessionEntity{
		SessionKey:  key,
		Title:       title,
		ProviderKey: pk,
		ModelID:     mid,
		Status:      int16(aienums.SessionActive),
		NextSeq:     1,
		Version:     1,
		CreateBy:    userID,
		UpdateBy:    userID,
	}
	if err := s.model.CreateSession(ctx, e); err != nil {
		if again, findErr := s.model.FindSessionByKey(ctx, key); findErr == nil && again != nil {
			return resolveExisting(again)
		}
		return nil, err
	}
	return e, nil
}

func (s *SessionService) GetSession(ctx context.Context, id int64, ownerID int64) (*aidto.SessionDetail, error) {
	sess, err := s.model.FindSessionByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if sess == nil || (ownerID > 0 && sess.CreateBy != ownerID) {
		return nil, ErrSessionNotFound
	}
	if err := s.checkScopedSession(ctx, sess, ownerID); err != nil {
		return nil, err
	}
	items, err := s.project(ctx, id)
	if err != nil {
		return nil, err
	}
	detail := &aidto.SessionDetail{
		Session:      sessionDTO(sess),
		Items:        items,
		VisibleCount: len(items),
	}
	for i := range items {
		detail.VisibleTokens += items[i].Tokens
	}
	return detail, nil
}

// ArchiveSession 仅改变状态，不能借归档一并改动供应商或会话内容。
func (s *SessionService) ArchiveSession(ctx context.Context, id, version, userID, ownerID int64) (*aidto.Session, error) {
	status := int16(aienums.SessionArchived)
	return s.RenameSession(ctx, aidto.RenameSessionReq{ID: id, Version: version, UserID: userID, Status: &status}, ownerID)
}

func (s *SessionService) RenameSession(ctx context.Context, req aidto.RenameSessionReq, ownerID int64) (*aidto.Session, error) {
	sess, err := s.model.FindSessionByID(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if sess == nil || ownerID > 0 && sess.CreateBy != ownerID || strings.HasPrefix(sess.SessionKey, operationSessionPrefix) {
		return nil, ErrSessionNotFound
	}
	fields := map[string]any{}
	if t := strings.TrimSpace(req.Title); t != "" {
		fields["title"] = t
	}
	if p := strings.TrimSpace(req.ProviderKey); p != "" {
		fields["provider_key"] = p
	}
	if m := strings.TrimSpace(req.ModelID); m != "" {
		fields["model_id"] = m
	}
	if req.Status != nil {
		if !aienums.IsValidSessionStatus(aienums.SessionStatus(*req.Status)) {
			return nil, ErrInvalidParam
		}
		fields["status"] = *req.Status
	}
	if len(fields) == 0 {

		return s.getSessionDTO(ctx, req.ID)
	}
	affected, err := s.model.UpdateSessionWithVersion(ctx, req.ID, req.Version, fields, req.UserID)
	if err != nil {
		return nil, err
	}
	if affected == 0 {

		if _, err = s.getSessionDTO(ctx, req.ID); err != nil {
			return nil, err
		}
		return nil, ErrSessionConflict
	}
	return s.getSessionDTO(ctx, req.ID)
}

func (s *SessionService) ListEvents(ctx context.Context, sessionID int64, page, size int, ownerID int64) ([]aidto.SessionEventItem, int64, error) {
	sess, err := s.model.FindSessionByID(ctx, sessionID)
	if err != nil {
		return nil, 0, err
	}
	if sess == nil || ownerID > 0 && sess.CreateBy != ownerID {
		return nil, 0, ErrSessionNotFound
	}
	if err = s.checkScopedSession(ctx, sess, ownerID); err != nil {
		return nil, 0, err
	}
	page, size = pagination.NormalizePageOrDefault(page, size, 50, 200)
	rows, total, err := s.model.ListEventsDesc(ctx, sessionID, pagination.ByPage(page, size))
	if err != nil {
		return nil, 0, err
	}
	out := make([]aidto.SessionEventItem, 0, len(rows))
	for i := range rows {
		out = append(out, sessionEventItemOf(rows[i]))
	}
	if err = s.sessionSuggestions(ctx, sessionID, ownerID, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// eventMetaForReader 交出「可以出接口的」事件 meta。
//
// 为什么需要这一层：meta 会随 GET /api/ai/session/events 原样进 JSON 响应。里面的
// replyError 是我们自己的**诊断字段** —— 新写入只放错误 key，但历史行里存过 cause.Error()
// 原文（URL、回显片段）。直接整份透传，等于让存量数据继续泄漏内部细节。
//
// 建议只从服务端任务记录恢复，不能从通用元数据传入。其他业务内容原样保留。
func eventMetaForReader(meta aimodel.JSONMap) map[string]any {
	if len(meta) == 0 {
		return nil
	}
	out := make(map[string]any, len(meta))
	for k, v := range meta {
		if k != "seoSuggestion" {
			out[k] = v
		}
	}
	if _, ok := out[eventMetaReplyError]; ok {
		out[eventMetaReplyError] = stableReplyErrorKey(out[eventMetaReplyError])
	}
	return out
}

// 历史记录和新写入共用已声明的 AI 错误集合。取词参数可能含上游原文，不对外返回。
func stableReplyErrorKey(v any) string {
	raw, _ := v.(string)
	key, _, _ := strings.Cut(raw, "|")
	key = strings.TrimSpace(key)
	if aienums.StatusOf(key) != 0 {
		return key
	}
	return aienums.ErrInternal
}

// FailedRound 是一轮「用户说了话、模型没答上来」的定位事实。
//
// 只给定位（会话 + 序号）与失败 key，不给正文，也不给原文：重试时正文从会话投影里取，
// 这里多带一份就成了第二份真源；原文里有上游 URL 与回显片段，只该进日志。
type FailedRound struct {
	SessionID int64
	Seq       int64
	Reason    string
}

// FailedRounds 列出某会话里外部调用失败的轮次，供补偿/运维重试。
//
// 这是 replyState 标记的对外出口：标记写在用户事件 meta 上，读侧按需扫，
// 不在会话列表里做全表配对（那会把每一次列表查询都变成 N+1）。
func (s *SessionService) FailedRounds(ctx context.Context, sessionID int64, limit int) ([]FailedRound, error) {
	if sessionID <= 0 {
		return nil, ErrSessionNotFound
	}
	rows, err := s.model.ListFailedRounds(ctx, sessionID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]FailedRound, 0, len(rows))
	for i := range rows {
		// 与 Events 出口同一套归一：存量行里可能是原文，这里也只交稳定 key。
		out = append(out, FailedRound{
			SessionID: rows[i].SessionID,
			Seq:       rows[i].Seq,
			Reason:    stableReplyErrorKey(rows[i].Meta[eventMetaReplyError]),
		})
	}
	return out, nil
}

func (s *SessionService) getSessionDTO(ctx context.Context, id int64) (*aidto.Session, error) {
	sess, err := s.model.FindSessionByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, ErrSessionNotFound
	}
	out := sessionDTO(sess)
	return &out, nil
}

func sessionDTO(e *aimodel.AISessionEntity) aidto.Session {
	return aidto.Session{
		ID:            e.ID,
		SessionKey:    e.SessionKey,
		Title:         e.Title,
		ProviderKey:   e.ProviderKey,
		ModelID:       e.ModelID,
		Status:        e.Status,
		EventCount:    e.NextSeq - 1,
		CompactCount:  e.CompactCount,
		ContextTokens: e.ContextTokens,
		Version:       e.Version,
		CreateTime:    utils.JSONTime(e.CreateTime),
		UpdateTime:    utils.JSONTime(e.UpdateTime),
	}
}

func estimateTokens(text string) int64 {
	n := len(strings.TrimSpace(text))
	if n <= 0 {
		return 0
	}
	return int64((n + 2) / 3)
}

func estimateSummaryTokens(segmentTokens int64) int64 {
	v := segmentTokens * summaryRatioPct / 100
	if v < minSummaryTokens {
		return minSummaryTokens
	}
	return v
}

func checkSessionBinding(cur *aimodel.AISessionEntity, providerKey, modelID string) error {
	if pk := strings.TrimSpace(providerKey); pk != "" && pk != cur.ProviderKey {
		return ErrSessionProviderMismatch
	}
	if mid := strings.TrimSpace(modelID); mid != "" && mid != cur.ModelID {
		return ErrSessionProviderMismatch
	}
	return nil
}

func (s *SessionService) AppendEvent(ctx context.Context, req aidto.AppendEventReq) (*aidto.AppendEventResult, error) {

	if req.UserID <= 0 {
		return nil, ErrUserRequired
	}
	if _, forged := req.Meta["seoSuggestion"]; forged {
		return nil, ErrInvalidParam
	}
	if _, forged := req.Meta["roleMatch"]; forged {
		return nil, ErrInvalidParam
	}
	kind := strings.TrimSpace(req.Kind)
	if req.RoleMatch != nil {
		if kind != string(aienums.EventKindUser) {
			return nil, ErrInvalidParam
		}
		meta := make(map[string]any, len(req.Meta)+1)
		for k, v := range req.Meta {
			meta[k] = v
		}
		meta["roleMatch"] = req.RoleMatch
		req.Meta = meta
	}
	if !aienums.IsValidEventKind(aienums.EventKind(kind)) {
		return nil, ErrEventKindInvalid
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		return nil, ErrEventContentEmpty
	}
	if req.SessionID <= 0 && strings.TrimSpace(req.SessionKey) == "" {
		return nil, ErrSessionKeyMissing
	}

	tokens := req.Tokens
	if tokens <= 0 {
		tokens = estimateTokens(content)
	}

	for attempt := 0; attempt < 2; attempt++ {
		out, err := s.appendInTx(ctx, req, kind, content, tokens)
		if err == nil {
			return out, nil
		}
		if attempt == 0 && database.IsUniqueViolation(err) {
			continue
		}
		return nil, err
	}
	return nil, ErrSessionConflict
}

func (s *SessionService) appendInTx(ctx context.Context, req aidto.AppendEventReq, kind, content string, tokens int64) (*aidto.AppendEventResult, error) {
	var (
		seq       int64
		sessionID int64
	)
	err := s.model.Transaction(ctx, func(tx *gorm.DB) error {
		sess, err := s.ensureSessionTx(ctx, tx, req)
		if err != nil {
			return err
		}

		if !operationSessionWritable(ctx, sess.SessionKey) {
			return ErrSessionNotFound
		}
		if sess.Status != int16(aienums.SessionActive) {
			return ErrSessionArchived
		}
		sessionID = sess.ID

		got, found, err := s.model.NextSeqTx(tx, sess.ID)
		if err != nil {
			return err
		}
		if !found {
			return ErrSessionNotFound
		}
		seq = got
		if err := s.model.InsertEventTx(tx, &aimodel.AIEventEntity{
			SessionID:     sess.ID,
			Seq:           got,
			Kind:          kind,
			SurfaceOp:     string(aienums.SurfaceAppend),
			Content:       content,
			ContentTokens: tokens,

			UserID: req.UserID,

			ProviderKey: req.ProviderKey,
			ModelID:     req.ModelID,
			Meta:        aimodel.JSONMap(req.Meta),
		}); err != nil {
			return err
		}
		return s.model.BumpAfterAppendTx(tx, sess.ID, got, tokens, req.UserID)
	})
	if err != nil {
		return nil, err
	}

	head, err := s.getSessionDTO(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	return &aidto.AppendEventResult{Seq: seq, Session: *head}, nil
}

func (s *SessionService) ensureSessionTx(ctx context.Context, tx *gorm.DB, req aidto.AppendEventReq) (*aimodel.AISessionEntity, error) {
	// 两条入口（按 id / 按 key）都要：①行锁 ②归属校验。
	//
	// 缺一不可的原因不同：
	//   · 不加锁 —— 追加靠 NextSeq 递增定序，两个并发追加会读到同一个 seq；
	//   · 不校验归属 —— key 分支是真正的绕过口：FAB 的 key 形如 admin-fab:<uid>、
	//     会话 key 又是「客户端给什么就存什么」，猜得到就能往别人的会话里追加事件。
	//
	// 归属口径与 EnsureSession / RecentDialogue 一致：会话属于创建人。对外统一回
	// 「会话不存在」，不泄漏「这条会话存在但不是你的」。
	if req.SessionID > 0 {
		sess, err := s.model.LockSessionByIDTx(tx, req.SessionID)
		if err != nil {
			return nil, err
		}
		if sess == nil {
			return nil, ErrSessionNotFound
		}
		if sess.CreateBy != req.UserID {
			return nil, ErrSessionNotFound
		}
		return sess, nil
	}

	key := strings.TrimSpace(req.SessionKey)
	if key == "" {
		return nil, ErrSessionKeyMissing
	}
	cur, err := s.model.LockSessionByKeyTx(tx, key)
	if err != nil {
		return nil, err
	}
	if cur != nil {
		if cur.CreateBy != req.UserID {
			return nil, ErrSessionNotFound
		}
		if err := checkSessionBinding(cur, req.ProviderKey, req.ModelID); err != nil {
			return nil, err
		}
		return cur, nil
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = key
	}

	e := &aimodel.AISessionEntity{
		SessionKey:  key,
		Title:       title,
		ProviderKey: strings.TrimSpace(req.ProviderKey),
		ModelID:     strings.TrimSpace(req.ModelID),
		Status:      int16(aienums.SessionActive),
		NextSeq:     1,
		Version:     1,
		CreateBy:    req.UserID,
		UpdateBy:    req.UserID,
	}
	if err := s.model.CreateSessionTx(tx, e); err != nil {
		return nil, err
	}
	return e, nil
}

const sessionCallPreview = 5

type CallLogReader interface {
	RecentCallsBySession(ctx context.Context, sessionIDs []int64, perSession int) ([]aimodel.SessionCallLogRow, error)
}

func (s *SessionService) SessionCallsOf(ctx context.Context, sessionIDs []int64) (map[int64]aidto.SessionCalls, error) {
	out := make(map[int64]aidto.SessionCalls, len(sessionIDs))
	if s.callLog == nil || len(sessionIDs) == 0 {
		return out, nil
	}
	rows, err := s.callLog.RecentCallsBySession(ctx, sessionIDs, sessionCallPreview)
	if err != nil {
		return out, err
	}
	for i := range rows {
		row := rows[i]
		item := out[row.SessionID]
		item.Total = row.Total
		item.Rows = append(item.Rows, callRowOf(row))
		out[row.SessionID] = item
	}
	return out, nil
}

func callRowOf(row aimodel.SessionCallLogRow) aidto.SessionCallRow {
	ok := row.Status == string(aienums.CallStatusOK)
	out := aidto.SessionCallRow{
		At:          utils.NewJSONTime(row.CreateTime),
		ProviderKey: row.ProviderKey,
		ModelID:     row.ModelID,
		LatencyMs:   row.LatencyMs,
		Tokens:      row.TotalTokens,
		OK:          ok,
	}
	if !ok {
		// 只给错误 key，不在这里取词：文案归模板用全局 t 取，
		// 缺词时由模板给的兜底句兜住（换语言要重算的成品句不进业务数据）。
		key := strings.TrimSpace(row.ErrorKey)
		if key == "" {
			key = aienums.ErrInternal
		}
		out.ErrorKey = key
	}
	return out
}
