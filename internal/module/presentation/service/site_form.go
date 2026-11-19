package presentationservice

import (
	"context"
	"strings"
	"time"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/components/form"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	"go_wp/pkg/logger"
)

// 站点表单提交（core.form 收件）：
//
//   - 键白名单来自**发布文档里的表单节点声明**（不是客户端说了算）：
//     按 page_path 反查 presentation 实例 → 取文档 → 找 form 节点的 fields 声明，
//     只收声明里存在的 name，值按类型与长度约束校验。
//   - 提交防刷：同一 IP 哈希在窗口内超过上限拒绝（口径与 comments 限流一致）。
//   - 入库走 RLS 工程作用域；payload 只存白名单键的原样值。

const (
	siteFormRateWindow  = time.Minute * 10
	siteFormRateMax     = 10
	siteFormValueMaxLen = 2000
	siteFormMaxFields   = 40
)

func (s *Service) SubmitSiteForm(ctx context.Context, req *presentationdto.SiteFormSubmitReq) (err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return presentationenums.Err(presentationenums.ErrProjectRequired)
	}
	if len(req.Fields) == 0 {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	if len(req.Fields) > siteFormMaxFields {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}

	// 防刷窗口：同一来源 IP 短时间内大量提交直接拒绝。
	if n, cerr := s.m.CountFormSubmissionsSince(ctx, req.ProjectID, req.IPHash, time.Now().Add(-siteFormRateWindow)); cerr == nil && n >= siteFormRateMax {
		logger.Scene("presentation.form").With("project_id", req.ProjectID).Warn("站点表单提交被限流拒绝")
		return presentationenums.SiteFormRateLimited()
	}

	decl, err := s.siteFormDeclOf(ctx, req.ProjectID, req.PagePath)
	if err != nil {
		return err
	}

	payload, err := filterSiteFormFields(decl, req.Fields)
	if err != nil {
		return err
	}

	row := &presentationmodel.FormSubmissionEntity{
		ProjectID:     strings.TrimSpace(req.ProjectID),
		PagePath:      truncateRunes(strings.TrimSpace(req.PagePath), 500),
		VisitorIPHash: strings.TrimSpace(req.IPHash),
		Locale:        truncateRunes(strings.TrimSpace(req.Locale), 16),
		Payload:       payload,
	}
	if err = s.m.InsertFormSubmission(ctx, row.ProjectID, row); err != nil {
		logger.Scene("presentation.form").Error(err, "站点表单提交写入失败")
		return err // 底层写库错误直接透传：失败出口按 500 归口，不吞细节。
	}
	return nil
}

// siteFormDeclOf 按页面路径反查发布实例，取文档内全部表单节点的字段声明合集。
// 页面可能有多张表单：提交只带字段名，无法区分具体哪张，白名单取并集，
// 重复字段名跨表单由构建器校验（form.go 的 name 去重）保证不冲突。
func (s *Service) siteFormDeclOf(ctx context.Context, projectID, pagePath string) (decl map[string]form.FormField, err error) {
	decl = map[string]form.FormField{}
	if strings.TrimSpace(pagePath) == "" {
		return decl, nil
	}
	inst, err := s.m.FindInstanceByPath(ctx, projectID, strings.TrimSpace(pagePath), "")
	if err != nil {
		// 查不到实例（路径错 / 未发布）：仍接受提交但白名单为空？不行 —— 那等于
		// 放弃了「键白名单来自声明」的约束。找不到声明就拒绝。
		return nil, presentationenums.SiteFormDeclMissing()
	}
	// 文档优先级：覆盖文档（工作台改过的页面文档）→ 当前快照（发布时的文档形态）。
	doc := inst.OverrideDocument
	if len(doc) == 0 && inst.CurrentSnapshotID != nil && *inst.CurrentSnapshotID != "" {
		snap, serr := s.m.GetSnapshot(ctx, *inst.CurrentSnapshotID)
		if serr == nil {
			doc = snap.Document
		}
	}
	if len(doc) == 0 {
		return nil, presentationenums.SiteFormDeclMissing()
	}
	collectFormFields(doc, decl)
	if len(decl) == 0 {
		return nil, presentationenums.SiteFormDeclMissing()
	}
	return decl, nil
}

// collectFormFields 在文档 JSON 里递归找 core.form 节点并收其字段声明。
// 文档结构是 {root:[{id,type,props:{fields:[...]},children:[...]}]}（可多根）。
func collectFormFields(doc json.RawMessage, decl map[string]form.FormField) {
	var probe struct {
		Root []struct {
			Type     string          `json:"type"`
			Props    json.RawMessage `json:"props"`
			Children json.RawMessage `json:"children"`
		} `json:"root"`
	}
	if err := json.Unmarshal(doc, &probe); err != nil {
		return
	}
	var walk func(nodes []struct {
		Type     string          `json:"type"`
		Props    json.RawMessage `json:"props"`
		Children json.RawMessage `json:"children"`
	})
	walk = func(nodes []struct {
		Type     string          `json:"type"`
		Props    json.RawMessage `json:"props"`
		Children json.RawMessage `json:"children"`
	}) {
		for _, n := range nodes {
			if n.Type == form.Type {
				var p form.Props
				if err := json.Unmarshal(n.Props, &p); err == nil {
					for _, f := range p.Fields {
						if _, dup := decl[f.Name]; !dup {
							decl[f.Name] = f
						}
					}
				}
			}
			if len(n.Children) > 0 && string(n.Children) != "null" {
				var kids []struct {
					Type     string          `json:"type"`
					Props    json.RawMessage `json:"props"`
					Children json.RawMessage `json:"children"`
				}
				if err := json.Unmarshal(n.Children, &kids); err == nil {
					walk(kids)
				}
			}
		}
	}
	walk(probe.Root)
}

// filterSiteFormFields 按声明过滤提交键并校验值：
//   - 只收声明内的 name（未声明键丢弃，不报错 —— 表单声明改版后旧页面缓存仍可提交）；
//   - required 缺值、select/radio 值不在选项内、text 族超长 → 拒绝；
//   - heading 不是输入控件，不收。
func filterSiteFormFields(decl map[string]form.FormField, fields map[string]string) (json.RawMessage, error) {
	payload := make(map[string]string, len(fields))
	for name, value := range fields {
		f, ok := decl[name]
		if !ok || f.Type == form.FieldHeading {
			continue
		}
		value = truncateRunes(strings.TrimSpace(value), siteFormValueMaxLen)
		if f.Required && value == "" {
			return nil, presentationenums.SiteFormFieldRequired(name)
		}
		if !f.Required && value == "" {
			continue // 空可选值不入库，减少 payload 噪音。
		}
		if (f.Type == form.FieldSelect || f.Type == form.FieldRadio) && !formOptionHas(f, value) {
			return nil, presentationenums.SiteFormOptionInvalid(name)
		}
		if f.MaxLength > 0 && len([]rune(value)) > maxInt(f.MaxLength, siteFormValueMaxLen) {
			return nil, presentationenums.SiteFormValueTooLong(name)
		}
		payload[name] = value
	}
	if len(payload) == 0 {
		return nil, presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	return json.Marshal(payload)
}

func formOptionHas(f form.FormField, value string) bool {
	for _, opt := range f.Options {
		if opt.Value == value {
			return true
		}
	}
	return false
}

func maxInt(a, b int) int {
	if a > 0 && a < b {
		return a
	}
	return b
}
