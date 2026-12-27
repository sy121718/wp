package aiservice

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

const reviewPrefix = "my_review_"

var errReviewDenied = enums.AuthError(enums.ErrPermissionDenied)

func reviewMetric(key string) (string, string) {
	metric, ok := strings.CutPrefix(key, reviewPrefix)
	if !ok {
		return "", ""
	}
	for _, def := range operationMetrics {
		if metric == def.metric {
			return def.source, def.metric
		}
	}
	return "", ""
}

func activeReview(k aimodel.ToolScope, item *aimodel.Operation) bool {
	if item == nil || k.OwnerID <= 0 || k.ProjectID == "" {
		return false
	}
	source, metric := reviewMetric(reviewPrefix + item.Metric)
	return metric != "" && source == item.Source && item.OwnerID == k.OwnerID && item.ProjectID == k.ProjectID && item.SiteID == k.SiteID &&
		item.IsCurrent && item.State == "reviewed" && item.Comparison == "improved" && item.HandledAt != nil && item.Latest != nil &&
		strings.TrimSpace(item.Lesson) != "" && validateMemoryContent("operation", item.Lesson) == nil
}

// 与行动变更处于同一事务。明确认可只产生建议，重新立项必须重新获得授权。
func (svc *Service) syncOperationToolTx(tx *gorm.DB, k aimodel.ToolScope, item *aimodel.Operation, action string) error {
	key := reviewPrefix + item.Metric
	switch action {
	case "learn":
		if !activeReview(k, item) {
			return errOperationConflict
		}
		digest := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d", item.ID, item.Version+1)))
		return svc.m.ProposeReviewToolTx(tx, k, key, fmt.Sprintf("%x", digest))
	case "recheck":
		if activeReview(k, item) {
			return nil
		}
		fallthrough
	case "forget", "reopen":
		return svc.m.RetireReviewToolTx(tx, k, key)
	}
	return nil
}

func emptyToolArgs(raw string) bool {
	return len(raw) <= 1024 && strings.HasPrefix(strings.TrimSpace(raw), "{") && json.Unmarshal([]byte(raw), &struct{}{}, json.RejectUnknownMembers(true)) == nil
}

func (svc *Service) activeReviewTools(ctx context.Context, k aimodel.ToolScope, rows []aimodel.ReusableTool) (map[string]aimodel.Operation, error) {
	if !slices.ContainsFunc(rows, func(r aimodel.ReusableTool) bool {
		_, metric := reviewMetric(r.ToolKey)
		return r.State != "ignored" && metric != ""
	}) {
		return nil, nil
	}
	items, err := rls.InProjectScopeTx(ctx, svc.m.DB(ctx), k.ProjectID, func(tx *gorm.DB) ([]aimodel.Operation, error) {
		return aimodel.OperationsTx(tx, k)
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]aimodel.Operation)
	for _, item := range items {
		if activeReview(k, &item) {
			out[reviewPrefix+item.Metric] = item
		}
	}
	return out, nil
}

// 按经营行动、工具的顺序加锁，与撤销经验和重新立项的写入顺序一致。
func lockReview(tx *gorm.DB, k aimodel.ToolScope, row ManagedTool) (*aimodel.Operation, error) {
	item, err := aimodel.LockOperationTx(tx, k, row.operationID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errManagerConflict
	}
	if err != nil {
		return nil, err
	}
	if !activeReview(k, item) || item.Metric != row.Metric || item.Version != row.operationVersion || row.ToolKey != reviewPrefix+item.Metric {
		return nil, errManagerConflict
	}
	return item, nil
}

func (svc *Service) decideReviewTool(ctx context.Context, k aimodel.ToolScope, row ManagedTool, next string) error {
	return rls.InProjectScope(ctx, svc.m.DB(ctx), k.ProjectID, func(tx *gorm.DB) error {
		if _, err := lockReview(tx, k, row); err != nil {
			return err
		}
		return managerWriteResult(svc.m.DecideToolTx(tx, k, row.ToolKey, row.State, next, row.Version))
	})
}

type OperationReview struct {
	Current    OperationSignal  `json:"current"`
	Baseline   *OperationSignal `json:"baseline,omitempty"`
	Experience string           `json:"experience,omitempty"`
	Comparison string           `json:"comparison"`
}

// 仅当当时和本次同口径复核均获改善，才附带经验及其基线。输出仅限指标，不含操作笔记和其他业务记录。
func reviewEvidence(item *aimodel.Operation, current OperationSignal, now time.Time) (*OperationReview, error) {
	base, err := operationSignal(item.Baseline, item)
	if err != nil {
		return nil, err
	}
	latest, err := operationSignal(*item.Latest, item)
	if err != nil {
		return nil, err
	}
	last, _ := compareOperation(base, latest, *item.HandledAt, now)
	live, _ := compareOperation(base, current, *item.HandledAt, now)
	evidence := &OperationReview{Current: current, Comparison: live}
	if last == "improved" && live == "improved" {
		evidence.Baseline = &base
		evidence.Experience = item.Lesson
	}
	return evidence, nil
}

// 工具抽屉和对话共享同一条只读路径，不把试用当成行动复查或经验授权。
func (p *OpenAPIToolProvider) ReviewTool(ctx context.Context, uid int64, req *aidto.ReviewToolReq) (*OperationReview, error) {
	if _, metric := reviewMetric(req.ToolKey); req.ProjectID == "" || metric == "" {
		return nil, ErrInvalidParam
	}
	out, err := p.managedTools(ctx, uid, req.ManagerScope, false, false)
	if err != nil {
		return nil, err
	}
	for _, row := range out.Tools {
		if row.ToolKey == req.ToolKey && row.Version == req.Version && row.State == "enabled" && row.Allowed && row.Metric != "" {
			return p.readReview(ctx, out.Scope, row)
		}
	}
	return nil, errManagerConflict
}

func (p *OpenAPIToolProvider) readReview(ctx context.Context, k aimodel.ToolScope, row ManagedTool) (*OperationReview, error) {
	current := rescanOperation(context.WithValue(ctx, turnKey{}, taskTurn{}), p, k.OwnerID, k.ProjectID, k.SiteID, row.Metric)
	switch current.Status {
	case "forbidden", "skipped":
		return nil, errReviewDenied
	case "success", "empty":
	default:
		return nil, errOperationNoData
	}
	allowed, err := p.operationAllowed(ctx, k, http.MethodGet, row.Path)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, errReviewDenied
	}
	svc := p.getAssistant()
	return rls.InProjectScopeTx(ctx, svc.m.DB(ctx), k.ProjectID, func(tx *gorm.DB) (*OperationReview, error) {
		item, e := lockReview(tx, k, row)
		if e != nil {
			return nil, e
		}
		evidence, e := reviewEvidence(item, current, time.Now().UTC())
		if e != nil {
			return nil, e
		}
		return evidence, managerWriteResult(svc.m.RecordToolUseTx(tx, k, row.ToolKey, row.Version))
	})
}

func (p *OpenAPIToolProvider) runReviewTool(ctx context.Context, k aimodel.ToolScope, row ManagedTool) (ToolRunResult, error) {
	result, err := p.readReview(ctx, k, row)
	if errors.Is(err, errManagerConflict) || errors.Is(err, errReviewDenied) {
		return ToolRunResult{Status: aienums.ToolCallStatusForbidden, Text: "Review unavailable."}, nil
	}
	if errors.Is(err, errOperationNoData) {
		return ToolRunResult{Status: aienums.ToolCallStatusFailed, Text: "Review failed."}, nil
	}
	if err != nil {
		return ToolRunResult{}, err
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return ToolRunResult{}, err
	}
	return ToolRunResult{Status: aienums.ToolCallStatusOK, Text: WrapUntrustedData(row.ToolKey, string(raw))}, nil
}
