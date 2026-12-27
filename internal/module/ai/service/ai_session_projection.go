package aiservice

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/uispec"
	"gorm.io/gorm"
	"slices"
	"strings"
)

const (
	FoldReasonOK = "ok"

	FoldReasonNoSegment = "no_segment"

	FoldReasonShortSegment = "short_segment"

	FoldReasonNotPositive = "not_positive"
)

const excerptLimit = 4000

func (s *SessionService) FoldPlan(ctx context.Context, req aidto.FoldPlanReq, ownerID int64) (*aidto.FoldPlanResult, error) {
	if req.SessionID <= 0 {
		return nil, ErrSessionNotFound
	}
	sess, err := s.model.FindSessionByID(ctx, req.SessionID)
	if err != nil {
		return nil, err
	}
	if sess == nil || strings.HasPrefix(sess.SessionKey, operationSessionPrefix) || (ownerID > 0 && sess.CreateBy != ownerID) {
		return nil, ErrSessionNotFound
	}
	if err := s.checkResearchSession(ctx, req.SessionID, ownerID, false); err != nil {
		return nil, err
	}
	items, err := s.project(ctx, req.SessionID)
	if err != nil {
		return nil, err
	}

	return foldPlanFor(req.SessionID, items, req.KeepRecent), nil
}

func foldPlanFor(sessionID int64, items []aidto.SessionItem, keep int) *aidto.FoldPlanResult {
	if keep <= 0 {
		keep = DefaultKeepRecent
	}
	out := &aidto.FoldPlanResult{SessionID: sessionID}
	// 仅对未折叠的常规事件计算下次折叠区间，避免把后追加的摘要块（Seq 更大）误选进来导致二次折叠恒失败（BUG-170）。
	unfolded := make([]aidto.SessionItem, 0, len(items))
	var visibleTokens int64
	for i := range items {
		visibleTokens += items[i].Tokens
		if !items[i].Folded {
			unfolded = append(unfolded, items[i])
		}
	}
	if len(unfolded) <= keep {
		out.Worthwhile = false
		out.Reason = FoldReasonNoSegment
		return out
	}

	segment := unfolded[:len(unfolded)-keep]
	var segmentTokens int64
	for i := range segment {
		segmentTokens += segment[i].Tokens
	}
	out.FromSeq = segment[0].Seq
	out.ToSeq = segment[len(segment)-1].Seq
	out.SegmentTokens = segmentTokens
	out.Excerpt = joinExcerpt(segment)

	summaryEst := estimateSummaryTokens(segmentTokens)
	out.EstimatedSave = segmentTokens - summaryEst
	out.EstimatedAfter = visibleTokens - out.EstimatedSave
	switch {
	case segmentTokens < MinFoldSegmentTokens:
		out.Worthwhile = false
		out.Reason = FoldReasonShortSegment
	case out.EstimatedSave <= 0:
		out.Worthwhile = false
		out.Reason = FoldReasonNotPositive
	default:
		out.Worthwhile = true
		out.Reason = FoldReasonOK
	}
	return out
}

func (s *SessionService) Fold(ctx context.Context, req aidto.FoldReq, ownerID int64) (*aidto.FoldResult, error) {
	if req.SessionID <= 0 {
		return nil, ErrSessionNotFound
	}
	if req.FromSeq <= 0 || req.ToSeq < req.FromSeq {
		return nil, ErrFoldRangeInvalid
	}
	summary := strings.TrimSpace(req.Summary)
	if summary == "" {
		return nil, ErrFoldSummaryEmpty
	}
	summaryTokens := req.SummaryTokens
	if summaryTokens <= 0 {
		summaryTokens = estimateTokens(summary)
	}
	if err := s.checkResearchSession(ctx, req.SessionID, ownerID, false); err != nil {
		return nil, err
	}
	marker := fmt.Sprintf("fold %d..%d", req.FromSeq, req.ToSeq)

	var (
		res       aidto.FoldResult
		sessionID = req.SessionID
	)
	err := s.model.Transaction(ctx, func(tx *gorm.DB) error {
		// 折叠前对会话行加 FOR UPDATE 锁，串行化并发折叠，避免重复/重叠区间破坏投影（BUG-173）。
		sess, err := s.model.LockSessionByIDTx(tx, sessionID)
		if err != nil {
			return err
		}
		if sess == nil || strings.HasPrefix(sess.SessionKey, operationSessionPrefix) || (ownerID > 0 && sess.CreateBy != ownerID) {
			return ErrSessionNotFound
		}
		if sess.Status != int16(aienums.SessionActive) {
			return ErrSessionArchived
		}

		events, err := s.model.ListEventsFromTx(tx, sessionID, 1)
		if err != nil {
			return err
		}
		if !foldRangeValid(events, req.FromSeq, req.ToSeq) {
			return ErrFoldRangeInvalid
		}

		start, found, err := s.model.NextSeqTx(tx, sessionID)
		if err != nil {
			return err
		}
		if !found {
			return ErrSessionNotFound
		}
		sumSeq, found, err := s.model.NextSeqTx(tx, sessionID)
		if err != nil {
			return err
		}
		if !found {
			return ErrSessionNotFound
		}
		end, found, err := s.model.NextSeqTx(tx, sessionID)
		if err != nil {
			return err
		}
		if !found {
			return ErrSessionNotFound
		}
		res.StartSeq, res.SummarySeq, res.EndSeq = start, sumSeq, end

		rows := []aimodel.AIEventEntity{
			{SessionID: sessionID, Seq: start, Kind: string(aienums.EventKindCompactStart), SurfaceOp: string(aienums.SurfaceAppend), Content: marker},
			{
				SessionID: sessionID, Seq: sumSeq, Kind: string(aienums.EventKindCompactSummary),
				SurfaceOp: string(aienums.SurfaceReplace), ReplaceFromSeq: req.FromSeq, ReplaceToSeq: req.ToSeq,
				Content: summary, ContentTokens: summaryTokens,
			},
			{SessionID: sessionID, Seq: end, Kind: string(aienums.EventKindCompactEnd), SurfaceOp: string(aienums.SurfaceAppend), Content: marker},
		}
		for i := range rows {
			if err := s.model.InsertEventTx(tx, &rows[i]); err != nil {
				return err
			}
		}

		after, err := s.model.ListEventsFromTx(tx, sessionID, 1)
		if err != nil {
			return err
		}
		tokens := projectedTokens(after)
		if err := s.model.RecalcAfterCompactTx(tx, sessionID, tokens, req.UserID); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	head, err := s.getSessionDTO(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	res.Session = *head
	return &res, nil
}

func foldRangeValid(events []aimodel.AIEventEntity, from, to int64) bool {
	var (
		hasFrom bool
		hasTo   bool
	)
	for i := range events {
		e := events[i]
		if e.Seq >= from && e.Seq <= to {

			if e.SurfaceOp == string(aienums.SurfaceReplace) {
				return false
			}
			if e.Kind == string(aienums.EventKindCompactStart) || e.Kind == string(aienums.EventKindCompactEnd) {
				return false
			}
		}
		if e.Seq == from {
			hasFrom = true
		}
		if e.Seq == to {
			hasTo = true
		}
	}
	if !hasFrom || !hasTo {
		return false
	}

	for i := range events {
		e := events[i]
		if e.SurfaceOp != string(aienums.SurfaceReplace) {
			continue
		}
		// 只要新区间与既有替换区间有任何交集（含新区间完全包络旧区间），一律拒绝（BUG-173）。
		if from <= e.ReplaceToSeq && to >= e.ReplaceFromSeq {
			return false
		}
	}
	return true
}

func projectedTokens(events []aimodel.AIEventEntity) int64 {
	return projectTokens(projectEvents(events))
}

func joinExcerpt(items []aidto.SessionItem) string {
	var b strings.Builder
	for i := range items {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(items[i].Content)
	}
	runes := []rune(b.String())
	if len(runes) > excerptLimit {
		return string(runes[:excerptLimit])
	}
	return string(runes)
}

const dialogueTurnLimit = 12

func (s *SessionService) RecentDialogue(ctx context.Context, key string, limit int, userID int64) ([]aidto.DialogueTurn, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, ErrSessionKeyMissing
	}
	if limit < 1 || limit > dialogueTurnLimit {
		limit = dialogueTurnLimit
	}
	sess, err := s.model.FindSessionByKey(ctx, key)
	if err != nil {
		return nil, err
	}

	if sess == nil || strings.HasPrefix(sess.SessionKey, operationSessionPrefix) || sess.CreateBy != userID {
		return nil, nil
	}

	if err := s.checkResearchSession(ctx, sess.ID, userID, false); err != nil {
		return nil, err
	}
	rows, _, err := s.model.ListEventsDesc(ctx, sess.ID, pagination.ByOffset(0, limit*4))
	if err != nil {
		return nil, err
	}

	turns := make([]aidto.DialogueTurn, 0, limit*2)

	for i := len(rows) - 1; i >= 0; i-- {
		kind := rows[i].Kind
		if kind != string(aienums.EventKindUser) && kind != string(aienums.EventKindAssistant) {
			continue
		}
		text := strings.TrimSpace(dialogueContent(rows[i]))
		if text == "" {
			continue
		}
		turn := aidto.DialogueTurn{Role: "user", Text: text}
		if kind == string(aienums.EventKindAssistant) {
			turn.Role = "assistant"
			if v, ok := rows[i].Meta[eventMetaReasoning].(string); ok {
				turn.Reasoning = v
			}
		} else {
			turn.ImageLabels = imageLabelsOf(rows[i].Meta)
			if raw, ok := rows[i].Meta["roleMatch"]; ok {
				if data, err := json.Marshal(raw); err == nil {
					var match aidto.RoleMatch
					if json.Unmarshal(data, &match) == nil && match.Source != "" {
						turn.RoleMatch = &match
					}
				}
			}
		}
		turns = append(turns, turn)
	}
	return tailDialogueTurns(turns, limit), nil
}

// 对话回放与回退优先使用用户原文。模型历史和事件导出保留完整输入。
func dialogueContent(ev aimodel.AIEventEntity) string {
	if ev.Kind == string(aienums.EventKindUser) {
		if text, ok := ev.Meta[eventMetaUserText].(string); ok && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
	}
	return ev.Content
}

func imageLabelsOf(meta map[string]any) []string {
	raw, ok := meta[eventMetaImageLabels].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}

func tailDialogueTurns(turns []aidto.DialogueTurn, limit int) []aidto.DialogueTurn {
	if len(turns) <= limit {
		return turns
	}
	seen := 0
	start := 0
	for i := len(turns) - 1; i >= 0; i-- {
		if turns[i].Role != "user" {
			continue
		}
		seen++
		if seen > limit {
			break
		}

		start = i
	}
	return turns[start:]
}

func (s *SessionService) project(ctx context.Context, sessionID int64) ([]aidto.SessionItem, error) {
	events, err := s.model.ListEventsFrom(ctx, sessionID, 1, 0)
	if err != nil {
		return nil, err
	}
	return projectEvents(events), nil
}

type foldSpan struct{ from, to int64 }

func projectEvents(events []aimodel.AIEventEntity) []aidto.SessionItem {
	spans := make([]foldSpan, 0, 4)
	for i := range events {
		if events[i].SurfaceOp == string(aienums.SurfaceReplace) {
			spans = append(spans, foldSpan{events[i].ReplaceFromSeq, events[i].ReplaceToSeq})
		}
	}
	foldedAway := func(seq int64) bool {
		for _, sp := range spans {
			if seq >= sp.from && seq <= sp.to {
				return true
			}
		}
		return false
	}

	type placed struct {
		order int64
		item  aidto.SessionItem
	}
	placedItems := make([]placed, 0, len(events))
	for i := range events {
		e := events[i]
		switch {
		case e.SurfaceOp == string(aienums.SurfaceReplace):
			// 空内容的 note+replace 用于回退（rewind）隐藏被撤销轮次：区间照常屏蔽，但不产生可见占位条目。
			if e.Kind == string(aienums.EventKindNote) && strings.TrimSpace(e.Content) == "" {
				continue
			}
			placedItems = append(placedItems, placed{order: e.ReplaceFromSeq, item: sessionItemOf(e, true)})
		case foldedAway(e.Seq):

		case e.Kind == string(aienums.EventKindCompactStart), e.Kind == string(aienums.EventKindCompactEnd):

		default:
			placedItems = append(placedItems, placed{order: e.Seq, item: sessionItemOf(e, false)})
		}
	}
	slices.SortStableFunc(placedItems, func(a, b placed) int { return cmp.Compare(a.order, b.order) })

	out := make([]aidto.SessionItem, 0, len(placedItems))
	for i := range placedItems {
		out = append(out, placedItems[i].item)
	}
	return out
}

func sessionItemOf(e aimodel.AIEventEntity, folded bool) aidto.SessionItem {
	item := aidto.SessionItem{
		Seq:     e.Seq,
		Kind:    e.Kind,
		Content: e.Content,
		Tokens:  e.ContentTokens,
		Folded:  folded,
	}
	// 工具事件仍供审计，模型投影不再向后续轮次提供已过期或可能已撤权的资料及检索参数。
	if name, ok := e.Meta["tool"].(string); e.Kind == roleTool && ok && isPrivateTool(name) {
		item.Content = ""
		item.Tokens = 0
	}
	if folded {
		item.FoldedFrom = e.ReplaceFromSeq
		item.FoldedTo = e.ReplaceToSeq
	}
	return item
}

func projectTokens(items []aidto.SessionItem) int64 {
	var total int64
	for i := range items {
		total += items[i].Tokens
	}
	return total
}

const renderMetaLimit = 64 << 10

type uiSpecResolver struct {
	provider ToolProvider
	userID   int64
}

func (r *uiSpecResolver) Resolve(ctx context.Context, source string, params map[string]string, limit int) (any, error) {
	if r.provider == nil {
		return nil, errors.New("没有可用的工具能力")
	}
	body := make(map[string]any, len(params)+1)
	for k, v := range params {
		body[k] = v
	}
	if limit > 0 {
		body["limit"] = limit
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	res, err := r.provider.Run(ctx, r.userID, source, string(raw))
	if err != nil {
		return nil, err
	}

	if res.Status != aienums.ToolCallStatusOK {
		return nil, errors.New(res.Text)
	}
	if res.Data == nil {
		return nil, fmt.Errorf("数据源 %s 没有可渲染的结构", source)
	}
	return res.Data, nil
}

func (s *SessionService) renderSpec(ctx context.Context, sessionID, userID int64, spec *uispec.Spec) []uispec.View {
	views, notes := uispec.Execute(ctx, spec, &uiSpecResolver{provider: s.tools, userID: userID})
	for _, n := range notes {
		if n.Kind == uispec.NoteOK {
			continue
		}

		logger.Scene("ai").With("session", sessionID).With("source", n.Source).
			With("kind", n.Kind).Warn("展示积木未渲染：" + n.Msg)
	}
	return views
}
