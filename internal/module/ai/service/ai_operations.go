package aiservice

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
)

var (
	errOperationConflict = aienums.Err(aienums.ErrOperationConflict)
	errOperationNoData   = aienums.Err(aienums.ErrOperationNoData)
	errOperationNotReady = aienums.Err(aienums.ErrOperationNotReady)
)

var operationExperts = []string{"analyst", "supply", "marketing", "cro", "strategy_seo", "editor", "email", "support", "researcher", "quality"}

type OperationContribution struct {
	Expert                                   string
	Improved, Unchanged, Worse, Incomparable int64
}

type OperationPanel struct {
	Unread                                   int
	Notices                                  []OperationNotice
	Experts                                  []string
	Contributions                            []OperationContribution
	ProjectID, SiteID, ProjectName, SiteName string
	Ready, CanSchedule                       bool
	Count                                    int
	Rows                                     []OperationRow
}
type OperationRow struct {
	Notice                                                                                                                    *OperationNotice
	CanSuggestSEO, CanManageReview                                                                                            bool
	PreviewKinds                                                                                                              []string
	Products, Sources, Warehouses                                                                                             []OperationOption
	Stocks                                                                                                                    []OperationStock
	Signal                                                                                                                    OperationSignal
	Action                                                                                                                    *OperationAction
	Pending                                                                                                                   []aimodel.OperationAttempt
	CanStart, CanAccept, CanDismiss, CanHandle, CanRecheck, CanLearn, CanReopen, CanAssist, CanForget, CanRepeat, HasExecuted bool
}
type OperationPlan struct{ Expert, TaskID string }

type OperationAction struct {
	Contributors                                                   []OperationPlan
	ID, Metric, State, Comparison, Reason, Note, HandledBy, Lesson string
	Version                                                        int64
	Baseline                                                       OperationSignal
	Latest                                                         *OperationSignal
	HandledAt, CheckedAt, RecheckAfter                             *time.Time
	Learned                                                        bool
}

func operationScope(uid int64, scope workbenchScope) aimodel.ToolScope {
	return aimodel.ToolScope{OwnerID: uid, ProjectID: scope.project, SiteID: scope.site}
}

func (p *OpenAPIToolProvider) operationAllowed(ctx context.Context, k aimodel.ToolScope, method, path string) (bool, error) {
	rt, ok := p.lookupRoute(method, path)
	svc := p.getAssistant()
	args := callAPIArgs{}
	if !ok || rt.Pattern != path || len(rt.Meta.ActingAs) == 0 || svc == nil || svc.pages.CanAccess == nil || !p.bindWorkspaceScope(overviewScope{k.OwnerID, k.ProjectID, k.SiteID}, method, path, &args, map[string]any{}) {
		return false, nil
	}
	for _, target := range rt.Meta.ActingAs {
		allowed, err := svc.pages.CanAccess(ctx, k.OwnerID, target.Path, target.Method)
		if err != nil || !allowed {
			return false, err
		}
	}
	return true, nil
}

func operationSignal(raw string, row *aimodel.Operation) (OperationSignal, error) {
	var signal OperationSignal
	if json.Unmarshal([]byte(raw), &signal) != nil || signal.Metric != row.Metric || signal.Source != row.Source || signal.Source == "" {
		return signal, errOperationNoData
	}
	return signal, nil
}
func successfulSignal(s OperationSignal) bool {
	return s.Status == "success" && s.HasValue && !s.Partial
}
func startableSignal(s OperationSignal) bool { return successfulSignal(s) && s.Actionable }
func operationWindow(s OperationSignal) bool { return s.Source == "orders" || s.Source == "analytics" }

func operationPeriod(s OperationSignal) (time.Time, time.Time, bool) {
	start, end, err := utils.ParseDateRangeUTC(s.From, s.To)
	return start, end, err == nil && len(s.From) == len(time.DateOnly) && len(s.To) == len(time.DateOnly) &&
		!end.Before(start) && end.Sub(start) <= 31*24*time.Hour
}
func recheckAfter(s OperationSignal, handled *time.Time) *time.Time {
	if handled == nil || !operationWindow(s) {
		return nil
	}
	start, end, ok := operationPeriod(s)
	if !ok {
		return nil
	}
	after := handled.UTC().Truncate(24 * time.Hour).Add(48*time.Hour + end.Sub(start))
	return &after
}
func compareOperation(base, current OperationSignal, handled, now time.Time) (string, string) {
	if !successfulSignal(base) || !successfulSignal(current) {
		return "incomparable", "empty"
	}
	if base.Metric != current.Metric || base.Source != current.Source || base.Goal != current.Goal {
		return "incomparable", "scope"
	}
	if base.Unit == "" || base.Unit != current.Unit || base.Currency != current.Currency || base.Unit == "cents" && base.Currency == "" {
		return "incomparable", "unit"
	}
	start, end, ok := operationPeriod(base)
	from, to, valid := operationPeriod(current)
	day := now.UTC().Truncate(24 * time.Hour)
	if !ok || !valid || end.Sub(start) != to.Sub(from) || to.After(day) || to.Before(end) {
		return "incomparable", "window"
	}
	if operationWindow(base) {
		if !from.After(end) || !from.After(handled.UTC().Truncate(24*time.Hour)) || !to.Before(day) {
			return "incomparable", "window"
		}
	} else if to.Before(handled.UTC().Truncate(24 * time.Hour)) {
		return "incomparable", "window"
	}
	if current.Value == base.Value {
		return "unchanged", ""
	}
	if (current.Value > base.Value) == (base.Goal == "increase") {
		return "improved", ""
	}
	return "worse", ""
}

func attemptState(rows []aimodel.OperationAttempt, now time.Time) (busy, executed bool) {
	for i := range rows {
		r := &rows[i]
		if r.Status == "pending" && r.ExpiresAt != nil && !r.ExpiresAt.After(now) {
			r.Status = "expired"
		}
		switch r.Status {
		case "pending", "executing":
			busy = true
		case "executed":
			executed = true
		}
	}
	return
}

func buildOperationRow(signal OperationSignal, item *aimodel.Operation, attempts []aimodel.OperationAttempt, now time.Time) (OperationRow, error) {
	row := OperationRow{Signal: signal}
	if item == nil {
		row.CanStart = startableSignal(signal)
		return row, nil
	}
	base, err := operationSignal(item.Baseline, item)
	if err != nil {
		return row, err
	}
	a := &OperationAction{ID: item.ID, Metric: item.Metric, State: item.State, Version: item.Version, Baseline: base, Comparison: item.Comparison, HandledBy: item.HandledBy, HandledAt: item.HandledAt, CheckedAt: item.CheckedAt, Reason: item.Reason, Note: item.Note, Lesson: item.Lesson, Learned: item.Lesson != "", RecheckAfter: recheckAfter(base, item.HandledAt)}
	if item.ExpertTasks != "" {
		var tasks map[string]string
		if err := json.Unmarshal([]byte(item.ExpertTasks), &tasks); err != nil {
			return row, err
		}
		for _, expert := range operationExperts {
			if id, ok := tasks[expert]; ok && uuid.Validate(id) == nil {
				a.Contributors = append(a.Contributors, OperationPlan{Expert: expert, TaskID: id})
			}
		}
	}
	if item.Latest != nil {
		latest, e := operationSignal(*item.Latest, item)
		if e != nil {
			return row, e
		}
		a.Latest = &latest
	}
	row.Action, row.Pending = a, attempts
	busy, executed := attemptState(attempts, now)
	row.HasExecuted = executed
	row.CanAccept = a.State == "suggested" && startableSignal(signal)
	row.CanDismiss = a.State == "suggested" || a.State == "open" && !busy && !executed
	row.CanHandle = a.State == "open" && !busy
	row.CanAssist = row.CanHandle && successfulSignal(signal)
	if row.CanAssist && signal.Actionable && item.SiteID == "" && !executed {
		row.PreviewKinds = operationKinds(signal.Source)
	}
	row.CanReopen = (a.State == "dismissed" || a.State == "reviewed") && startableSignal(signal)
	row.CanRecheck = a.State == "handled" || a.State == "reviewed"
	if row.CanRecheck && a.RecheckAfter != nil && now.Before(*a.RecheckAfter) {
		a.Reason = "waiting"
		row.CanRecheck = false
	}
	if a.State == "reviewed" && a.Comparison == "improved" && !a.Learned && a.HandledAt != nil && a.Latest != nil &&
		a.Latest.From == signal.From && a.Latest.To == signal.To && a.Latest.Value == signal.Value {
		result, _ := compareOperation(a.Baseline, signal, *a.HandledAt, now)
		row.CanLearn = result == "improved"
	}
	row.CanForget = a.Learned
	row.CanRepeat = a.State == "reviewed"
	return row, nil
}

func (p *OpenAPIToolProvider) Operations(ctx context.Context, uid int64, q *aidto.ManagerScope, countsOnly bool) (*OperationPanel, error) {
	svc := p.getAssistant()
	scope, err := svc.workbenchScope(ctx, uid, q.ProjectID, q.SiteID, !countsOnly)
	if err != nil {
		return nil, err
	}
	k := operationScope(uid, scope)
	out := &OperationPanel{ProjectID: k.ProjectID, SiteID: k.SiteID, ProjectName: scope.name, SiteName: scope.siteName(), Ready: k.ProjectID != "", CanSchedule: k.ProjectID != ""}
	if !out.Ready {
		return out, nil
	}
	var items []aimodel.Operation
	var attempts []aimodel.OperationAttempt
	var outcomes []aimodel.OperationOutcome
	err = rls.InProjectScope(ctx, svc.m.DB(ctx), k.ProjectID, func(tx *gorm.DB) error {
		rows, e := aimodel.OperationsTx(tx, k)
		if e != nil {
			return e
		}
		items = rows
		if countsOnly {
			return nil
		}
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		outcomes, e = aimodel.OperationOutcomesTx(tx, k)
		if e != nil {
			return e
		}
		attempts, e = aimodel.OperationAttemptsTx(tx, k, ids)
		return e
	})
	if err != nil {
		return nil, err
	}
	accessible := map[string]bool{}
	byMetric := map[string]*aimodel.Operation{}
	for i := range items {
		r := &items[i]
		if countsOnly && (r.State == "reviewed" || r.State == "dismissed") && (r.NoticeID == nil || r.NoticeRead) {
			continue
		}
		if _, seen := accessible[r.Source]; !seen {
			allowed, e := p.operationAllowed(ctx, k, http.MethodGet, operationReadPaths[r.Source])
			if e != nil {
				return nil, e
			}
			accessible[r.Source] = allowed
		}
		if !accessible[r.Source] {
			continue
		}
		byMetric[r.Metric] = r
		if countsOnly && r.NoticeID != nil && !r.NoticeRead {
			out.Unread++
		}
		if r.State == "open" || r.State == "suggested" || r.State == "handled" {
			out.Count++
		}
	}
	if countsOnly {
		return out, nil
	}
	out.Experts = slices.Clone(operationExperts)
	byID := map[string][]aimodel.OperationAttempt{}
	for _, r := range attempts {
		byID[r.OperationID] = append(byID[r.OperationID], r)
	}
	for _, signal := range scanOperations(ctx, p, uid, k.ProjectID, k.SiteID) {
		r := byMetric[signal.Metric]
		if signal.Status == "forbidden" || signal.Status == "skipped" || signal.Status == "failed" || r != nil && r.Source != signal.Source {
			r = nil
		}
		var pending []aimodel.OperationAttempt
		if r != nil {
			pending = byID[r.ID]
		}
		row, e := buildOperationRow(signal, r, pending, time.Now().UTC())
		if e != nil {
			return nil, e
		}
		row.CanManageReview = activeReview(k, r)
		if r != nil && r.NoticeID != nil {
			row.Notice, e = operationNotice(r)
			if e != nil {
				return nil, e
			}
			out.Notices = append(out.Notices, *row.Notice)
			if row.Notice.Unread {
				out.Unread++
			}
		}
		out.Rows = append(out.Rows, row)
	}
	orderNotices(out.Notices)
	out.Contributions = operationContributions(outcomes, out.Rows, accessible)
	if err := p.attachPreviewChoices(ctx, k, out.Rows); err != nil {
		return nil, err
	}
	sort.SliceStable(out.Rows, func(i, j int) bool { return operationRank(out.Rows[i]) < operationRank(out.Rows[j]) })
	return out, nil
}

func operationRank(row OperationRow) int {
	group := 3
	switch {
	case row.Action != nil && (row.Action.State == "open" || row.Action.State == "suggested" || row.Action.State == "handled"):
		group = 0
	case row.CanStart || row.CanReopen:
		group = 1
	case row.Action != nil || successfulSignal(row.Signal):
		group = 2
	}
	priority := 2
	switch row.Signal.Priority {
	case "high":
		priority = 0
	case "medium":
		priority = 1
	}
	return group*3 + priority
}

func newOperation(k aimodel.ToolScope, s OperationSignal, state string, now time.Time) (aimodel.Operation, error) {
	data, e := json.Marshal(s)
	return aimodel.Operation{ID: uuid.NewString(), OwnerID: k.OwnerID, ProjectID: k.ProjectID, SiteID: k.SiteID, Source: s.Source, Metric: s.Metric, State: state, IsCurrent: true, Version: 1, Baseline: string(data), CreateTime: now, UpdateTime: now}, e
}

func operationError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) || database.IsUniqueViolation(err) {
		return errOperationConflict
	}
	return err
}

func (p *OpenAPIToolProvider) WriteOperation(ctx context.Context, uid int64, req *aidto.OperationWriteReq) error {
	svc := p.getAssistant()
	scope, err := svc.workbenchScope(ctx, uid, req.ProjectID, req.SiteID, false)
	if err != nil {
		return err
	}
	k := operationScope(uid, scope)
	if k.ProjectID == "" || req.Action == "start" && (req.ID != "" || req.Version != 0) || req.Action != "start" && (req.ID == "" || req.Version < 1) {
		return ErrInvalidParam
	}
	if (req.Action == "read") != (req.NoticeID != "") {
		return ErrInvalidParam
	}
	if req.Action == "read" {
		if req.Note != "" {
			return ErrInvalidParam
		}
		source, metric := reviewMetric(reviewPrefix + req.Metric)
		if metric == "" {
			return ErrInvalidParam
		}
		allowed, e := p.operationAllowed(ctx, k, http.MethodGet, operationReadPaths[source])
		if e != nil {
			return e
		}
		if !allowed {
			return enums.AuthError(enums.ErrPermissionDenied)
		}
		return rls.InProjectScope(ctx, svc.m.DB(ctx), k.ProjectID, func(tx *gorm.DB) error {
			n, e := aimodel.ReadOperationNoticeTx(tx, k, req.ID, req.Version, metric, source, req.NoticeID)
			if e != nil {
				return e
			}
			if n != 1 {
				return errOperationConflict
			}
			return nil
		})
	}
	signal := rescanOperation(ctx, p, uid, k.ProjectID, k.SiteID, req.Metric)
	if signal.Status == "forbidden" || signal.Status == "skipped" {
		return enums.AuthError(enums.ErrPermissionDenied)
	}
	if signal.Status == "failed" || signal.Metric != req.Metric {
		return errOperationNoData
	}
	note := strings.TrimSpace(req.Note)
	if note != "" && (req.Action != "handled" && req.Action != "learn" || RedactSensitiveText(note) != note) {
		return ErrInvalidParam
	}
	now := time.Now().UTC()
	err = rls.InProjectScope(ctx, svc.m.DB(ctx), k.ProjectID, func(tx *gorm.DB) error {
		if req.Action == "start" {
			if !startableSignal(signal) {
				return errOperationNoData
			}
			row, e := newOperation(k, signal, "open", now)
			if e != nil {
				return e
			}
			return svc.m.CreateOperationTx(tx, &row)
		}
		item, e := aimodel.LockOperationTx(tx, k, req.ID)
		if e != nil {
			return e
		}
		if item.Version != req.Version || item.Metric != req.Metric || item.Source != signal.Source {
			return errOperationConflict
		}
		attempts, e := aimodel.OperationAttemptsTx(tx, k, []string{item.ID})
		if e != nil {
			return e
		}
		row, e := buildOperationRow(signal, item, attempts, now)
		if e != nil {
			return e
		}
		var replacement *aimodel.Operation
		switch req.Action {
		case "accept":
			if !row.CanAccept {
				return errOperationConflict
			}
			raw, e := json.Marshal(signal)
			if e != nil {
				return e
			}
			item.State, item.Baseline = "open", string(raw)
		case "dismiss":
			if !row.CanDismiss {
				return errOperationConflict
			}
			item.State = "dismissed"
		case "handled":
			if !row.CanHandle {
				return errOperationConflict
			}
			item.HandledBy = "manual"
			if row.HasExecuted {
				item.HandledBy = "assistant"
			} else if note == "" {
				return ErrInvalidParam
			}
			item.State, item.HandledAt, item.Note = "handled", &now, note
		case "recheck":
			if row.Action.Reason == "waiting" {
				return errOperationNotReady
			}
			if !row.CanRecheck || item.HandledAt == nil {
				return errOperationConflict
			}
			if err := applyOperationReview(item, row.Action.Baseline, signal, now); err != nil {
				return err
			}
		case "learn":
			if !row.CanLearn {
				return errOperationConflict
			}
			if note == "" || validateMemoryContent("operation", note) != nil {
				return ErrInvalidParam
			}
			item.Lesson = note
		case "forget":
			if !row.CanForget {
				return errOperationConflict
			}
			item.Lesson = ""
		case "reopen":
			if !row.CanReopen {
				return errOperationConflict
			}
			fresh, e := newOperation(k, signal, "open", now)
			if e != nil {
				return e
			}
			if item.Comparison == "improved" {
				fresh.Lesson, item.Lesson = item.Lesson, ""
			}
			replacement = &fresh
			item.IsCurrent = false
		default:
			return ErrInvalidParam
		}
		n, e := svc.m.UpdateOperationTx(tx, k, item)
		if e != nil {
			return e
		}
		if n != 1 {
			return errOperationConflict
		}
		if e := svc.syncOperationToolTx(tx, k, item, req.Action); e != nil {
			return e
		}
		if replacement != nil {
			return svc.m.CreateOperationTx(tx, replacement)
		}
		return nil
	})
	return operationError(err)
}

// 只汇总本轮仍能读取的来源与指标。同一行动内每个角色最多一票，结果不表示因果关系。
func operationContributions(outcomes []aimodel.OperationOutcome, rows []OperationRow, allowed map[string]bool) []OperationContribution {
	visible := make(map[string]string)
	for _, row := range rows {
		signal := row.Signal
		if allowed[signal.Source] && (signal.Status == "success" || signal.Status == "empty") {
			visible[signal.Metric] = signal.Source
		}
	}
	byExpert := map[string]OperationContribution{}
	for _, outcome := range outcomes {
		if outcome.Source == "" || visible[outcome.Metric] != outcome.Source {
			continue
		}
		entry := byExpert[outcome.Expert]
		entry.Expert = outcome.Expert
		switch outcome.Comparison {
		case "improved":
			entry.Improved += outcome.Count
		case "unchanged":
			entry.Unchanged += outcome.Count
		case "worse":
			entry.Worse += outcome.Count
		case "incomparable":
			entry.Incomparable += outcome.Count
		default:
			continue
		}
		byExpert[outcome.Expert] = entry
	}
	var result []OperationContribution
	for _, role := range append(slices.Clone(operationExperts), "") {
		if entry, ok := byExpert[role]; ok {
			result = append(result, entry)
		}
	}
	return result
}

func applyOperationReview(item *aimodel.Operation, base, signal OperationSignal, now time.Time) error {
	raw, err := json.Marshal(signal)
	if err != nil {
		return err
	}
	item.Comparison, item.Reason = compareOperation(base, signal, *item.HandledAt, now)
	if item.State == "handled" || item.Comparison != "improved" {
		item.Lesson = ""
	}
	latest := string(raw)
	item.Latest, item.CheckedAt, item.State = &latest, &now, "reviewed"
	return nil
}

// 重新立项可参考上轮经验。已复查的行动必须在本次巡检时仍有改善。
func operationLesson(k aimodel.ToolScope, item *aimodel.Operation, base, current OperationSignal, now time.Time) string {
	if item.Lesson == "" || validateMemoryContent("operation", item.Lesson) != nil {
		return ""
	}
	if item.State == "open" {
		return item.Lesson
	}
	if activeReview(k, item) {
		if comparison, _ := compareOperation(base, current, *item.HandledAt, now); comparison == "improved" {
			return item.Lesson
		}
	}
	return ""
}
