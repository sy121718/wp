package businessentityservice

import (
	"context"
	"errors"
	"github.com/google/uuid"
	admincontract "go_wp/internal/module/admin/contract"
	becontract "go_wp/internal/module/businessentity/contract"
	d "go_wp/internal/module/businessentity/dto"
	e "go_wp/internal/module/businessentity/enums"
	m "go_wp/internal/module/businessentity/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/web/actor"
	"gorm.io/gorm"
	"strings"
	"time"
	"unicode/utf8"
)

type AdminPort interface {
	admincontract.AdminStatusReader
	admincontract.GovernancePort
}
type ProjectPort interface {
	Exists(context.Context, string) (bool, error)
	GetSite(context.Context, string, string) (*projectcontract.SiteResp, error)
}
type ProjectPorts struct {
	ExistsPort interface {
		Exists(context.Context, string) (bool, error)
	}
	Sites projectcontract.SiteReader
}

func (p ProjectPorts) Exists(ctx context.Context, id string) (bool, error) {
	if p.ExistsPort == nil {
		return false, e.Err(e.ErrUnavailable)
	}
	return p.ExistsPort.Exists(ctx, id)
}
func (p ProjectPorts) GetSite(ctx context.Context, pid, sid string) (*projectcontract.SiteResp, error) {
	if p.Sites == nil {
		return nil, e.Err(e.ErrUnavailable)
	}
	return p.Sites.GetSite(ctx, pid, sid)
}

type Deps struct {
	DB       *gorm.DB
	Admin    AdminPort
	Projects ProjectPort
}
type Service struct {
	db       *gorm.DB
	model    *m.Model
	admin    AdminPort
	projects ProjectPort
}

func NewService(v Deps) (*Service, error) {
	if v.DB == nil || v.Admin == nil || v.Projects == nil {
		return nil, e.Err(e.ErrUnavailable)
	}
	return &Service{db: v.DB, model: m.New(v.DB), admin: v.Admin, projects: v.Projects}, nil
}
func validID(s string) bool {
	v, err := uuid.Parse(s)
	return err == nil && v != uuid.Nil && v.String() == s
}
func actorID(ctx context.Context) (uint64, error) {
	a := actor.From(ctx)
	if a.ID <= 0 {
		return 0, e.Err(e.ErrIdentity)
	}
	return uint64(a.ID), nil
}
func reasonValid(s string) bool {
	return s == strings.TrimSpace(s) && utf8.RuneCountInString(s) > 0 && utf8.RuneCountInString(s) <= 64
}
func auditFields(ctx context.Context, reason string) m.Audit {
	a := actor.From(ctx)
	now := time.Now().UTC()
	return m.Audit{CreateBy: a.ID, UpdateBy: a.ID, Reason: reason, CreateTime: now, UpdateTime: now}
}
func status(enabled bool) string {
	if enabled {
		return "active"
	}
	return "revoked"
}
func subjectResp(r *m.Subject) d.SubjectResp {
	return d.SubjectResp{ID: r.ID, Code: r.Code, Name: r.Name, Status: r.Status, AuthRevision: r.AuthRevision}
}
func dbError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return e.Err(e.ErrNotFound)
	}
	type sqlState interface{ SQLState() string }
	var state sqlState
	if errors.As(err, &state) {
		switch state.SQLState() {
		case "23505", "23503", "23514":
			return e.Err(e.ErrConflict)
		case "42501":
			return e.Err(e.ErrForbidden)
		}
	}
	return err
}

var (
	_ becontract.AccessPort  = (*Service)(nil)
	_ becontract.ScopePort   = (*Service)(nil)
	_ becontract.GrantWriter = (*Service)(nil)
)
