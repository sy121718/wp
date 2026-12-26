package aiservice

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
)

var errManagerConflict = facing.WithStatus(aienums.Err(aienums.ErrManagerConflict), http.StatusConflict)

type WorkbenchManager struct {
	MemoryAction          string
	CanWatchPages         bool
	Query                 aidto.ManagerQuery
	ProjectName, SiteName string
	Memories              []aimodel.Memory
	Schedules             []ManagedSchedule
	Paging                pagination.Page
}

type ManagedSchedule struct {
	aimodel.Schedule
	CanRun, CanChange bool
	NextAction        string
	TaskID            string
}

func nextPauseAction(enabled bool) string {
	if enabled {
		return "pause"
	}
	return "resume"
}

func managedSchedule(r aimodel.Schedule) ManagedSchedule {
	row := ManagedSchedule{Schedule: r, CanChange: r.RunID == nil}
	if row.CanChange {
		row.CanRun = r.Enabled
		row.NextAction = nextPauseAction(r.Enabled)
	}
	if r.LastTask != nil {
		row.TaskID = *r.LastTask
	}
	return row
}

func (scope workbenchScope) siteName() string {
	for _, site := range scope.sites {
		if site.ID == scope.site {
			return site.Name
		}
	}
	return ""
}

func (s *Service) WorkbenchManager(ctx context.Context, uid int64, q *aidto.ManagerQuery) (*WorkbenchManager, error) {
	scope, err := s.workbenchScope(ctx, uid, q.ProjectID, q.SiteID, true)
	if err != nil {
		return nil, err
	}
	k := aimodel.MemoryScope{OwnerID: uid, ProjectID: scope.project, SiteID: scope.site}
	out := &WorkbenchManager{Query: *q, ProjectName: scope.name, SiteName: scope.siteName()}
	out.Query.ProjectID, out.Query.SiteID, out.Query.Search = scope.project, scope.site, strings.TrimSpace(q.Search)

	const pageSize = 12
	switch q.Panel {
	case "memory":
		paused, err := s.m.MemoryPaused(ctx, k)
		if err != nil {
			return nil, err
		}
		out.MemoryAction = nextPauseAction(!paused)
		count, err := s.m.CountMemories(ctx, k, q.Category, out.Query.Search)
		if err != nil {
			return nil, err
		}
		out.Paging = pagination.NewPage(count, q.Page, pageSize)
		rows, err := s.m.SearchMemories(ctx, k, q.Category, out.Query.Search, pagination.PageOffset(out.Paging.Page, pageSize), pageSize)
		if err != nil {
			return nil, err
		}
		out.Memories = rows
		for i := range out.Memories {
			out.Memories[i].UpdateTime = out.Memories[i].UpdateTime.In(scheduleZone)
		}
	case "daily":
		out.CanWatchPages = scope.site != "" && scope.ReadPages && s.pages.PageEvents != nil
		count, err := s.m.CountSchedules(ctx, k)
		if err != nil {
			return nil, err
		}
		out.Paging = pagination.NewPage(count, q.Page, pageSize)
		rows, err := s.m.SchedulePage(ctx, k, pagination.PageOffset(out.Paging.Page, pageSize), pageSize)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			r.NextRun = r.NextRun.In(scheduleZone)
			if r.StartedAt != nil {
				local := r.StartedAt.In(scheduleZone)
				r.StartedAt = &local
			}
			if r.FinishedAt != nil {
				local := r.FinishedAt.In(scheduleZone)
				r.FinishedAt = &local
			}
			row := managedSchedule(r)
			out.Schedules = append(out.Schedules, row)
		}
	default:
		return nil, facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
	}
	return out, nil
}

func (s *Service) writableScope(ctx context.Context, uid int64, rec aidto.ManagerRecord, allowCreate bool) (aimodel.MemoryScope, error) {
	k, err := normalizeMemoryScope(uid, rec.ProjectID, rec.SiteID)
	if err != nil {
		return k, facing.WithStatus(err, http.StatusBadRequest)
	}
	if !(allowCreate && rec.ID == "" && rec.Version == 0) {
		if _, err := uuid.Parse(rec.ID); err != nil || rec.Version <= 0 {
			return k, facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
		}
	}
	return k, s.ValidateWorkbenchScope(ctx, uid, k.ProjectID, k.SiteID)
}

// 已删除、版本变化和不在本作用域的记录统一返回冲突，避免泄露他人记录是否存在。
func managerWriteResult(n int64, err error) error {
	if database.IsUniqueViolation(err) || (err == nil && n != 1) {
		return errManagerConflict
	}
	return err
}

func (s *Service) WriteMemory(ctx context.Context, uid int64, req *aidto.MemoryWriteReq) error {
	k, err := s.writableScope(ctx, uid, req.ManagerRecord, true)
	if err != nil {
		return err
	}
	key, content := strings.TrimSpace(req.Key), strings.TrimSpace(req.Content)
	if req.Category != normalizeMemoryCategory(req.Category, key) || validateMemoryContent(key, content) != nil {
		return facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
	}
	row := &aimodel.Memory{ID: req.ID, MemoryScope: k, Category: req.Category, MemoryKey: key, Content: content, Version: req.Version, UpdateTime: time.Now().UTC()}
	if req.ID == "" {
		row.Version = 1
		return managerWriteResult(1, s.m.InsertMemory(ctx, row))
	}
	return managerWriteResult(s.m.UpdateMemory(ctx, row))
}

func (s *Service) RemoveMemory(ctx context.Context, uid int64, req *aidto.ManagerRecord) error {
	k, err := s.writableScope(ctx, uid, *req, false)
	if err != nil {
		return err
	}
	return managerWriteResult(s.m.DeleteMemory(ctx, k, req.ID, req.Version))
}

func (s *Service) WriteSchedule(ctx context.Context, uid int64, req *aidto.ScheduleWriteReq) error {
	k, err := s.writableScope(ctx, uid, req.ManagerRecord, true)
	if err != nil {
		return err
	}
	if req.Frequency == "page_live" {
		access, err := s.pages.Access(uid)
		if err != nil {
			return err
		}
		if !access.ReadPages || s.pages.PageEvents == nil {
			return facing.WithStatus(facing.New(enums.ErrPermissionDenied), http.StatusForbidden)
		}
	}
	if strings.TrimSpace(req.ProviderKey) == "" || strings.TrimSpace(req.Model) == "" {
		return facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
	}
	provider, model, err := s.ResolveWorkbenchModel(ctx, req.ProviderKey, req.Model)
	if err != nil {
		return err
	}
	row, err := scheduleFromInput(k, req, provider, model, time.Now())
	if err != nil {
		return err
	}
	return s.saveSchedule(ctx, row, req.ID == "")
}

func (s *Service) saveSchedule(ctx context.Context, row *aimodel.Schedule, create bool) error {
	return s.m.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if create {
			return s.m.CreateScheduleTx(tx, row)
		}
		return managerWriteResult(s.m.UpdateScheduleTx(tx, row))
	})
}

func (s *Service) SwitchMemory(ctx context.Context, uid int64, req *aidto.MemorySwitchReq) error {
	if req.Action != "pause" && req.Action != "resume" {
		return facing.WithStatus(ErrInvalidParam, http.StatusBadRequest)
	}
	scope, err := s.workbenchScope(ctx, uid, req.ProjectID, req.SiteID, false)
	if err != nil {
		return err
	}
	return s.m.PauseMemory(ctx, aimodel.MemoryScope{OwnerID: uid, ProjectID: scope.project, SiteID: scope.site}, req.Action == "pause")
}
