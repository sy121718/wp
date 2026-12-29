package pageservice

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"go_wp/internal/builder/publish"
	blockcontract "go_wp/internal/module/block/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
)

// mergeAppearanceForSite 读取目标站点的独立外观（sites.appearance）合并进文档，不读取主题库原件。
func (s *Service) mergeAppearanceForSite(ctx context.Context, projectID, siteID string, doc json.RawMessage) (json.RawMessage, error) {
	var appearance json.RawMessage
	if s.sites != nil && strings.TrimSpace(projectID) != "" && strings.TrimSpace(siteID) != "" {
		if site, err := s.sites.GetSite(ctx, projectID, siteID); err == nil && site != nil {
			appearance = site.Appearance
		}
	}
	return pipeline.MergeAppearanceIntoDocument(doc, appearance)
}

// draftSite 对显式站点校验归属。仅当工程缺省站点未设置时才选首站，查询异常不降级。
func (s *Service) draftSite(ctx context.Context, projectID, requested string) (*projectcontract.SiteResp, error) {
	requested = strings.TrimSpace(requested)
	if s.sites == nil || (requested != "" && uuid.Validate(requested) != nil) {
		return nil, ErrInvalidParam
	}
	var site *projectcontract.SiteResp
	var err error
	if requested != "" {
		site, err = s.sites.GetSite(ctx, projectID, requested)
	} else {
		site, err = s.sites.GetDefaultSite(ctx, projectID)
		status, _ := facing.StatusOf(err)
		if (err == nil && (site == nil || site.ID == "")) || (err != nil && status == http.StatusNotFound) {
			list, listErr := s.sites.ListSites(ctx, projectID)
			if listErr != nil {
				return nil, listErr
			}
			if len(list) == 0 {
				return nil, ErrInvalidParam
			}
			site, err = &list[0], nil
		}
	}
	if err != nil {
		return nil, err
	}
	if site == nil || site.ProjectID != projectID || site.ID == "" || (requested != "" && site.ID != requested) {
		return nil, ErrInvalidParam
	}
	return site, nil
}

// defaultSiteIDOf 返回工程下默认站点的 ID（无显式默认时退回首个站点），找不到返回空串。
func (s *Service) defaultSiteIDOf(ctx context.Context, projectID string) string {
	if s == nil || s.sites == nil || strings.TrimSpace(projectID) == "" {
		return ""
	}
	sites, err := s.sites.ListSites(ctx, projectID)
	if err != nil || len(sites) == 0 {
		return ""
	}
	for i := range sites {
		if sites[i].IsDefault {
			if id := strings.TrimSpace(sites[i].ID); id != "" {
				return id
			}
		}
	}
	return strings.TrimSpace(sites[0].ID)
}

func (s *Service) MarkStaleForTheme(ctx context.Context, themeID string) (ids []string, err error) {
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	hit := &staleIDCollector{}
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		ids, merr := s.model.MarkStaleForTheme(ctx, projectID, themeID)
		if merr != nil {
			return nil, merr
		}
		hit.add(ids)
	}
	affected := hit.list()
	s.logStaleImpact(ctx, "theme:"+themeID, affected)
	return affected, nil
}

// MarkStaleForSites 仅标脏指定工程与站点下已发布的页面。
func (s *Service) MarkStaleForSites(ctx context.Context, projectID string, siteIDs []string) ([]string, error) {
	ids, err := s.model.MarkStaleForSites(ctx, projectID, siteIDs)
	if err != nil {
		return nil, err
	}
	s.logStaleImpact(ctx, "site:"+strings.Join(siteIDs, ","), ids)
	return ids, nil
}

func (s *Service) MarkStaleForBlock(ctx context.Context, blockID string) (ids []string, err error) {
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	blockIDs := s.blockDependencyClosure(ctx, blockID)
	hit := &staleIDCollector{}
	at := time.Now().UTC()
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		ids, merr := s.model.MarkStaleByBlockDependencies(ctx, projectID, blockIDs, at)
		if merr != nil {
			return nil, merr
		}
		hit.add(ids)
	}
	affected := hit.list()
	s.logStaleImpact(ctx, "block:"+blockID, affected)
	return affected, nil
}

// blockDependencyClosure 沿「块文档引用块」的关系递归扩展变更块闭包；
// 页面 page_dependencies 记录构建时实际命中的块集合（含结构模板内嵌块）。
func (s *Service) blockDependencyClosure(ctx context.Context, blockID string) []string {
	start := strings.TrimSpace(blockID)
	if start == "" {
		return nil
	}
	if s.blocks == nil {
		return []string{start}
	}
	seen := map[string]bool{start: true}
	queue := []string{start}
	out := []string{start}
	for len(queue) > 0 && len(out) < 256 {
		cur := queue[0]
		queue = queue[1:]
		refs, err := s.blocks.ListBlockSourceRefs(ctx, cur)
		if err != nil {
			logger.Scene("block").With("block_id", cur).Error(err, "递归反查块引用失败（使用已收集闭包）")
			break
		}
		for _, ref := range refs {
			if ref.Kind != blockcontract.UsageKindBlockDocument {
				continue
			}
			id := strings.TrimSpace(ref.EntityID)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			queue = append(queue, id)
			out = append(out, id)
		}
	}
	return out
}

func (s *Service) CountBlockReference(ctx context.Context, blockID string) (int64, error) {
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		n, cerr := s.model.CountBlockReference(ctx, projectID, blockID)
		if cerr != nil {
			return 0, cerr
		}
		total += n
	}
	return total, nil
}

func (s *Service) ListBlockSourceRefs(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error) {
	projectIDs, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]blockcontract.BlockUsage, 0, 2)
	for _, projectID := range projectIDs {
		if ctx.Err() != nil {
			break
		}
		rows, rerr := s.model.ListBlockSourceRefs(ctx, projectID, blockID)
		if rerr != nil {
			return nil, rerr
		}
		for i := range rows {
			row := rows[i]
			label := strings.TrimSpace(row.Path)
			if label == "" {
				label = row.ID
			}

			if row.InDocument {
				out = append(out, blockcontract.BlockUsage{
					Kind: blockcontract.UsageKindPageDocument, ProjectID: projectID, EntityID: row.ID, Label: label,
				})
			}
			if row.InStructure {
				out = append(out, blockcontract.BlockUsage{
					Kind: blockcontract.UsageKindPageStructure, ProjectID: projectID, EntityID: row.ID,
					Label: label, Detail: "header/footer/slots",
				})
			}
		}

		revs, rerr := s.model.ListBlockRevisionRefs(ctx, projectID, blockID)
		if rerr != nil {
			return nil, rerr
		}
		for i := range revs {
			label := strings.TrimSpace(revs[i].Path)
			if label == "" {
				label = revs[i].PageID
			}
			out = append(out, blockcontract.BlockUsage{
				Kind: blockcontract.UsageKindPageRevision, ProjectID: projectID, EntityID: revs[i].PageID,
				Label: label, Detail: fmt.Sprintf("revision v%d", revs[i].Version),
			})
		}
	}
	return out, nil
}

func (s *Service) AttachThemeToUnassigned(ctx context.Context, projectID, themeID string) error {
	return s.model.AttachThemeToUnassigned(ctx, projectID, themeID)
}

func (s *Service) pageContextOfWithDefault(ctx context.Context, pageID, lang, defaultLang string) (projectID, siteID, logicalPath string, err error) {
	if strings.TrimSpace(pageID) == "" {
		return "", "", "", ErrInvalidParam
	}
	page, err := s.locatePageInProjects(ctx, pageID)
	if err != nil {
		return "", "", "", err
	}
	if page == nil {
		return "", "", "", ErrPageNotFound
	}
	logicalPath = page.DraftPath
	pub, perr := s.model.GetPublication(ctx, pageID, buildLang(lang))
	if perr != nil && !errors.Is(perr, gorm.ErrRecordNotFound) {
		return "", "", "", perr
	}
	if pub != nil && pub.ActivePath != "" {
		rule := s.langURLRuleOf(ctx, page.ProjectID)
		if dl := strings.TrimSpace(defaultLang); dl != "" {
			rule = pipeline.LangURLRuleForProjectWithDefault(ctx, s.project, page.ProjectID, dl)
		}
		logicalPath = rule.Strip(buildLang(lang), pub.ActivePath)
	}
	return page.ProjectID, page.SiteID, logicalPath, nil
}
