package correctionservice

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go_wp/pkg/utils"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	correctioncontract "go_wp/internal/module/correction/contract"
	correctionenums "go_wp/internal/module/correction/enums"
	correctionmodel "go_wp/internal/module/correction/model"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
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
	if spec.Type == "" || spec.WritePath == "" || spec.Document == nil || len(spec.Fields) == 0 || s.specs[spec.Type].Document != nil {
		panic("更正规格不完整或重复")
	}
	s.specs[spec.Type] = spec
}

func (s *Service) WritePath(docType string) string {
	return s.specs[strings.TrimSpace(docType)].WritePath
}

func (s *Service) specOf(docType string) (correctioncontract.DocSpec, error) {
	spec, ok := s.specs[strings.TrimSpace(docType)]
	if !ok {
		return correctioncontract.DocSpec{}, correctionenums.Err(correctionenums.ErrDocNotFound)
	}
	return spec, nil
}

func validIdentity(spec correctioncontract.DocSpec, projectID, id string) bool {
	if pid, err := uuid.Parse(projectID); err != nil || pid.String() != projectID || pid == uuid.Nil {
		return false
	}
	if spec.NumericID {
		n, err := strconv.ParseInt(id, 10, 64)
		return err == nil && n > 0 && strconv.FormatInt(n, 10) == id
	}
	uid, err := uuid.Parse(id)
	return err == nil && uid != uuid.Nil && uid.String() == id
}

func correctionValue(field correctioncontract.Field, v string) (any, bool) {
	switch {
	case field.Cents:
		n, err := strconv.ParseInt(v, 10, 64)
		return n, err == nil && n >= 0
	case field.DecimalDigits > 0:
		whole, fraction, has := strings.Cut(v, ".")
		if whole == "" || len(whole) > field.DecimalDigits-2 || (has && (fraction == "" || len(fraction) > 2)) {
			return nil, false
		}
		for _, r := range whole + fraction {
			if r < '0' || r > '9' {
				return nil, false
			}
		}
		return v, true
	case field.Timestamp:
		if v == "" {
			return nil, true
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			t, err = utils.ParseDateOnlyUTC(v)
		}
		return t, err == nil && t.Year() > 0
	default:
		return v, utf8.ValidString(v) && !strings.ContainsRune(v, 0) && (field.MaxLength == 0 || utf8.RuneCountInString(v) <= field.MaxLength)
	}
}

func (s *Service) IsFrozen(ctx context.Context, projectID, docType, docID string) (bool, error) {
	spec, err := s.specOf(docType)
	if err != nil || !validIdentity(spec, projectID, docID) {
		return false, correctionenums.Err(correctionenums.ErrDocNotFound)
	}
	var frozen bool
	err = s.m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		row, err := spec.Document.ReadCorrectionTx(ctx, tx, projectID, docID, false)
		frozen = row["frozen_at"] != nil
		return err
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, correctionenums.Err(correctionenums.ErrDocNotFound)
	}
	return frozen, err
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
	pid := req.ProjectID
	if !validIdentity(spec, pid, req.DocID) {
		return nil, correctionenums.Err(correctionenums.ErrDocNotFound)
	}
	changes := make(map[string]any, len(req.Changes))
	for key, value := range req.Changes {
		field, ok := spec.Fields[key]
		v, valid := correctionValue(field, value)
		if !ok || !valid {
			return nil, correctionenums.Err(correctionenums.ErrFieldNotAllowed)
		}
		changes[key] = v
	}
	var out *correctioncontract.Version
	err = s.m.TransactionScoped(ctx, pid, func(tx *gorm.DB) error {
		before, lerr := spec.Document.ReadCorrectionTx(ctx, tx, pid, req.DocID, true)
		if errors.Is(lerr, gorm.ErrRecordNotFound) {
			return correctionenums.Err(correctionenums.ErrDocNotFound)
		} else if lerr != nil {
			return lerr
		}
		if before["frozen_at"] == nil {
			// 只有已冻结单据才需要（也才允许）走更正；未冻结请走常规编辑。
			return correctionenums.Err(correctionenums.ErrDocFrozen)
		}
		if spec.Derive != nil {
			if err := spec.Derive(ctx, tx, pid, req.DocID, changes); err != nil {
				return err
			}
		}
		beforeJSON := jsonText(ofStringMap(before))
		after := ofStringMap(before)
		diff := map[string][2]string{}
		for field, val := range changes {
			v := ofString(val)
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
		version, verr := s.m.NextVersionTx(ctx, tx, pid, spec.Type, req.DocID)
		if verr != nil {
			return verr
		}
		ver := &correctionmodel.VersionEntity{
			ID: uuid.NewString(), ProjectID: &pid, DocType: spec.Type, DocID: req.DocID, Version: version,
			BeforeSnapshot: beforeJSON, AfterSnapshot: jsonText(after), Diff: jsonText(diff),
			Reason: reason, AttachmentIDs: jsonText(req.AttachmentIDs),
			OperatorID: strings.TrimSpace(req.OperatorID), OperatorName: strings.TrimSpace(req.OperatorName),
			CreateTime: time.Now().UTC(),
		}
		if ierr := s.m.InsertVersionTx(ctx, tx, ver); ierr != nil {
			return ierr
		}
		// 写版本行后再设 correction_id，可冻结表触发器据此放行本次 UPDATE。
		if cerr := s.m.SetCorrectionID(ctx, tx, ver.ID); cerr != nil {
			return cerr
		}
		if err := spec.Document.PatchCorrectionTx(ctx, tx, pid, req.DocID, changes); err != nil {
			return err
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

func (s *Service) History(ctx context.Context, projectID, docType, docID string) ([]*correctioncontract.Version, error) {
	spec, err := s.specOf(docType)
	if err != nil || !validIdentity(spec, projectID, docID) {
		return nil, correctionenums.Err(correctionenums.ErrDocNotFound)
	}
	var rows []*correctionmodel.VersionEntity
	err = s.m.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var qerr error
		rows, qerr = s.m.ListVersionsTx(ctx, tx, projectID, spec.Type, docID)
		return qerr
	})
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
	case []byte:
		return string(t)
	case time.Time:
		return t.Format(time.RFC3339Nano)
	default:
		return fmt.Sprint(t)
	}
}

func ofStringMap(in map[string]any) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = ofString(v)
	}
	return out
}
