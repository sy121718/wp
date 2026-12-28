package aiservice

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	"go_wp/pkg/database"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
)

var errManagerConflict = aienums.Err(aienums.ErrManagerConflict)

type WorkbenchManager struct {
	BackgroundKey         string
	Background            *aimodel.Memory
	MemoryAction          string
	CanWatchPages         bool
	Query                 aidto.ManagerQuery
	ProjectName, SiteName string
	Memories              []aimodel.Memory
	Schedules             []ManagedSchedule
	ScheduleExperts       []aicontract.ExpertOption
	Paging                pagination.Page
}

type ManagedSchedule struct {
	aimodel.Schedule
	CanRun, CanChange bool
	ExpertInvalid     bool
	ExpertName        string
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
	if r.LastTask != nil && r.Workflow != "proactive" {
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
		var excludedID string
		if scope.project != "" {
			out.BackgroundKey = projectBackgroundKey
			out.Background, err = s.m.NamedMemory(ctx, k, "fact", projectBackgroundKey)
			if err != nil {
				return nil, err
			}
			if out.Background != nil {
				excludedID = out.Background.ID
			}
		}
		rows, count, err := s.m.SearchMemories(ctx, k, q.Category, out.Query.Search, excludedID, pagination.ByPage(q.Page, pageSize))
		if err != nil {
			return nil, err
		}
		out.Paging = pagination.NewPage(count, q.Page, pageSize)
		out.Memories = rows
		for i := range out.Memories {
			out.Memories[i].UpdateTime = out.Memories[i].UpdateTime.In(scheduleZone)
		}
	case "daily":
		profiles, err := s.expertProfiles(ctx, uid, scope)
		if err != nil {
			return nil, err
		}
		out.ScheduleExperts = channelExperts(profiles, "")
		names := make(map[string]string, len(out.ScheduleExperts))
		for _, opt := range out.ScheduleExperts {
			names[opt.Ref] = opt.Name
		}
		out.CanWatchPages = scope.site != "" && scope.ReadPages && s.pages.PageEvents != nil
		rows, count, err := s.m.SchedulePage(ctx, k, pagination.ByPage(q.Page, pageSize))
		if err != nil {
			return nil, err
		}
		out.Paging = pagination.NewPage(count, q.Page, pageSize)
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
			row.ExpertName = names[r.ExpertRef]
			row.ExpertInvalid = r.ExpertRef != "" && row.ExpertName == ""
			if row.ExpertInvalid {
				row.CanRun = false
				if row.NextAction == "resume" {
					row.NextAction = ""
				}
			}
			out.Schedules = append(out.Schedules, row)
		}
	default:
		return nil, ErrInvalidParam
	}
	return out, nil
}

// AttachScheduleReports 只对已经核验工程、站点的巡检分页补充仍可访问的报告编号。
func (s *TaskService) AttachScheduleReports(ctx context.Context, uid int64, out *WorkbenchManager) error {
	var ids []string
	for _, row := range out.Schedules {
		if row.Workflow == "proactive" && row.LastTask != nil {
			ids = append(ids, *row.LastTask)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	f, err := s.operationTaskScope(ctx, aimodel.ToolScope{OwnerID: uid, ProjectID: out.Query.ProjectID, SiteID: out.Query.SiteID}, false)
	if err != nil {
		return err
	}
	visible, err := s.model.ScheduleReportIDs(ctx, f, ids)
	if err != nil {
		return err
	}
	for i := range out.Schedules {
		row := &out.Schedules[i]
		if row.Workflow != "proactive" || row.LastTask == nil {
			continue
		}
		if slices.Contains(visible, *row.LastTask) {
			row.TaskID = *row.LastTask
		} else {
			row.LastTask = nil
		}
	}
	return nil
}

func (s *Service) writableScope(ctx context.Context, uid int64, rec aidto.ManagerRecord, allowCreate bool) (aimodel.MemoryScope, error) {
	k, err := normalizeMemoryScope(uid, rec.ProjectID, rec.SiteID)
	if err != nil {
		return k, facing.WithStatus(err, http.StatusBadRequest)
	}
	if !(allowCreate && rec.ID == "" && rec.Version == 0) {
		if _, err := uuid.Parse(rec.ID); err != nil || rec.Version <= 0 {
			return k, ErrInvalidParam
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
		return ErrInvalidParam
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
	if req.Frequency != "page_live" && req.Workflow != "proactive" {
		scope, err := s.workbenchScope(ctx, uid, k.ProjectID, k.SiteID, true)
		if err != nil {
			return err
		}
		if err := s.requireTarget(ctx, scope, req.Goal); err != nil {
			return err
		}
	}
	if req.Frequency == "page_live" {
		access, err := s.pages.Access(uid)
		if err != nil {
			return err
		}
		if !access.ReadPages || s.pages.PageEvents == nil {
			return enums.AuthError(enums.ErrPermissionDenied)
		}
	}
	if strings.TrimSpace(req.ProviderKey) == "" || strings.TrimSpace(req.Model) == "" {
		return ErrInvalidParam
	}
	provider, model, err := s.ResolveWorkbenchModel(ctx, req.ProviderKey, req.Model)
	if err != nil {
		return err
	}
	row, err := scheduleFromInput(k, req, provider, model, time.Now())
	if err != nil {
		return err
	}
	return s.saveSchedule(ctx, row, req.ID == "", req.Expert)
}

func (s *Service) saveSchedule(ctx context.Context, row *aimodel.Schedule, create bool, ref string) error {
	return s.m.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if ref != "" && ref != "none" {
			if err := s.m.LockExpertsTx(tx, row.MemoryScope); err != nil {
				return err
			}
			row.ExpertRef = ref
			if err := s.validateScheduleExpertTx(tx, row); err != nil {
				return err
			}
		}
		if create {
			return s.m.CreateScheduleTx(tx, row)
		}
		return managerWriteResult(s.m.UpdateScheduleTx(tx, row, ref == ""))
	})
}

func (s *Service) validateScheduleExpertTx(tx *gorm.DB, row *aimodel.Schedule) error {
	if row.ExpertRef == "" {
		return nil
	}
	rows, err := s.m.ExpertsTx(tx, row.MemoryScope, expertLimit)
	if err != nil {
		return err
	}
	_, err = channelExpert(expertProfilesOf(rows), row.ExpertRef, "")
	return err
}

func (s *Service) SwitchMemory(ctx context.Context, uid int64, req *aidto.MemorySwitchReq) error {
	if req.Action != "pause" && req.Action != "resume" {
		return ErrInvalidParam
	}
	scope, err := s.workbenchScope(ctx, uid, req.ProjectID, req.SiteID, false)
	if err != nil {
		return err
	}
	return s.m.PauseMemory(ctx, aimodel.MemoryScope{OwnerID: uid, ProjectID: scope.project, SiteID: scope.site}, req.Action == "pause")
}
