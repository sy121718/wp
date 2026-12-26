package pubservice

import (
	"context"
	json "go_wp/pkg/jsonx"
	"strconv"
	"strings"

	publish "go_wp/pkg/publish"
	"time"

	pubdto "go_wp/internal/module/publication/dto"
	pubenums "go_wp/internal/module/publication/enums"
	pubmodel "go_wp/internal/module/publication/model"
	"gorm.io/gorm"
)

func (s *Service) RollbackReceipts(ctx context.Context) (count int64, err error) {
	return s.model.RollbackPendingReceipts(ctx, time.Now().UTC())
}

func receiptAction(action, fallback string) string {
	if strings.TrimSpace(action) == "" {
		return fallback
	}
	return action
}

var errRouteOccupied = pubmodel.ErrRouteOccupied

type receiptPayload struct {
	To string `json:"to,omitempty"`
}

const publishReceiptAction = "switch_active"

type publishReceiptData struct {
	BatchID   string `json:"batchId,omitempty"`
	BatchSize int    `json:"batchSize,omitempty"`

	ProjectID      string `json:"projectId,omitempty"`
	SiteID         string `json:"siteId,omitempty"`
	Lang           string `json:"lang,omitempty"`
	OldPath        string `json:"oldPath,omitempty"`
	Redirect       bool   `json:"redirect,omitempty"`
	EntityType     string `json:"entityType,omitempty"`
	EntityID       string `json:"entityId,omitempty"`
	TargetRevision int64  `json:"targetRevision,omitzero"`

	CapturedInputVersion int64 `json:"capturedInputVersion,omitzero"`

	OldPaths []string `json:"oldPaths,omitempty"`

	SuccessfulReceipts map[string]string `json:"successfulReceipts,omitempty"`

	FromReceiptID string `json:"fromReceiptId,omitempty"`

	PathArtifacts map[string]pubdto.ReceiptPathIdentity `json:"pathArtifacts,omitempty"`

	BusinessCommitted bool `json:"businessCommitted,omitempty"`
}

func normalizeReceiptLinks(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for lang, id := range in {
		v := strings.TrimSpace(id)
		if v == "" {
			continue
		}
		out[lang] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func toArtifactOptional(action string) bool {
	switch strings.TrimSpace(action) {
	case pubdto.ReceiptActionUpdateURL, pubdto.ReceiptActionDeactivate, pubdto.ReceiptActionWithdrawTarget, pubdto.ReceiptActionRetireLocales:
		return true
	default:
		return false
	}
}

func normalizePathIdentities(in map[string]pubdto.ReceiptPathIdentity) map[string]pubdto.ReceiptPathIdentity {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]pubdto.ReceiptPathIdentity, len(in))
	for raw, id := range in {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		clean := pubdto.ReceiptPathIdentity{
			ArtifactID: strings.TrimSpace(id.ArtifactID),
			ReceiptID:  strings.TrimSpace(id.ReceiptID),
			Locator:    strings.TrimSpace(id.Locator),
		}
		if clean.ArtifactID == "" && clean.ReceiptID == "" && clean.Locator == "" {
			continue
		}
		out[path] = clean
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func deactivationOwnerRejected(owner pubdto.ReceiptOwner, projectID string) bool {
	sourceType := strings.TrimSpace(owner.SourceType)
	sourceID := strings.TrimSpace(owner.SourceID)
	switch sourceType {
	case pubdto.ReceiptSourcePage, pubdto.ReceiptSourcePresentation:
		return false
	case pubdto.ReceiptSourceProject:
		return sourceID == "" || sourceID != strings.TrimSpace(projectID)
	default:
		return true
	}
}

func receiptOwnerOf(req *pubdto.BeginPublishReceiptReq) (routeOwner, error) {
	owner := req.Owner
	if owner == nil || owner.IsZero() {
		return parseRouteOwner(req.PageID, req.PresentationID)
	}
	sourceType := strings.TrimSpace(owner.SourceType)
	sourceID := strings.TrimSpace(owner.SourceID)
	if sourceType != pubdto.ReceiptSourceProject {
		return routeOwner{}, pubenums.Err(pubenums.ErrInvalidParam)
	}
	action := receiptAction(req.Action, publishReceiptAction)
	if action != pubdto.ReceiptActionDeactivate && action != pubdto.ReceiptActionWithdrawTarget && action != pubdto.ReceiptActionRetireLocales {
		return routeOwner{}, pubenums.Err(pubenums.ErrInvalidParam)
	}
	if strings.TrimSpace(req.PageID) != "" || strings.TrimSpace(req.PresentationID) != "" {
		return routeOwner{}, pubenums.Err(pubenums.ErrInvalidParam)
	}
	if sourceID == "" || sourceID != strings.TrimSpace(req.ProjectID) {
		return routeOwner{}, pubenums.Err(pubenums.ErrInvalidParam)
	}

	return routeOwner{projectID: sourceID}, nil
}

func (s *Service) BeginPublishReceipt(ctx context.Context, req *pubdto.BeginPublishReceiptReq) (receiptID string, err error) {
	return s.beginReceipt(ctx, nil, req)
}

// BeginPublishReceiptTx 将待执行回执与业务账本放在同一事务，回滚时不留下孤立意图。
func (s *Service) BeginPublishReceiptTx(ctx context.Context, tx *gorm.DB, req *pubdto.BeginPublishReceiptReq) (string, error) {
	if tx == nil {
		return "", errTxRequired
	}
	return s.beginReceipt(ctx, tx, req)
}

func (s *Service) beginReceipt(ctx context.Context, tx *gorm.DB, req *pubdto.BeginPublishReceiptReq) (string, error) {
	if req == nil || strings.TrimSpace(req.Path) == "" {
		return "", pubenums.Err(pubenums.ErrInvalidParam)
	}
	action := receiptAction(req.Action, publishReceiptAction)
	to := strings.TrimSpace(req.ToArtifactID)

	if to == "" && !toArtifactOptional(action) {
		return "", pubenums.Err(pubenums.ErrInvalidParam)
	}
	owner, perr := receiptOwnerOf(req)
	if perr != nil {
		return "", perr
	}

	captured := req.CapturedInputVersion
	if captured < 0 {
		captured = 0
	}
	if (req.BatchID != "" || req.BatchSize != 0) && (tx == nil || req.BatchID == "" || req.BatchSize < 1) {
		return "", pubenums.Err(pubenums.ErrInvalidParam)
	}
	data, merr := json.Marshal(publishReceiptData{
		BatchID: req.BatchID, BatchSize: req.BatchSize,
		ProjectID:            strings.TrimSpace(req.ProjectID),
		SiteID:               strings.TrimSpace(req.SiteID),
		Lang:                 strings.TrimSpace(req.Lang),
		OldPath:              strings.TrimSpace(req.OldPath),
		OldPaths:             publish.NormalizePathList(req.OldPaths),
		Redirect:             req.Redirect,
		EntityType:           strings.TrimSpace(req.EntityType),
		EntityID:             strings.TrimSpace(req.EntityID),
		TargetRevision:       req.TargetRevision,
		CapturedInputVersion: captured,
		SuccessfulReceipts:   normalizeReceiptLinks(req.SuccessfulReceipts),
		FromReceiptID:        strings.TrimSpace(req.FromReceiptID),
		PathArtifacts:        normalizePathIdentities(req.PathArtifacts),
	})
	if merr != nil {
		return "", merr
	}
	entity := &pubmodel.ReceiptEntity{
		SourceType:   owner.sourceType(),
		SourceID:     owner.sourceID(),
		Action:       action,
		Path:         req.Path,
		ReceiptState: pubmodel.ReceiptPending,
		ReceiptData:  data,
		CreateTime:   time.Now().UTC(),
	}
	if to != "" {
		entity.ToArtifact = &to
	}
	if id := strings.TrimSpace(req.FromArtifactID); id != "" {
		entity.FromArtifact = &id
	}
	var err error
	if tx != nil {
		err = s.model.CreateReceiptTx(ctx, tx, entity)
	} else {
		err = s.model.CreateReceipt(ctx, entity)
	}
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(entity.ID, 10), nil
}

func (s *Service) CompletePublishReceipt(ctx context.Context, receiptID string) (err error) {
	return s.finishReceipt(ctx, receiptID, pubmodel.ReceiptCommitted)
}

func (s *Service) AbortPublishReceipt(ctx context.Context, receiptID string) (err error) {
	return s.finishReceipt(ctx, receiptID, pubmodel.ReceiptRolledBack)
}

func (s *Service) LockRollbackReceiptTx(ctx context.Context, tx *gorm.DB, instanceID, receiptID string) (*pubdto.PendingReceiptResp, error) {
	id, err := strconv.ParseInt(receiptID, 10, 64)
	if err != nil || id <= 0 || instanceID == "" {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	row, err := s.model.LockRollbackReceiptTx(ctx, tx, instanceID, id)
	if err != nil || row == nil {
		return nil, err
	}
	item := pendingReceiptRespOf(*row)
	return &item, nil
}

func (s *Service) AbortRollbackReceiptTx(ctx context.Context, tx *gorm.DB, instanceID, receiptID string) error {
	id, err := strconv.ParseInt(receiptID, 10, 64)
	if err != nil || id <= 0 || instanceID == "" {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.AbortRollbackReceiptTx(ctx, tx, instanceID, id, time.Now().UTC())
}

func (s *Service) finishReceipt(ctx context.Context, receiptID, state string) (err error) {
	id := strings.TrimSpace(receiptID)
	if id == "" {
		return nil
	}
	rid, perr := strconv.ParseInt(id, 10, 64)
	if perr != nil {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.FinishPendingReceipt(ctx, rid, state, time.Now().UTC())
}

func (s *Service) MarkDeactivationCommittedTx(ctx context.Context, tx *gorm.DB, owner pubdto.ReceiptOwner,
	projectID, receiptID string, pathArtifacts map[string]pubdto.ReceiptPathIdentity) error {
	if tx == nil || owner.IsZero() || deactivationOwnerRejected(owner, projectID) {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	rid, perr := strconv.ParseInt(strings.TrimSpace(receiptID), 10, 64)
	if perr != nil || rid <= 0 {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.MarkDeactivationCommittedTx(tx, owner, projectID, rid, pathArtifacts)
}

func (s *Service) LoadDeactivationReceiptTx(ctx context.Context, tx *gorm.DB, owner pubdto.ReceiptOwner,
	projectID, receiptID string) (row *pubmodel.ReceiptEntity, err error) {
	if tx == nil || owner.IsZero() || deactivationOwnerRejected(owner, projectID) {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	rid, perr := strconv.ParseInt(strings.TrimSpace(receiptID), 10, 64)
	if perr != nil || rid <= 0 {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.LoadDeactivationReceiptTx(tx, owner, projectID, rid)
}

func (s *Service) ReceiptAttemptVerdictTx(ctx context.Context, tx *gorm.DB, links map[string]string,
	ownedLangs map[string]string) (pubdto.ReceiptAttemptVerdict, error) {
	return s.model.ReceiptAttemptVerdictTx(tx, links, ownedLangs)
}

func (s *Service) ListPendingReceipts(ctx context.Context) (list []pubdto.PendingReceiptResp, err error) {
	rows, lerr := s.model.ListPendingReceipts(ctx)
	if lerr != nil {
		return nil, lerr
	}
	return pendingReceiptResps(rows), nil
}

func (s *Service) ClaimPendingReceipts(ctx context.Context, req *pubdto.ReceiptsQueryReq) (list []pubdto.PendingReceiptResp, err error) {
	limit := 0
	if req != nil {
		limit = req.Limit
	}
	if limit <= 0 {
		return nil, nil
	}
	rows, cerr := s.model.ClaimPendingReceipts(ctx, req.SourceType, req.Actions, limit)
	if cerr != nil {
		return nil, cerr
	}
	return pendingReceiptResps(rows), nil
}

func (s *Service) CountPendingReceipts(ctx context.Context, req *pubdto.ReceiptsQueryReq) (n int64, err error) {
	sourceType, actions := "", []string(nil)
	if req != nil {
		sourceType, actions = req.SourceType, req.Actions
	}
	return s.model.CountPendingReceipts(ctx, sourceType, actions)
}

func pendingReceiptResps(rows []pubmodel.ReceiptEntity) []pubdto.PendingReceiptResp {
	list := make([]pubdto.PendingReceiptResp, 0, len(rows))
	for i := range rows {
		list = append(list, pendingReceiptRespOf(rows[i]))
	}
	return list
}

func pendingReceiptRespOf(row pubmodel.ReceiptEntity) pubdto.PendingReceiptResp {
	var data publishReceiptData
	if len(row.ReceiptData) > 0 {
		_ = json.Unmarshal(row.ReceiptData, &data)
	}
	item := pubdto.PendingReceiptResp{
		BatchID: data.BatchID, BatchSize: data.BatchSize,
		ID: strconv.FormatInt(row.ID, 10), SourceType: row.SourceType, SourceID: row.SourceID,
		ProjectID: data.ProjectID, SiteID: data.SiteID, Lang: data.Lang, Path: row.Path, Action: row.Action,
		OldPath: data.OldPath, OldPaths: data.OldPaths, Redirect: data.Redirect,
		EntityType: data.EntityType, EntityID: data.EntityID, TargetRevision: data.TargetRevision,

		CapturedInputVersion: data.CapturedInputVersion,
		SuccessfulReceipts:   data.SuccessfulReceipts,
		FromReceiptID:        data.FromReceiptID,
		PathArtifacts:        data.PathArtifacts,
		BusinessCommitted:    data.BusinessCommitted,
		CreatedAt:            row.CreateTime.Format(time.RFC3339Nano),
	}
	if row.FromArtifact != nil {
		item.FromArtifactID = *row.FromArtifact
	}
	if row.ToArtifact != nil {
		item.ToArtifactID = *row.ToArtifact
	}
	return item
}

// LockReceiptBatchTx 在实际处理的事务内重新锁定整批，领取页只用于发现批次。
func (s *Service) LockReceiptBatchTx(ctx context.Context, tx *gorm.DB, batchID string) ([]pubdto.PendingReceiptResp, error) {
	if batchID == "" {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	rows, err := s.model.LockReceiptBatchTx(ctx, tx, batchID)
	if err != nil {
		return nil, err
	}
	items := pendingReceiptResps(rows)
	for _, item := range items {
		if item.BatchID != batchID || item.BatchSize != len(items) {
			return nil, pubmodel.ErrReceiptNotPending
		}
	}
	return items, nil
}

// FinishReceiptBatchTx 将仍有效的成员结案，已被新账本替代的成员同时退回。
func (s *Service) FinishReceiptBatchTx(ctx context.Context, tx *gorm.DB, batchID string, size int, replaced []string) error {
	if batchID == "" || size < 1 {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.FinishReceiptBatchTx(ctx, tx, batchID, size, replaced, time.Now().UTC())
}

// PageCommits 从当前工程和站点的成功发布记录中读取一批变更，时间相同以回执序号续取。
func (s *Service) PageCommits(ctx context.Context, project, site string, at time.Time, id int64) ([]pubmodel.PageCommit, error) {
	if strings.TrimSpace(project) == "" || strings.TrimSpace(site) == "" || at.IsZero() || id < 0 {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.PageCommits(ctx, project, site, at, id, 32)
}
