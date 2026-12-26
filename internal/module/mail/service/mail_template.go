package mailservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	htmltemplate "html/template"
	"strings"
	"text/template"
	"time"

	"gorm.io/gorm"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailmodel "go_wp/internal/module/mail/model"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
)

const templateOption = "missingkey=error"

func (s *Service) UpsertTemplate(ctx context.Context, req *maildto.SaveTemplateReq) (res *maildto.TemplateItem, err error) {
	if req == nil || strings.TrimSpace(req.TemplateKey) == "" || strings.TrimSpace(req.Subject) == "" {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}

	var (
		bodyJSON     mailmodel.JSONMap
		compiledHTML string
		compiledText string
	)
	if len(req.BodyJSON) > 0 {
		var tree TemplateTree
		if uerr := json.Unmarshal(req.BodyJSON, &tree); uerr != nil {
			return nil, fmt.Errorf("%w: %s", mailenums.Err(mailenums.ErrTemplateSyntax), uerr.Error())
		}
		// 商品卡片块在编译前按 contract 读口展开为卡片 HTML（未接线时展开为空，不阻断保存）。
		s.ExpandProductCards(ctx, &tree)
		html, text, cerr := CompileTemplate(s.renderer, tree)
		if cerr != nil {
			return nil, fmt.Errorf("%w: %s", mailenums.Err(mailenums.ErrTemplateSyntax), cerr.Error())
		}
		if uerr := json.Unmarshal(req.BodyJSON, &bodyJSON); uerr != nil {
			return nil, fmt.Errorf("%w: %s", mailenums.Err(mailenums.ErrTemplateSyntax), uerr.Error())
		}
		compiledHTML, compiledText = html, text
	}

	checkHTML, checkText := req.BodyHTML, req.BodyText
	if compiledHTML != "" {
		checkHTML, checkText = compiledHTML, compiledText
	}
	if _, _, _, rerr := RenderTemplate(req.Subject, checkHTML, checkText, map[string]any{}); rerr != nil && !isMissingKeyErr(rerr) {
		return nil, fmt.Errorf("%w: %s", mailenums.Err(mailenums.ErrTemplateSyntax), rerr.Error())
	}
	fields := map[string]any{
		"name":               strings.TrimSpace(req.Name),
		"subject":            req.Subject,
		"body_html":          req.BodyHTML,
		"body_text":          req.BodyText,
		"body_json":          bodyJSON,
		"body_compiled_html": compiledHTML,
		"body_compiled_text": compiledText,
		"status":             mailmodel.TemplateStatusEnabled,
		"update_time":        time.Now(),
	}
	if len(req.Variables) > 0 {
		fields["variables"] = mailmodel.StringArray(req.Variables)
	}
	e := &mailmodel.MailTemplateEntity{
		TemplateKey:      strings.TrimSpace(req.TemplateKey),
		Locale:           strings.TrimSpace(req.Locale),
		Name:             strings.TrimSpace(req.Name),
		Subject:          req.Subject,
		BodyHTML:         req.BodyHTML,
		BodyText:         req.BodyText,
		BodyJSON:         bodyJSON,
		BodyCompiledHTML: compiledHTML,
		BodyCompiledText: compiledText,
		Status:           mailmodel.TemplateStatusEnabled,
		Version:          1,
	}
	if len(req.Variables) > 0 {
		e.Variables = mailmodel.StringArray(req.Variables)
	}

	// 编辑时带 base_version：乐观锁 + 历史版本。未带则沿用 upsert（自动化/测试的幂等写入）。
	if req.BaseVersion > 0 {
		existing, gerr := s.m.GetTemplate(ctx, e.TemplateKey, e.Locale)
		if gerr != nil {
			return nil, mailenums.Err(mailenums.ErrTemplateNotFound)
		}
		if existing.Version != req.BaseVersion {
			return nil, mailenums.Err(mailenums.ErrTemplateVersionConflict)
		}
		if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
			affected, uerr := s.m.UpdateTemplateWithVersionTx(ctx, tx, existing.ID, req.BaseVersion, fields)
			if uerr != nil {
				return uerr
			}
			if !affected {
				return mailenums.Err(mailenums.ErrTemplateVersionConflict)
			}
			if verr := s.m.InsertTemplateVersionTx(ctx, tx, &mailmodel.MailTemplateVersionEntity{
				TemplateID: existing.ID, Version: existing.Version,
				Subject: existing.Subject, BodyHTML: existing.BodyHTML, BodyText: existing.BodyText,
				BodyJSON: existing.BodyJSON, CreateBy: req.OperatorID,
			}); verr != nil {
				return verr
			}
			return s.m.TrimTemplateVersionsTx(ctx, tx, existing.ID, 20)
		}); err != nil {
			return nil, err
		}
		row, rerr := s.m.GetTemplate(ctx, e.TemplateKey, e.Locale)
		if rerr != nil {
			return nil, rerr
		}
		s.invalidateTemplateCache()
		return templateItemOf(row), nil
	}

	if err = s.m.UpsertTemplate(ctx, e); err != nil {
		return nil, err
	}
	s.invalidateTemplateCache()
	return templateItemOf(e), nil
}

// ListTemplateVersions 列出模板最近 20 个历史版本。
func (s *Service) ListTemplateVersions(ctx context.Context, templateID uint64) ([]*maildto.TemplateVersionItem, error) {
	list, err := s.m.ListTemplateVersions(ctx, templateID, 20)
	if err != nil {
		return nil, err
	}
	out := make([]*maildto.TemplateVersionItem, 0, len(list))
	for _, v := range list {
		item := &maildto.TemplateVersionItem{
			Version: v.Version, Subject: v.Subject, BodyHTML: v.BodyHTML, BodyText: v.BodyText,
		}
		if v.CreateTime != nil {
			item.CreateTime = v.CreateTime.Format(time.RFC3339)
		}
		out = append(out, item)
	}
	return out, nil
}

// RollbackTemplate 把模板内容回滚到指定历史版本（回滚本身也写一个新版本，保证可再回滚）。
func (s *Service) RollbackTemplate(ctx context.Context, templateKey, locale string, version int64) error {
	tpl, err := s.m.GetTemplate(ctx, templateKey, locale)
	if err != nil {
		return mailenums.Err(mailenums.ErrTemplateNotFound)
	}
	old, verr := s.m.GetTemplateVersion(ctx, tpl.ID, version)
	if verr != nil {
		return mailenums.Err(mailenums.ErrTemplateNotFound)
	}
	// BodyJSON 只在历史版本确实存过块树时回传：mustJSON(nil) 是字面量 "null"，
	// 传给 UpsertTemplate 会先 Unmarshal 成空树再走块树编译分支，纯 HTML 模板直接报错。
	req := &maildto.SaveTemplateReq{
		TemplateKey: tpl.TemplateKey, Locale: tpl.Locale, Name: tpl.Name,
		Subject: old.Subject, BodyHTML: old.BodyHTML, BodyText: old.BodyText,
		BaseVersion: tpl.Version,
	}
	if old.BodyJSON != nil {
		if raw := mustJSON(old.BodyJSON); len(raw) > 0 && string(raw) != "null" {
			req.BodyJSON = json.RawMessage(raw)
		}
	}
	_, rerr := s.UpsertTemplate(ctx, req)
	return rerr
}

func (s *Service) ListTemplates(ctx context.Context, key string) (res []*maildto.TemplateItem, err error) {
	list, err := s.m.ListTemplates(ctx, key)
	if err != nil {
		return nil, err
	}
	res = make([]*maildto.TemplateItem, 0, len(list))
	for _, e := range list {
		res = append(res, templateItemOf(e))
	}
	return res, nil
}

// TemplateListFilter 区分未筛选语言与显式选择无语言的通用模板。
func TemplateListFilter(query *maildto.MailTemplateQuery) maildto.TemplateFilter {
	locale := strings.TrimSpace(query.Locale)
	filter := maildto.TemplateFilter{Keyword: query.Keyword, HasLocale: locale != "", HasFilter: query.Keyword != "" || locale != ""}
	if locale != "__common__" {
		filter.Locale = locale
	}
	return filter
}

func (s *Service) ListTemplatesPage(ctx context.Context, filter maildto.TemplateFilter, page, limit int) (res []*maildto.TemplateItem, pg pagination.Page, err error) {
	criteria := mailmodel.TemplateListFilter{Keyword: filter.Keyword, Locale: filter.Locale, IncludeLocale: filter.HasLocale}
	total, err := s.m.CountTemplates(ctx, criteria)
	if err != nil {
		return nil, pg, err
	}
	pg = pagination.NewPage(total, page, limit)
	list, err := s.m.ListTemplatesPage(ctx, criteria, pagination.PageOffset(pg.Page, pg.Limit), pg.Limit)
	if err != nil {
		return nil, pg, err
	}
	res = make([]*maildto.TemplateItem, 0, len(list))
	for _, e := range list {
		res = append(res, templateItemOf(e))
	}
	return res, pg, nil
}

// TemplateLocales 给出筛选下拉用的语言清单（去重、空串表示「通用」）。
func (s *Service) TemplateLocales(ctx context.Context) ([]string, error) {
	return s.m.ListTemplateLocales(ctx)
}

// TemplateForEditor 保留未指定键、指定新键和已有模板的不同编辑基线。
// 只有从未保存块树的模板才使用空树，读取或校验失败不能覆盖已有内容。
func (s *Service) TemplateForEditor(ctx context.Context, key, locale string) (*maildto.TemplateItem, *maildto.TemplateEditorMeta, error) {
	key = strings.TrimSpace(key)
	item := &maildto.TemplateItem{}
	var tree mailmodel.JSONMap
	if key != "" {
		locale = strings.TrimSpace(locale)
		e, err := s.m.GetTemplate(ctx, key, locale)
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			item.TemplateKey = key
			item.Locale = locale
		case err != nil:
			return nil, nil, err
		default:
			item = templateItemOf(e)
			tree = e.BodyJSON
		}
	}
	if tree == nil {
		tree = mailmodel.JSONMap{"schema": 1, "root": map[string]any{"key": "root", "type": tplBody, "children": []any{}}}
	} else {
		var stored TemplateTree
		if err := json.Unmarshal(item.BodyJSON, &stored); err != nil {
			return nil, nil, err
		}
		// 保存时商品卡片按 raw 块校验。只展开校验副本，不取商品数据，编辑器仍收到原始节点。
		expandProductCardsNode(ctx, nil, nil, &stored.Root)
		if err := ValidateTree(stored); err != nil {
			return nil, nil, err
		}
	}
	return item, &maildto.TemplateEditorMeta{
		Tree:         tree,
		CompiledHTML: item.BodyCompiledHTML,
		CompiledText: item.BodyCompiledText,
		Version:      item.Version,
	}, nil
}

func (s *Service) DeleteTemplate(ctx context.Context, key, locale string) (err error) {
	tpl, gerr := s.m.GetTemplate(ctx, key, locale)
	if gerr != nil {
		return mailenums.Err(mailenums.ErrTemplateNotFound)
	}
	_, err = s.DeleteTemplates(ctx, &maildto.DeleteIDsReq{IDs: []uint64{tpl.ID}})
	return err
}

// DeleteTemplates 整批原子删除模板：任一条不存在则整批拒绝，逐条原因进 data.items。
func (s *Service) DeleteTemplates(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error) {
	if req == nil || len(req.IDs) == 0 {
		return 0, mailenums.Err(mailenums.ErrInvalidParam)
	}
	ids, ok := dedupIDs(req.IDs)
	if !ok || len(ids) == 0 {
		return 0, mailenums.Err(mailenums.ErrInvalidParam)
	}
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		rows, lerr := s.m.TemplatesByIDsTx(ctx, tx, ids)
		if lerr != nil {
			return lerr
		}
		if missing := missingIDs(ids, rows, func(t *mailmodel.MailTemplateEntity) uint64 { return t.ID }); len(missing) > 0 {
			return rejectBatch(len(ids), blockedIDs(missing, mailenums.ErrTemplateNotFound))
		}
		// 预置模板挂的是注册验证 / 找回密码 / 订单通知这些链路：删掉等于把功能剪断，
		// 内容随手可改，删除一律拒绝（批量时整批打回并列出是哪几条）。
		var systemIDs []uint64
		for _, row := range rows {
			if row.IsSystem {
				systemIDs = append(systemIDs, row.ID)
			}
		}
		if len(systemIDs) > 0 {
			return rejectBatch(len(ids), blockedIDs(systemIDs, mailenums.ErrTemplateSystem))
		}
		var derr error
		deleted, derr = s.m.DeleteTemplatesByIDsTx(ctx, tx, ids)
		if derr != nil {
			return derr
		}
		if deleted != int64(len(ids)) {
			return rejectBatch(len(ids), blockedIDs(ids, mailenums.ErrTemplateNotFound))
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.invalidateTemplateCache()
	return deleted, nil
}

func bodyOf(tpl *mailmodel.MailTemplateEntity) (html, text string) {
	if tpl == nil {
		return "", ""
	}
	if len(tpl.BodyJSON) > 0 && (strings.TrimSpace(tpl.BodyCompiledHTML) != "" || strings.TrimSpace(tpl.BodyCompiledText) != "") {
		return tpl.BodyCompiledHTML, tpl.BodyCompiledText
	}
	return tpl.BodyHTML, tpl.BodyText
}

func messageSubject(override, original string) string {
	if strings.TrimSpace(override) != "" {
		return override
	}
	return original
}

func RenderTemplate(subject, bodyHTML, bodyText string, vars map[string]any) (sSubject, sHTML, sText string, err error) {
	return renderMessage(subject, bodyHTML, bodyText, vars, templateOption)
}

// 只有 HTML 按插值所在的标签、属性或 URL 上下文转义，标题和纯文本保留原始字符。
func renderMessage(subject, bodyHTML, bodyText string, vars map[string]any, option string) (sSubject, sHTML, sText string, err error) {
	render := func(name, src string) (string, error) {
		if strings.TrimSpace(src) == "" {
			return "", nil
		}
		var buf bytes.Buffer
		if name == "html" {
			t, err := htmltemplate.New(name).Option(option).Parse(src)
			if err != nil {
				return "", err
			}
			if err = t.Execute(&buf, vars); err != nil {
				return "", err
			}
		} else {
			t, err := template.New(name).Option(option).Parse(src)
			if err != nil {
				return "", err
			}
			if err = t.Execute(&buf, vars); err != nil {
				return "", err
			}
		}
		return buf.String(), nil
	}
	if sSubject, err = render("subject", subject); err != nil {
		return "", "", "", err
	}
	if sHTML, err = render("html", bodyHTML); err != nil {
		return "", "", "", err
	}
	if sText, err = render("text", bodyText); err != nil {
		return "", "", "", err
	}
	if strings.TrimSpace(sHTML) == "" && strings.TrimSpace(sText) == "" {
		return "", "", "", mailenums.Err(mailenums.ErrTemplateSyntax)
	}
	return sSubject, sHTML, sText, nil
}

func (s *Service) SendTransactional(ctx context.Context, in *mailcontract.SendInput) (res *mailcontract.SendOutcome, err error) {
	if in == nil {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	sent, serr := s.SendTemplate(ctx, &maildto.SendTemplateReq{
		TemplateKey: in.TemplateKey,
		Locale:      in.Locale,
		To:          in.To,
		Vars:        in.Vars,
	})
	if serr != nil {
		return nil, serr
	}
	return &mailcontract.SendOutcome{Queued: sent.Queued, Suppressed: sent.Suppressed}, nil
}

func (s *Service) writeLog(ctx context.Context, req *maildto.SendTemplateReq, status, subject string, accountID *uint64) (id uint64, err error) {
	e := &mailmodel.MailLogEntity{
		ToEmail:     strings.TrimSpace(req.To),
		Status:      status,
		TemplateKey: strPtr(strings.TrimSpace(req.TemplateKey)),
	}
	if strings.TrimSpace(subject) != "" {
		e.Subject = strPtr(subject)
	}
	if accountID != nil {
		e.AccountID = accountID
	}
	if req.ContactID > 0 {
		contactID := req.ContactID
		e.ContactID = &contactID
	}
	if req.CampaignID > 0 {
		campaignID := req.CampaignID
		e.CampaignID = &campaignID
	}
	if err = s.m.CreateLog(ctx, e); err != nil {
		return 0, err
	}
	return e.ID, nil
}

func isMissingKeyErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "map has no entry for key")
}

func templateItemOf(e *mailmodel.MailTemplateEntity) *maildto.TemplateItem {
	item := &maildto.TemplateItem{
		ID:          e.ID,
		TemplateKey: e.TemplateKey,
		Locale:      e.Locale,
		Name:        e.Name,
		Subject:     e.Subject,
		BodyHTML:    e.BodyHTML,
		BodyText:    e.BodyText,
		Status:      e.Status,
	}
	if len(e.Variables) > 0 {
		item.Variables = append(item.Variables, e.Variables...)
	}
	if len(e.BodyJSON) > 0 {
		if b, err := json.Marshal(e.BodyJSON); err == nil {
			item.BodyJSON = b
		}
	}
	item.Version = e.Version
	item.IsSystem = e.IsSystem
	item.CanDelete = !e.IsSystem
	item.BodyCompiledHTML = e.BodyCompiledHTML
	item.BodyCompiledText = e.BodyCompiledText
	if e.UpdateTime != nil {
		item.UpdateTime = e.UpdateTime.Format(time.RFC3339)
	}
	return item
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// mustJSON 把任意值序列化为 JSON 字节；失败返回空（用于历史版本回填正文）。
func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

// RenderTemplateLenient 渲染时缺失变量留空（不报错），返回正文与缺失键列表。
// 正式发送用：缺变量不应阻断发信，但要留日志供排障（计划书 M6-T2）。
//
// text/template 对 map 缺键在 missingkey=zero/missingkey=default 下拿到的「零值」仍是
// 未定义接口（打印为 <no value>），因此不能靠选项；这里先把模板声明而 vars 未提供的键
// 显式补成空串再渲染，缺失键同时返回给调用方记日志。
func RenderTemplateLenient(subject, bodyHTML, bodyText string, vars map[string]any) (sSubject, sHTML, sText string, missing []string, err error) {
	renderVars := make(map[string]any, len(vars)+4)
	for k, v := range vars {
		renderVars[k] = v
	}
	missing = ExtractTemplateVariables(subject, bodyHTML, bodyText)
	kept := missing[:0]
	for _, key := range missing {
		if _, ok := renderVars[key]; ok {
			continue
		}
		renderVars[key] = ""
		kept = append(kept, key)
	}
	missing = kept
	sSubject, sHTML, sText, err = renderMessage(subject, bodyHTML, bodyText, renderVars, "missingkey=zero")
	return
}
