package businessentityservice

import (
	"context"
	"errors"
	admincontract "go_wp/internal/module/admin/contract"
	d "go_wp/internal/module/businessentity/dto"
	e "go_wp/internal/module/businessentity/enums"
	m "go_wp/internal/module/businessentity/model"
	"go_wp/pkg/database"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
	"sort"
	"strconv"
	"strings"
)

func normalizedResources(resources []d.ResourceRef, caps []d.Capability) ([]d.ResourceRef, []string, error) {
	if len(resources) == 0 || len(resources) > 200 || len(caps) == 0 || len(caps) > 4 {
		return nil, nil, e.Err(e.ErrInput)
	}
	seen := map[string]bool{}
	cs := []string{}
	for _, c := range caps {
		if !c.Valid() {
			return nil, nil, e.Err(e.ErrInput)
		}
		if seen[string(c)] {
			continue
		}
		seen[string(c)] = true
		cs = append(cs, string(c))
	}
	rs := []d.ResourceRef{}
	seen = map[string]bool{}
	for _, r := range resources {
		if r.Key == "" || len(r.Key) > 80 || strings.TrimSpace(r.Key) != r.Key {
			return nil, nil, e.Err(e.ErrInput)
		}
		for _, c := range cs {
			if !d.ResourceCapability(r.Kind, d.Capability(c)) {
				return nil, nil, e.Err(e.ErrInput)
			}
		}
		key := r.Kind + "\x00" + r.Key
		if !seen[key] {
			seen[key] = true
			rs = append(rs, r)
		}
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].Kind+rs[i].Key < rs[j].Kind+rs[j].Key })
	return rs, cs, nil
}
func (s *Service) Require(ctx context.Context, req d.AccessRequest) error {
	resources, caps, err := normalizedResources(req.Resources, req.Capabilities)
	if err != nil {
		return err
	}
	check := func(tx *gorm.DB) error {
		ctx := tx.Statement.Context
		a, err := actorID(ctx)
		if err != nil {
			return err
		}
		kinds, keys := []string{}, []string{}
		for _, r := range resources {
			kinds = append(kinds, r.Kind)
			keys = append(keys, r.Key)
		}
		rows, err := s.model.ResourceGrants(ctx, req.SubjectID, a, kinds, keys, caps)
		if err != nil {
			return err
		}
		allowed := map[string]bool{}
		for _, r := range rows {
			allowed[r.ResourceKind+"\x00"+r.ResourceKey+"\x00"+r.Capability] = true
		}
		for _, r := range resources {
			for _, c := range caps {
				if !allowed[r.Kind+"\x00"+r.Key+"\x00"+c] {
					return e.Err(e.ErrForbidden)
				}
			}
		}
		if req.Site != nil {
			rows, err := s.model.SiteGrants(ctx, req.SubjectID, a, req.Site.ProjectID, req.Site.SiteID, caps)
			if err != nil {
				return err
			}
			if len(rows) != len(caps) {
				return e.Err(e.ErrForbidden)
			}
		}
		return nil
	}
	if req.Site != nil {
		return s.WithinBusinessTx(ctx, req.SubjectID, *req.Site, check)
	}
	return s.WithinSubjectTx(ctx, req.SubjectID, check)
}
func (s *Service) SetResourceGrantsTx(ctx context.Context, tx *gorm.DB, req d.ResourceGrantChange) error {
	if database.EnsureActiveTx(ctx) != nil || !activeTx(ctx, tx) || !validID(req.SubjectID) || req.TargetAdminID == 0 || !reasonValid(req.Reason) {
		return e.Err(e.ErrInput)
	}
	id, a, _, ok := database.ActiveSubject(ctx)
	actor, err := actorID(ctx)
	if err != nil {
		return err
	}
	if !ok || id != req.SubjectID || a != actor {
		return e.Err(e.ErrForbidden)
	}
	resources, _, err := normalizedResources(req.Resources, []d.Capability{req.Capability})
	if err != nil {
		return err
	}
	if err := s.admin.RequireActiveSuperAdminTx(ctx, tx); err != nil {
		return err
	}
	if err := rls.ScopeGovernanceTx(tx); err != nil {
		return err
	}
	locked, err := s.model.LockScope(ctx, req.SubjectID, actor)
	if err != nil {
		return err
	}
	if !locked {
		return e.Err(e.ErrForbidden)
	}
	subject, err := s.lockRevision(ctx, req.SubjectID, req.ExpectedAuthRevision)
	if err != nil {
		return err
	}
	if subject.Status != "active" {
		return e.Err(e.ErrForbidden)
	}
	active, err := s.admin.AdminActive(ctx, req.TargetAdminID)
	if err != nil {
		return err
	}
	if !active {
		return e.Err(e.ErrNotFound)
	}
	member, err := s.model.Member(ctx, id, req.TargetAdminID)
	if err != nil || member.Status != "active" {
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		return e.Err(e.ErrNotFound)
	}
	changed := false
	for _, r := range resources {
		row := m.ResourceGrant{SubjectID: id, AdminID: req.TargetAdminID, ResourceKind: r.Kind, ResourceKey: r.Key, Capability: string(req.Capability), Status: status(req.Enabled), Revision: 1, Audit: auditFields(ctx, req.Reason)}
		old, err := s.model.Resource(ctx, row)
		if err == nil {
			if old.Status == row.Status {
				continue
			}
			row.Revision = old.Revision + 1
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := s.model.PutResourceTx(ctx, tx, &row); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, subject, "resource_grant", strconv.FormatUint(req.TargetAdminID, 10)+":"+r.Kind+":"+r.Key, grantAction(req.Enabled), string(req.Capability), req.Reason); err != nil {
			return err
		}
		changed = true
	}
	if changed {
		return s.bump(ctx, tx, subject, req.Reason)
	}
	return nil
}
func (s *Service) audit(ctx context.Context, tx *gorm.DB, subject *m.Subject, kind, key, action, capability, reason string) error {
	return s.admin.RecordGovernanceTx(ctx, tx, admincontract.GovernanceAudit{SubjectID: subject.ID, TargetKind: kind, TargetKey: key, Action: action, Capability: capability, BeforeRevision: subject.AuthRevision, AfterRevision: subject.AuthRevision + 1, Reason: reason})
}
func grantAction(enabled bool) string {
	if enabled {
		return "grant"
	}
	return "revoke"
}
