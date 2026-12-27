package pubmodel

import (
	"context"
	"database/sql"
	"errors"
	"go_wp/pkg/database"
	"strconv"
	"strings"
	"time"

	pubenums "go_wp/internal/module/publication/enums"
	json "go_wp/pkg/jsonx"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go_wp/pkg/rls"
)

const (
	tableNamePageRoutes = "page_routes"
	tableNameReceipts   = "publication_receipts"
)

const (
	RouteReserved = "reserved"
	RouteActive   = "active"
	RouteRedirect = "redirect"
)

const (
	ReceiptPending    = "pending"
	ReceiptCommitted  = "committed"
	ReceiptRolledBack = "rolled_back"
)

type RouteEntity struct {
	ProjectID      string    `gorm:"column:project_id;not null"`
	SiteID         string    `gorm:"column:site_id;primaryKey"`
	Path           string    `gorm:"column:path;primaryKey"`
	PageID         *string   `gorm:"column:page_id"`
	PresentationID *string   `gorm:"column:presentation_id"`
	RouteKind      string    `gorm:"column:route_kind;not null"`
	ArtifactID     *string   `gorm:"column:artifact_id"`
	UpdatedAt      time.Time `gorm:"column:update_time;not null"`
}

func (RouteEntity) TableName() string { return tableNamePageRoutes }

type ReceiptEntity struct {
	ID           int64           `gorm:"column:id;primaryKey"`
	SourceType   string          `gorm:"column:source_type;not null"`
	SourceID     string          `gorm:"column:source_id;not null"`
	Action       string          `gorm:"column:action;not null"`
	Path         string          `gorm:"column:path;not null"`
	FromArtifact *string         `gorm:"column:from_artifact_id"`
	ToArtifact   *string         `gorm:"column:to_artifact_id"`
	ReceiptState string          `gorm:"column:receipt_state;not null"`
	ReceiptData  json.RawMessage `gorm:"column:receipt_data;type:jsonb;not null"`
	CreateTime   time.Time       `gorm:"column:create_time;not null"`
	CompletedAt  *time.Time      `gorm:"column:completed_at"`
}

func (ReceiptEntity) TableName() string { return tableNameReceipts }

type Model struct {
	db *gorm.DB
}

func NewPublicationModel(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) RouteDB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&RouteEntity{})
}

func (m *Model) ReceiptDB(ctx context.Context) *gorm.DB {
	return m.db.WithContext(ctx).Model(&ReceiptEntity{})
}

func (m *Model) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	_, err := database.WithTx(ctx, m.db, func(tx *gorm.DB) (struct{}, error) {
		return struct{}{}, fn(tx)
	})
	return err
}

func (m *Model) ListActivePaths(ctx context.Context, projectID, siteID string) (paths []string, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&RouteEntity{}).
			Where("project_id = ? AND site_id = ? AND route_kind = ? AND enabled", projectID, siteID, RouteActive).
			Order("path ASC").
			Pluck("path", &paths).Error
	})
	return paths, err
}

// AuditRoute 是本站已启用内容页及重定向的只读投影。
type AuditRoute struct {
	Path           string `gorm:"column:path"`
	RouteKind      string `gorm:"column:route_kind"`
	RedirectTarget string `gorm:"column:redirect_target"`
	RedirectStatus int    `gorm:"column:redirect_status"`
}

func (m *Model) ListAuditRoutes(ctx context.Context, projectID, siteID string) (routes []AuditRoute, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&RouteEntity{}).Select("path", "route_kind", "redirect_target", "redirect_status").
			Where("project_id = ? AND site_id = ? AND enabled AND route_kind IN ?", projectID, siteID, []string{RouteActive, RouteRedirect}).
			Order("path ASC").Find(&routes).Error
	})
	return routes, err
}

func (m *Model) ListRedirectPaths(ctx context.Context, projectID string) (paths []string, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&RouteEntity{}).
			Where("project_id = ? AND route_kind = ?", projectID, RouteRedirect).
			Order("path ASC").
			Pluck("path", &paths).Error
	})
	return paths, err
}

func (m *Model) ListActiveRoutes(ctx context.Context, projectID string) (routes []RouteEntity, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&RouteEntity{}).
			Where("project_id = ? AND route_kind = ?", projectID, RouteActive).
			Order("site_id ASC, path ASC").
			Find(&routes).Error
	})
	return routes, err
}

// ListActiveRoutesBySite 按站点维度精确列出本站点全部 active 路由（按路径升序）。
func (m *Model) ListActiveRoutesBySite(ctx context.Context, projectID, siteID string) (routes []RouteEntity, err error) {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return nil, errSiteIDRequired
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&RouteEntity{}).
			Where("project_id = ? AND site_id = ? AND route_kind = ?", projectID, sid, RouteActive).
			Order("path ASC").
			Find(&routes).Error
	})
	return routes, err
}

var errSiteIDRequired = errors.New("publication: site_id 不能为空")

func (m *Model) GetRoute(ctx context.Context, projectID, path string) (e *RouteEntity, err error) {
	return m.getRoute(ctx, projectID, "", path)
}

// GetRouteForSite 按站点维度 (site_id, path) 精确读取路由记录。
func (m *Model) GetRouteForSite(ctx context.Context, projectID, siteID, path string) (e *RouteEntity, err error) {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return nil, errSiteIDRequired
	}
	return m.getRoute(ctx, projectID, sid, path)
}

func (m *Model) getRoute(ctx context.Context, projectID, siteID, path string) (e *RouteEntity, err error) {
	e = &RouteEntity{}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&RouteEntity{}).
			Where("project_id = ? AND path = ?", projectID, path)
		if siteID != "" {
			q = q.Where("site_id = ?", siteID)
		}
		return q.First(e).Error
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}

func (m *Model) RouteOwnerTx(ctx context.Context, tx *gorm.DB, projectID, path string) (*RouteEntity, error) {
	return m.routeOwnerTx(ctx, tx, projectID, "", path)
}

// RouteOwnerForSiteTx 在调用方事务内按站点维度 (site_id, path) 精确查询路由归属。
func (m *Model) RouteOwnerForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (*RouteEntity, error) {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return nil, errSiteIDRequired
	}
	return m.routeOwnerTx(ctx, tx, projectID, sid, path)
}

func (m *Model) routeOwnerTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (*RouteEntity, error) {
	e := &RouteEntity{}
	q := tx.WithContext(ctx).Model(&RouteEntity{}).
		Where("project_id = ? AND path = ?", projectID, path)
	if siteID != "" {
		q = q.Where("site_id = ?", siteID)
	}
	if err := q.First(e).Error; err != nil {
		return nil, err
	}
	return e, nil
}

// RouteOwnersTx 在调用方事务内批量查询多条路径的当前归属路由（path -> *RouteEntity）。
func (m *Model) RouteOwnersTx(ctx context.Context, tx *gorm.DB, projectID string, paths []string) (map[string]*RouteEntity, error) {
	return m.routeOwnersTx(ctx, tx, projectID, "", paths)
}

// RouteOwnersForSiteTx 在调用方事务内按站点维度批量查询多条路径的当前归属路由（path -> *RouteEntity）。
func (m *Model) RouteOwnersForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, paths []string) (map[string]*RouteEntity, error) {
	if len(paths) == 0 {
		return map[string]*RouteEntity{}, nil
	}
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return nil, errSiteIDRequired
	}
	return m.routeOwnersTx(ctx, tx, projectID, sid, paths)
}

func (m *Model) routeOwnersTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, paths []string) (map[string]*RouteEntity, error) {
	out := make(map[string]*RouteEntity, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	q := tx.WithContext(ctx).Model(&RouteEntity{}).
		Where("project_id = ? AND path IN ?", projectID, paths)
	if siteID != "" {
		q = q.Where("site_id = ?", siteID)
	}
	var rows []*RouteEntity
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r != nil {
			out[r.Path] = r
		}
	}
	return out, nil
}

func (m *Model) ListRoutePathsByPage(ctx context.Context, projectID, pageID string) (paths []string, err error) {
	paths = []string{}

	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.WithContext(ctx).Model(&RouteEntity{}).
			Where("project_id = ? AND page_id = ? AND route_kind IN ?",
				projectID, pageID, []string{RouteActive, RouteRedirect}).
			Pluck("path", &paths).Error
	})
	if err != nil {
		return nil, err
	}
	return paths, nil
}

func (m *Model) ListRoutePathsByPresentation(ctx context.Context, projectID, presentationID string) (paths []string, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var readErr error
		paths, readErr = m.ListRoutePathsByPresentationTx(ctx, tx, projectID, presentationID)
		return readErr
	})
	if err != nil {
		return nil, err
	}
	return paths, nil
}

// ListRoutePathsByPresentationTx 在实例锁保护下读取要撤销的入口和重定向。
func (m *Model) ListRoutePathsByPresentationTx(ctx context.Context, tx *gorm.DB, projectID, presentationID string) ([]string, error) {
	paths := []string{}
	err := tx.WithContext(ctx).Model(&RouteEntity{}).
		Where("project_id = ? AND presentation_id = ? AND route_kind IN ?", projectID, presentationID, []string{RouteActive, RouteRedirect}).
		Pluck("path", &paths).Error
	return paths, err
}

func (m *Model) DeleteRoutesByPresentation(ctx context.Context, projectID, presentationID string) error {
	return rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return m.deleteRoutesByPresentationScope(tx.WithContext(ctx), projectID, presentationID).
			Delete(&RouteEntity{}).Error
	})
}

func (m *Model) IsPathOccupied(ctx context.Context, projectID, siteID, path, excludePageID, excludePresentationID string) (occupied bool, err error) {
	var foreign int64

	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.WithContext(ctx).Model(&RouteEntity{}).Where("project_id = ? AND path = ?", projectID, path)
		if sid := strings.TrimSpace(siteID); sid != "" {
			q = q.Where("site_id = ?", sid)
		}
		if exclude := strings.TrimSpace(excludePageID); exclude != "" {
			q = q.Where("(page_id IS NULL OR page_id <> ?)", exclude)
		}
		if exclude := strings.TrimSpace(excludePresentationID); exclude != "" {
			q = q.Where("(presentation_id IS NULL OR presentation_id <> ?)", exclude)
		}
		return q.Count(&foreign).Error
	})
	if err != nil {
		return false, err
	}
	return foreign > 0, nil
}

func (m *Model) ListPendingReceipts(ctx context.Context) (list []ReceiptEntity, err error) {
	err = m.ReceiptDB(ctx).Where("receipt_state = ?", ReceiptPending).Order("create_time ASC").Find(&list).Error
	return list, err
}

func (m *Model) pendingReceiptsQuery(ctx context.Context, sourceType string, actions []string) *gorm.DB {
	q := m.ReceiptDB(ctx).Where("receipt_state = ?", ReceiptPending)
	if s := strings.TrimSpace(sourceType); s != "" {
		q = q.Where("source_type = ?", s)
	}
	if len(actions) > 0 {
		q = q.Where("action IN ?", actions)
	}
	return q
}

func (m *Model) ClaimPendingReceipts(ctx context.Context, sourceType string, actions []string, limit int) (list []ReceiptEntity, err error) {
	if limit <= 0 {
		return nil, nil
	}
	list, err = database.WithTx(ctx, m.db, func(tx *gorm.DB) ([]ReceiptEntity, error) {
		rows := make([]ReceiptEntity, 0, limit)
		q := tx.Model(&ReceiptEntity{}).Where("receipt_state = ?", ReceiptPending)
		if s := strings.TrimSpace(sourceType); s != "" {
			q = q.Where("source_type = ?", s)
		}
		if len(actions) > 0 {
			q = q.Where("action IN ?", actions)
		}
		if qerr := q.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Order("create_time ASC").Limit(limit).Find(&rows).Error; qerr != nil {
			return nil, qerr
		}
		return rows, nil
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (m *Model) ReceiptStatesTx(tx *gorm.DB, ids map[string]string) (map[string]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	wanted := make([]int64, 0, len(ids))
	strOf := make(map[int64]string, len(ids))
	for _, raw := range ids {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			continue
		}
		wanted = append(wanted, id)
		strOf[id] = v
	}
	if len(wanted) == 0 {
		return nil, nil
	}
	var rows []struct {
		ID    int64  `gorm:"column:id"`
		State string `gorm:"column:receipt_state"`
	}
	db := tx
	if db == nil {
		db = m.db
	}
	if err := db.WithContext(context.Background()).Model(&ReceiptEntity{}).
		Select("id", "receipt_state").Where("id IN ?", wanted).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[strOf[row.ID]] = row.State
	}
	return out, nil
}

type ReceiptAttemptVerdict = pubenums.ReceiptAttemptVerdict

const (
	ReceiptAttemptNoEvidence ReceiptAttemptVerdict = pubenums.ReceiptAttemptNoEvidence
	ReceiptAttemptInProgress ReceiptAttemptVerdict = pubenums.ReceiptAttemptInProgress
	ReceiptAttemptSucceeded  ReceiptAttemptVerdict = pubenums.ReceiptAttemptSucceeded
	ReceiptAttemptFailed     ReceiptAttemptVerdict = pubenums.ReceiptAttemptFailed
)

func (m *Model) ReceiptAttemptVerdictTx(tx *gorm.DB, links map[string]string,
	ownedLangs map[string]string) (ReceiptAttemptVerdict, error) {
	states, err := m.ReceiptStatesTx(tx, links)
	if err != nil {
		return ReceiptAttemptNoEvidence, err
	}
	want := 0
	missing := false
	interim := false
	for lang, raw := range links {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		want++
		st, ok := states[id]
		if !ok {

			missing = true
			continue
		}
		switch st {
		case ReceiptCommitted:
		case ReceiptPending:

			interim = true
			delete(links, lang)
			_ = lang
		default:

			return ReceiptAttemptFailed, nil
		}
	}
	if want == 0 || missing || interim {
		return ReceiptAttemptInProgress, nil
	}

	for lang, raw := range links {
		if owned := strings.TrimSpace(ownedLangs[lang]); owned != "" && owned == strings.TrimSpace(raw) {
			return ReceiptAttemptSucceeded, nil
		}
	}
	return ReceiptAttemptFailed, nil
}

func (m *Model) CountPendingReceipts(ctx context.Context, sourceType string, actions []string) (n int64, err error) {
	err = m.pendingReceiptsQuery(ctx, sourceType, actions).Count(&n).Error
	return n, err
}

func (m *Model) CreateReceipt(ctx context.Context, e *ReceiptEntity) error {
	return m.ReceiptDB(ctx).Create(e).Error
}

var ErrReceiptNotPending = errors.New("publication: 回执已不在 pending 状态")

func (m *Model) MarkDeactivationCommittedTx(tx *gorm.DB, owner pubenums.ReceiptOwner, projectID string,
	id int64, pathArtifacts map[string]pubenums.ReceiptPathIdentity) error {
	if terr := requireRealTx(tx); terr != nil {
		return terr
	}
	if id <= 0 {
		return ErrReceiptNotPending
	}
	if strings.TrimSpace(projectID) == "" {
		return ErrReceiptNotPending
	}
	payload := map[string]any{"businessCommitted": true}
	if len(pathArtifacts) > 0 {
		payload["pathArtifacts"] = pathArtifacts
	}
	encoded, merr := json.Marshal(payload)
	if merr != nil {
		return merr
	}

	result := tx.Model(&ReceiptEntity{}).
		Where("id = ? AND source_type = ? AND source_id = ? AND action IN ? AND receipt_state = ?",
			id, owner.SourceType, owner.SourceID, []string{pubenums.ReceiptActionDeactivate, pubenums.ReceiptActionWithdrawTarget}, ReceiptPending).
		Where("receipt_data->>'projectId' = ?", strings.TrimSpace(projectID)).
		Update("receipt_data", gorm.Expr("receipt_data || ?::jsonb", string(encoded)))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrReceiptNotPending
	}
	return nil
}

func (m *Model) LoadDeactivationReceiptTx(tx *gorm.DB, owner pubenums.ReceiptOwner, projectID string,
	id int64) (e *ReceiptEntity, err error) {
	if terr := requireRealTx(tx); terr != nil {
		return nil, terr
	}
	if owner.IsZero() {
		return nil, errors.New("publication: 下线回执读取必须给出显式 owner")
	}
	if strings.TrimSpace(projectID) == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var row ReceiptEntity

	if err = tx.Model(&ReceiptEntity{}).
		Where("id = ? AND source_type = ? AND source_id = ? AND action IN ?",
			id, owner.SourceType, owner.SourceID, []string{pubenums.ReceiptActionDeactivate, pubenums.ReceiptActionWithdrawTarget}).
		Where("receipt_data->>'projectId' = ?", strings.TrimSpace(projectID)).
		First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func requireRealTx(tx *gorm.DB) error {
	if tx == nil || tx.Statement == nil || tx.Statement.ConnPool == nil {
		return errors.New("publication: 该操作必须在调用方真实事务内执行")
	}
	if err := tx.Error; err != nil {
		return err
	}
	switch conn := tx.Statement.ConnPool.(type) {
	case *sql.Tx:
		if conn == nil {
			return errors.New("publication: 该操作必须在调用方真实事务内执行")
		}
	case *gorm.PreparedStmtTX:
		if conn == nil || conn.Tx == nil {
			return errors.New("publication: 该操作必须在调用方真实事务内执行")
		}
	default:
		return errors.New("publication: 该操作必须在调用方真实事务内执行")
	}
	return nil
}

func (m *Model) RollbackPendingReceipts(ctx context.Context, now time.Time) (int64, error) {
	result := m.ReceiptDB(ctx).
		Where("receipt_state = ? AND receipt_data->>'batchId' IS NULL", ReceiptPending).
		Updates(map[string]any{"receipt_state": ReceiptRolledBack, "completed_at": now})
	return result.RowsAffected, result.Error
}

// rollbackReceipt 只匹配当前实例的单条待处理回滚，不能触及其他动作和批次。
func rollbackReceipt(tx *gorm.DB, instanceID string, id int64) *gorm.DB {
	return tx.Model(&ReceiptEntity{}).Where("id = ? AND source_type = ? AND source_id = ? AND action = ? AND receipt_state = ? AND receipt_data->>'batchId' IS NULL", id, pubenums.ReceiptSourcePresentation, instanceID, pubenums.ReceiptActionRollback, ReceiptPending)
}

func (m *Model) LockRollbackReceiptTx(ctx context.Context, tx *gorm.DB, instanceID string, id int64) (*ReceiptEntity, error) {
	if err := requireRealTx(tx); err != nil {
		return nil, err
	}
	var row ReceiptEntity
	q := rollbackReceipt(tx.WithContext(ctx), instanceID, id).Clauses(clause.Locking{Strength: "UPDATE"}).Limit(1).Find(&row)
	if q.Error != nil || q.RowsAffected == 0 {
		return nil, q.Error
	}
	return &row, nil
}

func (m *Model) AbortRollbackReceiptTx(ctx context.Context, tx *gorm.DB, instanceID string, id int64, now time.Time) error {
	if err := requireRealTx(tx); err != nil {
		return err
	}
	return rollbackReceipt(tx.WithContext(ctx), instanceID, id).Updates(map[string]any{"receipt_state": ReceiptRolledBack, "completed_at": now}).Error
}

func (m *Model) FinishPendingReceipt(ctx context.Context, id int64, state string, now time.Time) error {
	return m.ReceiptDB(ctx).
		Where("id = ? AND receipt_state = ? AND receipt_data->>'batchId' IS NULL", id, ReceiptPending).
		Updates(map[string]any{"receipt_state": state, "completed_at": now}).Error
}

// ListReferencedArtifactIDs 仅查询当前工程的有效引用范围；停用与预留路由仍保留其产物。
func (m *Model) ListReferencedArtifactIDs(ctx context.Context, projectID string) ([]string, error) {
	return rls.InProjectScopeTx(ctx, m.db, projectID, func(tx *gorm.DB) ([]string, error) {
		var ids []string
		err := tx.WithContext(ctx).Model(&RouteEntity{}).Where("project_id = ? AND artifact_id IS NOT NULL", projectID).Distinct().Pluck("artifact_id", &ids).Error
		return ids, err
	})
}

// LockReceiptBatchTx 同一事务内按主键顺序锁定所有成员，不使用领取页的 LIMIT 或 SKIP LOCKED。
func (m *Model) LockReceiptBatchTx(ctx context.Context, tx *gorm.DB, batchID string) ([]ReceiptEntity, error) {
	if err := requireRealTx(tx); err != nil {
		return nil, err
	}
	var rows []ReceiptEntity
	err := tx.WithContext(ctx).Where("receipt_state = ? AND receipt_data->>'batchId' = ?", ReceiptPending, batchID).
		Clauses(clause.Locking{Strength: "UPDATE"}).Order("id").Find(&rows).Error
	return rows, err
}

// FinishReceiptBatchTx 一条更新处理整组，数量不符由调用方回滚事务。
func (m *Model) FinishReceiptBatchTx(ctx context.Context, tx *gorm.DB, batchID string, size int, replaced []string, now time.Time) error {
	if err := requireRealTx(tx); err != nil {
		return err
	}
	updates := map[string]any{"receipt_state": ReceiptCommitted, "completed_at": now}
	if len(replaced) > 0 {
		updates["receipt_state"] = gorm.Expr("CASE WHEN id IN ? THEN ? ELSE ? END", replaced, ReceiptRolledBack, ReceiptCommitted)
	}
	result := tx.WithContext(ctx).Model(&ReceiptEntity{}).
		Where("receipt_state = ? AND receipt_data->>'batchId' = ?", ReceiptPending, batchID).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != int64(size) {
		return ErrReceiptNotPending
	}
	return nil
}

// PageCommit 只投影已完成回执，不暴露发布参数和产物内容。
type PageCommit struct {
	ID          int64
	Path        string
	CompletedAt time.Time
}

func (m *Model) PageCommits(ctx context.Context, project, site string, at time.Time, id int64, limit int) ([]PageCommit, error) {
	var out []PageCommit
	err := m.ReceiptDB(ctx).Select("id,path,completed_at").
		Where("source_type=? AND action=? AND receipt_state=?", pubenums.ReceiptSourcePage, pubenums.ReceiptActionSwitchActive, ReceiptCommitted).
		Where("receipt_data->>'projectId'=? AND receipt_data->>'siteId'=?", project, site).
		Where("(completed_at,id)>(?,?)", at, id).Order("completed_at,id").Limit(limit).Find(&out).Error
	return out, err
}
