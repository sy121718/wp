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
	"time"
	"unicode"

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
	case "unread", "read", "handled", "spam":
		return s, true
	case "restore":
		return s, !allowEmpty
	default:
		return "", false
	}
}

// FormInbox 通过可见页面或工程作用域读取表单收件，支持状态筛选与整站查看。
func (s *Service) FormInbox(ctx context.Context, req *presentationdto.SiteFormInboxQuery) (*presentationcontract.SiteFormInbox, error) {
	return s.readFormInbox(ctx, req, false)
}

func (s *Service) readFormInbox(ctx context.Context, req *presentationdto.SiteFormInboxQuery, export bool) (*presentationcontract.SiteFormInbox, error) {
	if req == nil {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	status, ok := normalizeFormInboxStatus(req.Status, true)
	if !ok || strings.ContainsRune(req.Keyword, 0) {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	var inbox *presentationcontract.SiteFormInbox
	var err error
	if strings.TrimSpace(req.PageID) == "" {
		inbox, err = s.projectFormInbox(ctx, req, status)
	} else {
		inbox, err = s.pageFormInbox(ctx, req, status)
	}
	if err != nil {
		return nil, err
	}
	inbox.Keyword = strings.TrimSpace(req.Keyword)
	if inbox.ProjectID == "" || inbox.PageID != "" && len(inbox.Forms) == 0 {
		return inbox, nil
	}
	filter := presentationmodel.FormSubmissionFilter{
		Source: presentationmodel.FormSubmissionSource{ProjectID: inbox.ProjectID, Locale: inbox.Locale},
		SiteID: inbox.SiteID, Instance: inbox.Instance, Keyword: inbox.Keyword, Status: status,
	}
	if inbox.PageID != "" {
		filter.Source.SourceType = publish.SourceTypePage
		filter.Source.SourceID = inbox.PageID
	}
	sites := inbox.Sites
	if inbox.SiteID != "" {
		sites = []presentationcontract.SiteFormProjectOption{{ID: inbox.SiteID}}
	}
	for _, site := range sites {
		flags := s.formFeatures(inbox.ProjectID, site.ID)
		if flags.Has(projectcontract.FeatureFormNotify) {
			inbox.NotifyEnabled = true
		}
		if flags.Has(projectcontract.FeatureFormSpam) {
			inbox.SpamEnabled = true
			filter.SpamSites = append(filter.SpamSites, site.ID)
		}
	}
	if status == "spam" {
		if !inbox.SpamEnabled {
			return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
		}
		filter.IsSpam = true
		filter.Status = ""
	}
	page, limit := pagination.NormalizePageParams(req.Page, req.Limit, 20, 100)
	resolve := pagination.ByPage(page, limit)
	if export {
		page, limit = 1, formInboxExportMaxRows
		filter.CheckExportBytes = checkFormExportBytes
		resolve = func(total int64) (int, int) {
			if total > formInboxExportMaxRows {
				return 0, 0
			}
			return 0, formInboxExportMaxRows
		}
	}
	rows, total, err := s.m.ListFormSubmissions(ctx, filter, resolve)
	if err != nil {
		return nil, err
	}
	if export && total > formInboxExportMaxRows {
		return nil, presentationenums.Err(presentationenums.ErrFormExportLimit)
	}
	inbox.Pagination = pagination.NewPage(total, page, limit)
	inbox.Rows, err = decodeSubmissionRows(rows)
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		var flags projectcontract.FeatureSet
		if row.SourceSiteID != nil {
			flags = s.formFeatures(inbox.ProjectID, *row.SourceSiteID)
		}
		inbox.Rows[i].NotifyEnabled = flags.Has(projectcontract.FeatureFormNotify)
		if !flags.Has(projectcontract.FeatureFormSpam) {
			inbox.Rows[i].StatusTargets = slices.DeleteFunc(inbox.Rows[i].StatusTargets, func(v string) bool { return v == "spam" || v == "restore" })
		}
	}
	if !export && inbox.NotifyEnabled {
		if err := s.fillFormNotificationFacts(ctx, inbox); err != nil {
			return nil, err
		}
	}
	return inbox, nil
}

func (s *Service) pageFormInbox(ctx context.Context, req *presentationdto.SiteFormInboxQuery, status string) (*presentationcontract.SiteFormInbox, error) {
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
	if strings.TrimSpace(siteID) == "" || req.SiteID != "" && req.SiteID != siteID || req.Project != "" && req.Project != projectID {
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
	selected := false
	for _, p := range projects {
		opts = append(opts, presentationcontract.SiteFormProjectOption{ID: p.ID, Name: p.Name})
		if p.ID == pid {
			pname = p.Name
			selected = true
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
	if !selected {
		return nil, presentationenums.Err(presentationenums.ErrNotFound)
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
			IsSpam:    row.IsSpam,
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
		if row.IsSpam {
			receipt.StatusTargets = []string{"restore"}
		} else {
			receipt.StatusTargets = append(receipt.StatusTargets, "spam")
		}
		if err := json.Unmarshal(row.Payload, &receipt.Fields); err != nil {
			return nil, err
		}
		out = append(out, receipt)
	}
	return out, nil
}

// UpdateFormSubmissionStatus 更新站点表单收件的处理状态或隔离标记。
func (s *Service) UpdateFormSubmissionStatus(ctx context.Context, req *presentationdto.SiteFormInboxStatusFormReq) error {
	if req == nil || req.ID <= 0 || strings.TrimSpace(req.ProjectID) == "" {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	return s.changeFormInboxStatus(ctx, req.ProjectID, []int64{req.ID}, req.Status)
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
	ids, err := parseFormInboxBulkIDs(req.IDs)
	if err != nil {
		return err
	}
	return s.changeFormInboxStatus(ctx, req.ProjectID, ids, req.Status)
}

func (s *Service) changeFormInboxStatus(ctx context.Context, projectID string, ids []int64, raw string) error {
	status, ok := normalizeFormInboxStatus(raw, false)
	if !ok {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	if _, err := s.project.Detail(ctx, &projectcontract.DetailReq{ID: projectID}); err != nil {
		return err
	}
	return s.writeFormSubmissions(ctx, projectID, ids, func(tx *gorm.DB, found []presentationmodel.LockedFormSubmission) (int64, error) {
		for _, row := range found {
			if (status == "spam" || status == "restore") && !s.formFeatures(projectID, row.SourceSiteID).Has(projectcontract.FeatureFormSpam) {
				return 0, presentationenums.Err(presentationenums.ErrInvalidParam)
			}
			if row.IsSpam != (status == "restore") {
				return 0, presentationenums.Err(presentationenums.ErrFormSpamChanged)
			}
		}
		switch status {
		case "spam":
			notices, err := s.m.LockFormNotificationsBySubmissionsTx(tx, projectID, ids)
			if err != nil {
				return 0, err
			}
			for _, notice := range notices {
				if notice.State == "sending" {
					return 0, facing.WithStatus(presentationenums.Err(presentationenums.ErrFormNoticeChanged), 409)
				}
			}
			if err := s.m.BlockQueuedFormNotificationsTx(tx, projectID, ids, "spam_review", time.Now().UTC()); err != nil {
				return 0, err
			}
			return s.m.SetSubmissionsSpamTx(tx, projectID, ids, true)
		case "restore":
			// 仅解除隔离。人工核对后才能重试，避免旧任务或误触恢复造成重复投递。
			return s.m.SetSubmissionsSpamTx(tx, projectID, ids, false)
		default:
			return s.m.UpdateSubmissionStatusesTx(tx, projectID, ids, status)
		}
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
	return s.writeFormSubmissions(ctx, req.ProjectID, ids, func(tx *gorm.DB, _ []presentationmodel.LockedFormSubmission) (int64, error) {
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

func (s *Service) writeFormSubmissions(ctx context.Context, projectID string, ids []int64, write func(*gorm.DB, []presentationmodel.LockedFormSubmission) (int64, error)) error {
	return s.m.FormSubmissionsTx(ctx, projectID, func(tx *gorm.DB) error {
		found, err := s.m.LockSubmissionsTx(tx, projectID, ids)
		if err != nil {
			return err
		}
		if len(found) != len(ids) {
			present := make(map[int64]bool, len(found))
			for _, row := range found {
				present[row.ID] = true
			}
			var blocked []facing.BlockedItem
			for _, id := range ids {
				if !present[id] {
					blocked = append(blocked, facing.BlockedItem{ID: strconv.FormatInt(id, 10), ReasonKey: presentationenums.ErrNotFound})
				}
			}
			return facing.WithBlockedItems(presentationenums.Err(presentationenums.ErrNotFound), blocked)
		}
		affected, err := write(tx, found)
		if err != nil {
			return err
		}
		if affected != int64(len(ids)) {
			return fmt.Errorf("收件批量写入行数异常：预期 %d，实际 %d", len(ids), affected)
		}
		return nil
	})
}

// 分别限制数据库读取量、异构字段的并集以及最终 CSV 大小。
const (
	formInboxExportMaxRows   = 5000
	formInboxExportMaxFields = 128
	formInboxExportMaxBytes  = 16 << 20
)

func checkFormExportBytes(size int64) error {
	if size > formInboxExportMaxBytes {
		return presentationenums.Err(presentationenums.ErrFormExportLimit)
	}
	return nil
}

// FormInboxExport 与列表共用归属和筛选，一次快照导出，超量拒绝以免遗漏。
func (s *Service) FormInboxExport(ctx context.Context, req *presentationdto.SiteFormInboxQuery) ([]byte, error) {
	inbox, err := s.readFormInbox(ctx, req, true)
	if err != nil {
		return nil, err
	}
	return formInboxCSV(inbox.Rows)
}

// safeCSVCell 防止表格软件忽略前导空白或不可见字符后将访客文本当作公式。
func safeCSVCell(v string) string {
	for _, r := range v {
		switch r {
		case '=', '+', '-', '@', '\t', '\r', '\n', '＝', '＋', '－', '＠':
			return "'" + v
		}
		if !unicode.IsSpace(r) && !unicode.IsControl(r) && !unicode.Is(unicode.Cf, r) {
			break
		}
	}
	return v
}

// formInboxCSV 把收件列表写进 CSV：列 = 固定头 + 全部出现过的字段名并集（字典序）。
func formInboxCSV(rows []presentationcontract.SiteFormReceipt) ([]byte, error) {
	seen := make(map[string]struct{}, 8)
	for _, row := range rows {
		for name := range row.Fields {
			seen[name] = struct{}{}
			if len(seen) > formInboxExportMaxFields {
				return nil, presentationenums.Err(presentationenums.ErrFormExportLimit)
			}
		}
	}
	fields := make([]string, 0, len(seen))
	for name := range seen {
		fields = append(fields, name)
	}
	sort.Strings(fields)

	// 前置 BOM 使电子表格按 UTF-8 打开。
	buf := bytes.NewBufferString("\ufeff")
	writer := csv.NewWriter(buf)
	headers := make([]string, 0, 4+len(fields))
	headers = append(headers, "收件时间", "来源页面", "表单实例", "状态")
	for _, name := range fields {
		headers = append(headers, safeCSVCell(name))
	}
	if err := writer.Write(headers); err != nil {
		return nil, err
	}
	for _, row := range rows {
		status := row.Status
		if row.IsSpam {
			status = "spam"
		}
		line := make([]string, 0, 4+len(fields))
		line = append(line,
			row.CreatedAt.Local().Format("2006-01-02 15:04:05"),
			safeCSVCell(row.PagePath),
			safeCSVCell(row.Instance),
			safeCSVCell(status),
		)
		for _, name := range fields {
			line = append(line, safeCSVCell(row.Fields[name]))
		}
		if err := writer.Write(line); err != nil {
			return nil, err
		}
		if err := checkFormExportBytes(int64(buf.Len())); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	if err := checkFormExportBytes(int64(buf.Len())); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
