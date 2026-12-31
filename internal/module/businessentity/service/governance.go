package businessentityservice

import (
	"context"
	"errors"
	"github.com/google/uuid"
	admincontract "go_wp/internal/module/admin/contract"
	d "go_wp/internal/module/businessentity/dto"
	e "go_wp/internal/module/businessentity/enums"
	m "go_wp/internal/module/businessentity/model"
	"go_wp/pkg/database"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (s *Service) lockRevision(ctx context.Context, id string, revision int64) (*m.Subject, error) {
	if revision < 1 {
		return nil, e.Err(e.ErrInput)
	}
	r, err := s.model.Subject(ctx, id, true)
	if err != nil {
		return nil, dbError(err)
	}
	if r.AuthRevision != revision {
		return nil, e.Err(e.ErrConflict)
	}
	return r, nil
}
func (s *Service) bump(ctx context.Context, tx *gorm.DB, r *m.Subject, reason string) error {
	if r.AuthRevision == int64(^uint64(0)>>1) {
		return e.Err(e.ErrConflict)
	}
	r.AuthRevision++
	a := auditFields(ctx, reason)
	r.UpdateBy = a.UpdateBy
	r.UpdateTime = a.UpdateTime
	r.Reason = reason
	return s.model.SaveSubjectTx(ctx, tx, r)
}
func (s *Service) mutate(ctx context.Context, req d.RevisionReq, fn func(context.Context, *gorm.DB, *m.Subject) (bool, error)) error {
	if !validID(req.SubjectID) || !reasonValid(req.Reason) {
		return e.Err(e.ErrInput)
	}
	return s.governanceTx(ctx, req.SubjectID, func(tx *gorm.DB) error {
		ctx := tx.Statement.Context
		r, err := s.lockRevision(ctx, req.SubjectID, req.ExpectedAuthRevision)
		if err != nil {
			return err
		}
		changed, err := fn(ctx, tx, r)
		if err != nil {
			return err
		}
		if changed {
			return s.bump(ctx, tx, r, req.Reason)
		}
		return nil
	})
}
func (s *Service) CreateSubject(ctx context.Context, req *d.CreateSubjectReq) (*d.SubjectResp, error) {
	if req == nil || !reasonValid(req.Reason) || strings.TrimSpace(req.Code) != req.Code || req.Code == "" || len(req.Code) > 64 || strings.TrimSpace(req.Name) != req.Name || utf8.RuneCountInString(req.Name) < 1 || utf8.RuneCountInString(req.Name) > 120 {
		return nil, e.Err(e.ErrInput)
	}
	r := m.Subject{ID: uuid.NewString(), Code: req.Code, Name: req.Name, Status: "active", AuthRevision: 1, Audit: auditFields(ctx, req.Reason)}
	err := s.governanceTx(ctx, r.ID, func(tx *gorm.DB) error {
		ctx := tx.Statement.Context
		if err := s.model.CreateSubjectTx(ctx, tx, &r); err != nil {
			return err
		}
		a, err := actorID(ctx)
		if err != nil {
			return err
		}
		member := m.Member{SubjectID: r.ID, AdminID: a, Status: "active", Audit: auditFields(ctx, req.Reason)}
		if err := s.model.PutMemberTx(ctx, tx, &member); err != nil {
			return err
		}
		return s.admin.RecordGovernanceTx(ctx, tx, admincontract.GovernanceAudit{SubjectID: r.ID, TargetKind: "subject", TargetKey: r.ID, Action: "create", BeforeRevision: 0, AfterRevision: 1, Reason: req.Reason})
	})
	if err != nil {
		return nil, err
	}
	out := subjectResp(&r)
	return &out, nil
}
func (s *Service) BindProject(ctx context.Context, req *d.BindProjectReq) error {
	if req == nil || !validID(req.ProjectID) {
		return e.Err(e.ErrInput)
	}
	return s.mutate(ctx, req.RevisionReq, func(ctx context.Context, tx *gorm.DB, r *m.Subject) (bool, error) {
		if r.Status != "active" {
			return false, e.Err(e.ErrForbidden)
		}
		exists, err := s.projects.Exists(ctx, req.ProjectID)
		if err != nil {
			return false, err
		}
		if !exists {
			return false, e.Err(e.ErrNotFound)
		}
		old, err := s.model.Project(ctx, req.ProjectID)
		if err == nil {
			if old.SubjectID == r.ID {
				return false, nil
			}
			return false, e.Err(e.ErrConflict)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return false, err
		}
		row := m.Project{ProjectID: req.ProjectID, SubjectID: r.ID, Audit: auditFields(ctx, req.Reason)}
		if err := s.model.BindProjectTx(ctx, tx, &row); err != nil {
			return false, err
		}
		return true, s.audit(ctx, tx, r, "project", req.ProjectID, "bind", "", req.Reason)
	})
}
func (s *Service) SetMember(ctx context.Context, req *d.MemberReq) error {
	if req == nil || req.AdminID == 0 {
		return e.Err(e.ErrInput)
	}
	return s.mutate(ctx, req.RevisionReq, func(ctx context.Context, tx *gorm.DB, r *m.Subject) (bool, error) {
		if r.Status != "active" {
			return false, e.Err(e.ErrForbidden)
		}
		if req.Enabled {
			ok, err := s.admin.AdminActive(ctx, req.AdminID)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, e.Err(e.ErrNotFound)
			}
		}
		old, err := s.model.Member(ctx, r.ID, req.AdminID)
		if err == nil && old.Status == status(req.Enabled) {
			return false, nil
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return false, err
		}
		if !req.Enabled {
			resources, sites, err := s.model.Grants(ctx, r.ID, req.AdminID)
			if err != nil {
				return false, err
			}
			for _, g := range resources {
				g.Status = "revoked"
				g.Revision++
				g.Audit = auditFields(ctx, req.Reason)
				if err := s.model.PutResourceTx(ctx, tx, &g); err != nil {
					return false, err
				}
				if err := s.audit(ctx, tx, r, "resource_grant", strconv.FormatUint(req.AdminID, 10)+":"+g.ResourceKind+":"+g.ResourceKey, "revoke", g.Capability, req.Reason); err != nil {
					return false, err
				}
			}
			for _, g := range sites {
				g.Status = "revoked"
				g.Revision++
				g.Audit = auditFields(ctx, req.Reason)
				if err := s.model.PutSiteTx(ctx, tx, &g); err != nil {
					return false, err
				}
				if err := s.audit(ctx, tx, r, "site_grant", strconv.FormatUint(req.AdminID, 10)+":"+g.SiteID, "revoke", g.Capability, req.Reason); err != nil {
					return false, err
				}
			}
		}
		row := m.Member{SubjectID: r.ID, AdminID: req.AdminID, Status: status(req.Enabled), Audit: auditFields(ctx, req.Reason)}
		if err := s.model.PutMemberTx(ctx, tx, &row); err != nil {
			return false, err
		}
		return true, s.audit(ctx, tx, r, "member", strconv.FormatUint(req.AdminID, 10), grantAction(req.Enabled), "", req.Reason)
	})
}
func (s *Service) SetSiteGrant(ctx context.Context, req *d.SiteGrantReq) error {
	if req == nil || req.AdminID == 0 || !validID(req.ProjectID) || !validID(req.SiteID) || !req.Capability.Valid() {
		return e.Err(e.ErrInput)
	}
	return s.mutate(ctx, req.RevisionReq, func(ctx context.Context, tx *gorm.DB, r *m.Subject) (bool, error) {
		if r.Status != "active" {
			return false, e.Err(e.ErrForbidden)
		}
		if req.Enabled {
			active, err := s.admin.AdminActive(ctx, req.AdminID)
			if err != nil {
				return false, err
			}
			if !active {
				return false, e.Err(e.ErrNotFound)
			}
		}
		member, err := s.model.Member(ctx, r.ID, req.AdminID)
		if err != nil {
			return false, dbError(err)
		}
		if member.Status != "active" {
			return false, e.Err(e.ErrNotFound)
		}
		project, err := s.model.Project(ctx, req.ProjectID)
		if err != nil {
			return false, dbError(err)
		}
		if project.SubjectID != r.ID {
			return false, e.Err(e.ErrNotFound)
		}
		err = rls.InProjectScope(ctx, s.db, req.ProjectID, func(ptx *gorm.DB) error {
			site, err := s.projects.GetSite(ptx.Statement.Context, req.ProjectID, req.SiteID)
			if err != nil {
				return err
			}
			if site == nil || site.ID != req.SiteID || site.ProjectID != req.ProjectID {
				return e.Err(e.ErrNotFound)
			}
			if req.Enabled && req.Capability == d.Launch && site.Status == "disabled" {
				return e.Err(e.ErrForbidden)
			}
			return nil
		})
		if err != nil {
			return false, err
		}
		row := m.SiteGrant{SubjectID: r.ID, AdminID: req.AdminID, ProjectID: req.ProjectID, SiteID: req.SiteID, Capability: string(req.Capability), Status: status(req.Enabled), Revision: 1, Audit: auditFields(ctx, req.Reason)}
		old, err := s.model.Site(ctx, row)
		if err == nil {
			if old.Status == row.Status {
				return false, nil
			}
			row.Revision = old.Revision + 1
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return false, err
		}
		if err := s.model.PutSiteTx(ctx, tx, &row); err != nil {
			return false, err
		}
		return true, s.audit(ctx, tx, r, "site_grant", strconv.FormatUint(req.AdminID, 10)+":"+req.SiteID, grantAction(req.Enabled), string(req.Capability), req.Reason)
	})
}
func (s *Service) SetStatus(ctx context.Context, req *d.SubjectStatusReq) error {
	if req == nil {
		return e.Err(e.ErrInput)
	}
	return s.mutate(ctx, req.RevisionReq, func(ctx context.Context, tx *gorm.DB, r *m.Subject) (bool, error) {
		target := "disabled"
		action := "disable"
		if req.Enabled {
			target = "active"
			action = "enable"
		}
		if r.Status == target {
			return false, nil
		}
		if !req.Enabled {
			exists, err := s.model.HasResourceHistory(ctx, r.ID)
			if err != nil {
				return false, err
			}
			if exists {
				return false, e.Err(e.ErrConflict)
			}
		}
		if err := s.audit(ctx, tx, r, "subject", r.ID, action, "", req.Reason); err != nil {
			return false, err
		}
		r.Status = target
		return true, nil
	})
}
func (s *Service) ListGovernance(ctx context.Context, req *d.SubjectQuery) (*d.SubjectPage, error) {
	if req == nil {
		return nil, e.Err(e.ErrInput)
	}
	query := *req
	if query.Limit == 0 {
		query.Limit = 20
	}
	req = &query
	if req.Limit < 1 || req.Limit > 100 || (req.After != "" && !validID(req.After)) {
		return nil, e.Err(e.ErrInput)
	}
	if _, err := actorID(ctx); err != nil {
		return nil, err
	}
	out := &d.SubjectPage{Items: []d.SubjectResp{}}
	_, err := database.WithTx(ctx, s.db, func(tx *gorm.DB) (struct{}, error) {
		ctx := tx.Statement.Context
		if err := s.admin.RequireActiveSuperAdminTx(ctx, tx); err != nil {
			return struct{}{}, err
		}
		a, err := actorID(ctx)
		if err != nil {
			return struct{}{}, err
		}
		if err := rls.ScopeGovernanceDirectoryTx(tx, a); err != nil {
			return struct{}{}, err
		}
		rows, err := s.model.List(ctx, req.After, req.Limit+1)
		if err != nil {
			return struct{}{}, err
		}
		if len(rows) > req.Limit {
			out.HasMore = true
			rows = rows[:req.Limit]
		}
		for _, r := range rows {
			out.Items = append(out.Items, subjectResp(&r))
		}
		if out.HasMore {
			out.Next = rows[len(rows)-1].ID
		}
		return struct{}{}, nil
	})
	if err != nil {
		return nil, dbError(err)
	}
	return out, nil
}
func (s *Service) GetGovernance(ctx context.Context, id string) (*d.GovernanceDetail, error) {
	out := &d.GovernanceDetail{Members: []d.MemberResp{}, Sites: []d.SiteGrantResp{}}
	err := s.governanceTx(ctx, id, func(tx *gorm.DB) error {
		ctx := tx.Statement.Context
		r, err := s.model.Subject(ctx, id, false)
		if err != nil {
			return err
		}
		members, sites, err := s.model.Detail(ctx, id)
		if err != nil {
			return err
		}
		if len(members) > 200 || len(sites) > 200 {
			return e.Err(e.ErrConflict)
		}
		out.Subject = subjectResp(r)
		for _, v := range members {
			out.Members = append(out.Members, d.MemberResp{AdminID: v.AdminID, Status: v.Status})
		}
		for _, v := range sites {
			out.Sites = append(out.Sites, d.SiteGrantResp{AdminID: v.AdminID, SiteRef: d.SiteRef{ProjectID: v.ProjectID, SiteID: v.SiteID}, Capability: d.Capability(v.Capability), Status: v.Status})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
