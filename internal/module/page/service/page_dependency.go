package pageservice

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	artifactcontract "go_wp/internal/module/artifact/contract"
	mediacontract "go_wp/internal/module/media/contract"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils"
)

func (s *Service) SourceType() string { return publish.SourceTypePage }

func (s *Service) MarkProjectStaleByDependency(ctx context.Context, projectID, kind, key string) ([]string, error) {
	at := time.Now().UTC()
	return s.model.MarkStaleByDependency(ctx, projectID, kind, key, at)
}

func (s *Service) MarkStaleByDependency(ctx context.Context, kind, key string) ([]string, error) {
	if strings.TrimSpace(kind) == "" || strings.TrimSpace(key) == "" {
		return nil, nil
	}
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	at := time.Now().UTC()

	hit := &staleIDCollector{}
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		ids, herr := s.model.MarkStaleByDependency(ctx, projectID, kind, key, at)
		if herr != nil {
			return nil, herr
		}
		hit.add(ids)
	}
	affected := hit.list()

	s.logStaleImpact(ctx, "dependency:"+kind+":"+key, affected)
	return affected, nil
}

func (s *Service) MarkMenuStaleTx(ctx context.Context, tx *gorm.DB, projectID, kind string, at time.Time) (int64, error) {
	if s == nil || s.model == nil {

		return 0, ErrProjectRequired
	}
	if strings.TrimSpace(projectID) == "" {
		return 0, ErrProjectRequired
	}
	return s.model.MarkMenuStaleTx(ctx, tx, projectID, kind, at)
}

func (s *Service) MarkNavigationStaleTx(ctx context.Context, tx *gorm.DB, projectID, navigationID string) (int64, error) {
	if s == nil || s.model == nil {
		return 0, ErrProjectRequired
	}
	if strings.TrimSpace(projectID) == "" {
		return 0, ErrProjectRequired
	}
	return s.model.MarkNavigationStaleTx(ctx, tx, projectID, navigationID)
}

func (s *Service) RebuildStale(ctx context.Context, ids []string) error {
	_, err := s.rebuildStale(ctx, "", ids, false)
	if errors.Is(err, ErrRebuildOverloaded) {

		return nil
	}
	return err
}

func (s *Service) RebuildStaleStrict(ctx context.Context, ids []string) error {
	_, err := s.rebuildStale(ctx, "", ids, true)
	return err
}

func (s *Service) ListStalePageIDs(ctx context.Context, projectID string) ([]string, error) {
	if s == nil || s.model == nil {
		return nil, ErrProjectRequired
	}
	pid := strings.TrimSpace(projectID)
	if pid != "" {
		return s.model.ListStaleIDs(ctx, pagemodel.StaleFilter{ProjectID: pid})
	}
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	hit := &staleIDCollector{}
	for _, id := range projectIDs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		list, lerr := s.model.ListStaleIDs(ctx, pagemodel.StaleFilter{ProjectID: id})
		if lerr != nil {
			return nil, lerr
		}
		hit.add(list)
	}
	return hit.list(), nil
}

func (s *Service) RebuildProjectStale(ctx context.Context, projectID string, ids []string) error {
	if strings.TrimSpace(projectID) == "" {
		return ErrProjectRequired
	}
	_, err := s.rebuildStale(ctx, projectID, ids, true)
	return err
}

func (s *Service) pageForRebuild(ctx context.Context, projectID, id string) (*pagemodel.PageEntity, error) {
	if projectID != "" {
		return s.model.GetByID(ctx, id, projectID)
	}
	return s.locatePageInProjects(ctx, id)
}

func (s *Service) rebuildStale(ctx context.Context, projectID string, ids []string, strict bool) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	overloaded := false
	var overflowErr error
	if len(ids) > maxAutoRebuildPages {

		overflow := append([]string(nil), ids[maxAutoRebuildPages:]...)
		ids = ids[:maxAutoRebuildPages]
		overloaded = true
		if eerr := s.enqueueOverflowBuildJobs(ctx, projectID, overflow); eerr != nil {

			logger.Scene("dependency").With("count", len(overflow)).
				Error(eerr, "超限重建页面入队失败")
			overflowErr = fmt.Errorf("超限重建入队: %w", eerr)
		}
	}
	rebuilt, published := 0, 0
	for _, id := range ids {
		if ctx.Err() != nil {
			if strict {
				return rebuilt, ctx.Err()
			}
			return rebuilt, nil
		}

		page, err := s.pageForRebuild(ctx, projectID, id)
		if err != nil {
			logger.Scene("dependency").With("page_id", id).Warn("自动重建跳过：页面不存在或已删除")

			if strict {
				return rebuilt, fmt.Errorf("重建页面 %s: %w", id, err)
			}
			continue
		}

		plan, perr := s.planPageRebuild(ctx, page, nil, pagecontract.BuildIntentDependency)
		if perr != nil {
			logger.Scene("dependency").With("page_id", id).
				Error(perr, "自动重建跳过：站点语言清单或旧发布范围不可读（页面保持 stale）")

			s.markRebuildFailure(ctx, page, pageRebuildStagePlan)
			if strict {
				return rebuilt, fmt.Errorf("重建页面 %s（计划阶段）: %w", id, perr)
			}
			continue
		}
		r, p, rerr := s.rebuildPage(ctx, plan)
		rebuilt += r
		published += p
		if rerr != nil {
			logger.Scene("dependency").With("page_id", id).
				Error(rerr, "依赖失效后的自动重建失败（页面保持 stale）")
			s.markRebuildFailure(ctx, page, pageRebuildStageBuild)
			if strict {
				return rebuilt, fmt.Errorf("重建页面 %s: %w", id, rerr)
			}
			continue
		}
	}
	if rebuilt > 0 {
		logger.Scene("dependency").With("rebuilt", rebuilt).With("published", published).
			Info("依赖失效后的自动重建完成")
	}
	if overflowErr != nil {
		return rebuilt, overflowErr
	}
	// 工程事件的超限部分成功交给队列即完成投递，入队失败由上面的 overflowErr 返回。
	if overloaded && projectID == "" {
		return rebuilt, ErrRebuildOverloaded
	}
	return rebuilt, nil
}

func (s *Service) persistDependencies(ctx context.Context, projectID, pageID, artifactID string, deps []publish.Dependency) {
	rows, rerr := dependencyRows(pageID, artifactID, deps)
	if rerr != nil {
		return
	}
	if err := s.requireArtifactPage(ctx, pageID, artifactID); err != nil {
		logger.Scene("dependency").With("page_id", pageID).With("artifact_id", artifactID).
			Error(err, "依赖记录的产物归属校验失败（已降级，不影响构建结果）")
		return
	}
	if err := s.model.ReplaceDependencies(ctx, projectID, pageID, artifactID, rows); err != nil {
		logger.Scene("dependency").With("page_id", pageID).With("artifact_id", artifactID).
			Error(err, "依赖记录写入失败（已降级，不影响构建结果）")
	}
}

func (s *Service) persistDependenciesTx(ctx context.Context, tx *gorm.DB, projectID, pageID, artifactID string, deps []publish.Dependency) error {
	rows, rerr := dependencyRows(pageID, artifactID, deps)
	if rerr != nil {
		return rerr
	}
	if err := s.requireArtifactPage(ctx, pageID, artifactID); err != nil {
		return err
	}
	return s.model.ReplaceDependenciesTx(ctx, tx, projectID, pageID, artifactID, rows)
}

func (s *Service) pageArtifactReader() artifactcontract.PageArtifactReader {
	if s == nil {
		return nil
	}
	r, _ := s.artifacts.(artifactcontract.PageArtifactReader)
	return r
}

func (s *Service) requireArtifactPage(ctx context.Context, pageID, artifactID string) error {
	r := s.pageArtifactReader()
	if r == nil {
		return errors.New("page: artifact 契约未注入，无法校验产物归属")
	}
	got, err := r.PageArtifactPageID(ctx, artifactID)
	if err != nil {
		return err
	}
	if got == "" || got != pageID {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s *Service) pageArtifactHashes(ctx context.Context) ([]string, error) {
	r := s.pageArtifactReader()
	if r == nil {
		return nil, errors.New("page: artifact 契约未注入，孤儿对账退化为只按本模块清单判定")
	}
	return r.ListPageArtifactHashes(ctx)
}

func (s *Service) pageArtifactHashByID(ctx context.Context, id string) (string, error) {
	r := s.pageArtifactReader()
	if r == nil {
		return "", errors.New("page: artifact 契约未注入")
	}
	return r.PageArtifactHashByID(ctx, id)
}

func dependencyRows(pageID, artifactID string, deps []publish.Dependency) ([]pagemodel.DependencyEntity, error) {
	if strings.TrimSpace(pageID) == "" || strings.TrimSpace(artifactID) == "" {
		return nil, nil
	}
	now := time.Now().UTC()
	rows := make([]pagemodel.DependencyEntity, 0, len(deps))
	seen := map[[2]string]bool{}
	for _, d := range deps {
		kind, key := strings.TrimSpace(d.Kind), strings.TrimSpace(d.Key)
		if kind == "" || key == "" {
			continue
		}

		if seen[[2]string{kind, key}] {
			continue
		}
		seen[[2]string{kind, key}] = true
		row := pagemodel.DependencyEntity{
			PageID: pageID, ArtifactID: artifactID,
			DependencyKind: kind, DependencyKey: key, LastChecked: now,
		}
		if rev := strings.TrimSpace(d.Revision); rev != "" {
			r := rev
			row.Revision = &r
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (s *Service) persistDependenciesFromManifest(ctx context.Context, projectID, pageID, artifactID string, manifestJSON json.RawMessage) {
	if len(manifestJSON) == 0 {
		return
	}
	var m publish.Manifest
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		logger.Scene("dependency").With("page_id", pageID).With("artifact_id", artifactID).
			Warn("产物 Manifest 解析失败，跳过依赖记录补写")
		return
	}
	s.persistDependencies(ctx, projectID, pageID, artifactID, m.Dependencies)
}

func (s *Service) pageDependencyKeys(ctx context.Context, page *pagemodel.PageEntity) []publish.Dependency {
	if page == nil {
		return nil
	}
	keys := map[[2]string]string{}
	add := func(k publish.DepKey) {
		keys[[2]string{k.Kind, k.Key}] = k.Key
	}

	if t := strings.TrimSpace(page.ContentTargetType); t != "" && t != "none" {
		if page.ContentTargetID != nil {
			if id := strings.TrimSpace(*page.ContentTargetID); id != "" {
				add(publish.DirectContentKey(t, id))
			}
		}
	}

	// 结构绑定现在只在编译期与站点外观合并，草稿里不带站点快照；
	// 依赖登记必须按合并后的文档计算，否则站点绑定的结构模板不会被记账。
	doc := page.DraftDocument
	if merged, err := s.mergeAppearanceForSite(ctx, page.ProjectID, page.SiteID, doc); err == nil && len(merged) > 0 {
		doc = merged
	}
	if len(doc) > 0 {
		if parsed, err := builder.ParsePage(doc); err == nil {
			for _, id := range builder.ReferencedBlockIDs(parsed.Root) {
				add(publish.BlockKey(id))
			}

			for _, dep := range pipeline.StructureSlotDependencies(ctx, s.structureTemplates, page.ProjectID, parsed.Settings.Structure) {
				add(publish.DepKey{Kind: dep.Kind, Key: dep.Key})
			}
			for _, src := range s.collectionSourcesOf(ctx, parsed.Root) {
				add(publish.DepKey{Kind: publish.DepKindContentCollection, Key: "collection:" + src})
			}
			for _, ref := range builder.CollectBoundEntities(parsed.Root) {
				add(publish.DirectContentKey(ref.EntityType, ref.EntityID))
			}
		}
	}
	out := make([]publish.Dependency, 0, len(keys))
	for key := range keys {
		out = append(out, publish.Dependency{Kind: key[0], Key: key[1]})
	}
	return out
}

func (s *Service) collectionSourcesOf(ctx context.Context, roots []*core.Node) []string {
	seen := map[string]bool{}
	var out []string
	add := func(src string) {
		if src = strings.TrimSpace(src); src != "" && !seen[src] {
			seen[src] = true
			out = append(out, src)
		}
	}

	for _, src := range core.CollectionSourcesOf(roots) {
		add(src)
	}
	return out
}

const (
	pageRebuildStagePlan  = "plan"
	pageRebuildStageBuild = "build"
)

func (s *Service) markRebuildFailure(ctx context.Context, page *pagemodel.PageEntity, stage string) {
	if page == nil {
		return
	}
	if err := s.model.MarkRebuildFailure(ctx, page.ProjectID, page.ID, stage, time.Now()); err != nil {
		logger.Scene("dependency").With("page_id", page.ID).Error(err, "记录重建失败阶段失败（页面上的失败原因会缺失）")
	}
}

func (s *Service) FindPagesByDependency(ctx context.Context, projectID, dependencyKind, dependencyKey string) (
	refs []pagecontract.DependencyPageRef, err error) {
	if s == nil || s.model == nil {
		return nil, ErrProjectRequired
	}
	pid, kind, key, err := normalizeDependencyLookup(projectID, dependencyKind, dependencyKey)
	if err != nil {
		return nil, err
	}
	if kind == "" || key == "" {

		return nil, nil
	}
	rows, lerr := s.model.ListPagesByDependency(ctx, pid, kind, key)
	if lerr != nil {
		return nil, lerr
	}
	return dependencyRefsOf(rows), nil
}

func normalizeDependencyLookup(projectID, dependencyKind, dependencyKey string) (pid, kind, key string, err error) {
	pid = strings.TrimSpace(projectID)
	if pid == "" {
		return "", "", "", ErrProjectRequired
	}

	return pid, strings.TrimSpace(dependencyKind), strings.TrimSpace(dependencyKey), nil
}

func dependencyRefsOf(rows []pagemodel.DependencyRefRow) []pagecontract.DependencyPageRef {
	if len(rows) == 0 {
		return nil
	}
	out := make([]pagecontract.DependencyPageRef, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))
	for i := range rows {
		id := strings.TrimSpace(rows[i].ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, pagecontract.DependencyPageRef{
			ID: id, Title: strings.TrimSpace(rows[i].Title),
		})
	}
	if len(out) == 0 {
		return nil
	}
	slices.SortFunc(out, func(a, b pagecontract.DependencyPageRef) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

type staleIDCollector struct {
	seen map[string]bool
	ids  []string
}

func (c *staleIDCollector) add(hit []string) {
	for _, id := range hit {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if c.seen == nil {
			c.seen = make(map[string]bool, len(hit))
		}
		if c.seen[id] {
			continue
		}
		c.seen[id] = true
		c.ids = append(c.ids, id)
	}
}

func (c *staleIDCollector) list() []string { return c.ids }

const (
	staleImpactSampleLimit = 5

	staleImpactIDChunkSize = 500
)

func (s *Service) ListStalePages(ctx context.Context, req *pagedto.StalePageListReq) (res *pagedto.StalePageListResp, err error) {
	if s == nil || s.model == nil {
		return nil, ErrProjectRequired
	}
	if req == nil {
		req = &pagedto.StalePageListReq{}
	}
	orderBy, oerr := pagemodel.NormalizeStaleOrder(req.OrderBy)
	if oerr != nil {
		return nil, ErrInvalidParam
	}
	pagedMode := req.Paged || req.Page > 0 || strings.TrimSpace(req.Keyword) != ""
	filters, names, err := s.staleFilters(ctx, req.ProjectID, req.Keyword)
	if err != nil {
		return nil, err
	}
	var total int64
	for _, filter := range filters {
		n, err := s.model.CountStale(ctx, filter)
		if err != nil {
			return nil, err
		}
		total += n
	}
	page, limit := 1, pagemodel.NormalizeStaleListLimit(req.Limit)
	if pagedMode {
		page, limit = pagination.NormalizePageParams(req.Page, req.Limit, 20, 100)
	}
	pg := pagination.NewPage(total, page, limit)
	parts := make([][]pagemodel.StalePageRow, 0, len(filters))
	for _, filter := range filters {
		rows, err := s.model.ListStale(ctx, filter, pg.End, orderBy, req.Descending)
		if err != nil {
			return nil, err
		}
		parts = append(parts, rows)
	}
	merged := mergeStaleRows(parts, pg.End, orderBy, req.Descending)
	if pg.Start > 1 {
		merged = merged[min(pg.Start-1, len(merged)):]
	}
	pages := make([]pagedto.StalePageResp, len(merged))
	for i := range merged {
		pages[i] = staleRowToDTO(merged[i], names)
	}
	return &pagedto.StalePageListResp{Pages: pages, Total: int(total), Limit: limit, Truncated: !pagedMode && int(total) > len(pages), Pagination: pg}, nil
}

// staleFilters 为待重建列表、选中重建与按筛选全部重建构造相同的范围。
func (s *Service) staleFilters(ctx context.Context, projectID, keyword string) ([]pagemodel.StaleFilter, map[string]string, error) {
	if s == nil || s.project == nil {
		return nil, nil, ErrProjectRequired
	}
	projects, err := s.project.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	pid := strings.TrimSpace(projectID)
	kw := strings.TrimSpace(keyword)
	names := make(map[string]string, len(projects))
	filters := make([]pagemodel.StaleFilter, 0, len(projects))
	for _, p := range projects {
		if p.ID == "" || pid != "" && pid != p.ID {
			continue
		}
		names[p.ID] = p.Name
		f := pagemodel.StaleFilter{ProjectID: p.ID}
		if kw != "" && !strings.Contains(strings.ToLower(p.Name), strings.ToLower(kw)) {
			f.PathKeyword = kw
		}
		filters = append(filters, f)
	}
	if pid != "" && len(filters) == 0 {
		return nil, nil, ErrInvalidParam
	}
	return filters, names, nil
}

// RebuildStaleSelection 在首次写入前拒绝混入其他工程、筛选范围外或已不再待重建的 ID。
func (s *Service) RebuildStaleSelection(ctx context.Context, req *pagedto.PagesStaleRebuildFormReq) (int, error) {
	if req == nil {
		return 0, ErrInvalidParam
	}
	selected := &staleIDCollector{}
	selected.add(req.IDs)
	ids := selected.list()
	if req.All == (len(ids) > 0) {
		return 0, ErrInvalidParam
	}
	filters, _, err := s.staleFilters(ctx, req.ProjectID, req.Keyword)
	if err != nil {
		return 0, err
	}
	type batch struct {
		projectID string
		ids       []string
	}
	batches := make([]batch, 0, len(filters))
	total := 0
	for _, f := range filters {
		f.IDs = ids
		hits, err := s.model.ListStaleIDs(ctx, f)
		if err != nil {
			return 0, err
		}
		if len(hits) > 0 {
			batches = append(batches, batch{f.ProjectID, hits})
			total += len(hits)
		}
	}
	if !req.All && total != len(ids) {
		return 0, ErrInvalidParam
	}
	for _, b := range batches {
		if err := s.RebuildProjectStale(ctx, b.projectID, b.ids); err != nil {
			return 0, err
		}
	}
	return total, nil
}

func (s *Service) StaleImpactOfIDs(ctx context.Context, ids []string) *pagedto.StaleImpactSummaryResp {
	if s == nil || s.model == nil || len(ids) == 0 {
		return nil
	}
	projectIDs, names, err := s.staleProjectScope(ctx, "")
	if err != nil {
		return nil
	}
	limit := staleImpactSampleLimit
	parts := make([][]pagemodel.StalePageRow, 0, len(projectIDs))
	seen := map[string]bool{}
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return nil
	}

	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			return nil
		}
		for _, chunk := range chunkIDs(uniq, staleImpactIDChunkSize) {
			rows, lerr := s.model.ListBriefsByIDs(ctx, projectID, chunk, limit, pagemodel.StaleOrderUpdateTime, true)
			if lerr != nil {

				return nil
			}
			parts = append(parts, rows)
		}
	}
	merged := mergeStaleRows(parts, limit, pagemodel.StaleOrderUpdateTime, true)
	pages := make([]pagedto.StalePageResp, 0, len(merged))
	for i := range merged {
		pages = append(pages, staleRowToDTO(merged[i], names))
	}
	return &pagedto.StaleImpactSummaryResp{
		Total:     len(uniq),
		Pages:     pages,
		Limit:     limit,
		Truncated: len(uniq) > len(pages),
	}
}

func chunkIDs(ids []string, size int) [][]string {
	if len(ids) == 0 {
		return nil
	}
	if size <= 0 || len(ids) <= size {
		return [][]string{ids}
	}
	out := make([][]string, 0, (len(ids)+size-1)/size)
	for start := 0; start < len(ids); start += size {
		end := start + size
		if end > len(ids) {
			end = len(ids)
		}
		out = append(out, ids[start:end])
	}
	return out
}

type staleImpactLogPlan struct {
	Total int

	NoSample bool

	Sample string

	SampleShown int

	Truncated bool

	Message string
}

func planStaleImpactLog(affected int, impact *pagedto.StaleImpactSummaryResp) staleImpactLogPlan {
	plan := staleImpactLogPlan{Total: affected}
	if impact == nil {
		plan.NoSample = true
		plan.Message = "依赖失效：本次影响 " + strconv.Itoa(affected) + " 个页面（影响面摘要不可用，仅记条数）"
		return plan
	}
	plan.Sample = formatStaleImpactSample(impact.Pages)
	plan.SampleShown = len(impact.Pages)
	plan.Truncated = impact.Truncated
	plan.Message = "依赖失效：本次影响 " + strconv.Itoa(affected) +
		" 个页面（前 " + strconv.Itoa(plan.SampleShown) + " 个：标题 / 路径）"
	return plan
}

func (s *Service) logStaleImpact(ctx context.Context, reason string, ids []string) {
	if s == nil {
		return
	}

	c := &staleIDCollector{}
	c.add(ids)
	uniq := c.list()
	if len(uniq) == 0 {
		return
	}
	plan := planStaleImpactLog(len(uniq), s.StaleImpactOfIDs(ctx, uniq))
	entry := logger.Scene("dependency").
		With("reason", reason).
		With("affected", plan.Total).
		With("sample_limit", staleImpactSampleLimit)
	if plan.NoSample {

		entry.Info(plan.Message)
		return
	}
	entry.With("truncated", plan.Truncated).With("sample", plan.Sample).Info(plan.Message)
}

func formatStaleImpactSample(pages []pagedto.StalePageResp) string {
	parts := make([]string, 0, len(pages))
	for i := range pages {
		label := strings.TrimSpace(pages[i].Title)
		path := strings.TrimSpace(pages[i].Path)
		switch {
		case label == "":
			label = path
		case path != "" && path != label:
			label = label + " (" + path + ")"
		}
		if label != "" {
			parts = append(parts, label)
		}
	}
	return strings.Join(parts, "; ")
}

func (s *Service) staleProjectScope(ctx context.Context, projectID string) (ids []string, names map[string]string, err error) {
	if pid := strings.TrimSpace(projectID); pid != "" {
		return []string{pid}, s.staleProjectNames(ctx), nil
	}
	ids, err = s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, nil, err
	}
	return ids, s.staleProjectNames(ctx), nil
}

func (s *Service) staleProjectNames(ctx context.Context) map[string]string {
	out := map[string]string{}
	if s == nil || s.project == nil {
		return out
	}
	list, err := s.project.List(ctx)
	if err != nil {
		logger.Scene("page").Error(err, "读取工程列表失败，待重建清单不显示工程名")
		return out
	}
	for i := range list {
		out[list[i].ID] = list[i].Name
	}
	return out
}

func mergeStaleRows(parts [][]pagemodel.StalePageRow, limit int, orderBy string, descending bool) []pagemodel.StalePageRow {
	total := 0
	for i := range parts {
		total += len(parts[i])
	}
	all := make([]pagemodel.StalePageRow, 0, total)
	for i := range parts {
		all = append(all, parts[i]...)
	}
	slices.SortStableFunc(all, func(a, b pagemodel.StalePageRow) int {
		switch {
		case staleRowLess(a, b, orderBy, descending):
			return -1
		case staleRowLess(b, a, orderBy, descending):
			return 1
		default:
			return 0
		}
	})
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all
}

func staleRowLess(a, b pagemodel.StalePageRow, orderBy string, descending bool) bool {
	var less, equal bool
	switch orderBy {
	case pagemodel.StaleOrderDraftPath:
		less, equal = a.DraftPath < b.DraftPath, a.DraftPath == b.DraftPath
	case pagemodel.StaleOrderTitle:
		less, equal = a.Title < b.Title, a.Title == b.Title
	case pagemodel.StaleOrderID:
		less, equal = a.ID < b.ID, a.ID == b.ID
	default:
		less, equal = a.UpdatedAt.Before(b.UpdatedAt), a.UpdatedAt.Equal(b.UpdatedAt)
	}
	if equal {

		return a.ID < b.ID
	}
	if descending {
		return !less
	}
	return less
}

func staleRowToDTO(row pagemodel.StalePageRow, names map[string]string) pagedto.StalePageResp {
	return pagedto.StalePageResp{
		ID:          row.ID,
		ProjectID:   row.ProjectID,
		ProjectName: names[strings.TrimSpace(row.ProjectID)],
		Title:       strings.TrimSpace(row.Title),
		Path:        staleDisplayPath(row),
		Published:   stalePublished(row),
		Stale:       row.Stale,
		UpdatedAt:   utils.NewJSONTime(row.UpdatedAt),

		RebuildFailedAt:    failedAtDTO(row.RebuildFailedAt),
		RebuildFailedStage: strings.TrimSpace(derefString(row.RebuildFailedStage)),
	}
}

func failedAtDTO(at *time.Time) *utils.JSONTime {
	if at == nil || at.IsZero() {
		return nil
	}
	v := utils.NewJSONTime(*at)
	return &v
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func staleDisplayPath(row pagemodel.StalePageRow) string {
	if row.ActivePath != nil && strings.TrimSpace(*row.ActivePath) != "" {
		return strings.TrimSpace(*row.ActivePath)
	}
	if p := strings.TrimSpace(row.DraftPath); p != "" {
		return p
	}
	return row.ID
}

func stalePublished(row pagemodel.StalePageRow) bool {
	return row.ActivePath != nil && strings.TrimSpace(*row.ActivePath) != ""
}

var _ mediacontract.StaleMarker = (*Service)(nil)

func (s *Service) RefKinds() []string { return []string{mediacontract.RefKindPage} }

func (s *Service) MarkStaleByMediaRefs(ctx context.Context, refs []mediacontract.MediaRef) (marked []string, err error) {
	if s == nil || s.model == nil {
		return nil, ErrProjectRequired
	}
	ids := make([]string, 0, len(refs))
	seen := map[string]bool{}
	for i := range refs {
		if strings.TrimSpace(refs[i].Kind) != mediacontract.RefKindPage {
			continue
		}
		id := strings.TrimSpace(refs[i].ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	at := time.Now()
	collector := &staleIDCollector{}
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			return collector.list(), ctx.Err()
		}
		hit, merr := s.model.MarkStaleByIDs(ctx, projectID, ids, at)
		if merr != nil {
			return nil, merr
		}
		collector.add(hit)
	}

	s.logStaleImpact(ctx, "media_replace", collector.list())
	return collector.list(), nil
}
