package correctionservice

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	correctioncontract "go_wp/internal/module/correction/contract"
	correctionenums "go_wp/internal/module/correction/enums"
	correctionmodel "go_wp/internal/module/correction/model"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
)

// Service 实现更正框架；注册表在进程内按 doc_type 保存可冻结单据规格。
type Service struct {
	m     *correctionmodel.Model
	specs map[string]correctioncontract.DocSpec
}

func NewService(db *gorm.DB) *Service {
	return &Service{m: correctionmodel.NewModel(db), specs: map[string]correctioncontract.DocSpec{}}
}

var _ correctioncontract.Service = (*Service)(nil)

func (s *Service) Register(spec correctioncontract.DocSpec) {
	if strings.TrimSpace(spec.Type) == "" || strings.TrimSpace(spec.Table) == "" {
		panic("correction: DocSpec 必须给出 Type 与 Table")
	}
	if spec.IDColumn == "" {
		spec.IDColumn = "id"
	}
	if spec.FrozenColumn == "" {
		spec.FrozenColumn = "frozen_at"
	}
	normalized := make([]string, 0, len(spec.AllowedFields))
	for _, f := range spec.AllowedFields {
		if v := strings.TrimSpace(f); v != "" {
			normalized = append(normalized, v)
		}
	}
	sort.Strings(normalized)
	spec.AllowedFields = normalized
	s.specs[spec.Type] = spec
}

func (s *Service) specOf(docType string) (correctioncontract.DocSpec, error) {
	spec, ok := s.specs[strings.TrimSpace(docType)]
	if !ok {
		return correctioncontract.DocSpec{}, correctionenums.Err(correctionenums.ErrDocNotFound)
	}
	return spec, nil
}

func isAllowed(spec correctioncontract.DocSpec, field string) bool {
	for _, f := range spec.AllowedFields {
		if f == field {
			return true
		}
	}
	return false
}

func (s *Service) IsFrozen(ctx context.Context, docType, docID string) (bool, error) {
	spec, err := s.specOf(docType)
	if err != nil {
		return false, err
	}
	var (
		frozen bool
		lerr   error
	)
	lerr = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		_, f, err := s.m.LoadRowTx(ctx, tx, spec.Table, spec.IDColumn, spec.FrozenColumn, docID, false)
		frozen = f
		return err
	})
	if errors.Is(lerr, gorm.ErrRecordNotFound) {
		return false, correctionenums.Err(correctionenums.ErrDocNotFound)
	}
	return frozen, lerr
}

// Correct 执行一次更正：校验权限名由路由层负责；这里校验原因、白名单、
// 冻结态，然后同事务写版本行 + SET LOCAL app.correction_id + 改本单。
func (s *Service) Correct(ctx context.Context, req *correctioncontract.CorrectReq) (*correctioncontract.Version, error) {
	if req == nil {
		return nil, correctionenums.Err(correctionenums.ErrDocNotFound)
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, correctionenums.Err(correctionenums.ErrReasonRequired)
	}
	if strings.TrimSpace(req.DocID) == "" {
		return nil, correctionenums.Err(correctionenums.ErrDocNotFound)
	}
	spec, err := s.specOf(req.DocType)
	if err != nil {
		return nil, err
	}
	if len(req.Changes) == 0 {
		return nil, correctionenums.Err(correctionenums.ErrFieldNotAllowed)
	}
	for field := range req.Changes {
		if !isAllowed(spec, field) {
			return nil, correctionenums.Err(correctionenums.ErrFieldNotAllowed)
		}
	}

	var out *correctioncontract.Version
	pid := strings.TrimSpace(req.ProjectID)
	if pid == "" {
		// 项目隔离靠 RLS 作用域 + project_id 比对；缺工程号时不得放行跨工程改单。
		return nil, correctionenums.Err(correctionenums.ErrDocNotFound)
	}
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, pid); serr != nil {
			return serr
		}
		before, frozen, lerr := s.m.LoadRowTx(ctx, tx, spec.Table, spec.IDColumn, spec.FrozenColumn, req.DocID, true)
		if errors.Is(lerr, gorm.ErrRecordNotFound) {
			return correctionenums.Err(correctionenums.ErrDocNotFound)
		} else if lerr != nil {
			return lerr
		}
		if pid != "" {
			if rawProj, hasProj := before["project_id"]; hasProj && ofString(rawProj) != pid {
				return correctionenums.Err(correctionenums.ErrDocNotFound)
			}
		}
		if !frozen {
			// 只有已冻结单据才需要（也才允许）走更正；未冻结请走常规编辑。
			return correctionenums.Err(correctionenums.ErrDocFrozen)
		}
		beforeJSON := jsonText(ofStringMap(before))
		after := ofStringMap(before)
		diff := map[string][2]string{}
		for field, v := range req.Changes {
			oldV := ofString(before[field])
			if oldV == v {
				continue
			}
			after[field] = v
			diff[field] = [2]string{oldV, v}
		}
		if len(diff) == 0 {
			return correctionenums.Err(correctionenums.ErrFieldNotAllowed)
		}
		version, verr := s.m.NextVersionTx(ctx, tx, spec.Type, req.DocID)
		if verr != nil {
			return verr
		}
		ver := &correctionmodel.VersionEntity{
			ID: uuid.NewString(), DocType: spec.Type, DocID: req.DocID, Version: version,
			BeforeSnapshot: beforeJSON, AfterSnapshot: jsonText(after), Diff: jsonText(diff),
			Reason: reason, AttachmentIDs: jsonText(req.AttachmentIDs),
			OperatorID: strings.TrimSpace(req.OperatorID), OperatorName: strings.TrimSpace(req.OperatorName),
			CreateTime: time.Now().UTC(),
		}
		if req.ProjectID != "" {
			pid := req.ProjectID
			ver.ProjectID = &pid
		}
		if ierr := s.m.InsertVersionTx(ctx, tx, ver); ierr != nil {
			return ierr
		}
		// 写版本行后再设 correction_id，可冻结表触发器据此放行本次 UPDATE。
		if cerr := s.m.SetCorrectionID(ctx, tx, ver.ID); cerr != nil {
			return cerr
		}
		if uerr := s.m.UpdateRowTx(ctx, tx, spec.Table, spec.IDColumn, req.DocID, req.Changes); uerr != nil {
			return uerr
		}
		// 派生字段重算（同事务）：订单改金额后利润必须跟着重算，不能留旧值。
		if hook := spec.AfterCorrect; hook != nil {
			if herr := hook.AfterCorrect(ctx, *tx, req); herr != nil {
				return herr
			}
		}
		out = &correctioncontract.Version{
			ID: ver.ID, DocType: ver.DocType, DocID: ver.DocID, Version: ver.Version,
			Before: ver.BeforeSnapshot, After: ver.AfterSnapshot, Diff: ver.Diff,
			Reason: ver.Reason, OperatorName: ver.OperatorName,
			CreateTime: ver.CreateTime.Format(time.RFC3339),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	logger.Scene("correction").With("doc_type", req.DocType).With("doc_id", req.DocID).
		Info("单据更正完成，版本号 " + strconv.Itoa(out.Version))
	return out, nil
}

func (s *Service) History(ctx context.Context, docType, docID string) ([]*correctioncontract.Version, error) {
	rows, err := s.m.ListVersions(ctx, strings.TrimSpace(docType), strings.TrimSpace(docID))
	if err != nil {
		return nil, err
	}
	out := make([]*correctioncontract.Version, 0, len(rows))
	for _, r := range rows {
		out = append(out, &correctioncontract.Version{
			ID: r.ID, DocType: r.DocType, DocID: r.DocID, Version: r.Version,
			Before: r.BeforeSnapshot, After: r.AfterSnapshot, Diff: r.Diff,
			Reason: r.Reason, OperatorName: r.OperatorName,
			CreateTime: r.CreateTime.Format(time.RFC3339),
		})
	}
	return out, nil
}

func jsonText(v any) string {
	b, err := jsonx.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func ofString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	default:
		b, _ := jsonx.Marshal(t)
		return string(b)
	}
}

func ofStringMap(in map[string]any) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = ofString(v)
	}
	return out
}
