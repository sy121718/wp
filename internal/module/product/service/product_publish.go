package productservice

import (
	"context"
	"errors"
	"fmt"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"sort"
	"strings"
	"time"
)

const (
	outboxBatchMax = 200
	// 重领间隔按尝试次数线性增长，故障恢复后旧事件仍能继续投递。
	outboxMaxBackoff = 40 * time.Minute

	outboxLease = 5 * time.Minute

	outboxDispatchInterval = 15 * time.Second
)

type invalidationTarget struct {
	EntityType string
	EntityID   string
}

func productInvalidationTarget(productID string) invalidationTarget {
	return invalidationTarget{EntityType: productcontract.EntityTypeProduct, EntityID: productID}
}

func membershipDiff(before, after []string) []string {
	inBefore := make(map[string]bool, len(before))
	for _, id := range before {
		if id = strings.TrimSpace(id); id != "" {
			inBefore[id] = true
		}
	}
	inAfter := make(map[string]bool, len(after))
	changed := make([]string, 0, len(after))
	for _, id := range after {
		if id = strings.TrimSpace(id); id != "" {
			inAfter[id] = true
			if !inBefore[id] {
				changed = append(changed, id)
			}
		}
	}
	for _, id := range before {
		if id = strings.TrimSpace(id); id != "" && !inAfter[id] {
			changed = append(changed, id)
		}
	}
	sort.Strings(changed)
	return changed
}

func (s *Service) enqueueInvalidationTx(ctx context.Context, tx *gorm.DB, projectID string, targets ...invalidationTarget) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || tx == nil || len(targets) == 0 {
		return nil
	}
	now := time.Now().UTC()
	rows := make([]productmodel.OutboxEventEntity, 0, len(targets)*2)
	seen := map[[2]string]bool{}
	collectionEmitted := false
	for _, t := range targets {
		t.EntityType = strings.TrimSpace(t.EntityType)
		t.EntityID = strings.TrimSpace(t.EntityID)
		key := [2]string{t.EntityType, t.EntityID}
		if t.EntityType == "" || t.EntityID == "" || seen[key] {
			continue
		}
		seen[key] = true
		rev, err := s.m.NextOutboxRevisionTx(ctx, tx, t.EntityType, t.EntityID)
		if err != nil {
			return err
		}
		direct := publish.DirectContentKey(t.EntityType, t.EntityID)
		keys := []publish.DepKey{direct}

		if !collectionEmitted {
			collectionEmitted = true
			keys = append(keys, publish.ContentCollectionKey(productcontract.EntityTypeProduct))
		}
		for _, k := range keys {
			rows = append(rows, productmodel.OutboxEventEntity{
				ProjectID:      projectID,
				EntityType:     t.EntityType,
				EntityID:       t.EntityID,
				EntityRevision: rev,
				DependencyKind: k.Kind,
				DependencyKey:  k.Key,
				CreateTime:     now,
			})
		}
	}
	return s.m.AppendOutboxTx(ctx, tx, rows)
}

func (s *Service) enqueueProductInvalidationTx(ctx context.Context, tx *gorm.DB, projectID, productID string) error {
	return s.enqueueInvalidationTx(ctx, tx, projectID, productInvalidationTarget(productID))
}

func (s *Service) DispatchOutbox(ctx context.Context, limit int) (int, error) {
	if s == nil || s.m == nil {
		return 0, nil
	}
	if limit <= 0 || limit > outboxBatchMax {
		limit = outboxBatchMax
	}
	if s.invalidator == nil {
		return 0, errors.New("商品依赖失效端口未接入")
	}
	rows, err := s.m.ClaimPendingOutbox(ctx, outboxLease, outboxMaxBackoff, limit)
	if err != nil {
		return 0, err
	}
	groups := make(map[string][]productmodel.OutboxEventEntity)
	for _, row := range rows {
		groups[row.ProjectID] = append(groups[row.ProjectID], row)
	}
	var failures []error
	done := 0
	for projectID, events := range groups {
		seen := make(map[publish.DepKey]bool)
		keys := make([]publish.DepKey, 0, len(events))
		for _, row := range events {
			k := publish.DepKey{Kind: row.DependencyKind, Key: row.DependencyKey}
			if !seen[k] {
				keys = append(keys, k)
				seen[k] = true
			}
		}
		reason := ""
		if err := s.invalidator.InvalidateProjectBatch(ctx, projectID, keys); err != nil {
			failures = append(failures, fmt.Errorf("工程 %s 依赖失效失败: %w", projectID, err))
			reason = "invalidate_failed"
		}
		n, err := s.m.FinishOutbox(ctx, projectID, events, reason)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if int(n) != len(events) {
			failures = append(failures, errors.New("商品事件已由其他消费者重领"))
		}
		if reason == "" {
			done += int(n)
		}
	}
	return done, errors.Join(failures...)
}

// 返回的 stop 等待在途一轮结束：调用方必须在关闭数据库之前调用它。
func (s *Service) StartOutboxWorker(ctx context.Context, interval time.Duration) func() {
	if s == nil || s.invalidator == nil {
		return func() {}
	}
	if interval <= 0 {
		interval = outboxDispatchInterval
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.runOutboxLoop(runCtx, interval)
	}()
	return func() {
		cancel()
		<-done
	}
}

func (s *Service) runOutboxLoop(ctx context.Context, interval time.Duration) {
	s.dispatchOutboxBatch(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.dispatchOutboxBatch(ctx)
		}
	}
}

func (s *Service) dispatchOutboxBatch(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			logger.Scene("product").With("panic", r).
				Error(fmt.Errorf("outbox worker panic: %v", r), "商品依赖事件消费发生 panic（已捕获，等待下一轮重试）")
		}
	}()
	n, err := s.DispatchOutbox(ctx, outboxBatchMax)
	if err != nil {
		logger.Scene("product").Error(err, "商品依赖事件消费失败（事件保留待重试）")
		return
	}
	if n > 0 {
		logger.Scene("product").With("count", n).Info("商品依赖事件已扇出")
	}
}

const maxRenameFanoutProducts = 5000

func (s *Service) enqueueEntityRenameFanout(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string,
	referencedProductIDs []string) error {
	if len(referencedProductIDs) > maxRenameFanoutProducts {
		logger.Scene("product").With("entity_type", entityType).With("entity_id", entityID).
			With("referencing", len(referencedProductIDs)).With("limit", maxRenameFanoutProducts).
			Warn("实体改名牵涉的商品数超过单次扇出上限：按上限逐个发失效事件（超出部分不在本次失效范围内）")
		referencedProductIDs = referencedProductIDs[:maxRenameFanoutProducts]
	}
	targets := make([]invalidationTarget, 0, len(referencedProductIDs)+1)
	targets = append(targets, invalidationTarget{EntityType: entityType, EntityID: entityID})
	for _, pid := range referencedProductIDs {
		targets = append(targets, productInvalidationTarget(pid))
	}
	return s.enqueueInvalidationTx(ctx, tx, projectID, targets...)
}

const ProductPublishRecordPageSize = 20

const (
	publishFilterActive = "active"
	publishFilterDraft  = "draft"
	publishFilterNone   = "none"
)

func (s *Service) QueryPublishRecords(ctx context.Context, req *productdto.ProductPublishRecordPageReq) (*productcontract.PublishRecordList, error) {
	if req == nil {
		req = &productdto.ProductPublishRecordPageReq{}
	}
	result := &productcontract.PublishRecordList{
		Records: []productdto.PublishRecordRowResp{},
		Page:    1, Limit: ProductPublishRecordPageSize,
	}
	scope, err := s.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	page, err := s.m.QueryPublishRecordPage(ctx, scope.ProjectID,
		strings.TrimSpace(req.Keyword), normalizePublishStatus(req.Status), result.Limit, max(1, req.Page))
	if err != nil {
		return nil, err
	}
	result.Pagination = pagination.NewPage(page.Total, page.Page, result.Limit)
	result.Total = page.Total
	result.Page = page.Page
	result.Records = publishRowsOf(page.Rows)
	return result, nil
}

// MatchPublishRecordSites 每个详情站点只交付一次；同商品的其他角色不提供详情重发操作。
func MatchPublishRecordSites(ctx context.Context, sites projectcontract.SiteReader, projectID string, rows []productdto.PublishRecordRowResp) error {
	hasDetail := false
	for i := range rows {
		rows[i].DetailSites = nil
		for _, lang := range rows[i].Langs {
			if lang.InstanceRole == "detail" && lang.SiteID != "" {
				hasDetail = true
				break
			}
		}
	}
	if sites == nil || !hasDetail {
		return nil
	}
	list, err := sites.ListSites(ctx, projectID)
	if err != nil {
		return err
	}
	byID := make(map[string]productdto.PublishRecordSiteResp, len(list))
	for _, site := range list {
		if site.ID != "" && site.ProjectID == projectID {
			byID[site.ID] = productdto.PublishRecordSiteResp{ID: site.ID, Name: site.Name, Code: site.Code}
		}
	}
	for i := range rows {
		row := &rows[i]
		seen := make(map[string]bool)
		for _, lang := range row.Langs {
			if lang.InstanceRole != "detail" || seen[lang.SiteID] {
				continue
			}
			if site, ok := byID[lang.SiteID]; ok {
				seen[site.ID] = true
				row.DetailSites = append(row.DetailSites, site)
			}
		}
	}
	return nil
}

// publishRowsOf 把读模型的行还原成发布记录行：明细在 SQL 里已经按
// 「实例新→旧、语言升序」排好，这里逐语言再稳一遍，与页面显示的旧口径一致。
func publishRowsOf(rows []productmodel.PublishRecordPageRow) []productdto.PublishRecordRowResp {
	out := make([]productdto.PublishRecordRowResp, 0, len(rows))
	for _, r := range rows {
		row := productdto.PublishRecordRowResp{
			ProductID:   r.ProductID,
			ProductName: r.ProductName,
			ProductSlug: r.ProductSlug,
			HasInstance: len(r.Facts) > 0,
			Langs:       make([]productdto.PublishRecordLangResp, 0, len(r.Facts)),
		}
		for _, f := range r.Facts {
			row.Langs = append(row.Langs, productdto.PublishRecordLangResp{
				SiteID: f.SiteID, InstanceRole: f.InstanceRole,
				Lang:            f.Lang,
				OnlinePath:      f.ActivePath,
				Online:          f.Active,
				Stale:           f.Stale,
				PublishedAt:     f.PublishedAt,
				ArtifactVersion: f.ArtifactVersion,
				ArtifactHash:    f.ArtifactHash,
			})
		}
		row.Langs = sortPublishLangs(row.Langs)
		for _, l := range row.Langs {
			row.Online = row.Online || l.Online
			row.Stale = row.Stale || l.Stale
			if l.PublishedAt.After(row.PublishedAt) {
				row.PublishedAt = l.PublishedAt
			}
			if l.ArtifactVersion > row.ArtifactVersion {
				row.ArtifactVersion = l.ArtifactVersion
				row.ArtifactHash = l.ArtifactHash
			}
		}
		out = append(out, row)
	}
	return out
}

func sortPublishLangs(in []productdto.PublishRecordLangResp) []productdto.PublishRecordLangResp {
	out := make([]productdto.PublishRecordLangResp, len(in))
	copy(out, in)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Online != out[j].Online {
			return out[i].Online
		}
		if out[i].Online && !out[i].PublishedAt.Equal(out[j].PublishedAt) {
			return out[i].PublishedAt.After(out[j].PublishedAt)
		}
		return out[i].Lang < out[j].Lang
	})
	return out
}

func normalizePublishStatus(status string) string {
	switch strings.TrimSpace(status) {
	case publishFilterActive:
		return publishFilterActive
	case publishFilterDraft:
		return publishFilterDraft
	case publishFilterNone:
		return publishFilterNone
	default:
		return ""
	}
}

const (
	publishAttemptPageSize = 10
	publishAttemptMaxSize  = 100
)

func (s *Service) ProductPublishAttempts(ctx context.Context, req *productdto.PublishAttemptListReq) (*productdto.PublishAttemptListResp, error) {
	if req == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	scope, err := s.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if scope.ProjectID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}

	productID := strings.TrimSpace(req.ProductID)
	pageNo, size := pagination.NormalizePageParams(req.Page, req.Size, publishAttemptPageSize, publishAttemptMaxSize)
	if productID == "" {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	res := &productdto.PublishAttemptListResp{
		Rows:  []productdto.PublishAttemptRowResp{},
		Page:  pageNo,
		Size:  size,
		Ready: s.presentations != nil,
	}
	offset := pagination.PageOffset(pageNo, size)
	if !res.Ready || offset >= publishAttemptMaxSize {
		return res, nil
	}
	want := min(offset+size, publishAttemptMaxSize)
	pg, err := s.presentations.PublishAttempts(ctx, scope.ProjectID, productcontract.EntityTypeProduct, productID, want)
	if err != nil {
		return nil, err
	}
	res.Total = pg.Total
	if offset >= len(pg.Rows) {
		return res, nil
	}
	pageRows := pg.Rows[offset:]
	if len(pageRows) > size {
		pageRows = pageRows[:size]
	}
	rows := make([]productdto.PublishAttemptRowResp, 0, len(pageRows))
	for _, r := range pageRows {
		rows = append(rows, productdto.PublishAttemptRowResp{
			ID:              r.ID,
			CreatedAt:       utils.NewJSONTime(r.CreatedAt),
			Trigger:         r.Trigger,
			Outcome:         r.Outcome,
			Langs:           r.Langs,
			Attempts:        r.Attempts,
			ArtifactVersion: r.ArtifactVersion,
			ArtifactHash:    r.ArtifactHash,
			OperatorName:    r.OperatorName,
			DurationMs:      r.DurationMs,
			ErrorText:       r.ErrorText,
		})
	}
	res.Rows = rows
	res.HasMore = (pg.HasMore && offset+len(pageRows) < publishAttemptMaxSize) || len(pg.Rows) > offset+len(pageRows)
	if res.HasMore {
		res.NextPage = pageNo + 1
	}
	return res, nil
}
