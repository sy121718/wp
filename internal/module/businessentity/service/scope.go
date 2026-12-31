package businessentityservice

import (
	"context"
	d "go_wp/internal/module/businessentity/dto"
	e "go_wp/internal/module/businessentity/enums"
	"go_wp/pkg/database"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

func (s *Service) WithinSubjectTx(ctx context.Context, id string, fn func(*gorm.DB) error) error {
	if !validID(id) || fn == nil {
		return e.Err(e.ErrInput)
	}
	a, err := actorID(ctx)
	if err != nil {
		return err
	}
	_, err = rls.InSubjectScopeTx(ctx, s.db, id, a, func(tx *gorm.DB) (struct{}, error) {
		ctx := tx.Statement.Context
		ok, err := s.admin.AdminActive(ctx, a)
		if err != nil {
			return struct{}{}, err
		}
		if !ok {
			return struct{}{}, e.Err(e.ErrIdentity)
		}
		locked, err := s.model.LockScope(ctx, id, a)
		if err != nil {
			return struct{}{}, err
		}
		if !locked {
			return struct{}{}, e.Err(e.ErrNotFound)
		}
		allowed, err := s.model.MemberAllowed(ctx, id, a)
		if err != nil {
			return struct{}{}, err
		}
		if !allowed {
			return struct{}{}, e.Err(e.ErrNotFound)
		}
		return struct{}{}, fn(tx)
	})
	return dbError(err)
}
func (s *Service) WithinBusinessTx(ctx context.Context, id string, site d.SiteRef, fn func(*gorm.DB) error) error {
	if !validID(site.ProjectID) || !validID(site.SiteID) || fn == nil {
		return e.Err(e.ErrInput)
	}
	return s.WithinSubjectTx(ctx, id, func(tx *gorm.DB) error {
		ctx := tx.Statement.Context
		binding, err := s.model.Project(ctx, site.ProjectID)
		if err != nil {
			return dbError(err)
		}
		if binding.SubjectID != id {
			return e.Err(e.ErrNotFound)
		}
		return rls.InProjectScope(ctx, s.db, site.ProjectID, func(ptx *gorm.DB) error {
			actual, err := s.projects.GetSite(ptx.Statement.Context, site.ProjectID, site.SiteID)
			if err != nil {
				return err
			}
			if actual == nil || actual.ProjectID != site.ProjectID || actual.ID != site.SiteID || actual.Status == "disabled" {
				return e.Err(e.ErrNotFound)
			}
			if err := rls.ScopeSiteTx(ptx, site.SiteID); err != nil {
				return err
			}
			return fn(ptx)
		})
	})
}
func (s *Service) governanceTx(ctx context.Context, id string, fn func(*gorm.DB) error) error {
	a, err := actorID(ctx)
	if err != nil {
		return err
	}
	if !validID(id) {
		return e.Err(e.ErrInput)
	}
	_, err = rls.InSubjectScopeTx(ctx, s.db, id, a, func(tx *gorm.DB) (struct{}, error) {
		ctx := tx.Statement.Context
		if err := s.admin.RequireActiveSuperAdminTx(ctx, tx); err != nil {
			return struct{}{}, err
		}
		if err := rls.ScopeGovernanceTx(tx); err != nil {
			return struct{}{}, err
		}
		locked, err := s.model.LockScope(ctx, id, a)
		if err != nil {
			return struct{}{}, err
		}
		if !locked {
			return struct{}{}, e.Err(e.ErrForbidden)
		}
		return struct{}{}, fn(tx)
	})
	return dbError(err)
}
func activeTx(ctx context.Context, tx *gorm.DB) bool {
	active, _, ok := database.ActiveTx(ctx)
	return ok && active != nil && tx != nil && active.Statement != nil && tx.Statement != nil && active.Statement.ConnPool == tx.Statement.ConnPool
}
