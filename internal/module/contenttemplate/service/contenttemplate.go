package contenttemplateservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go_wp/internal/builder/publish"
	blockcontract "go_wp/internal/module/block/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/builder/designreset"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
	"go_wp/pkg/task"
)

func (s *Service) Create(ctx context.Context, req *contenttemplatedto.CreateReq) (res *contenttemplatedto.TemplateResp, err error) {
	if req == nil || !s.validEntityType(req.EntityType) || req.Name == "" {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	e, err := s.prepareTemplate(projectID, uuid.NewString(), req)
	if err != nil {
		return nil, err
	}
	if req.StructurePreset {
		e.DraftDocument, err = designreset.Mark(e.DraftDocument, "import")
	} else {
		e.DraftDocument, err = designreset.Reconcile(nil, e.DraftDocument)
	}
	if err != nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrDataInvalid)
	}
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		return s.createTemplateTx(ctx, tx, e)
	}); err != nil {
		return nil, err
	}
	return toResp(e), nil
}

func (s *Service) prepareTemplate(projectID, id string, req *contenttemplatedto.CreateReq) (*contenttemplatemodel.TemplateEntity, error) {
	draftDoc := req.DraftDocument
	if len(draftDoc) == 0 && !req.FromFields {
		draftDoc = json.RawMessage(defaultTemplateDocument(req.EntityType, req.TemplateRole))
	}
	if req.FromFields && s.registry != nil {
		if fields := builder.InferSkeletonFields(req.EntityType, s.registry.FieldWhitelist(req.EntityType)); len(fields) > 0 {
			if _, generated, gerr := builder.GenerateSkeleton(req.EntityType, fields); gerr == nil {
				draftDoc = generated
			}
		}
	}
	if !json.Valid(draftDoc) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrDataInvalid)
	}

	merged, err := pipeline.MergeAppearanceIntoDocument(draftDoc, nil)
	if err != nil {
		return nil, err
	}

	doc, err := s.validateDocument(req.EntityType, merged)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	role := strings.TrimSpace(req.TemplateRole)
	if role == "" {
		role = contenttemplatemodel.TemplateRoleDetail
	}
	if !contenttemplatemodel.IsValidTemplateRole(role) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	condRaw := json.RawMessage(`{}`)
	if len(req.Conditions) > 0 {
		cond := contenttemplatecontract.ParseTemplateConditions(req.Conditions)
		if b, merr := json.Marshal(cond); merr == nil {
			condRaw = b
		}
	}
	e := &contenttemplatemodel.TemplateEntity{
		ID: id, ProjectID: projectID, Name: req.Name, EntityType: req.EntityType,
		TemplateRole:  role,
		Conditions:    condRaw,
		Priority:      req.Priority,
		DraftDocument: doc, DraftVersion: 1, CreatedAt: now, UpdatedAt: now,
	}

	verID := uuid.NewString()
	e.CurrentVersionID = &verID
	return e, nil
}

func (s *Service) createTemplateTx(ctx context.Context, tx *gorm.DB, e *contenttemplatemodel.TemplateEntity) error {
	// 文档里的结构模板绑定与删除共用工程内容写锁，锁内确认模板仍存在。
	if err := s.LockAndCheckTemplateRefsTx(ctx, tx, e.ProjectID, e.DraftDocument); err != nil {
		return err
	}
	return s.m.CreateWithVersionTx(ctx, tx, e, &contenttemplatemodel.VersionEntity{
		ID: *e.CurrentVersionID, TemplateID: e.ID, Version: 1, Document: e.DraftDocument,
		SourceHash: hashDocument(e.DraftDocument), CreatedBy: systemCreator, CreatedAt: e.CreatedAt,
	})
}

// CreateThemeTemplatesTx 只新增云模板及首个版本，不改默认模板和分配策略。上层已在事务中锁定归属站点。
func (s *Service) CreateThemeTemplatesTx(ctx context.Context, tx *gorm.DB, projectID string, drafts []projectcontract.ThemeTemplateDraft) error {
	for _, draft := range drafts {
		if !s.validEntityType(draft.EntityType) || strings.TrimSpace(draft.Name) == "" || len(draft.DraftDocument) == 0 || uuid.Validate(draft.Key) != nil {
			return contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
		}
		e, err := s.prepareTemplate(projectID, draft.Key, &contenttemplatedto.CreateReq{
			Name: draft.Name, EntityType: draft.EntityType, TemplateRole: draft.TemplateRole, DraftDocument: draft.DraftDocument,
		})
		if err != nil {
			return err
		}
		if err = s.createTemplateTx(ctx, tx, e); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Update(ctx context.Context, req *contenttemplatedto.UpdateReq) (res *contenttemplatedto.TemplateResp, err error) {
	if req == nil || req.ID == "" {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}

	e, err := s.locateTemplate(ctx, req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
		}
		return nil, err
	}
	if req.ExpectedVersion > 0 && req.ExpectedVersion != e.DraftVersion {
		return nil, contenttemplateenums.DraftVersionConflict()
	}
	if !json.Valid(req.DraftDocument) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrDataInvalid)
	}
	merged, err := pipeline.MergeAppearanceIntoDocument(req.DraftDocument, nil)
	if err != nil {
		return nil, err
	}
	doc, err := s.validateDocument(e.EntityType, merged)
	if err != nil {
		return nil, err
	}
	expectedVersion := e.DraftVersion
	if req.ExpectedVersion > 0 {
		expectedVersion = req.ExpectedVersion
	}
	doc, err = designreset.Reconcile(e.DraftDocument, doc)
	if err != nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrDataInvalid)
	}
	e.DraftDocument = doc
	e.DraftVersion = expectedVersion + 1
	e.UpdatedAt = time.Now().UTC()
	verID := uuid.NewString()
	e.CurrentVersionID = &verID

	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if lerr := s.LockAndCheckTemplateRefsTx(ctx, tx, e.ProjectID, doc); lerr != nil {
			return lerr
		}
		return s.m.SaveWithVersionTx(ctx, tx, e.ProjectID, expectedVersion, &contenttemplatemodel.VersionEntity{
			ID: verID, TemplateID: e.ID, Version: e.DraftVersion, Document: doc,
			SourceHash: hashDocument(doc), CreatedBy: systemCreator, CreatedAt: e.UpdatedAt,
		}, e)
	}); err != nil {
		if errors.Is(err, contenttemplatemodel.ErrDraftVersionConflict) {
			return nil, contenttemplateenums.DraftVersionConflict()
		}
		return nil, err
	}

	s.notifyTemplateChanged(ctx, e.ID)
	return toResp(e), nil
}

func (s *Service) Activate(ctx context.Context, req *contenttemplatedto.ActivateReq) (res *contenttemplatedto.TemplateResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	var e *contenttemplatemodel.TemplateEntity
	scope := req.Scope
	if scope == nil {
		e, err = s.locateTemplate(ctx, req.ID)
	} else {
		if strings.TrimSpace(scope.ProjectID) == "" || scope.EntityType == "" ||
			(scope.TemplateRole != contenttemplatecontract.TemplateRoleDetail && scope.TemplateRole != contenttemplatecontract.TemplateRoleArchive) {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
		}
		pid, resolveErr := s.resolveProjectID(ctx, scope.ProjectID)
		if resolveErr != nil {
			return nil, resolveErr
		}
		e, err = s.m.Get(ctx, pid, req.ID)
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
		}
		return nil, err
	}
	if scope != nil && (e.EntityType != scope.EntityType || e.TemplateRole != scope.TemplateRole) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	if err = s.m.ProjectTransaction(ctx, e.ProjectID, func(tx *gorm.DB) error {
		// 与 BulkDelete / SaveDraftDocumentTx 共用工程内容写锁：
		// 串行化同工程同角色默认模板切换，避免并发激活撞唯一索引 500 或并发删除清空默认。
		if lerr := rls.LockProjectContentWrite(ctx, tx, e.ProjectID); lerr != nil {
			return lerr
		}
		return s.m.SetDefaultTx(tx, e.ProjectID, e.EntityType, e.TemplateRole, e.ID, now)
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
		}
		return nil, err
	}
	e.IsDefault = true
	e.UpdatedAt = now
	// 商品设置的外层事务还要追加审计，回滚时不能触发失效。
	if !task.AfterCommit(ctx, func() { s.notifyTemplateChanged(context.Background(), e.ID) }) {
		s.notifyTemplateChanged(ctx, e.ID)
	}
	return toResp(e), nil
}

// UpdateConditions 更新模板的分发条件（分类/品牌/标签）与优先级，
// 并对同工程同类型的所有模板触发依赖失效，使受影响实体按新条件重分派。
func (s *Service) UpdateConditions(ctx context.Context, req *contenttemplatedto.UpdateConditionsReq) (res *contenttemplatedto.TemplateResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	var e *contenttemplatemodel.TemplateEntity
	if pid := strings.TrimSpace(req.ProjectID); pid != "" {
		e, err = s.m.Get(ctx, pid, req.ID)
	} else {
		e, err = s.locateTemplate(ctx, req.ID)
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
		}
		return nil, err
	}
	cond := contenttemplatecontract.TemplateConditions{
		CategoryIDs: splitConditionInput(req.CategoryIDs),
		BrandIDs:    splitConditionInput(req.BrandIDs),
		Tags:        splitConditionInput(req.Tags),
	}
	condRaw, merr := json.Marshal(cond)
	if merr != nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrDataInvalid)
	}
	now := time.Now().UTC()
	if err = s.m.UpdateConditions(ctx, e.ProjectID, e.ID, condRaw, req.Priority, now); err != nil {
		return nil, err
	}
	e.Conditions = condRaw
	e.Priority = req.Priority
	e.UpdatedAt = now
	if peers, lerr := s.m.List(ctx, e.ProjectID, e.EntityType, nil); lerr == nil && len(peers) > 0 {
		for _, peer := range peers {
			if peer != nil {
				s.notifyTemplateChanged(ctx, peer.ID)
			}
		}
	} else {
		s.notifyTemplateChanged(ctx, e.ID)
	}
	return toResp(e), nil
}

func splitConditionInput(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	if len(fields) == 0 {
		return nil
	}
	out := make([]string, 0, len(fields))
	seen := map[string]bool{}
	for _, f := range fields {
		v := strings.TrimSpace(f)
		if v == "" || seen[strings.ToLower(v)] {
			continue
		}
		seen[strings.ToLower(v)] = true
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Delete 是单条删除：与批量删除共用同一条事务规则（工程内容锁、锁内重验引用、
// 整批原子写入），单条失败时主消息取该条的具体业务原因。
func (s *Service) Delete(ctx context.Context, req *contenttemplatedto.DeleteReq) (err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	return s.BulkDelete(ctx, &contenttemplatedto.BulkDeleteReq{IDs: []string{req.ID}})
}

func hashDocument(doc []byte) string {
	sum := sha256.Sum256(doc)
	return hex.EncodeToString(sum[:])
}

func (s *Service) validateDocument(entityType string, raw json.RawMessage) (json.RawMessage, error) {
	return s.validateDocumentMode(entityType, raw, true)
}

func (s *Service) validateDocumentStrict(entityType string, raw json.RawMessage) (json.RawMessage, error) {
	return s.validateDocumentMode(entityType, raw, false)
}

func (s *Service) validateDocumentMode(entityType string, raw json.RawMessage, tolerant bool) (json.RawMessage, error) {
	page, err := builder.ParsePage(raw)
	if err != nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrDataInvalid)
	}
	if tolerant {
		if _, err = builder.ValidatePageTolerant(page); err != nil {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrDataInvalid)
		}
	} else if err = builder.ValidatePage(page); err != nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrDataInvalid)
	}
	if contenttemplatemodel.IsStructureTemplateType(entityType) ||
		entityType == contenttemplatemodel.EntityTypeCommerce ||
		entityType == contenttemplatemodel.EntityTypeSystem {
		if err = builder.ValidateFieldRefs(page, "", s.registry); err != nil {
			return nil, contenttemplateenums.ErrDetail(contenttemplateenums.ErrFieldBindingInvalid, err.Error())
		}
	} else if err = builder.ValidateFieldRefs(page, entityType, s.registry); err != nil {
		return nil, contenttemplateenums.ErrDetail(contenttemplateenums.ErrFieldBindingInvalid, err.Error())
	}
	doc, err := json.Marshal(page)
	if err != nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrDataInvalid)
	}
	return doc, nil
}

func (s *Service) ListBlockSourceRefs(ctx context.Context, blockID string) (out []blockcontract.BlockUsage, err error) {
	ids, err := s.fanoutProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	for _, projectID := range ids {
		if ctx.Err() != nil {
			break
		}
		rows, rerr := s.m.ListBlockDocumentRefs(ctx, projectID, blockID)
		if rerr != nil {
			return nil, rerr
		}
		for i := range rows {
			detail := ""
			if rows[i].FromVersion {
				detail = fmt.Sprintf("version %d", rows[i].Version)
			}
			out = append(out, blockcontract.BlockUsage{
				Kind: blockcontract.UsageKindContentTemplate, ProjectID: projectID,
				EntityID: rows[i].ID, Label: rows[i].Name, Detail: detail,
			})
		}
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, req *contenttemplatedto.GetReq) (res *contenttemplatedto.TemplateResp, err error) {
	if req == nil || req.ID == "" {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	if req.ProjectID != "" {
		return s.GetScoped(ctx, req.ProjectID, req.ID)
	}
	e, err := s.locateTemplate(ctx, req.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
		}
		return nil, err
	}
	return toResp(e), nil
}

func (s *Service) GetScoped(ctx context.Context, projectID, id string) (res *contenttemplatedto.TemplateResp, err error) {
	e, err := s.m.Get(ctx, projectID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
		}
		return nil, err
	}
	return toResp(e), nil
}

func (s *Service) List(ctx context.Context, req *contenttemplatedto.ListReq) (list []*contenttemplatedto.TemplateResp, err error) {
	if req == nil {
		req = &contenttemplatedto.ListReq{}
	}
	if req.EntityType != "" && !s.validEntityType(req.EntityType) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidType)
	}

	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	rows, err := s.m.List(ctx, projectID, req.EntityType, req.IDs)
	if err != nil {
		return nil, err
	}
	out := make([]*contenttemplatedto.TemplateResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, toResp(r))
	}
	return out, nil
}

// ListDetailVersions 与按 ID 解析模板使用相同的文档校验。最新版本无效时不回退到旧版本。
func (s *Service) ListDetailVersions(ctx context.Context, projectID, entityType string) ([]contenttemplatecontract.DetailVersion, error) {
	if entityType == "" || !s.validEntityType(entityType) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidType)
	}
	projectID, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, err := s.m.ListDetailVersions(ctx, projectID, entityType)
	if err != nil {
		return nil, err
	}
	out := make([]contenttemplatecontract.DetailVersion, 0, len(rows))
	for _, row := range rows {
		if _, err := s.validateDocumentStrict(entityType, row.Document); err != nil {
			continue
		}
		out = append(out, contenttemplatecontract.DetailVersion{ID: row.ID, Name: row.Name, Version: row.Version})
	}
	return out, nil
}

func (s *Service) ResolveTemplateScoped(ctx context.Context, projectID, entityType string) (res *contenttemplatecontract.ResolvedTemplate, err error) {
	if entityType == "" || !s.validEntityType(entityType) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidType)
	}

	return s.ResolveTemplateByRoleScoped(ctx, projectID, entityType, contenttemplatemodel.TemplateRoleDetail)
}

func (s *Service) ResolveTemplateByRoleScoped(ctx context.Context, projectID, entityType, role string) (res *contenttemplatecontract.ResolvedTemplate, err error) {
	return s.ResolveTemplateForAttributesScoped(ctx, projectID, entityType, role, contenttemplatecontract.MatchAttributes{})
}

func (s *Service) ResolveTemplateForAttributesScoped(ctx context.Context, projectID, entityType, role string,
	attrs contenttemplatecontract.MatchAttributes) (res *contenttemplatecontract.ResolvedTemplate, err error) {
	if entityType == "" || !s.validEntityType(entityType) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidType)
	}
	if role != "" && !contenttemplatemodel.IsValidTemplateRole(role) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	rows, err := s.m.ListByRole(ctx, projectID, entityType, role)
	if err != nil {
		return nil, err
	}
	tpl := SelectTemplateForAttributes(rows, attrs)
	if tpl == nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
	}
	if !tpl.IsDefault && contenttemplatecontract.ParseTemplateConditions(tpl.Conditions).IsEmpty() {
		logger.Scene("contenttemplate").With("entityType", entityType).With("templateId", tpl.ID).
			Warn("未标记默认模板，回落到最新更新的模板")
	}
	ver, err := s.m.LatestVersion(ctx, tpl.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
		}
		return nil, err
	}
	return s.resolvedTemplateFromVersion(tpl, ver)
}

// SelectTemplateForAttributes 从同工程同角色的模板列表中按「命中非空条件（priority DESC > update_time DESC） > is_default > 最新更新」选出最佳模板。
func SelectTemplateForAttributes(rows []*contenttemplatemodel.TemplateEntity, attrs contenttemplatecontract.MatchAttributes) *contenttemplatemodel.TemplateEntity {
	if len(rows) == 0 {
		return nil
	}
	var bestCond *contenttemplatemodel.TemplateEntity
	for _, r := range rows {
		if r == nil {
			continue
		}
		cond := contenttemplatecontract.ParseTemplateConditions(r.Conditions)
		if !contenttemplatecontract.MatchConditions(cond, attrs) {
			continue
		}
		if bestCond == nil ||
			r.Priority > bestCond.Priority ||
			(r.Priority == bestCond.Priority && r.UpdatedAt.After(bestCond.UpdatedAt)) ||
			(r.Priority == bestCond.Priority && r.UpdatedAt.Equal(bestCond.UpdatedAt) && r.ID > bestCond.ID) {
			bestCond = r
		}
	}
	if bestCond != nil {
		return bestCond
	}
	for _, r := range rows {
		if r != nil && r.IsDefault {
			return r
		}
	}
	for _, r := range rows {
		if r != nil {
			return r
		}
	}
	return nil
}

func (s *Service) ResolveTemplateByIDScoped(ctx context.Context, projectID, templateID string) (res *contenttemplatecontract.ResolvedTemplate, err error) {
	if strings.TrimSpace(templateID) == "" {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	tpl, err := s.m.Get(ctx, projectID, templateID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
		}
		return nil, err
	}
	ver, err := s.m.LatestVersion(ctx, tpl.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
		}
		return nil, err
	}
	return s.resolvedTemplateFromVersion(tpl, ver)
}

func (s *Service) resolvedTemplateFromVersion(tpl *contenttemplatemodel.TemplateEntity, ver *contenttemplatemodel.VersionEntity) (*contenttemplatecontract.ResolvedTemplate, error) {
	doc, err := s.validateDocumentStrict(tpl.EntityType, ver.Document)
	if err != nil {
		return nil, err
	}
	return &contenttemplatecontract.ResolvedTemplate{
		TemplateID:   tpl.ID,
		TemplateName: tpl.Name,
		VersionID:    ver.ID,
		Version:      ver.Version,
		EntityType:   tpl.EntityType,
		TemplateRole: tpl.TemplateRole,
		Document:     doc,
	}, nil
}

func (s *Service) Impact(ctx context.Context, req *contenttemplatedto.ImpactReq) (res *contenttemplatedto.ImpactResp, err error) {
	if req == nil {
		req = &contenttemplatedto.ImpactReq{}
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	if !s.impactSourcesReady() {
		return &contenttemplatedto.ImpactResp{Available: false, References: []contenttemplatedto.TemplateReference{}}, nil
	}
	ids, lerr := s.templateIDsOf(ctx, projectID)
	if lerr != nil {
		return nil, lerr
	}
	refs, unparsable, ierr := s.listTemplateReferences(ctx, projectID, ids)
	if ierr != nil {
		return nil, ierr
	}
	if refs == nil {
		refs = []contenttemplatedto.TemplateReference{}
	}
	return &contenttemplatedto.ImpactResp{Available: true, References: refs, Unparsable: unparsable}, nil
}

func (s *Service) templateIDsOf(ctx context.Context, projectID string) ([]string, error) {
	rows, err := s.m.List(ctx, projectID, "", nil)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if r == nil {
			continue
		}
		if id := strings.TrimSpace(r.ID); id != "" {
			out = append(out, id)
		}
	}
	return out, nil
}

// ThemeDrafts 仅返回当前工程内点名的模板。模板被删除时拒绝产生不完整的离线包。
func (s *Service) ThemeDrafts(ctx context.Context, req *contenttemplatedto.ThemeDraftsReq) ([]*contenttemplatedto.TemplateResp, error) {
	if req == nil || req.ProjectID == "" || len(req.IDs) == 0 {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	rows, err := s.List(ctx, &contenttemplatedto.ListReq{ProjectID: req.ProjectID, IDs: req.IDs})
	if err != nil {
		return nil, err
	}
	if len(rows) != len(req.IDs) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
	}
	return rows, nil
}
