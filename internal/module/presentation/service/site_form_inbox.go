package presentationservice

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gorm.io/gorm"

	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/publish"
	"go_wp/pkg/web/bulkids"
)

func samePublishedPath(a, b string) bool {
	if a == b {
		return true
	}
	na, errA := publish.NormalizeURL(a)
	nb, errB := publish.NormalizeURL(b)
	return errA == nil && errB == nil && na == nb
}

func normalizeFormInboxStatus(raw string, allowEmpty bool) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "":
		return "", allowEmpty
	case "unread", "read", "handled":
		return s, true
	default:
		return "", false
	}
}

// FormInbox 通过可见页面或工程作用域读取表单收件，支持状态筛选与整站查看。
func (s *Service) FormInbox(ctx context.Context, req *presentationdto.SiteFormInboxQuery) (*presentationcontract.SiteFormInbox, error) {
	if req == nil {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	status, ok := normalizeFormInboxStatus(req.Status, true)
	if !ok {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	if strings.TrimSpace(req.PageID) == "" {
		return s.projectFormInbox(ctx, req, status)
	}
	projectID, err := s.actionPages.ProjectOfPage(ctx, req.PageID)
	if err != nil {
		return nil, err
	}
	project, err := s.project.Detail(ctx, &projectcontract.DetailReq{ID: projectID})
	if err != nil {
		return nil, err
	}
	locale := req.Locale
	if locale == "" {
		locale, err = s.project.DefaultLocale(ctx, projectID)
		if err != nil {
			return nil, err
		}
	}
	path, err := s.actionPages.PublishedPagePath(ctx, projectID, req.PageID, locale)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, presentationenums.Err(presentationenums.ErrNotFound)
	}
	siteID, err := s.actionPages.SiteOfPage(ctx, req.PageID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(siteID) == "" {
		return nil, presentationenums.Err(presentationenums.ErrNotFound)
	}
	scopedPub, perr := publish.PublicationStoreForSpace(publish.ActiveRoot(), siteID)
	if perr != nil {
		return nil, perr
	}
	art, _, err := scopedPub.ActiveArtifact(s.store, path)
	if err != nil {
		return nil, err
	}
	if art == nil || art.Manifest.SourceType != publish.SourceTypePage || art.Manifest.SourceID != req.PageID ||
		art.Manifest.References == nil || art.Manifest.References.ProjectID != projectID ||
		!samePublishedPath(art.Manifest.CanonicalPath, path) || art.Manifest.Lang != locale {
		return nil, presentationenums.Err(presentationenums.ErrNotFound)
	}
	inbox := &presentationcontract.SiteFormInbox{
		PageID: req.PageID, ProjectID: projectID, ProjectName: project.Name, SiteID: siteID,
		Path: path, Locale: locale, Instance: req.Instance, Status: status,
	}
	for _, form := range art.Manifest.Forms {
		inbox.Forms = append(inbox.Forms, form.Instance)
	}
	slices.Sort(inbox.Forms)
	if inbox.Instance == "" {
		if len(inbox.Forms) == 0 {
			return inbox, nil
		}
		inbox.Instance = inbox.Forms[0]
	} else if !slices.Contains(inbox.Forms, inbox.Instance) {
		return nil, presentationenums.Err(presentationenums.ErrNotFound)
	}
	page, limit := pagination.NormalizePageParams(req.Page, req.Limit, 20, 100)
	rows, total, err := s.m.ListFormSubmissions(ctx, formSubmissionSource(&art.Manifest), siteID, inbox.Instance, status, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	inbox.Pagination = pagination.NewPage(total, page, limit)
	inbox.Rows, err = decodeSubmissionRows(rows)
	if err != nil {
		return nil, err
	}
	if err := s.fillFormNotificationFacts(ctx, inbox); err != nil {
		return nil, err
	}
	return inbox, nil
}

func (s *Service) projectFormInbox(ctx context.Context, req *presentationdto.SiteFormInboxQuery, status string) (*presentationcontract.SiteFormInbox, error) {
	projects, err := s.project.List(ctx)
	if err != nil {
		return nil, err
	}
	pid := projectcontract.PickSelected(req.Project, projects)
	opts := make([]presentationcontract.SiteFormProjectOption, 0, len(projects))
	pname := ""
	for _, p := range projects {
		opts = append(opts, presentationcontract.SiteFormProjectOption{ID: p.ID, Name: p.Name})
		if p.ID == pid {
			pname = p.Name
		}
	}
	inbox := &presentationcontract.SiteFormInbox{
		ProjectID: pid, ProjectName: pname, Path: "—",
		Locale: strings.TrimSpace(req.Locale), Instance: strings.TrimSpace(req.Instance),
		Status: status, Projects: opts, SiteID: strings.TrimSpace(req.SiteID),
	}
	if pid == "" {
		return inbox, nil
	}
	if s.sites != nil {
		sites, err := s.sites.ListSites(ctx, pid)
		if err != nil {
			return nil, err
		}
		for _, site := range sites {
			inbox.Sites = append(inbox.Sites, presentationcontract.SiteFormProjectOption{ID: site.ID, Name: site.Name})
		}
		if inbox.SiteID != "" {
			site, err := s.sites.GetSite(ctx, pid, inbox.SiteID)
			if err != nil {
				return nil, err
			}
			if site == nil || site.ProjectID != pid {
				return nil, presentationenums.Err(presentationenums.ErrNotFound)
			}
		}
	} else if inbox.SiteID != "" {
		return nil, presentationenums.Err(presentationenums.ErrNotFound)
	}
	page, limit := pagination.NormalizePageParams(req.Page, req.Limit, 20, 100)
	src := presentationmodel.FormSubmissionSource{ProjectID: pid, Locale: inbox.Locale}
	rows, total, err := s.m.ListFormSubmissions(ctx, src, strings.TrimSpace(req.SiteID), inbox.Instance, status, pagination.ByPage(page, limit))
	if err != nil {
		return nil, err
	}
	inbox.Pagination = pagination.NewPage(total, page, limit)
	inbox.Rows, err = decodeSubmissionRows(rows)
	if err != nil {
		return nil, err
	}
	if err := s.fillFormNotificationFacts(ctx, inbox); err != nil {
		return nil, err
	}
	return inbox, nil
}

func decodeSubmissionRows(rows []*presentationmodel.FormSubmissionEntity) ([]presentationcontract.SiteFormReceipt, error) {
	out := make([]presentationcontract.SiteFormReceipt, 0, len(rows))
	for _, row := range rows {
		st := strings.TrimSpace(row.Status)
		if st == "" {
			st = "unread"
		}
		receipt := presentationcontract.SiteFormReceipt{
			ID:        row.ID,
			PagePath:  row.PagePath,
			Instance:  row.FormNodeID,
			Status:    st,
			CreatedAt: row.CreateTime,
		}
		switch st {
		case "unread":
			receipt.StatusTargets = []string{"read", "handled"}
		case "read":
			receipt.StatusTargets = []string{"handled"}
		case "handled":
			receipt.StatusTargets = []string{"unread"}
		}
		if err := json.Unmarshal(row.Payload, &receipt.Fields); err != nil {
			return nil, err
		}
		out = append(out, receipt)
	}
	return out, nil
}

// UpdateFormSubmissionStatus 更新站点表单收件的处理状态（unread / read / handled）。
func (s *Service) UpdateFormSubmissionStatus(ctx context.Context, req *presentationdto.SiteFormInboxStatusFormReq) error {
	if req == nil || req.ID <= 0 || strings.TrimSpace(req.ProjectID) == "" {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	status, ok := normalizeFormInboxStatus(req.Status, false)
	if !ok {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	if _, err := s.project.Detail(ctx, &projectcontract.DetailReq{ID: req.ProjectID}); err != nil {
		return err
	}
	updated, err := s.m.UpdateSubmissionStatus(ctx, req.ProjectID, req.ID, status)
	if err != nil {
		return err
	}
	if !updated {
		return presentationenums.Err(presentationenums.ErrNotFound)
	}
	return nil
}

func parseFormInboxBulkIDs(raw []string) ([]int64, error) {
	norm, err := bulkids.Normalize(raw)
	if err != nil {
		return nil, err
	}
	if len(norm) == 0 {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	out := make([]int64, 0, len(norm))
	for _, s := range norm {
		id, perr := strconv.ParseInt(s, 10, 64)
		if perr != nil || id <= 0 {
			return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
		}
		out = append(out, id)
	}
	return out, nil
}

// BulkUpdateFormSubmissionStatus 批量更新站点表单收件的处理状态。
func (s *Service) BulkUpdateFormSubmissionStatus(ctx context.Context, req *presentationdto.SiteFormInboxBulkStatusFormReq) error {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	status, ok := normalizeFormInboxStatus(req.Status, false)
	if !ok {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	ids, err := parseFormInboxBulkIDs(req.IDs)
	if err != nil {
		return err
	}
	if _, err := s.project.Detail(ctx, &projectcontract.DetailReq{ID: req.ProjectID}); err != nil {
		return err
	}
	return s.writeFormSubmissions(ctx, req.ProjectID, ids, func(tx *gorm.DB) (int64, error) {
		return s.m.UpdateSubmissionStatusesTx(tx, req.ProjectID, ids, status)
	})
}

// BulkDeleteFormSubmissions 批量删除站点表单收件。
func (s *Service) BulkDeleteFormSubmissions(ctx context.Context, req *presentationdto.SiteFormInboxBulkDeleteFormReq) error {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	ids, err := parseFormInboxBulkIDs(req.IDs)
	if err != nil {
		return err
	}
	if _, err := s.project.Detail(ctx, &projectcontract.DetailReq{ID: req.ProjectID}); err != nil {
		return err
	}
	return s.writeFormSubmissions(ctx, req.ProjectID, ids, func(tx *gorm.DB) (int64, error) {
		notices, err := s.m.LockFormNotificationsBySubmissionsTx(tx, req.ProjectID, ids)
		if err != nil {
			return 0, err
		}
		for _, notice := range notices {
			if notice.State == "sending" || notice.State == "unknown" {
				return 0, facing.WithStatus(presentationenums.Err(presentationenums.ErrFormNoticeChanged), 409)
			}
		}
		return s.m.DeleteSubmissionsTx(tx, req.ProjectID, ids)
	})
}

func (s *Service) writeFormSubmissions(ctx context.Context, projectID string, ids []int64, write func(*gorm.DB) (int64, error)) error {
	return s.m.FormSubmissionsTx(ctx, projectID, func(tx *gorm.DB) error {
		found, err := s.m.LockSubmissionIDsTx(tx, projectID, ids)
		if err != nil {
			return err
		}
		if len(found) != len(ids) {
			present := make(map[int64]bool, len(found))
			for _, id := range found {
				present[id] = true
			}
			var blocked []facing.BlockedItem
			for _, id := range ids {
				if !present[id] {
					blocked = append(blocked, facing.BlockedItem{ID: strconv.FormatInt(id, 10), ReasonKey: presentationenums.ErrNotFound})
				}
			}
			return facing.WithBlockedItems(presentationenums.Err(presentationenums.ErrNotFound), blocked)
		}
		affected, err := write(tx)
		if err != nil {
			return err
		}
		if affected != int64(len(ids)) {
			return fmt.Errorf("收件批量写入行数异常：预期 %d，实际 %d", len(ids), affected)
		}
		return nil
	})
}

// formInboxExportMaxRows 是导出上限：超过的收件请先缩小筛选（状态 / 表单 / 页面）。
const formInboxExportMaxRows = 5000

// FormInboxExport 按当前筛选逐页取全部收件（上限 formInboxExportMaxRows），组装成 CSV 字节。
// 列 = 收件时间 / 来源页面 / 表单实例 / 状态 + 各收件字段名并集（字典序）；带 UTF-8 BOM。
func (s *Service) FormInboxExport(ctx context.Context, req *presentationdto.SiteFormInboxQuery) ([]byte, error) {
	if req == nil {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	const pageSize = 100
	rows := make([]presentationcontract.SiteFormReceipt, 0, pageSize)
	for page := 1; len(rows) < formInboxExportMaxRows; page++ {
		scoped := *req
		scoped.Page, scoped.Limit = page, pageSize
		inbox, err := s.FormInbox(ctx, &scoped)
		if err != nil {
			return nil, err
		}
		rows = append(rows, inbox.Rows...)
		if len(inbox.Rows) == 0 || len(inbox.Rows) < pageSize || int64(len(rows)) >= inbox.Pagination.Total {
			break
		}
	}
	if len(rows) > formInboxExportMaxRows {
		rows = rows[:formInboxExportMaxRows]
	}
	return formInboxCSV(rows), nil
}

// safeCSVCell 阻止 CSV 公式注入：访客可控文本以公式引导符开头时前置单引号。
func safeCSVCell(v string) string {
	if v == "" {
		return ""
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	default:
		return v
	}
}

// formInboxCSV 把收件列表写进 CSV：列 = 固定头 + 全部出现过的字段名并集（字典序）。
func formInboxCSV(rows []presentationcontract.SiteFormReceipt) []byte {
	seen := make(map[string]struct{}, 8)
	for _, row := range rows {
		for name := range row.Fields {
			seen[name] = struct{}{}
		}
	}
	fields := make([]string, 0, len(seen))
	for name := range seen {
		fields = append(fields, name)
	}
	sort.Strings(fields)

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	headers := make([]string, 0, 4+len(fields))
	headers = append(headers, "收件时间", "来源页面", "表单实例", "状态")
	for _, name := range fields {
		headers = append(headers, safeCSVCell(name))
	}
	_ = writer.Write(headers)
	for _, row := range rows {
		line := make([]string, 0, 4+len(fields))
		line = append(line,
			row.CreatedAt.Local().Format("2006-01-02 15:04:05"),
			safeCSVCell(row.PagePath),
			safeCSVCell(row.Instance),
			safeCSVCell(row.Status),
		)
		for _, name := range fields {
			line = append(line, safeCSVCell(row.Fields[name]))
		}
		_ = writer.Write(line)
	}
	writer.Flush()
	// 前置 BOM 让 Excel 按 UTF-8 打开，否则中文列名会变乱码。
	return append([]byte("\ufeff"), buf.Bytes()...)
}
