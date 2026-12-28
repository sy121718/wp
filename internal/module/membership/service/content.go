package membershipservice

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipmodel "go_wp/internal/module/membership/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
)

// 目录元数据与正文分开读取。只有编辑单篇或本人已通过本次资格复核才取正文。
func (s *Service) contentRows(ctx context.Context, project, site string, page int, live bool) (rows []membershipmodel.Content, p pagination.Page, err error) {
	err = s.model.TransactionScoped(ctx, project, func(tx *gorm.DB) error {
		n, e := s.model.CountContentTx(ctx, tx, project, site, live)
		if e != nil {
			return e
		}
		p = pagination.NewPage(n, page, 20)
		rows, e = s.model.ListContentTx(ctx, tx, project, site, live, pagination.PageOffset(p.Page, p.Limit), p.Limit)
		return e
	})
	return
}

func (s *Service) contentItem(ctx context.Context, project, site, id string, version int64) (row membershipmodel.Content, err error) {
	err = s.model.TransactionScoped(ctx, project, func(tx *gorm.DB) error {
		var e error
		row, e = s.model.GetContentTx(ctx, tx, project, site, id, version)
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return membershipenums.Err(membershipenums.ErrNotFound)
		}
		return e
	})
	return
}

func (s *Service) contentEnabled(p, site string) bool {
	return s.features != nil && s.features.Features(p, site).Has(projectcontract.FeatureMemberContent)
}
func (s *Service) ContentCatalog(ctx context.Context, req *membershipdto.ContentQuery, projects []projectcontract.ProjectResp) (*membershipdto.ContentCatalog, error) {
	if req == nil || s.sites == nil || s.products == nil {
		return nil, membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	projects = slices.DeleteFunc(slices.Clone(projects), func(v projectcontract.ProjectResp) bool { return !s.contentEnabled(v.ID, "") })
	p := projectcontract.PickSelected(req.ProjectID, projects)
	out := &membershipdto.ContentCatalog{ProjectID: p, Projects: projects, SiteID: req.SiteID}
	if p == "" && req.SiteID == "" && req.Edit == "" {
		return out, nil
	}
	if !slices.ContainsFunc(projects, func(r projectcontract.ProjectResp) bool { return r.ID == p }) {
		return nil, membershipenums.Err(membershipenums.ErrNotFound)
	}
	sites, err := s.sites.ListSites(ctx, p)
	if err != nil {
		return nil, err
	}
	sites = slices.DeleteFunc(slices.Clone(sites), func(v projectcontract.SiteResp) bool { return !s.contentEnabled(p, v.ID) })
	out.Sites = sites
	if out.SiteID == "" && len(sites) > 0 {
		out.SiteID = sites[0].ID
	}
	site := out.SiteID
	if site == "" && req.Edit == "" {
		return out, nil
	}
	if !slices.ContainsFunc(sites, func(r projectcontract.SiteResp) bool { return r.ID == site && r.ProjectID == p }) {
		return nil, membershipenums.Err(membershipenums.ErrNotFound)
	}
	tierRows, err := s.model.ListTiers(ctx, p)
	if err != nil {
		return nil, err
	}
	productRows, err := s.products.ListAllBasic(ctx, p)
	if err != nil {
		return nil, err
	}
	tiers := make(map[int64]membershipdto.ContentAudience, len(tierRows))
	products := make(map[string]membershipdto.ContentAudience, len(productRows))
	for _, t := range tierRows {
		a := membershipdto.ContentAudience{Audience: "tier:" + strconv.FormatInt(t.ID, 10), Name: t.Name}
		tiers[t.ID] = a
		out.Tiers = append(out.Tiers, a)
	}
	for _, v := range productRows {
		a := membershipdto.ContentAudience{Audience: "product:" + v.ID, Name: v.Name, SKUCode: v.SKUCode}
		products[v.ID] = a
		out.Products = append(out.Products, a)
	}
	rows, pg, err := s.contentRows(ctx, p, site, req.Page, false)
	if err != nil {
		return nil, err
	}
	out.Pagination = pg
	for _, r := range rows {
		v := membershipdto.ContentSummary{ID: r.ID, Title: r.Title, DelayDays: r.DelayDays, ValidDays: r.ValidDays, Enabled: r.Enabled}
		if r.TierID != nil {
			v.TierName = tiers[*r.TierID].Name
		}
		if r.ProductID != nil {
			v.ProductName = products[*r.ProductID].Name
		}
		out.Contents = append(out.Contents, v)
	}
	out.Current = membershipdto.ContentSaveReq{ProjectID: p, SiteID: site, ID: uuid.NewString()}
	if req.Edit != "" {
		r, e := s.contentItem(ctx, p, site, req.Edit, 0)
		if e != nil {
			return nil, e
		}
		var audience string
		if r.ProductID != nil {
			audience = products[*r.ProductID].Audience
		} else if r.TierID != nil {
			audience = tiers[*r.TierID].Audience
		}
		if audience == "" {
			audience = "unchanged"
		}
		out.Current = membershipdto.ContentSaveReq{ID: r.ID, ProjectID: p, SiteID: site, Revision: r.Revision, Title: r.Title, Body: r.Body, Enabled: r.Enabled, Audience: audience, DelayDays: r.DelayDays, ValidDays: r.ValidDays}
	}
	return out, nil
}

func (s *Service) SaveContent(ctx context.Context, req *membershipdto.ContentSaveReq) error {
	if req == nil || s.sites == nil || s.products == nil || s.projects == nil || uuid.Validate(req.ID) != nil || req.Revision < 0 || req.Revision == math.MaxInt64 ||
		req.DelayDays < 0 || req.DelayDays > 36500 || req.ValidDays < 0 || req.ValidDays > 36500 {
		return membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	p, site := req.ProjectID, req.SiteID
	if !s.contentEnabled(p, site) {
		return membershipenums.Err(membershipenums.ErrContentDenied)
	}
	title, body := strings.TrimSpace(req.Title), strings.TrimSpace(req.Body)
	if title == "" || body == "" || utf8.RuneCountInString(title) > 150 || utf8.RuneCountInString(body) > 30000 || strings.ContainsRune(title+body, 0) {
		return membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	ids, err := s.projects.ListProjectIDs(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(ids, p) {
		return membershipenums.Err(membershipenums.ErrNotFound)
	}
	scope, err := s.sites.GetSite(ctx, p, site)
	if err != nil {
		return err
	}
	if scope == nil || scope.ID != site || scope.ProjectID != p {
		return membershipenums.Err(membershipenums.ErrNotFound)
	}
	row := membershipmodel.Content{ProjectID: p, SiteID: site, Title: title, Body: body, ID: req.ID, Enabled: req.Enabled, DelayDays: req.DelayDays, ValidDays: req.ValidDays, Revision: req.Revision + 1, UpdatedAt: time.Now().UTC()}
	kind, id, _ := strings.Cut(req.Audience, ":")
	switch kind {
	case "unchanged":
		// 商品或等级已移除仍可下线旧文稿，但重新开放必须提供可用的资格。
		if req.Audience != "unchanged" || req.Revision == 0 || req.Enabled {
			return membershipenums.Err(membershipenums.ErrInvalidParam)
		}
	case "tier":
		tid, e := strconv.ParseInt(id, 10, 64)
		if e != nil || tid <= 0 {
			return membershipenums.Err(membershipenums.ErrInvalidParam)
		}
		row.TierID = &tid
	case "product":
		if uuid.Validate(id) != nil {
			return membershipenums.Err(membershipenums.ErrInvalidParam)
		}
		product, e := s.products.GetBasic(ctx, p, id)
		if e != nil {
			return e
		}
		if product == nil || product.ProjectID != p || product.ID != id {
			return membershipenums.Err(membershipenums.ErrNotFound)
		}
		row.ProductID = &id
	default:
		return membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return s.model.TransactionScoped(ctx, p, func(tx *gorm.DB) error {
		if kind == "unchanged" {
			current, e := s.model.GetContentTx(ctx, tx, p, site, req.ID, 0)
			if errors.Is(e, gorm.ErrRecordNotFound) {
				return membershipenums.Err(membershipenums.ErrNotFound)
			}
			if e != nil {
				return e
			}
			row.ProductID, row.TierID = current.ProductID, current.TierID
		} else if row.TierID != nil {
			tiers, e := s.model.AssessmentTiersTx(ctx, tx, p)
			if e != nil {
				return e
			}
			if tierByID(tiers, *row.TierID) == nil {
				return membershipenums.Err(membershipenums.ErrNotFound)
			}
		}
		var changed bool
		var e error
		if req.Revision == 0 {
			changed, e = s.model.CreateContentTx(ctx, tx, &row)
		} else {
			changed, e = s.model.ReplaceContentTx(ctx, tx, &row, req.Revision)
		}
		if e != nil {
			return e
		}
		if !changed {
			return membershipenums.Err(membershipenums.ErrContentConflict)
		}
		return nil
	})
}

// 每笔购买独立计时。续购等待期不打断已开放的旧期，取可读期中最晚截止时间。
func contentWindow(row membershipmodel.Content, starts []time.Time, tierEnd *time.Time, now time.Time) membershipdto.LibraryEntry {
	item := membershipdto.LibraryEntry{ID: row.ID, Title: row.Title}
	for _, start := range starts {
		if start.IsZero() || start.After(now) {
			continue
		}
		open := start.Add(time.Duration(row.DelayDays) * 24 * time.Hour)
		end := tierEnd
		if row.ValidDays > 0 {
			limit := open.Add(time.Duration(row.ValidDays) * 24 * time.Hour)
			if end == nil || limit.Before(*end) {
				end = &limit
			}
		}
		if end != nil && (!end.After(open) || !now.Before(*end)) {
			continue
		}
		if now.Before(open) {
			if !item.CanRead && (item.OpensAt == nil || open.Before(*item.OpensAt)) {
				item.OpensAt = &open
			}
			continue
		}
		if !item.CanRead || end == nil || (item.ExpiresAt != nil && end.After(*item.ExpiresAt)) {
			item.CanRead = true
			item.OpensAt = nil
			item.ExpiresAt = end
		}
	}
	return item
}

func (s *Service) Library(ctx context.Context, project, site string, user uint64, req *membershipdto.LibraryQuery) (*membershipdto.Library, error) {
	if user == 0 {
		return nil, membershipenums.Err(membershipenums.ErrContentAuth)
	}
	if req == nil || s.sites == nil || project == "" || site == "" || !s.contentEnabled(project, site) {
		return nil, membershipenums.Err(membershipenums.ErrContentDenied)
	}
	scope, err := s.sites.GetSite(ctx, project, site)
	if err != nil {
		return nil, err
	}
	if scope == nil || scope.ID != site || scope.ProjectID != project || scope.Status != "active" {
		return nil, membershipenums.Err(membershipenums.ErrContentDenied)
	}
	rows, pg, err := s.contentRows(ctx, project, site, req.Page, true)
	if err != nil {
		return nil, err
	}
	tierRequired := false
	var products []string
	for _, r := range rows {
		if r.TierID != nil {
			tierRequired = true
		}
		if r.ProductID != nil {
			products = append(products, *r.ProductID)
		}
	}
	var member *membershipcontract.Membership
	if tierRequired {
		member, err = s.Resolve(ctx, project, user)
		if err != nil && facing.KeyOf(err) != membershipcontract.ErrNotConfigured {
			return nil, err
		}
	}
	now := time.Now().UTC()
	var starts map[string][]time.Time
	if len(products) > 0 {
		if s.contentOrders == nil {
			return nil, membershipenums.Err(membershipenums.ErrRecalcUnavailable)
		}
		err = s.model.TransactionScoped(ctx, project, func(tx *gorm.DB) error {
			var e error
			starts, e = s.contentOrders.ContentPurchasesTx(ctx, tx, project, site, user, products, now)
			return e
		})
		if err != nil {
			return nil, err
		}
	}
	out := &membershipdto.Library{Pagination: pg}
	found := false
	for _, r := range rows {
		var dates []time.Time
		var expires *time.Time
		if r.ProductID != nil {
			dates = starts[*r.ProductID]
		} else if r.TierID != nil && member != nil && *r.TierID == member.TierID && member.AssignedAt != nil {
			dates = []time.Time{member.AssignedAt.Time()}
			if member.ExpiresAt != nil {
				expires = member.ExpiresAt.TimePtr()
			}
		}
		entry := contentWindow(r, dates, expires, now)
		if r.ID == req.Read && entry.CanRead {
			// 目录与资格计算期间可能改稿或停用；读取正文时再次匹配版本和可用状态。
			article, e := s.contentItem(ctx, project, site, r.ID, r.Revision)
			if e != nil {
				return nil, e
			}
			entry.Body = article.Body
			found = true
		}
		out.Entries = append(out.Entries, entry)
	}
	if req.Read != "" && !found {
		return nil, membershipenums.Err(membershipenums.ErrContentDenied)
	}
	return out, nil
}
